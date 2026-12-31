package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/CinthoDev/ckiiya-phone/control/internal/asterisk"
	"github.com/CinthoDev/ckiiya-phone/control/internal/config"
	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
)

var started = time.Now()

// ---- status ----

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	st := s.App.Settings()
	out := map[string]any{
		"version":          s.App.Version,
		"asterisk_up":      s.App.AMI.Connected(),
		"asterisk_version": "",
		"last_apply":       s.App.LastApply(),
		"sip_ip":           st.SipIP,
		"detected_ip":      config.DetectIP(),
		"sip_port":         st.SipPort,
		"public_ip":        st.PublicIP,
		"uptime_s":         int64(time.Since(started).Seconds()),
	}
	if res, err := s.App.AMI.Action(asterisk.Msg{"Action": "CoreSettings"}); err == nil {
		out["asterisk_version"] = res.Get("AsteriskVersion")
	}
	if res, err := s.App.AMI.Action(asterisk.Msg{"Action": "CoreStatus"}); err == nil {
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", res.Get("CoreStartupDate")+" "+res.Get("CoreStartupTime"), time.Local); err == nil {
			out["asterisk_uptime_s"] = int64(time.Since(t).Seconds())
		}
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(s.App.Paths.Data, &fs) == nil && fs.Blocks > 0 {
		out["disk"] = 100 * float64(fs.Blocks-fs.Bavail) / float64(fs.Blocks)
		out["disk_free_gb"] = float64(fs.Bavail) * float64(fs.Bsize) / (1 << 30)
	}
	writeJSON(w, 200, out)
}

// ---- presence ----

func (s *Server) presence(w http.ResponseWriter, r *http.Request) {
	exts, err := store.List[store.Extension](s.App.Store, store.KindExtension)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, s.App.Presences(exts))
}

func (s *Server) extByID(w http.ResponseWriter, r *http.Request) (store.Extension, bool) {
	e, err := store.Get[store.Extension](s.App.Store, store.KindExtension, pathID(r))
	if err != nil {
		respond(w, nil, err)
		return e, false
	}
	return e, true
}

