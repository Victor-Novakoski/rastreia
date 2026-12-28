package server

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestSite(t *testing.T, opts Options) http.Handler {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "web")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "assets"), 0o755))
	for name, body := range map[string]string{
		"index.html": "<html>front</html>", "assets/app-1a2b.js": "js", "manifest.webmanifest": "{}", "../secret.txt": "secret",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600))
	}
	h, err := WithWeb(New(testDeps(opts)), dir, opts.Production)
	require.NoError(t, err)
	return h
}

func TestWeb_FrontAndAPIOnTheSameOrigin(t *testing.T) {
	h := newTestSite(t, Options{})
	front := func(path string) {
		t.Helper()
		rec := get(h, path, nil)
		assert.Equal(t, http.StatusOK, rec.Code, path)
		assert.Contains(t, rec.Body.String(), "front", path)
	}
	front("/")
	// Reloading a page of the front opens the front, not a 404.
	front("/transportadora/entregas/1")
	front("/motorista/rota")
	front("/rastreio/RS7K2M9QXA4P")

	rec := get(h, "/health", nil)
	assert.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
	assert.Equal(t, http.StatusUnauthorized, get(h, "/deliveries", nil).Code)
	assert.Equal(t, http.StatusUnauthorized, get(h, "/deliveries/1", nil).Code)
	assert.Equal(t, http.StatusMethodNotAllowed, get(h, "/auth/login", nil).Code)

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/rastreio", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestWeb_Files(t *testing.T) {
	h := newTestSite(t, Options{})
	rec := get(h, "/assets/app-1a2b.js", nil)
	assert.Equal(t, "js", rec.Body.String())
	assert.Contains(t, rec.Header().Get("Cache-Control"), "immutable")
	assert.Contains(t, rec.Header().Get("Content-Type"), "javascript")
	assert.Equal(t, "application/manifest+json", get(h, "/manifest.webmanifest", nil).Header().Get("Content-Type"))

	for _, path := range []string{"/assets/old-9z.js", "/../secret.txt", "/assets/../../secret.txt", "/%2e%2e/secret.txt"} {
		rec := get(h, path, nil)
		assert.Equal(t, http.StatusNotFound, rec.Code, path)
		assert.NotContains(t, rec.Body.String(), "secret", path)
	}
}

func TestWeb_Headers(t *testing.T) {
	rec := get(newTestSite(t, Options{Production: true}), "/", nil)
	assert.Equal(t, "frame-ancestors 'none'", rec.Header().Get("Content-Security-Policy"))
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", rec.Header().Get("Referrer-Policy"))
	assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	assert.NotEmpty(t, rec.Header().Get("Strict-Transport-Security"))
}

func TestWeb_FilesDoNotCountInTheRateLimit(t *testing.T) {
	h := newTestSite(t, Options{RateLimit: 1})
	for range 5 {
		assert.Equal(t, http.StatusOK, get(h, "/", nil).Code)
	}
	assert.Equal(t, http.StatusOK, get(h, "/health", nil).Code)
	assert.Equal(t, http.StatusTooManyRequests, get(h, "/health", nil).Code)
}

func TestWeb_NeedsABuild(t *testing.T) {
	_, err := WithWeb(New(testDeps(Options{})), t.TempDir(), false)
	assert.ErrorContains(t, err, "index.html")
	_, err = WithWeb(New(testDeps(Options{})), "/does/not/exist", false)
	assert.Error(t, err)
}
