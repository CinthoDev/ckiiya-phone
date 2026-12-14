package app

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/CinthoDev/ckiiya-phone/control/internal/asterisk"
	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
)

// Contact is one registered phone of an extension.
type Contact struct {
	URI       string  `json:"uri"`
	UserAgent string  `json:"user_agent"`
	Status    string  `json:"status"`
	RTTms     float64 `json:"rtt_ms"`
}

type presence struct {
	mu       sync.Mutex
	contacts map[string]map[string]Contact // endpoint -> uri -> contact
	devices  map[string]string             // "PJSIP/2104" -> NOT_INUSE, INUSE, RINGING...
}

// Presence of one extension, with the words and states from the brand guide.
type Presence struct {
	Number   string    `json:"number"`
	State    string    `json:"state"` // available | ringing | on-call | on-hold | dnd | offline
	Device   string    `json:"device"`
	DND      bool      `json:"dnd"`
	Forward  string    `json:"forward"`
	Contacts []Contact `json:"contacts"`
}

// OnEvent implements the AMI event handler.
func (a *App) OnEvent(m asterisk.Msg) {
	switch m.Get("Event") {
	case "Cdr":
		go a.onCDR(m)
	case "ContactStatus":
		ep := m.Get("EndpointName")
		if ep == "" {
			ep = m.Get("AOR")
		}
		a.state.mu.Lock()
		a.state.init()
		if a.state.contacts[ep] == nil {
			a.state.contacts[ep] = map[string]Contact{}
		}
		uri := m.Get("URI")
		switch m.Get("ContactStatus") {
		case "Removed":
			delete(a.state.contacts[ep], uri)
		default:
			c := a.state.contacts[ep][uri]
			c.URI = uri
			if ua := m.Get("UserAgent"); ua != "" {
				c.UserAgent = ua
			}
			if st := m.Get("ContactStatus"); st != "Created" && st != "Updated" {
				c.Status = st
			} else if c.Status == "" {
				c.Status = "Unknown"
			}
			if us, err := strconv.ParseFloat(m.Get("RoundtripUsec"), 64); err == nil && us > 0 {
				c.RTTms = us / 1000
			}
			a.state.contacts[ep][uri] = c
		}
		a.state.mu.Unlock()
	case "DeviceStateChange":
		a.state.mu.Lock()
		a.state.init()
		a.state.devices[m.Get("Device")] = m.Get("State")
		a.state.mu.Unlock()
	}
}

func (p *presence) init() {
	if p.contacts == nil {
		p.contacts = map[string]map[string]Contact{}
		p.devices = map[string]string{}
	}
}

func (a *App) refreshPresence() {
	contacts := map[string]map[string]Contact{}
	if evs, err := a.AMI.List(asterisk.Msg{"Action": "PJSIPShowContacts"}); err == nil {
		for _, e := range evs {
			ep := e.Get("Endpoint")
			if ep == "" {
				ep = e.Get("Aor")
			}
			if contacts[ep] == nil {
				contacts[ep] = map[string]Contact{}
			}
			c := Contact{URI: e.Get("Uri"), UserAgent: e.Get("UserAgent"), Status: e.Get("Status")}
			if us, err := strconv.ParseFloat(e.Get("RoundtripUsec"), 64); err == nil && us > 0 {
				c.RTTms = us / 1000
			}
			contacts[ep][c.URI] = c
		}
	} else {
		a.Log.Warn("list contacts", "err", err)
	}
	devices := map[string]string{}
	if evs, err := a.AMI.List(asterisk.Msg{"Action": "DeviceStateList"}); err == nil {
		for _, e := range evs {
			devices[e.Get("Device")] = e.Get("State")
		}
	}
	a.state.mu.Lock()
	a.state.contacts, a.state.devices = contacts, devices
	a.state.mu.Unlock()
}

// astDB reads the CKP family (do not disturb and call forwarding) from AstDB.
func (a *App) astDB() (dnd map[string]bool, cf map[string]string) {
	dnd, cf = map[string]bool{}, map[string]string{}
	out, err := a.AMI.Command("database show CKP")
	if err != nil {
		return
	}
	for _, line := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		parts := strings.Split(strings.TrimSpace(k), "/")
		v = strings.TrimSpace(v)
		if len(parts) == 4 && parts[1] == "CKP" {
			switch parts[2] {
			case "dnd":
				dnd[parts[3]] = v == "1"
			case "cf":
				cf[parts[3]] = v
			}
		}
	}
	return
}

