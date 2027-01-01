package app

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// stream is an open page that follows the diary: what the server sends it arrives in events, one string per event.
type stream struct {
	events chan string
	ended  chan struct{}
	close  func()
}

// follow opens the stream of events with the given client; header is as for browser.send.
func follow(t *testing.T, with *http.Client, address string, header ...string) (*stream, int) {
	t.Helper()
	request, _ := http.NewRequest("GET", address, nil)
	for i := 0; i+1 < len(header); i += 2 {
		request.Header.Set(header[i], header[i+1])
	}
	response, err := with.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 {
		response.Body.Close()
		return nil, response.StatusCode
	}
	if kind := response.Header.Get("Content-Type"); kind != "text/event-stream" || response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("X-Accel-Buffering") != "no" {
		t.Errorf("headers of the stream: %v", response.Header)
	}
	s := &stream{events: make(chan string, 16), ended: make(chan struct{}), close: func() { response.Body.Close() }}
	t.Cleanup(s.close)
	go func() {
		defer close(s.ended)
		var event []string
		lines := bufio.NewScanner(response.Body)
		for lines.Scan() {
			switch line := lines.Text(); {
			case line == "" && len(event) > 0:
				s.events <- strings.Join(event, " | ")
				event = nil
			case strings.HasPrefix(line, "event: ") || strings.HasPrefix(line, "data: "):
				event = append(event, line)
			}
		}
	}()
	return s, 200
}

func (s *stream) next(t *testing.T) string {
	t.Helper()
	select {
	case event := <-s.events:
		return event
	case <-time.After(3 * time.Second):
		t.Fatal("no event within three seconds")
		return ""
	}
}

// quiet says that nothing arrives for a moment.
func (s *stream) quiet(t *testing.T, why string) {
	t.Helper()
	select {
	case event := <-s.events:
		t.Fatalf("%s, but got %q", why, event)
	case <-time.After(150 * time.Millisecond):
	}
}

func (s *stream) over(t *testing.T, why string) {
	t.Helper()
	select {
	case <-s.ended:
	case <-time.After(3 * time.Second):
		t.Fatalf("the stream goes on: %s", why)
	}
}

