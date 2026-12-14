// Package app ties the pieces together: it renders and applies the Asterisk
// configuration, follows Asterisk's events (registrations, phone states,
// call records) and runs housekeeping.
package app

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CinthoDev/ckiiya-phone/control/internal/asterisk"
	"github.com/CinthoDev/ckiiya-phone/control/internal/config"
	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
)

type App struct {
	Store   *store.Store
	Paths   asterisk.Paths
	AMI     *asterisk.AMI
	Log     *slog.Logger
	Version string

	mu        sync.Mutex
	lastApply ApplyResult
	transport string // TransportKey Asterisk was last started with

	state presence
}

type ApplyResult struct {
	TS        int64    `json:"ts"`
	OK        bool     `json:"ok"`
	Restarted bool     `json:"restarted"`
	Reloaded  []string `json:"reloaded"`
	Warnings  []string `json:"warnings"`
	Error     string   `json:"error,omitempty"`
}

func (a *App) Settings() config.Settings {
	m, err := a.Store.GetSettingsRaw()
	if err != nil {
		a.Log.Error("read settings", "err", err)
	}
	return config.FromMap(m)
}

func (a *App) LastApply() ApplyResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastApply
}

// Init creates the data directories and renders the configuration once so
// Asterisk can start.
func (a *App) Init() error {
	for _, d := range []string{a.Paths.Etc(), a.Paths.Spool(), a.Paths.Recordings(), a.Paths.Prompts(),
		filepath.Join(a.Paths.Data, "run"), filepath.Join(a.Paths.Data, "log"), filepath.Join(a.Paths.Data, "astdb"),
		filepath.Join(a.Paths.Data, "keys")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return err
		}
	}
	res := a.Apply()
	a.mu.Lock()
	a.transport = asterisk.TransportKey(a.Settings())
	a.mu.Unlock()
	if !res.OK {
		return errorString(res.Error)
	}
	return nil
}

type errorString string

func (e errorString) Error() string { return string(e) }

// Apply renders everything and tells Asterisk to reload what changed.
// Calls in progress are not affected by a reload. Network changes need a
// restart of Asterisk, which drops calls; the UI says so before saving.
func (a *App) Apply() ApplyResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	res := ApplyResult{TS: time.Now().Unix()}
	fail := func(err error) ApplyResult {
		res.Error = err.Error()
		a.lastApply = res
		a.Log.Error("apply failed", "err", err)
		return res
	}
	s := a.Settings()
	all, err := a.Store.LoadAll()
	if err != nil {
		return fail(err)
	}
	files, warn := asterisk.Render(a.Paths, asterisk.Input{Settings: s, All: all, AMISecret: a.AMI.Secret})
	res.Warnings = append(res.Warnings, warn...)
	changed, err := asterisk.Write(a.Paths.Etc(), files)
	if err != nil {
		return fail(err)
	}
	res.OK = true
	tk := asterisk.TransportKey(s)
	if a.transport != "" && tk != a.transport && a.AMI.Connected() {
		if _, err := a.AMI.Command("core restart now"); err != nil {
			res.Warnings = append(res.Warnings, "restart failed: "+err.Error())
		} else {
			res.Restarted = true
			a.transport = tk
		}
	} else if len(changed) > 0 && a.AMI.Connected() {
		cmds := map[string]bool{}
		for _, f := range changed {
			if c := asterisk.Reloads[f]; c != "" && !cmds[c] {
				cmds[c] = true
				if _, err := a.AMI.Command(c); err != nil {
					res.Warnings = append(res.Warnings, "live reload failed: "+err.Error())
				}
			}
		}
		res.Reloaded = changed
	}
	if a.transport == "" {
		a.transport = tk
	}
	a.lastApply = res
	a.Log.Info("applied", "changed", strings.Join(changed, ","), "restarted", res.Restarted, "warnings", len(res.Warnings))
	return res
}

// OnConnect runs after every (re)connection to Asterisk: Asterisk may have
// restarted and read files written while it was down, and our view of
// phone states must be rebuilt.
func (a *App) OnConnect() {
	a.mu.Lock()
	a.transport = asterisk.TransportKey(a.Settings())
	a.mu.Unlock()
	a.refreshPresence()
}

// Housekeeping prunes old call records and recordings, and rotates logs.
func (a *App) Housekeeping(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s := a.Settings()
		recs, err := a.Store.Prune(ctx, time.Now(), s.CDRDays, s.RecordingDays)
		if err != nil {
			a.Log.Error("prune", "err", err)
		}
		for _, r := range recs {
			if p, ok := a.RecordingPath(r); ok {
				os.Remove(p)
			}
		}
		a.rotateLog()
	}
}

func (a *App) rotateLog() {
	p := filepath.Join(a.Paths.Data, "log", "messages")
	if fi, err := os.Stat(p); err != nil || fi.Size() < 20<<20 {
		return
	}
	if _, err := a.AMI.Command("logger rotate"); err != nil {
		return
	}
	// "rotate" strategy keeps messages.0, .1, ...; keep three.
	for i := 3; i < 50; i++ {
		os.Remove(p + "." + strconv.Itoa(i))
	}
}

// RecordingPath resolves a recording's relative path safely inside the recordings directory.
func (a *App) RecordingPath(rel string) (string, bool) {
	if rel == "" || strings.Contains(rel, "..") || strings.HasPrefix(rel, "/") || !strings.HasSuffix(rel, ".wav") {
		return "", false
	}
	p := filepath.Join(a.Paths.Recordings(), filepath.FromSlash(rel))
	if !strings.HasPrefix(p, a.Paths.Recordings()+string(filepath.Separator)) {
		return "", false
	}
	return p, true
}
