package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHandler(t *testing.T) {
	h := handler(fstest.MapFS{
		"index.html":    {Data: []byte("<html>app</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	})
	tests := []struct {
		path     string
		wantCode int
		wantBody string
	}{
		{"/", 200, "<html>app"},
		{"/assets/app.js", 200, "console.log"},
		{"/w/x/home", 200, "<html>app"},
		{"/assets", 200, "<html>app"},
		{"/api/nope", 404, ""},
	}
	for _, tt := range tests {
		rec := get(h, tt.path)
		if rec.Code != tt.wantCode {
			t.Errorf("%s: code = %d, want %d", tt.path, rec.Code, tt.wantCode)
		}
		if !strings.Contains(rec.Body.String(), tt.wantBody) {
			t.Errorf("%s: body = %q", tt.path, rec.Body.String())
		}
	}
}

func TestHandlerNotBuilt(t *testing.T) {
	h := handler(fstest.MapFS{".gitkeep": {}})
	for _, p := range []string{"/", "/w/x/home"} {
		rec := get(h, p)
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "make build") {
			t.Errorf("%s: %d %q", p, rec.Code, rec.Body.String())
		}
	}
	if rec := get(h, "/api/x"); rec.Code != 404 {
		t.Errorf("/api/x: code = %d", rec.Code)
	}
}
