package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/syncclient"
)

const (
	wsPrefix      = "/api/w/"
	maxProxyBody  = 8 << 20
	kindTeam      = "team"
	invitationsAt = "invitations"
)

// TeamRouting sends the /api/w/{ws}/... requests of team workspaces to the
// server: writes (and every invitation call) are forwarded, reads come from the
// local cache, and resources and repositories are not served at all. Personal
// and unknown workspaces go to next. kindOf returns "" for an unknown id.
func TeamRouting(kindOf func(ctx context.Context, ws string) string, proxy *syncclient.Proxy, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, wsPrefix)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		ws, rest, _ := strings.Cut(rest, "/")
		if kindOf(r.Context(), ws) != kindTeam {
			next.ServeHTTP(w, r)
			return
		}
		area, _, _ := strings.Cut(rest, "/")
		switch {
		case area == "resources" || area == "repositories":
			writeError(w, r, service.ErrNotFound)
		case area != invitationsAt && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			next.ServeHTTP(w, r)
		default:
			forward(w, r, proxy, targetOf(r), func([]byte) string { return ws }, service.ErrOfflineReadOnly)
		}
	})
}

// CreateTeamWorkspace serves POST /api/workspaces: the server creates the
// workspace and this device pulls it into its cache.
func CreateTeamWorkspace(proxy *syncclient.Proxy) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		forward(w, r, proxy, "/v1/workspaces", func(body []byte) string {
			var res struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(body, &res) // no id: nothing to pull
			return res.ID
		}, service.ErrLoginRequired)
	}
}

// targetOf is the request's own path and query: the server serves the same routes.
func targetOf(r *http.Request) string {
	if r.URL.RawQuery == "" {
		return r.URL.EscapedPath()
	}
	return r.URL.EscapedPath() + "?" + r.URL.RawQuery
}

// forward sends the request to the server target and copies its answer back.
// notLoggedIn is the error to answer while the device has no token.
func forward(w http.ResponseWriter, r *http.Request, proxy *syncclient.Proxy, target string, pullWS func([]byte) string, notLoggedIn error) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxProxyBody))
	if err != nil {
		writeError(w, r, err)
		return
	}
	res, err := proxy.Do(r.Context(), r.Method, target, r.Header.Get("Content-Type"), body, pullWS)
	if err != nil {
		if errors.Is(err, syncclient.ErrNotLoggedIn) {
			err = notLoggedIn
		}
		writeError(w, r, err)
		return
	}
	if res.ContentType != "" {
		w.Header().Set("Content-Type", res.ContentType)
	}
	w.WriteHeader(res.Status)
	_, _ = w.Write(res.Body)
}
