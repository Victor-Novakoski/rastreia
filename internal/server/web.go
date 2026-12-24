package server

import (
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"
)

const indexFile = "index.html"

func init() {
	// The distroless image has no mime.types file to know this one.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// WithWeb serves the front's build (dir) and the API on the same origin, for
// hosts where they share one service. A path belongs to the API when one of
// its routes takes it; the other pages are routes of the front, so they get
// index.html. The files are public and skip the API's log and rate limit.
func WithWeb(routes chi.Routes, dir string, production bool) (http.Handler, error) {
	api, ok := routes.(http.Handler)
	if !ok {
		return nil, errors.New("web: the API routes are not a handler")
	}
	site := os.DirFS(dir)
	// Listing the files once means a request can only name one of them.
	files := map[string]bool{}
	err := fs.WalkDir(site, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files[name] = true
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("web: %w", err)
	}
	if !files[indexFile] {
		return nil, fmt.Errorf("web: no %s in %s", indexFile, dir)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			api.ServeHTTP(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		switch {
		case files[name]:
		case len(allowedMethods(routes, r.URL.Path)) > 0, path.Ext(name) != "":
			// An API route, or a missing file: the API answers its 404.
			api.ServeHTTP(w, r)
			return
		default:
			name = indexFile
		}
		webHeaders(w.Header(), name, production)
		http.ServeFileFS(w, r, site, name) //nolint:gosec // name is one of files
	}), nil
}

// webHeaders sets what the CSP <meta> of the build cannot (frame-ancestors)
// and how long each file is cached.
func webHeaders(h http.Header, name string, production bool) {
	h.Set("Content-Security-Policy", "frame-ancestors 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	// OpenStreetMap refuses map tiles without a Referer. This sends only the
	// origin to other sites, never the path with the tracking code.
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	if production {
		h.Set("Strict-Transport-Security", hsts)
	}
	if strings.HasPrefix(name, "assets/") {
		// Vite puts a hash of the content in these names.
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
}
