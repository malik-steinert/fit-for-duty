package app

import (
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"
)

// An open page follows the diary of its person over one request that stays open (server-sent events). The server
// says nothing but "something changed": the page then asks again for what it shows, the way it does after a change
// of its own, so there is no second way for data to reach it.

const maxStreams = 12 // open pages one person can have told; a household's devices, not a way to tie up the server

// streamKeep is how often a silent stream is checked: whether the sign-in it was opened with still holds, and with
// a line that keeps proxies from closing it and shows a page that is gone.
var streamKeep = 25 * time.Second

// quietRoutes change nothing an open page shows: they ask a model or a product database, and what comes of it is
// only saved by a request of its own. Every other request that is not a GET is news, so a new route is, too.
var quietRoutes = map[string]bool{
	"POST /api/estimates":         true,
	"POST /api/workout-estimates": true,
	"POST /api/products":          true,
	"POST /api/admin/ai/test":     true,
}

var pageName = regexp.MustCompile(`^[a-z0-9]{8,32}$`)

// hub knows the open pages by the person they belong to.
type hub struct {
	mu      sync.Mutex
	pages   map[string]map[*listener]struct{}
	stopped chan struct{}
	stop    sync.Once
}

// listener is one open page. Its channel holds at most one piece of news: a page that is told once loads everything
// again, however much changed.
type listener struct {
	page    string
	changed chan struct{}
}

func newHub() *hub {
	return &hub{pages: map[string]map[*listener]struct{}{}, stopped: make(chan struct{})}
}

// listen adds a page of owner, unless that person has too many open; leave takes it away again.
func (h *hub) listen(owner, page string) (l *listener, leave func(), ok bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.pages[owner]) >= maxStreams {
		return nil, nil, false
	}
	l = &listener{page, make(chan struct{}, 1)}
	if h.pages[owner] == nil {
		h.pages[owner] = map[*listener]struct{}{}
	}
	h.pages[owner][l] = struct{}{}
	return l, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.pages[owner], l)
		if len(h.pages[owner]) == 0 {
			delete(h.pages, owner)
		}
	}, true
}

// changed tells every open page of owner, except the one the change came from. It never waits for a page.
func (h *hub) changed(owner, from string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for l := range h.pages[owner] {
		if l.page == from {
			continue
		}
		select {
		case l.changed <- struct{}{}:
		default: // it has not picked up the last news yet, which says the same
		}
	}
}

// close ends every stream, so that stopping the server does not wait for pages that would stay for hours.
func (h *hub) close() { h.stop.Do(func() { close(h.stopped) }) }

func (a *App) getEvents(w http.ResponseWriter, r *http.Request) {
	owner, ok := a.signedIn(w, r)
	if !ok {
		return
	}
	page := r.FormValue("page")
	if !pageName.MatchString(page) {
		reply(w, http.StatusBadRequest, map[string]string{"error": "page must be 8 to 32 letters or digits"})
		return
	}
	mine, leave, ok := a.events.listen(owner, page)
	if !ok {
		reply(w, http.StatusTooManyRequests, map[string]string{"error": "too many open pages"})
		return
	}
	defer leave()

	control := http.NewResponseController(w)
	send := func(text string) bool { // the server's own time limit is for answers that end
		control.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := io.WriteString(w, text); err != nil {
			return false
		}
		return control.Flush() == nil
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no") // nginx would otherwise collect the events
	served := build
	if served == "" {
		served = "-"
	}
	// The script of the served page comes first: a page left open over an update of the server learns of it here.
	if !send("retry: 2000\nevent: build\ndata: " + served + "\n\n") {
		return
	}
	keep := time.NewTicker(streamKeep)
	defer keep.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-a.events.stopped:
			return
		case <-mine.changed:
			if !send("event: changed\ndata: 1\n\n") {
				return
			}
		case <-keep.C:
			// Signed out, locked, renamed or deleted since: the stream ends, and the page has to ask anew.
			if still, err := a.who(r); err != nil || still != owner || !send(": keep\n\n") {
				return
			}
		}
	}
}
