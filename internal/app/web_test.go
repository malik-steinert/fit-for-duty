package app

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// get needs no login: the page itself is public, only the diary behind /api is not.
func (c client) get(path string) (*http.Response, []byte) {
	c.t.Helper()
	response, err := http.Get(c.base + path)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	return response, raw
}

func TestPageCanBeInstalledAsAnApp(t *testing.T) {
	c := newClient(t)
	page, html := c.get("/")
	if page.StatusCode != 200 || !strings.Contains(string(html), "<title>") {
		t.Skip("the interface is not built: cd ui && npm run build")
	}
	// Behind a login proxy the browser must send its cookie to get the manifest at all.
	if !strings.Contains(string(html), `rel="manifest" href="/manifest.webmanifest" crossorigin="use-credentials"`) ||
		!strings.Contains(string(html), `rel="apple-touch-icon" href="/apple-touch-icon.png"`) {
		t.Fatalf("the page does not link manifest and touch icon: %s", html)
	}
	response, raw := c.get("/manifest.webmanifest")
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "application/manifest+json" {
		t.Fatalf("manifest: status %d, type %q", response.StatusCode, response.Header.Get("Content-Type"))
	}
	var manifest struct {
		Name, ID, Scope, Display string
		StartURL                 string `json:"start_url"`
		Icons                    []struct{ Src, Sizes, Type, Purpose string }
		Shortcuts                []struct{ Name, URL string }
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name == "" || manifest.ID != "/" || manifest.StartURL != "/" || manifest.Scope != "/" || manifest.Display != "standalone" {
		t.Fatalf("manifest %+v", manifest)
	}
	sizes := map[string]bool{}
	for _, icon := range append(manifest.Icons, struct{ Src, Sizes, Type, Purpose string }{"/apple-touch-icon.png", "180x180", "image/png", ""}) {
		response, picture := c.get(icon.Src)
		if response.StatusCode != 200 || response.Header.Get("Content-Type") != icon.Type || len(picture) < 500 {
			t.Fatalf("icon %s: status %d, type %q, %d bytes", icon.Src, response.StatusCode, response.Header.Get("Content-Type"), len(picture))
		}
		sizes[icon.Sizes+" "+icon.Purpose] = true
	}
	if !sizes["192x192 any"] || !sizes["512x512 any"] || !sizes["512x512 maskable"] {
		t.Fatalf("installing needs PNG icons in 192 and 512 and one that may be cropped: %v", sizes)
	}
	for _, shortcut := range manifest.Shortcuts {
		if response, _ := c.get(shortcut.URL); response.StatusCode != 200 {
			t.Fatalf("shortcut %s: status %d", shortcut.URL, response.StatusCode)
		}
	}
	if len(manifest.Shortcuts) != 3 {
		t.Fatalf("shortcuts %+v", manifest.Shortcuts)
	}
}

func TestEveryAnswerNamesTheScriptThePageShouldRun(t *testing.T) {
	for page, script := range map[string]string{
		`<head><script type="module" crossorigin src="/assets/index-BcwNXr-o.js"></script><link rel="stylesheet" href="/assets/index-D1.css"></head>`: "index-BcwNXr-o.js",
		`<script type="module" src="/src/main.ts"></script>`: "", // not a build
		``: "",
	} {
		if got := scriptOf([]byte(page)); got != script {
			t.Errorf("%s: %q", page, got)
		}
	}
	// What the server says is the script of the page it serves, on the page as on every answer of the API, also on a refusal.
	index, _ := dist.ReadFile("dist/index.html") // missing where the interface was not built, then there is nothing to say
	wanted := scriptOf(index)
	c := newClient(t)
	for _, path := range []string{"/", "/healthz", "/api/session", "/api/suggestions?day=2026-12-27", "/api/nothing"} {
		request, _ := http.NewRequest("GET", c.base+path, nil)
		request.Header.Set("Remote-User", c.user)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if got := response.Header.Get("X-FFD-Build"); got != wanted {
			t.Errorf("%s (%d): build %q, wanted %q", path, response.StatusCode, got, wanted)
		}
	}
	if wanted == "" && build != "" {
		t.Errorf("build %q without a page", build)
	}
}
