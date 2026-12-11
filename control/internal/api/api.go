// Package api is the HTTP API behind the web UI.
package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CinthoDev/ckiiya-phone/control/internal/app"
	"github.com/CinthoDev/ckiiya-phone/control/internal/config"
	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
)

type Server struct {
	App    *app.App
	UI     fs.FS // built web UI; may be nil
	Log    *slog.Logger
	Secure bool // set Secure on cookies (when served over HTTPS)

	// SetupToken must accompany POST /api/setup. main generates it at start
	// while no user exists and prints it to the log and a file in the data
	// directory, so only someone with access to the box can claim it.
	// Empty means setup through the API is disabled.
	SetupToken string
	// OnSetupDone runs once the first admin exists (e.g. to delete the file).
	OnSetupDone func()

	setupMu   sync.Mutex
	loginMu   sync.Mutex
	loginFail map[string][]time.Time
}

const cookieName = "phone_session"

type ctxUser struct{}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	st := s.App.Store

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true, "version": s.App.Version})
	})
	mux.HandleFunc("GET /api/setup", s.setupStatus)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)

	// Everything below needs a session. view = any role, admin = admin only.
	view := func(p string, h http.HandlerFunc) { mux.Handle(p, s.auth(h, false)) }
	admin := func(p string, h http.HandlerFunc) { mux.Handle(p, s.auth(h, true)) }

	view("GET /api/me", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, userFrom(r)) })
	view("GET /api/status", s.status)
	view("GET /api/dashboard", s.dashboard)
	view("GET /api/presence", s.presence)
	view("GET /api/calls/active", s.activeCalls)
	view("GET /api/calls", s.calls)
	view("GET /api/queues/status", s.queueStatus)
	admin("POST /api/queues/{id}/pause", s.queuePause)

	s.registerObjects(view, admin)
	admin("PUT /api/extensions/{id}/dnd", s.setDND)
	admin("PUT /api/extensions/{id}/forward", s.setForward)

	admin("POST /api/prompts", s.uploadPrompt)
	view("GET /api/prompts/{id}/audio", s.promptAudio)

	view("GET /api/voicemail", s.voicemailBoxes)
	admin("GET /api/voicemail/{box}", s.voicemailMessages)
	admin("GET /api/voicemail/{box}/{folder}/{msg}/audio", s.voicemailAudio)
	admin("DELETE /api/voicemail/{box}/{folder}/{msg}", s.voicemailDelete)
	admin("GET /api/recordings/audio", s.recordingAudio)

	view("GET /api/settings", s.getSettings)
	admin("PUT /api/settings", s.putSettings)
	admin("POST /api/apply", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.App.Apply()) })

	admin("GET /api/users", func(w http.ResponseWriter, r *http.Request) {
		u, err := st.ListUsers()
		respond(w, u, err)
	})
	admin("POST /api/users", s.createUser)
	admin("DELETE /api/users/{id}", s.deleteUser)
	view("POST /api/password", s.changePassword)

	admin("GET /api/backup", s.backup)
	admin("POST /api/restore", s.restore)

	mux.Handle("/", s.static())
	return securityHeaders(mux)
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'")
		h.ServeHTTP(w, r)
	})
}

// static serves the single-page UI, falling back to index.html for client routes.
func (s *Server) static() http.Handler {
	if s.UI == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "web UI not built", 404)
		})
	}
	files := http.FileServerFS(s.UI)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(s.UI, p); err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		} else if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	})
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func respond(w http.ResponseWriter, v any, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "not found")
		return
	}
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint") {
			writeErr(w, 409, "an item with that name already exists")
			return
		}
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, v)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeErr(w, 415, "expected application/json")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
	if err := dec.Decode(v); err != nil {
		writeErr(w, 400, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func userFrom(r *http.Request) store.User {
	u, _ := r.Context().Value(ctxUser{}).(store.User)
	return u
}

// ---- auth ----

func (s *Server) auth(h http.HandlerFunc, adminOnly bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeErr(w, 401, "login required")
			return
		}
		u, err := s.App.Store.SessionUser(c.Value)
		if err != nil {
			writeErr(w, 401, "login required")
			return
		}
		if adminOnly && u.Role != "admin" {
			writeErr(w, 403, "admin role required")
			return
		}
		ctx := r.Context()
		r = r.WithContext(contextWithUser(ctx, u))
		h(w, r)
	})
}

func (s *Server) rateLimited(ip string) bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginFail == nil {
		s.loginFail = map[string][]time.Time{}
	}
	cut := time.Now().Add(-15 * time.Minute)
	l := s.loginFail[ip][:0]
	for _, t := range s.loginFail[ip] {
		if t.After(cut) {
			l = append(l, t)
		}
	}
	if len(l) == 0 {
		delete(s.loginFail, ip) // keep the map from growing with every IP seen
	} else {
		s.loginFail[ip] = l
	}
	return len(l) >= 10
}