// from sends a request the way the page with that name does.
func (c client) from(page, method, path, body string, wantStatus int) {
	c.t.Helper()
	request, _ := http.NewRequest(method, c.base+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Remote-User", c.user)
	if page != "" {
		request.Header.Set("X-FFD-Page", page)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != wantStatus {
		c.t.Fatalf("%s %s: status %d, want %d", method, path, response.StatusCode, wantStatus)
	}
}

func TestAnOpenPageIsToldWhenItsDiaryChangesElsewhere(t *testing.T) {
	c := newClient(t)
	phone, _ := follow(t, http.DefaultClient, c.base+"/api/events?page=phone001", "Remote-User", c.user)
	// First it learns which script the served page runs, so that a page left open over an update finds out.
	if hello := phone.next(t); hello != "event: build | data: "+buildOrNone() {
		t.Fatalf("first event: %q", hello)
	}
	tablet, _ := follow(t, http.DefaultClient, c.base+"/api/events?page=tablet01", "Remote-User", c.user)
	tablet.next(t)
	other := c
	other.user = "jordan"
	hers, _ := follow(t, http.DefaultClient, c.base+"/api/events?page=hers0001", "Remote-User", other.user)
	hers.next(t)

	// The tablet logs a meal: the phone is told, the tablet knows already, and nobody else learns of it.
	c.from("tablet01", "POST", "/api/entries", oats, 201)
	if event := phone.next(t); event != "event: changed | data: 1" {
		t.Fatalf("the phone got %q", event)
	}
	tablet.quiet(t, "a page is not told about its own change")
	hers.quiet(t, "another person's diary changed")

	// A program with a key, or anything else that does not say which page it is, is news to every page.
	c.from("", "POST", "/api/measurements", weight("2026-12-27", "07:00", "80"), 201)
	if phone.next(t) != "event: changed | data: 1" || tablet.next(t) != "event: changed | data: 1" {
		t.Fatal("a change from elsewhere did not reach both pages")
	}
	// Reading changes nothing, and neither does what the server refused.
	c.from("tablet01", "GET", "/api/days/2026-12-27", "", 200)
	c.from("tablet01", "POST", "/api/entries", `{"day":"2026-12-27","time":"08:10","name":"","kcal":1}`, 400)
	c.from("tablet01", "DELETE", "/api/entries/999", "", 404)
	phone.quiet(t, "nothing changed")
	// Asking a model for an estimate saves nothing; only logging what it said does.
	for route := range quietRoutes {
		if !strings.HasPrefix(route, "POST /api/") {
			t.Errorf("%s: only a request that could be taken for a change needs to be named", route)
		}
	}
	// Several changes while a page is busy are one piece of news: it loads everything again anyway.
	for range 5 {
		c.from("tablet01", "POST", "/api/entries", oats, 201)
	}
	phone.next(t)
	hers.quiet(t, "still another person's diary")
}

func buildOrNone() string {
	if build == "" {
		return "-"
	}
	return build
}

func TestTheStreamIsOnlyForSomebodySignedInWithAPage(t *testing.T) {
	c := newClient(t)
	for address, status := range map[string]int{
		"/api/events":        400, // which page?
		"/api/events?page=":  400,
		"/api/events?page=x": 400,
		"/api/events?page=" + strings.Repeat("a", 33): 400,
		"/api/events?page=new%0Aline":                 400,
	} {
		if _, got := follow(t, http.DefaultClient, c.base+address, "Remote-User", c.user); got != status {
			t.Errorf("%s: %d", address, got)
		}
	}
	if _, got := follow(t, http.DefaultClient, c.base+"/api/events?page=nobody01"); got != 401 {
		t.Errorf("without a login: %d", got)
	}
	// A key reads the diary when it is asked to; it does not sit and listen.
	var key struct{ Token string }
	c.do("POST", "/api/keys", `{"name":"Home Assistant","write":true}`, 201, &key)
	if _, got := follow(t, http.DefaultClient, c.base+"/api/events?page=akey0001", "Authorization", "Bearer "+key.Token); got != 403 {
		t.Errorf("with a key: %d", got)
	}
	// One person cannot hold more streams open than a few devices need.
	for i := range maxStreams {
		if _, got := follow(t, http.DefaultClient, c.base+"/api/events?page=page00"+string(rune('a'+i))+"0", "Remote-User", c.user); got != 200 {
			t.Fatalf("stream %d: %d", i, got)
		}
	}
	if _, got := follow(t, http.DefaultClient, c.base+"/api/events?page=onemore0", "Remote-User", c.user); got != 429 {
		t.Errorf("one more than %d: %d", maxStreams, got)
	}
	other := c
	other.user = "jordan"
	if _, got := follow(t, http.DefaultClient, c.base+"/api/events?page=hers0001", "Remote-User", other.user); got != 200 {
		t.Errorf("somebody else is not kept out by that: %d", got)
	}
}

func TestAStreamEndsWithTheSignInItWasOpenedWith(t *testing.T) {
	loginDelay = time.Millisecond
	before := streamKeep
	streamKeep = 40 * time.Millisecond
	t.Cleanup(func() { streamKeep = before })
	b := newBrowser(serve(t, withAdmin(t, openTestStore(t), "morgan", secret), Auth{}, AISettings{}))
	b.want(204, "POST", "/api/login", `{"user":"morgan","password":"`+secret+`"}`)
	page, status := follow(t, b.http, b.base+"/api/events?page=phone001")
	if status != 200 {
		t.Fatalf("signed in: %d", status)
	}
	page.next(t)
	time.Sleep(4 * streamKeep) // it stays open while the sign-in holds
	select {
	case <-page.ended:
		t.Fatal("the stream ended although nothing happened")
	default:
	}
	b.want(204, "POST", "/api/logout", "")
	page.over(t, "its session was signed out")
	if _, status := follow(t, b.http, b.base+"/api/events?page=phone001"); status != 401 {
		t.Fatalf("after signing out: %d", status)
	}
}

func TestStreamsEndWhenTheServerStops(t *testing.T) {
	site := NewApp(openTestStore(t), Auth{DevUser: "demo"}, AISettings{}, nil, ProductSettings{})
	server := httptest.NewServer(site)
	t.Cleanup(server.Close)
	page, status := follow(t, http.DefaultClient, server.URL+"/api/events?page=phone001")
	if status != 200 {
		t.Fatalf("status %d", status)
	}
	page.next(t)
	site.Close()
	page.over(t, "the server is stopping, and would wait for it")
	site.Close() // twice is fine
}

func TestAModelsEstimateIsNoNewsButLoggingItIs(t *testing.T) {
	p := newProvider(t, meal)
	c := newClient(t, p.settings(t, `{}`))
	phone, _ := follow(t, http.DefaultClient, c.base+"/api/events?page=phone001", "Remote-User", c.user)
	phone.next(t)
	c.upload("/api/estimates", [][]byte{photo(t)}, nil, 200, nil)
	phone.quiet(t, "an estimate is not in the diary yet")
	c.do("POST", "/api/entries", oats, 201, nil)
	phone.next(t)
}

// The server limits how long a request may take to arrive and an answer to be written. A stream outlives both.
func TestAStreamOutlivesTheTimeTheServerGivesARequest(t *testing.T) {
	site := NewApp(openTestStore(t), Auth{DevUser: "demo"}, AISettings{}, nil, ProductSettings{})
	server := httptest.NewUnstartedServer(site)
	server.Config.ReadTimeout, server.Config.WriteTimeout = 60*time.Millisecond, 60*time.Millisecond
	server.Start()
	t.Cleanup(server.Close)
	page, _ := follow(t, http.DefaultClient, server.URL+"/api/events?page=phone001")
	page.next(t)
	time.Sleep(300 * time.Millisecond)
	site.events.changed("demo", "")
	if event := page.next(t); event != "event: changed | data: 1" {
		t.Fatalf("after the time limits: %q", event)
	}
}

func TestTellingNeverWaitsForAPageAndForgetsTheOnesThatLeft(t *testing.T) {
	h := newHub()
	busy, leave, _ := h.listen("morgan", "phone001")
	told := make(chan struct{})
	go func() {
		for range 3 { // nobody reads in between
			h.changed("morgan", "tablet01")
		}
		close(told)
	}()
	select {
	case <-told:
	case <-time.After(2 * time.Second):
		t.Fatal("telling a page that does not listen holds up the one who saves")
	}
	if len(busy.changed) != 1 {
		t.Fatalf("%d pieces of news are waiting, one says it all", len(busy.changed))
	}
	leave()
	if len(h.pages) != 0 {
		t.Fatalf("a page that left is still known: %v", h.pages)
	}
	h.changed("morgan", "") // nobody there is fine
}
