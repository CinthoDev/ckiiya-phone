// ckiiya-phone is the Ckiiya Phone control service: web UI and API,
// configuration generator for Asterisk, and collector for call records and
// phone states over AMI.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/CinthoDev/ckiiya-phone/control/internal/api"
	"github.com/CinthoDev/ckiiya-phone/control/internal/app"
	"github.com/CinthoDev/ckiiya-phone/control/internal/asterisk"
	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
	"github.com/CinthoDev/ckiiya-phone/control/internal/webui"
)

var version = "dev"

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func main() {
	dataDir := flag.String("data", env("PHONE_DATA_DIR", "/var/lib/ckiiya-phone"), "data directory (shared with Asterisk)")
	listen := flag.String("listen", env("PHONE_LISTEN", ":8080"), "web UI / API listen address")
	adminUser := flag.String("admin-user", env("PHONE_ADMIN_USER", ""), "create this admin on first start (optional)")
	adminPass := flag.String("admin-password", env("PHONE_ADMIN_PASSWORD", ""), "password for -admin-user")
	tlsCert := flag.String("web-cert", env("PHONE_WEB_CERT", ""), "serve the UI over HTTPS with this certificate")
	tlsKey := flag.String("web-key", env("PHONE_WEB_KEY", ""), "key for -web-cert")
	sounds := flag.String("asterisk-data", env("PHONE_ASTERISK_DATA", "/var/lib/asterisk"), "Asterisk's data directory (sounds, documentation)")
	moh := flag.String("moh", env("PHONE_MOH_DIR", "/usr/share/asterisk/moh"), "music on hold directory")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := os.MkdirAll(*dataDir, 0o750); err != nil {
		log.Error("data dir", "err", err)
		os.Exit(1)
	}
	st, err := store.Open(filepath.Join(*dataDir, "phone.db"))
	if err != nil {
		log.Error("open database", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	if *adminUser != "" && *adminPass != "" {
		if n, _ := st.CountUsers(); n == 0 {
			if _, err := st.CreateUser(*adminUser, *adminPass, "admin"); err != nil {
				log.Error("create admin", "err", err)
			} else {
				log.Info("created admin user", "user", *adminUser)
			}
		}
	}

	// While no user exists, the web setup screen needs a one-time token that
	// only someone with access to this machine can read.
	setupToken, tokenFile := "", filepath.Join(*dataDir, "setup-token")
	if n, err := st.CountUsers(); err == nil && n == 0 {
		setupToken = env("PHONE_SETUP_TOKEN", randomHex(16))
		if err := os.WriteFile(tokenFile, []byte(setupToken+"\n"), 0o600); err != nil {
			log.Warn("write setup token file", "err", err)
		}
		log.Info("no admin yet: open the web UI and enter this setup token", "token", setupToken, "file", tokenFile)
	} else {
		os.Remove(tokenFile)
	}

	secret, err := st.Secret("ami", func() string { return randomHex(24) })
	if err != nil {
		log.Error("AMI secret", "err", err)
		os.Exit(1)
	}
	paths := asterisk.DefaultPaths(*dataDir)
	paths.Sounds, paths.MOH = *sounds, *moh
	ami := &asterisk.AMI{Addr: fmt.Sprintf("127.0.0.1:%d", asterisk.AMIPort), User: "ckiiya", Secret: secret, Log: log}
	a := &app.App{Store: st, Paths: paths, AMI: ami, Log: log, Version: version}
	ami.OnEvent, ami.OnConnect = a.OnEvent, a.OnConnect

	// Render everything once at boot so Asterisk can start.
	if err := a.Init(); err != nil {
		log.Error("initial render failed", "err", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go ami.Run(ctx)
	go a.Housekeeping(ctx)

	srv := &api.Server{App: a, UI: webui.FS(), Log: log, Secure: *tlsCert != "",
		SetupToken: setupToken, OnSetupDone: func() { os.Remove(tokenFile) }}
	hs := &http.Server{Addr: *listen, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		hs.Shutdown(sh)
	}()
	log.Info("ckiiya-phone started", "version", version, "listen", *listen, "data", *dataDir)
	if *tlsCert != "" {
		err = hs.ListenAndServeTLS(*tlsCert, *tlsKey)
	} else {
		err = hs.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("http", "err", err)
		os.Exit(1)
	}
}
