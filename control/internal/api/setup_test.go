package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CinthoDev/ckiiya-phone/control/internal/app"
	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
)

func newTestServer(t *testing.T, token string) (*Server, *bool) {
	st, err := store.Open(filepath.Join(t.TempDir(), "phone.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	done := false
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Server{App: &app.App{Store: st, Log: log}, Log: log, SetupToken: token, OnSetupDone: func() { done = true }}, &done
}

func post(h http.Handler, path, body, ip string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = ip + ":40000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestSetupNeedsToken(t *testing.T) {
	s, done := newTestServer(t, "s3cret-token")
	h := s.Handler()
	const creds = `"username":"admin","password":"long-enough-pw"`

	if w := post(h, "/api/setup", `{`+creds+`}`, "192.0.2.1"); w.Code != 403 {
		t.Fatalf("setup without token: %d %s", w.Code, w.Body)
	}
	if w := post(h, "/api/setup", `{`+creds+`,"token":"wrong"}`, "192.0.2.1"); w.Code != 403 {
		t.Fatalf("setup with wrong token: %d %s", w.Code, w.Body)
	}
	if n, _ := s.App.Store.CountUsers(); n != 0 {
		t.Fatalf("users created without a valid token: %d", n)
	}
	if w := post(h, "/api/setup", `{`+creds+`,"token":"s3cret-token"}`, "192.0.2.1"); w.Code != 200 {
		t.Fatalf("setup with token: %d %s", w.Code, w.Body)
	}
	if !*done {
		t.Error("OnSetupDone not called")
	}
	// The token is single-use.
	if w := post(h, "/api/setup", `{"username":"other","password":"long-enough-pw","token":"s3cret-token"}`, "192.0.2.1"); w.Code == 200 {
		t.Fatalf("second setup succeeded: %s", w.Body)
	}
}

func TestSetupDisabledWithoutToken(t *testing.T) {
	s, _ := newTestServer(t, "")
	if w := post(s.Handler(), "/api/setup", `{"username":"admin","password":"long-enough-pw","token":""}`, "192.0.2.1"); w.Code != 403 {
		t.Fatalf("setup with no server token: %d %s", w.Code, w.Body)
	}
}

func TestSetupRateLimited(t *testing.T) {
	s, _ := newTestServer(t, "s3cret-token")
	h := s.Handler()
	for i := 0; i < 10; i++ {
		post(h, "/api/setup", `{"username":"admin","password":"long-enough-pw","token":"guess"}`, "192.0.2.7")
	}
	if w := post(h, "/api/setup", `{"username":"admin","password":"long-enough-pw","token":"s3cret-token"}`, "192.0.2.7"); w.Code != 429 {
		t.Fatalf("want 429 after 10 bad tokens, got %d", w.Code)
	}
}