func (s *Server) setDND(w http.ResponseWriter, r *http.Request) {
	e, ok := s.extByID(w, r)
	if !ok {
		return
	}
	var in struct{ On bool }
	if !decode(w, r, &in) {
		return
	}
	if err := s.App.SetDND(e.Number, in.On); err != nil {
		writeErr(w, 503, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) setForward(w http.ResponseWriter, r *http.Request) {
	e, ok := s.extByID(w, r)
	if !ok {
		return
	}
	var in struct{ To string }
	if !decode(w, r, &in) {
		return
	}
	in.To = strings.TrimSpace(in.To)
	if in.To != "" && (!cidRe.MatchString(in.To) || in.To == e.Number) {
		writeErr(w, 400, "forward to a number: digits, optionally with a leading +, and not the extension itself")
		return
	}
	if err := s.App.SetForward(e.Number, strings.TrimPrefix(in.To, "+")); err != nil {
		writeErr(w, 503, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- live calls ----

type liveCall struct {
	ID       string   `json:"id"`
	From     string   `json:"from"`
	FromName string   `json:"from_name"`
	To       string   `json:"to"`
	State    string   `json:"state"` // ringing | talking | waiting
	Where    string   `json:"where"` // application, e.g. Queue, VoiceMail
	Channels []string `json:"channels"`
	Seconds  int      `json:"seconds"`
	Inbound  bool     `json:"inbound"`
	Outbound bool     `json:"outbound"`
}

func hms(v string) int {
	p := strings.Split(v, ":")
	if len(p) != 3 {
		n, _ := strconv.Atoi(v)
		return n
	}
	h, _ := strconv.Atoi(p[0])
	m, _ := strconv.Atoi(p[1])
	sec, _ := strconv.Atoi(p[2])
	return h*3600 + m*60 + sec
}

func (s *Server) liveCalls() ([]liveCall, error) {
	evs, err := s.App.AMI.List(asterisk.Msg{"Action": "CoreShowChannels"})
	if err != nil {
		return nil, err
	}
	byID := map[string]*liveCall{}
	order := []string{}
	for _, e := range evs {
		id := e.Get("Linkedid")
		if id == "" {
			id = e.Get("Uniqueid")
		}
		ch := e.Get("Channel")
		c := byID[id]
		if c == nil {
			c = &liveCall{ID: id, State: "ringing"}
			byID[id] = c
			order = append(order, id)
		}
		if strings.HasPrefix(ch, "Local/") {
			continue // helper legs of ring groups and queues
		}
		c.Channels = append(c.Channels, ch)
		if d := hms(e.Get("Duration")); d > c.Seconds {
			c.Seconds = d
		}
		if e.Get("Uniqueid") == id { // the leg that started the call
			c.From, c.FromName = e.Get("CallerIDNum"), e.Get("CallerIDName")
			c.To = e.Get("Exten")
			if app := e.Get("Application"); app != "" && app != "Dial" && app != "AppDial" {
				c.Where = app
			}
			if strings.HasPrefix(ch, "PJSIP/ckp-trunk-") {
				c.Inbound = true
			}
		} else if strings.HasPrefix(ch, "PJSIP/ckp-trunk-") {
			c.Outbound = true
			c.To = e.Get("CallerIDNum")
			if c.To == "" {
				c.To = e.Get("ConnectedLineNum")
			}
		}
		if e.Get("BridgeId") != "" {
			c.State = "talking"
		}
	}
	out := []liveCall{}
	for _, id := range order {
		c := byID[id]
		if len(c.Channels) == 0 {
			continue
		}
		if c.State != "talking" && (c.Where == "Queue" || c.Where == "VoiceMail" || c.Where == "BackGround" || c.Where == "WaitExten" || c.Where == "Playback") {
			c.State = "waiting"
		}
		out = append(out, *c)
	}
	return out, nil
}

func (s *Server) activeCalls(w http.ResponseWriter, r *http.Request) {
	calls, err := s.liveCalls()
	if err != nil {
		writeErr(w, 503, "Asterisk is not answering: "+err.Error())
		return
	}
	writeJSON(w, 200, calls)
}

// ---- queues ----

type queueLive struct {
	ID        int64         `json:"id"`
	Number    string        `json:"number"`
	Name      string        `json:"name"`
	Waiting   int           `json:"waiting"`
	Longest   int           `json:"longest"`
	Completed int           `json:"completed"`
	Abandoned int           `json:"abandoned"`
	HoldTime  int           `json:"holdtime"`
	Members   []queueMember `json:"members"`
	Callers   []queueCaller `json:"callers"`
}

type queueMember struct {
	Number     string `json:"number"`
	Name       string `json:"name"`
	Status     string `json:"status"` // available | in-use | ringing | unavailable | busy
	Paused     bool   `json:"paused"`
	CallsTaken int    `json:"calls_taken"`
	LastCall   int64  `json:"last_call"`
}

type queueCaller struct {
	Position int    `json:"position"`
	From     string `json:"from"`
	Name     string `json:"name"`
	Wait     int    `json:"wait"`
}

// Asterisk device states as numbers (AST_DEVICE_*).
var memberStatus = map[string]string{"0": "unknown", "1": "available", "2": "in-use", "3": "busy", "4": "invalid", "5": "unavailable", "6": "ringing", "7": "ringing", "8": "on-hold"}

func (s *Server) queuesLive() ([]queueLive, error) {
	qs, err := store.List[store.Queue](s.App.Store, store.KindQueue)
	if err != nil {
		return nil, err
	}
	evs, err := s.App.AMI.List(asterisk.Msg{"Action": "QueueStatus"})
	if err != nil {
		return nil, err
	}
	byName := map[string]*queueLive{}
	out := make([]queueLive, len(qs))
	for i, q := range qs {
		out[i] = queueLive{ID: q.ID, Number: q.Number, Name: q.Name, Members: []queueMember{}, Callers: []queueCaller{}}
		byName["ckp-q-"+q.Number] = &out[i]
	}
	for _, e := range evs {
		q := byName[e.Get("Queue")]
		if q == nil {
			continue
		}
		atoi := func(k string) int { n, _ := strconv.Atoi(e.Get(k)); return n }
		switch e.Get("Event") {
		case "QueueParams":
			q.Waiting, q.Completed, q.Abandoned, q.HoldTime = atoi("Calls"), atoi("Completed"), atoi("Abandoned"), atoi("Holdtime")
		case "QueueMember":
			num := strings.TrimSuffix(strings.TrimPrefix(e.Get("Location"), "Local/"), "@ckp-agent/n")
			q.Members = append(q.Members, queueMember{Number: num, Name: e.Get("Name"), Status: memberStatus[e.Get("Status")],
				Paused: e.Get("Paused") == "1", CallsTaken: atoi("CallsTaken"), LastCall: int64(atoi("LastCall"))})
		case "QueueEntry":
			c := queueCaller{Position: atoi("Position"), From: e.Get("CallerIDNum"), Name: e.Get("CallerIDName"), Wait: atoi("Wait")}
			q.Callers = append(q.Callers, c)
			if c.Wait > q.Longest {
				q.Longest = c.Wait
			}
		}
	}
	for i := range out {
		sort.Slice(out[i].Callers, func(a, b int) bool { return out[i].Callers[a].Position < out[i].Callers[b].Position })
	}
	return out, nil
}

func (s *Server) queueStatus(w http.ResponseWriter, r *http.Request) {
	q, err := s.queuesLive()
	if err != nil {
		writeErr(w, 503, "Asterisk is not answering: "+err.Error())
		return
	}
	writeJSON(w, 200, q)
}

func (s *Server) queuePause(w http.ResponseWriter, r *http.Request) {
	q, err := store.Get[store.Queue](s.App.Store, store.KindQueue, pathID(r))
	if err != nil {
		respond(w, nil, err)
		return
	}
	var in struct {
		Member string
		Paused bool
	}
	if !decode(w, r, &in) {
		return
	}
	if !numberRe.MatchString(in.Member) {
		writeErr(w, 400, "bad member")
		return
	}
	res, err := s.App.AMI.Action(asterisk.Msg{"Action": "QueuePause", "Queue": "ckp-q-" + q.Number,
		"Interface": "Local/" + in.Member + "@ckp-agent/n", "Paused": strconv.FormatBool(in.Paused), "Reason": "dashboard"})
	if err != nil {
		writeErr(w, 503, err.Error())
		return
	}
	if strings.EqualFold(res.Get("Response"), "Error") {
		writeErr(w, 400, res.Get("Message"))
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---- dashboard ----

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	today, err := s.App.Store.Summary(midnight)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	hourly, _ := s.App.Store.Hourly(now.Add(-23 * time.Hour).Unix())
	exts, _ := store.List[store.Extension](s.App.Store, store.KindExtension)
	pres := s.App.Presences(exts)
	counts := map[string]int{}
	for _, p := range pres {
		counts[p.State]++
	}
	out := map[string]any{
		"asterisk_up": s.App.AMI.Connected(),
		"today":       today,
		"hourly":      hourly,
		"extensions":  len(exts),
		"presence":    counts,
		"calls":       []liveCall{},
		"queues":      []queueLive{},
	}
	if calls, err := s.liveCalls(); err == nil {
		out["calls"] = calls
	}
	if q, err := s.queuesLive(); err == nil {
		out["queues"] = q
	}
	out["trunks"] = s.trunkStates()
	writeJSON(w, 200, out)
}

type trunkState struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	State    string  `json:"state"` // up | down | unknown | disabled
	RTTms    float64 `json:"rtt_ms"`
	RegState string  `json:"reg_state,omitempty"`
}

func (s *Server) trunkStates() []trunkState {
	trunks, _ := store.List[store.Trunk](s.App.Store, store.KindTrunk)
	contacts := map[string]asterisk.Msg{}
	if evs, err := s.App.AMI.List(asterisk.Msg{"Action": "PJSIPShowContacts"}); err == nil {
		for _, e := range evs {
			contacts[e.Get("Aor")] = e
		}
	}
	regs := map[string]string{}
	if evs, err := s.App.AMI.List(asterisk.Msg{"Action": "PJSIPShowRegistrationsOutbound"}); err == nil {
		for _, e := range evs {
			regs[e.Get("ObjectName")] = e.Get("Status")
		}
	}
	out := []trunkState{}
	for _, t := range trunks {
		ts := trunkState{ID: t.ID, Name: t.Name, Kind: t.Kind, State: "unknown"}
		id := fmt.Sprintf("ckp-trunk-%d", t.ID)
		if !t.Enabled {
			ts.State = "disabled"
		} else if c, ok := contacts[id]; ok {
			switch c.Get("Status") {
			case "Reachable":
				ts.State = "up"
			case "Unreachable":
				ts.State = "down"
			}
			if us, err := strconv.ParseFloat(c.Get("RoundtripUsec"), 64); err == nil {
				ts.RTTms = us / 1000
			}
		}
		if t.Register && t.Enabled {
			ts.RegState = regs[id+"-reg"]
		}
		out = append(out, ts)
	}
	return out
}

// ---- call history ----

// call is one call as people think of it: every leg with the same linked id.
type call struct {
	ID         string `json:"id"`
	Start      int64  `json:"start"`
	From       string `json:"from"`
	FromName   string `json:"from_name"`
	To         string `json:"to"`
	AnsweredBy string `json:"answered_by"`
	Status     string `json:"status"` // answered | missed | busy | failed
	Direction  string `json:"direction"`
	Talk       int    `json:"talk"`
	Duration   int    `json:"duration"`
	Recording  string `json:"recording"`
	Legs       int    `json:"legs"`
}

func parseCLID(clid string) (name, num string) {
	if i := strings.LastIndex(clid, "<"); i >= 0 && strings.HasSuffix(clid, ">") {
		return strings.Trim(strings.TrimSpace(clid[:i]), `"`), clid[i+1 : len(clid)-1]
	}
	return "", clid
}

func phoneOf(ch string) string {
	// PJSIP/2104-0000001a -> 2104
	if !strings.HasPrefix(ch, "PJSIP/") || strings.HasPrefix(ch, "PJSIP/ckp-trunk-") {
		return ""
	}
	ch = strings.TrimPrefix(ch, "PJSIP/")
	if i := strings.LastIndex(ch, "-"); i > 0 {
		ch = ch[:i]
	}
	return ch
}

func groupCalls(rows []store.CDR) []call {
	byID := map[string]*call{}
	order := []string{}
	for i := len(rows) - 1; i >= 0; i-- { // oldest first within the page
		c := rows[i]
		id := c.LinkedID
		if id == "" {
			id = c.UniqueID
		}
		k := byID[id]
		if k == nil {
			k = &call{ID: id, Start: c.StartTS, Direction: c.Direction, Status: "missed"}
			k.FromName, k.From = parseCLID(c.CLID)
			if k.From == "" {
				k.From = c.Src
			}
			k.To = c.Dst
			byID[id] = k
			order = append(order, id)
		}
		k.Legs++
		if c.Direction < k.Direction { // inbound < internal < outbound: a trunk leg decides
			k.Direction = c.Direction
		}
		if c.Direction == "outbound" {
			k.Direction = "outbound"
		}
		rank := map[string]int{"missed": 0, "failed": 1, "busy": 2, "voicemail": 3, "answered": 4}
		st := ""
		switch {
		case c.Disposition == "ANSWERED" && c.DstChannel != "" && !strings.HasPrefix(c.DstChannel, "Local/"):
			st = "answered"
			if p := phoneOf(c.DstChannel); p != "" {
				k.AnsweredBy = p
			} else if k.AnsweredBy == "" {
				k.AnsweredBy = "outside"
			}
		case c.Disposition == "ANSWERED" && c.LastApp == "VoiceMail":
			st = "voicemail"
		case c.Disposition == "ANSWERED" && c.DstChannel == "" && c.LastApp == "Queue":
			// Hung up while waiting in a queue: nobody took it.
		case c.Disposition == "ANSWERED" && c.DstChannel == "":
			// Answered by the PBX itself: an IVR menu, the echo test, a
			// voicemail menu (*97) or a prompt.
			st = "answered"
		case c.Disposition == "BUSY":
			st = "busy"
		case c.Disposition == "FAILED" || c.Disposition == "CONGESTION":
			st = "failed"
		}
		if st != "" && rank[st] > rank[k.Status] {
			k.Status = st
		}
		if c.Billsec > k.Talk {
			k.Talk = c.Billsec
		}
		if end := c.StartTS + int64(c.Duration) - k.Start; int(end) > k.Duration {
			k.Duration = int(end)
		}
		if c.Recording != "" {
			k.Recording = c.Recording
		}
	}
	out := make([]call, 0, len(order))
	for i := len(order) - 1; i >= 0; i-- {
		out = append(out, *byID[order[i]])
	}
	return out
}

func (s *Server) calls(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	// Page over calls, not legs: fetch the linked ids of the page first.
	cq := store.CDRQuery{Q: strings.TrimSpace(q.Get("q")), Direction: q.Get("direction"), HasRec: q.Get("recorded") == "1", Limit: 1000}
	rows, _, err := s.App.Store.ListCDRs(cq)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	all := groupCalls(rows)
	switch q.Get("status") {
	case "answered":
		all = filter(all, func(c call) bool { return c.Status == "answered" })
	case "missed":
		all = filter(all, func(c call) bool { return c.Status != "answered" })
	}
	total := len(all)
	if offset > total {
		offset = total
	}
	page := all[offset:min(offset+limit, total)]
	if q.Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=ckiiya-phone-calls-%s.csv", time.Now().Format("20060102-1504")))
		cw := csv.NewWriter(w)
		cw.Write([]string{"start", "direction", "from", "from_name", "to", "answered_by", "status", "talk_s", "duration_s", "recorded", "id"})
		for _, c := range all {
			cw.Write([]string{time.Unix(c.Start, 0).Format(time.RFC3339), c.Direction, csvSafe(c.From), csvSafe(c.FromName), csvSafe(c.To), c.AnsweredBy, c.Status,
				strconv.Itoa(c.Talk), strconv.Itoa(c.Duration), strconv.FormatBool(c.Recording != ""), c.ID})
		}
		cw.Flush()
		return
	}
	writeJSON(w, 200, map[string]any{"total": total, "rows": page})
}

// csvSafe stops spreadsheet apps from running caller-controlled text as a formula.
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) && !isPhoneNumber(v) {
		return "'" + v
	}
	return v
}

func isPhoneNumber(v string) bool {
	if len(v) < 2 || v[0] != '+' {
		return false
	}
	for _, r := range v[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func filter[T any](in []T, keep func(T) bool) []T {
	out := in[:0:0]
	for _, v := range in {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}

// ---- backup ----

type backupObject struct {
	ID     int64           `json:"id"`
	Kind   string          `json:"kind"`
	Name   string          `json:"name"`
	Number string          `json:"number"`
	Data   json.RawMessage `json:"data"`
}

type backup struct {
	Product  string          `json:"product"`
	Version  int             `json:"version"`
	Created  int64           `json:"created"`
	Settings config.Settings `json:"settings"`
	Objects  []backupObject  `json:"objects"`
}

func (s *Server) backup(w http.ResponseWriter, r *http.Request) {
	rows, err := s.App.Store.DB.Query(`SELECT id,kind,name,COALESCE(number,''),data FROM objects ORDER BY id`)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer rows.Close()
	b := backup{Product: "ckiiya-phone", Version: 1, Created: time.Now().Unix(), Settings: s.App.Settings(), Objects: []backupObject{}}
	for rows.Next() {
		var o backupObject
		var data string
		if err := rows.Scan(&o.ID, &o.Kind, &o.Name, &o.Number, &data); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		o.Data = json.RawMessage(data)
		b.Objects = append(b.Objects, o)
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=ckiiya-phone-backup-%s.json", time.Now().Format("20060102-1504")))
	writeJSON(w, 200, b)
}

// restore replaces the settings and every PBX object with a backup. Prompt
// audio, voicemail and recordings are files, and are not in the backup.
func (s *Server) restore(w http.ResponseWriter, r *http.Request) {
	var b backup
	if !decode(w, r, &b) {
		return
	}
	if b.Product != "ckiiya-phone" || b.Version != 1 {
		writeErr(w, 400, "this is not a Ckiiya Phone backup (version 1)")
		return
	}
	if err := b.Settings.Validate(); err != nil {
		writeErr(w, 400, "settings: "+err.Error())
		return
	}
	known := map[string]bool{}
	for k := range kindWord {
		known[k] = true
	}
	tx, err := s.App.Store.DB.Begin()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM objects`); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if _, err := tx.Exec(`DELETE FROM settings WHERE key NOT LIKE 'secret:%'`); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for k, v := range b.Settings.ToMap() {
		tx.Exec(`INSERT INTO settings(key,value) VALUES(?,?)`, k, v)
	}
	now := time.Now().Unix()
	for _, o := range b.Objects {
		if !known[o.Kind] || !json.Valid(o.Data) {
			writeErr(w, 400, fmt.Sprintf("object %d is not valid", o.ID))
			return
		}
		var num any
		if o.Number != "" {
			num = o.Number
		}
		if _, err := tx.Exec(`INSERT INTO objects(id,kind,name,number,data,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`,
			o.ID, o.Kind, o.Name, num, string(o.Data), now, now); err != nil {
			writeErr(w, 400, fmt.Sprintf("%s %s: %v", kindWord[o.Kind], o.Name, err))
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "apply": s.App.Apply()})
}