// Presences returns the live state of every extension.
func (a *App) Presences(exts []store.Extension) map[string]Presence {
	dnd, cf := a.astDB()
	a.state.mu.Lock()
	defer a.state.mu.Unlock()
	out := map[string]Presence{}
	for _, e := range exts {
		p := Presence{Number: e.Number, DND: dnd[e.Number], Forward: cf[e.Number], Contacts: []Contact{}}
		for _, c := range a.state.contacts[e.Number] {
			p.Contacts = append(p.Contacts, c)
		}
		p.Device = a.state.devices["PJSIP/"+e.Number]
		reachable := false
		for _, c := range p.Contacts {
			if c.Status != "Unreachable" {
				reachable = true
			}
		}
		switch {
		case !e.Enabled || !a.AMI.Connected() || !reachable:
			p.State = "offline"
		case p.Device == "RINGING" || p.Device == "RINGINUSE":
			p.State = "ringing"
		case p.Device == "ONHOLD":
			p.State = "on-hold"
		case p.Device == "INUSE" || p.Device == "BUSY":
			p.State = "on-call"
		case p.DND:
			p.State = "dnd"
		default:
			p.State = "available"
		}
		out[e.Number] = p
	}
	return out
}

// SetDND turns do not disturb on or off, as *78 / *79 do from a phone.
func (a *App) SetDND(number string, on bool) error {
	if on {
		_, err := a.AMI.Action(asterisk.Msg{"Action": "DBPut", "Family": "CKP/dnd", "Key": number, "Val": "1"})
		return err
	}
	_, err := a.AMI.Action(asterisk.Msg{"Action": "DBDel", "Family": "CKP/dnd", "Key": number})
	return err
}

// SetForward sets or clears unconditional call forwarding, as *72 / *73 do.
func (a *App) SetForward(number, to string) error {
	if to != "" {
		_, err := a.AMI.Action(asterisk.Msg{"Action": "DBPut", "Family": "CKP/cf", "Key": number, "Val": to})
		return err
	}
	_, err := a.AMI.Action(asterisk.Msg{"Action": "DBDel", "Family": "CKP/cf", "Key": number})
	return err
}

func (a *App) onCDR(m asterisk.Msg) {
	ts := func(k string) int64 {
		v := m.Get(k)
		if v == "" {
			return 0
		}
		t, err := time.ParseInLocation("2006-01-02 15:04:05", v, time.Local)
		if err != nil {
			return 0
		}
		return t.Unix()
	}
	atoi := func(k string) int { n, _ := strconv.Atoi(m.Get(k)); return n }
	c := store.CDR{
		UniqueID: m.Get("UniqueID"), LinkedID: m.Get("LinkedID"),
		StartTS: ts("StartTime"), AnswerTS: ts("AnswerTime"), EndTS: ts("EndTime"),
		Duration: atoi("Duration"), Billsec: atoi("BillableSeconds"),
		Src: m.Get("Source"), Dst: m.Get("Destination"), CLID: m.Get("CallerID"),
		DContext: m.Get("DestinationContext"), Channel: m.Get("Channel"), DstChannel: m.Get("DestinationChannel"),
		LastApp: m.Get("LastApplication"), Disposition: m.Get("Disposition"), Recording: m.Get("UserField"),
	}
	if d := m.Get("Dialed"); d != "" {
		c.Dst = d
	} else if c.Dst == "s" || c.Dst == "h" || c.Dst == "i" {
		c.Dst = "" // Asterisk's internal start/hangup/invalid extensions, not a number anyone dialled
	}
	if c.StartTS == 0 {
		c.StartTS = time.Now().Unix()
	}
	switch {
	case strings.HasPrefix(c.Channel, "PJSIP/ckp-trunk-"):
		c.Direction = "inbound"
	case strings.HasPrefix(c.DstChannel, "PJSIP/ckp-trunk-"):
		c.Direction = "outbound"
	default:
		c.Direction = "internal"
	}
	if c.Recording != "" {
		// MixMonitor records only while the call is bridged; a call that went
		// to voicemail leaves an empty file. Give it a moment to close, then
		// drop recordings with no audio.
		p, ok := a.RecordingPath(c.Recording)
		if ok {
			time.Sleep(1500 * time.Millisecond)
			if fi, err := os.Stat(p); err != nil || fi.Size() <= 44 {
				os.Remove(p)
				ok = false
			}
		}
		if !ok {
			c.Recording = ""
		}
	}
	if err := a.Store.AddCDR(&c); err != nil {
		a.Log.Error("store CDR", "err", err)
	}
}
