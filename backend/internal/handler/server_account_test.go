package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/storage"
	"github.com/emre-tiryaki/YAP/backend/internal/syncclient"
)

type noTokens struct{}

func (noTokens) Get(string) (string, error) { return "", model.ErrNoCredential }
func (noTokens) Set(string, string) error   { return nil }
func (noTokens) Delete(string) error        { return nil }

// serverMux wires the server account and sync status routes of the local
// app against serverURL (empty: account features off).
func serverMux(t *testing.T, serverURL string) (*http.ServeMux, *syncclient.Hub) {
	t.Helper()
	e := newTestEnv(t)
	store, err := storage.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	identity := service.NewIdentity(e.session)
	accounts := service.NewAccountService(e.db, repository.NewAccountRepository(), repository.NewResourceRepository(),
		repository.NewWorkspaceRepository(), repository.NewSettingsRepository(), store, "tester")
	sessions := service.NewSessionService(e.db, repository.NewSessionRepository(), repository.NewRoleRepository())
	hub := syncclient.NewHub()
	engine := syncclient.NewEngine(context.Background(), e.db, serverURL, identity.Current, noTokens{}, hub)
	svc := service.NewServerAccountService(e.db, repository.NewLocalAccountRepository(), accounts, sessions,
		identity, engine, noTokens{}, serverURL, t.TempDir())
	mux := http.NewServeMux()
	NewServerAccountHandler(svc).Register(mux)
	NewSyncStatusHandler(engine, hub).Register(mux)
	return mux, hub
}

func call(mux http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestServerAccountRoutesAreOffWithoutServerURL(t *testing.T) {
	mux, _ := serverMux(t, "")
	rec := call(mux, "GET", "/api/server", "")
	wantStatus(t, rec, 200)
	if st := decode[serverStatusResponse](t, rec); st.Configured || st.LoggedIn {
		t.Errorf("status = %+v", st)
	}
	for _, r := range [][2]string{{"POST", "/api/server/login"}, {"POST", "/api/server/register"}, {"POST", "/api/server/logout"},
		{"POST", "/api/server/login/resolve"}, {"GET", "/api/server/devices"}, {"DELETE", "/api/server/devices/x"}} {
		wantErrorCode(t, call(mux, r[0], r[1], `{}`), 404, "not_found")
	}
	rec = call(mux, "GET", "/api/sync/status", "")
	wantStatus(t, rec, 200)
	if st := decode[syncclient.Status](t, rec); st.State != "off" || len(st.Workspaces) != 1 || st.Workspaces[0].State != "synced" {
		t.Errorf("sync status = %+v", st)
	}
}

func TestServerAccountPassesServerAnswersThrough(t *testing.T) {
	status, body := 401, `{"error":"invalid_credentials"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	mux, _ := serverMux(t, srv.URL)

	wantErrorCode(t, call(mux, "POST", "/api/server/login", `{"email":"a@b.c","password":"x"}`), 401, "invalid_credentials")
	status, body = 409, `{"error":"email_taken"}`
	wantErrorCode(t, call(mux, "POST", "/api/server/register", `{"email":"a@b.c","password":"x","display_name":"A"}`), 409, "email_taken")
	wantErrorCode(t, call(mux, "POST", "/api/server/login/resolve", `{"mode":"merge"}`), 404, "not_found")
	wantErrorCode(t, call(mux, "POST", "/api/server/login/resolve", `{"mode":"x"}`), 400, "invalid_input")

	srv.Close()
	wantErrorCode(t, call(mux, "POST", "/api/server/login", `{"email":"a@b.c","password":"x"}`), 502, "server_unavailable")
	wantErrorCode(t, call(mux, "GET", "/api/server/devices", ""), 502, "server_unavailable")
	wantStatus(t, call(mux, "POST", "/api/server/logout", ""), 204)
}

func TestEventsStreamsChangedAndStatus(t *testing.T) {
	mux, hub := serverMux(t, "")
	srv := httptest.NewServer(mux)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type = %q", ct)
	}
	hub.Publish(syncclient.Event{Kind: "changed", WS: "w1"})
	hub.Publish(syncclient.Event{Kind: "status", State: "offline"})
	buf := make([]byte, 256)
	var got string
	for !strings.Contains(got, "offline") {
		n, err := resp.Body.Read(buf)
		got += string(buf[:n])
		if err != nil {
			break
		}
	}
	want := "event: changed\ndata: {\"ws\":\"w1\"}\n\nevent: status\ndata: {\"state\":\"offline\"}\n\n"
	if got != want {
		t.Errorf("stream = %q, want %q", got, want)
	}
}
