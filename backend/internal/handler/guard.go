package handler

import (
	"net/http"
)

// devOrigins are where the Vite dev server runs; allowed only in dev mode.
var devOrigins = []string{"http://localhost:5173", "http://127.0.0.1:5173"}

// LocalOnly guards the local API, which now holds the server token. It
// refuses a request whose Host is not this app's address (DNS rebinding) and,
// for writes, one whose Origin is another site (CSRF). Requests without an
// Origin header (curl, the Vite proxy for same-origin pages) pass.
func LocalOnly(port string, dev bool, next http.Handler) http.Handler {
	hosts := map[string]bool{"localhost:" + port: true, "127.0.0.1:" + port: true}
	origins := map[string]bool{"http://localhost:" + port: true, "http://127.0.0.1:" + port: true}
	if dev {
		for _, o := range devOrigins {
			origins[o] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hosts[r.Host] {
			writeJSON(w, http.StatusForbidden, errorResponse{Error: "forbidden"})
			return
		}
		if o := r.Header.Get("Origin"); o != "" && r.Method != http.MethodGet && r.Method != http.MethodHead && !origins[o] {
			writeJSON(w, http.StatusForbidden, errorResponse{Error: "forbidden"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