func (s *Server) noteFail(ip string) {
	s.loginMu.Lock()
	if s.loginFail == nil {
		s.loginFail = map[string][]time.Time{}
	}
	s.loginFail[ip] = append(s.loginFail[ip], time.Now())
	s.loginMu.Unlock()
}

func (s *Server) startSession(w http.ResponseWriter, u store.User) {
	tok, err := s.App.Store.CreateSession(u.ID, 12*time.Hour)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: s.Secure,
		SameSite: http.SameSiteStrictMode, MaxAge: 12 * 3600})
	writeJSON(w, 200, u)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if s.rateLimited(ip) {
		writeErr(w, 429, "too many failed logins, try again in 15 minutes")
		return
	}
	var in struct{ Username, Password string }
	if !decode(w, r, &in) {
		return
	}
	u, err := s.App.Store.Authenticate(in.Username, in.Password)
	if err != nil {
		s.noteFail(ip)
		s.Log.Warn("failed login", "user", in.Username, "ip", ip)
		writeErr(w, 401, "wrong username or password")
		return
	}
	s.startSession(w, u)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.App.Store.DeleteSession(c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) setupStatus(w http.ResponseWriter, r *http.Request) {
	n, err := s.App.Store.CountUsers()
	respond(w, map[string]bool{"needs_setup": n == 0}, err)
}

// setup creates the first admin account. It only works while no user exists.
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password, Token string }
	if !decode(w, r, &in) {
		return
	}
	ip := clientIP(r)
	if s.rateLimited(ip) {
		writeErr(w, 429, "too many failed attempts, try again in 15 minutes")
		return
	}
	// One setup at a time, so two requests can't both see zero users.
	s.setupMu.Lock()
	defer s.setupMu.Unlock()
	if s.SetupToken == "" || subtle.ConstantTimeCompare([]byte(in.Token), []byte(s.SetupToken)) != 1 {
		s.noteFail(ip)
		s.Log.Warn("setup attempt with wrong token", "ip", ip)
		writeErr(w, 403, "invalid setup token")
		return
	}
	n, err := s.App.Store.CountUsers()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if n > 0 {
		writeErr(w, 409, "already set up")
		return
	}
	if msg := validateCredentials(in.Username, in.Password); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	u, err := s.App.Store.CreateUser(in.Username, in.Password, "admin")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.SetupToken = ""
	if s.OnSetupDone != nil {
		s.OnSetupDone()
	}
	s.startSession(w, u)
}

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9_.@-]{3,64}$`)

func validateCredentials(user, pass string) string {
	if !usernameRe.MatchString(user) {
		return "username must be 3-64 letters, digits or _ . @ -"
	}
	if len(pass) < 10 {
		return "password must be at least 10 characters"
	}
	return ""
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password, Role string }
	if !decode(w, r, &in) {
		return
	}
	if msg := validateCredentials(in.Username, in.Password); msg != "" {
		writeErr(w, 400, msg)
		return
	}
	if in.Role != "admin" && in.Role != "viewer" {
		writeErr(w, 400, "role must be admin or viewer")
		return
	}
	u, err := s.App.Store.CreateUser(in.Username, in.Password, in.Role)
	respond(w, u, err)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	if id == userFrom(r).ID {
		writeErr(w, 400, "you cannot delete yourself")
		return
	}
	respond(w, map[string]bool{"ok": true}, s.App.Store.DeleteUser(id))
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Current, New string }
	if !decode(w, r, &in) {
		return
	}
	u := userFrom(r)
	if _, err := s.App.Store.Authenticate(u.Username, in.Current); err != nil {
		writeErr(w, 400, "current password is wrong")
		return
	}
	if len(in.New) < 10 {
		writeErr(w, 400, "password must be at least 10 characters")
		return
	}
	if err := s.App.Store.SetPassword(u.ID, in.New); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.startSession(w, u)
}

// ---- settings ----

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"settings": s.App.Settings(), "detected_ip": config.DetectIP()})
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	in := s.App.Settings()
	if !decode(w, r, &in) {
		return
	}
	if err := in.Validate(); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if in.RecordNotice != 0 {
		if _, err := store.Get[store.Prompt](s.App.Store, store.KindPrompt, in.RecordNotice); err != nil {
			writeErr(w, 400, "the recording notice prompt does not exist")
			return
		}
	}
	if err := s.App.Store.PutSettingsRaw(in.ToMap()); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"settings": in, "apply": s.App.Apply()})
}
