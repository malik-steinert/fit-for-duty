package app

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"regexp"
	"strings"
)

func init() {
	// The image contains nothing but this program, so no list of types from the system either.
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

//go:embed all:dist
var dist embed.FS

// build names the script the served page runs; names carry a content hash, so it changes with every build of the
// interface. Every answer says it, and a page that runs another script knows by it that it is out of date: an app
// left open on a phone over an update would otherwise go on asking the way the server used to be asked.
var build = func() string {
	index, _ := dist.ReadFile("dist/index.html") // missing where the interface was not built
	return scriptOf(index)
}()

var pageScript = regexp.MustCompile(`src="/assets/(index-[^"/]+\.js)"`)

// scriptOf finds the script of a built page, empty for anything else.
func scriptOf(page []byte) string {
	if found := pageScript.FindSubmatch(page); found != nil {
		return string(found[1])
	}
	return ""
}

func static() http.Handler {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // the directory is part of the binary
	}
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // names carry a content hash
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		server.ServeHTTP(w, r)
	})
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; "+
			"img-src 'self' blob:; connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if build != "" {
			h.Set("X-FFD-Build", build)
		}
		next.ServeHTTP(w, r)
	})
}
