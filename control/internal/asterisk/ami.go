package asterisk

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Msg is one AMI message (response or event). Keys keep Asterisk's case;
// Get looks them up case-insensitively. Repeated keys (Output:) are joined
// with newlines.
type Msg map[string]string

func (m Msg) Get(k string) string {
	if v, ok := m[k]; ok {
		return v
	}
	for kk, v := range m {
		if strings.EqualFold(kk, k) {
			return v
		}
	}
	return ""
}

// AMI is a client for the Asterisk Manager Interface. It reconnects on its
// own; Run delivers events to OnEvent and calls OnConnect after each login.
type AMI struct {
	Addr      string
	User      string
	Secret    string
	Log       *slog.Logger
	OnEvent   func(Msg)
	OnConnect func()

	mu      sync.Mutex
	conn    net.Conn
	w       *bufio.Writer
	pending map[string]*call
	seq     atomic.Int64
	up      atomic.Bool
}

type call struct {
	resp   Msg
	events []Msg
	list   bool
	done   chan struct{}
}

var ErrNotConnected = errors.New("asterisk is not connected")

func (a *AMI) Connected() bool { return a.up.Load() }

// Run keeps a connection open until ctx ends.
func (a *AMI) Run(ctx context.Context) {
	backoff := time.Second
	logged := false
	for ctx.Err() == nil {
		err := a.session(ctx)
		a.up.Store(false)
		if ctx.Err() != nil {
			return
		}
		if !logged || backoff >= 8*time.Second {
			a.Log.Warn("AMI connection", "err", err)
			logged = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 10*time.Second {
			backoff *= 2
		}
		if err == nil {
			backoff = time.Second
		}
	}
}

func (a *AMI) session(ctx context.Context) error {
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", a.Addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	banner, err := r.ReadString('\n')
	if err != nil {
		return fmt.Errorf("banner: %w", err)
	}
	if !strings.HasPrefix(banner, "Asterisk Call Manager") {
		return fmt.Errorf("unexpected banner %q", strings.TrimSpace(banner))
	}
	conn.SetReadDeadline(time.Time{})

	a.mu.Lock()
	a.conn, a.w, a.pending = conn, bufio.NewWriter(conn), map[string]*call{}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		for _, c := range a.pending {
			close(c.done)
		}
		a.conn, a.pending = nil, nil
		a.mu.Unlock()
	}()

	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	readErr := make(chan error, 1)
	go func() { readErr <- a.readLoop(r) }()

	res, err := a.Action(Msg{"Action": "Login", "Username": a.User, "Secret": a.Secret, "Events": "on"})
	if err != nil {
		return err
	}
	if !strings.EqualFold(res.Get("Response"), "Success") {
		return fmt.Errorf("login: %s", res.Get("Message"))
	}
	a.up.Store(true)
	a.Log.Info("connected to Asterisk", "addr", a.Addr)
	if a.OnConnect != nil {
		go a.OnConnect()
	}
	// Keep the connection honest: a ping every 20 s.
	t := time.NewTicker(20 * time.Second)
	defer t.Stop()
	for {
		select {
		case err := <-readErr:
			return err
		case <-t.C:
			if _, err := a.Action(Msg{"Action": "Ping"}); err != nil {
				return err
			}
		}
	}
}

func (a *AMI) readLoop(r *bufio.Reader) error {
	msg := Msg{}
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			if len(msg) > 0 {
				a.dispatch(msg)
				msg = Msg{}
			}
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			// Old-style command output without a key.
			k, v = "Output", line
		}
		v = strings.TrimPrefix(v, " ")
		if prev, ok := msg[k]; ok {
			msg[k] = prev + "\n" + v
		} else {
			msg[k] = v
		}
	}
}

func (a *AMI) dispatch(m Msg) {
	id := m.Get("ActionID")
	a.mu.Lock()
	c := a.pending[id]
	if c != nil {
		switch {
		case m.Get("Response") != "":
			c.resp = m
			if strings.EqualFold(m.Get("EventList"), "start") || strings.Contains(strings.ToLower(m.Get("Message")), "will follow") {
				c.list = true
			}
			if !c.list || !strings.EqualFold(m.Get("Response"), "Success") {
				delete(a.pending, id)
				close(c.done)
			}
		case m.Get("Event") != "":
			if strings.EqualFold(m.Get("EventList"), "Complete") || strings.HasSuffix(m.Get("Event"), "Complete") {
				delete(a.pending, id)
				close(c.done)
			} else {
				c.events = append(c.events, m)
			}
		}
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	if m.Get("Event") != "" && a.OnEvent != nil {
		a.OnEvent(m)
	}
}

// Action sends an action and waits for its response.
func (a *AMI) Action(m Msg) (Msg, error) {
	res, _, err := a.do(m, 10*time.Second)
	return res, err
}

// List sends an action whose results come as a list of events.
func (a *AMI) List(m Msg) ([]Msg, error) {
	res, ev, err := a.do(m, 10*time.Second)
	if err != nil {
		return nil, err
	}
	if strings.EqualFold(res.Get("Response"), "Error") {
		return nil, fmt.Errorf("%s: %s", m["Action"], res.Get("Message"))
	}
	return ev, nil
}

// Command runs an Asterisk CLI command and returns its output.
func (a *AMI) Command(cmd string) (string, error) {
	res, err := a.Action(Msg{"Action": "Command", "Command": cmd})
	if err != nil {
		return "", err
	}
	if strings.EqualFold(res.Get("Response"), "Error") {
		return "", fmt.Errorf("%s: %s %s", cmd, res.Get("Message"), res.Get("Output"))
	}
	return res.Get("Output"), nil
}

func (a *AMI) do(m Msg, timeout time.Duration) (Msg, []Msg, error) {
	id := fmt.Sprintf("ckp-%d", a.seq.Add(1))
	c := &call{done: make(chan struct{})}
	var sb strings.Builder
	// Action first, as AMI expects.
	fmt.Fprintf(&sb, "Action: %s\r\nActionID: %s\r\n", m["Action"], id)
	for k, v := range m {
		if k == "Action" {
			continue
		}
		for _, line := range strings.Split(v, "\n") {
			fmt.Fprintf(&sb, "%s: %s\r\n", k, strings.TrimRight(line, "\r"))
		}
	}
	sb.WriteString("\r\n")

	a.mu.Lock()
	if a.conn == nil || a.pending == nil {
		a.mu.Unlock()
		return nil, nil, ErrNotConnected
	}
	a.pending[id] = c
	a.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := a.w.WriteString(sb.String())
	if err == nil {
		err = a.w.Flush()
	}
	a.mu.Unlock()
	if err != nil {
		return nil, nil, err
	}
	select {
	case <-c.done:
		if c.resp == nil {
			return nil, nil, ErrNotConnected
		}
		return c.resp, c.events, nil
	case <-time.After(timeout):
		a.mu.Lock()
		delete(a.pending, id)
		a.mu.Unlock()
		return nil, nil, fmt.Errorf("AMI %s: timed out", m["Action"])
	}
}
