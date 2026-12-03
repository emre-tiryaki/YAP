package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalOnly(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, tc := range []struct {
		name   string
		dev    bool
		method string
		host   string
		origin string
		want   int
	}{
		{"localhost", false, "GET", "localhost:8080", "", 204},
		{"loopback ip", false, "POST", "127.0.0.1:8080", "", 204},
		{"foreign host (rebinding)", false, "GET", "evil.example:8080", "", 403},
		{"host without the port", false, "GET", "localhost", "", 403},
		{"other port", false, "GET", "localhost:9999", "", 403},
		{"write from the app itself", false, "POST", "localhost:8080", "http://localhost:8080", 204},
		{"write from another site", false, "POST", "localhost:8080", "https://evil.example", 403},
		{"delete from another site", false, "DELETE", "localhost:8080", "http://localhost:5173", 403},
		{"null origin", false, "PUT", "localhost:8080", "null", 403},
		{"read from another site is not blocked here", false, "GET", "localhost:8080", "https://evil.example", 204},
		{"dev server origin in dev", true, "POST", "127.0.0.1:8080", "http://localhost:5173", 204},
		{"other origin in dev", true, "POST", "127.0.0.1:8080", "http://localhost:3000", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/x", nil)
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			LocalOnly("8080", tc.dev, ok).ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
