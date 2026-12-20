//go:build frontend

package frontend

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestEmbeddedFrontend(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux)
	get := func(path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Fatalf("%s: got %d, want %d", path, w.Code, status)
		}
		return w
	}
	for _, path := range []string{"/", "/manage", "/manage/", "/manage/index.html"} {
		w := get(path, 200)
		if !bytes.Equal(w.Body.Bytes(), index) || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s: expected Vite entry", path)
		}
	}
	links := regexp.MustCompile(`(?:src|href)="(/[^"]+)"`).FindAllSubmatch(index, -1)
	if len(links) == 0 {
		t.Fatal("missing frontend assets")
	}
	for _, link := range links {
		if w := get(string(link[1]), 200); w.Body.Len() == 0 || strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Errorf("invalid asset %s", link[1])
		}
	}
	get("/art.svg", 200)
	for _, path := range []string{"/manage/missing", "/assets/", "/assets/missing.js", "/qiezi/api/missing", "/.env"} {
		get(path, 404)
	}
}
