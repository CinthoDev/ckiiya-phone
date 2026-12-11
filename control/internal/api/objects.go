package api

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
)

func contextWithUser(ctx context.Context, u store.User) context.Context {
	return context.WithValue(ctx, ctxUser{}, u)
}

var (
	numberRe  = regexp.MustCompile(`^[0-9]{2,6}$`)
	nameRe    = regexp.MustCompile(`^[\p{L}\p{N} _.()'-]{1,64}$`)
	hostRe    = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9.-]{0,252})$`)
	secretRe  = regexp.MustCompile(`^[A-Za-z0-9]{12,64}$`)
	pinRe     = regexp.MustCompile(`^[0-9]{4,8}$`)
	cidRe     = regexp.MustCompile(`^\+?[0-9]{0,20}$`)
	emailRe   = regexp.MustCompile(`^[^\s@,;"<>]+@[^\s@,;"<>]+\.[^\s@,;"<>]+$`)
	safeRe    = regexp.MustCompile(`^[A-Za-z0-9_.+@-]{0,128}$`)
	patternRe = regexp.MustCompile(`^_?[0-9XZNxzn.!*#+\[\]-]{1,32}$`)
	didRe     = regexp.MustCompile(`^[0-9XZN.!*#+\[\]-]{0,32}$`)
	prefixRe  = regexp.MustCompile(`^[0-9+*#]{0,16}$`)
)

func randomString(n int, alphabet string) string {
	b := make([]byte, n)
	for i := range b {
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[k.Int64()]
	}
	return string(b)
}

const alnum = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

func cleanName(n *string) string {
	*n = strings.TrimSpace(*n)
	if !nameRe.MatchString(*n) {
		return "name must be 1-64 letters, digits, spaces or _ . ( ) ' -"
	}
	return ""
}

// checkNumber makes sure an internal number is well formed and free.
func (s *Server) checkNumber(number string, self int64, optional bool) string {
	if number == "" && optional {
		return ""
	}
	if !numberRe.MatchString(number) {
		return "number must be 2-6 digits"
	}
	kind, name, id, err := s.App.Store.NumberOwner(number)
	if err != nil {
		return err.Error()
	}
	if kind != "" && id != self {
		return fmt.Sprintf("%s is already used by %s %s", number, kindWord[kind], name)
	}
	return ""
}

var kindWord = map[string]string{
	store.KindExtension: "extension", store.KindRingGroup: "ring group", store.KindQueue: "queue", store.KindIVR: "IVR menu",
	store.KindPrompt: "prompt", store.KindTrunk: "trunk", store.KindInbound: "inbound route", store.KindOutbound: "outbound route",
}

// checkDest validates a call destination against what exists now.
func (s *Server) checkDest(d store.Dest, allowEmpty bool) string {
	if d == "" {
		if allowEmpty {
			return ""
		}
		return "pick a destination"
	}
	typ, target, _ := strings.Cut(string(d), ":")
	st := s.App.Store
	switch typ {
	case "hangup":
		return ""
	case "ext", "vm":
		exts, _ := store.List[store.Extension](st, store.KindExtension)
		for _, e := range exts {
			if e.Number == target {
				if typ == "vm" && !e.VMEnabled {
					return fmt.Sprintf("extension %s has no voicemail box", target)
				}
				return ""
			}
		}
		return fmt.Sprintf("there is no extension %s", target)
	case "group", "queue", "ivr":
		id, _ := strconv.ParseInt(target, 10, 64)
		kind := map[string]string{"group": store.KindRingGroup, "queue": store.KindQueue, "ivr": store.KindIVR}[typ]
		var err error
		switch typ {
		case "group":
			_, err = store.Get[store.RingGroup](st, kind, id)
		case "queue":
			_, err = store.Get[store.Queue](st, kind, id)
		case "ivr":
			_, err = store.Get[store.IVR](st, kind, id)
		}
		if err != nil {
			return fmt.Sprintf("that %s no longer exists", kindWord[kind])
		}
		return ""
	}
	return fmt.Sprintf("unknown destination %q", string(d))
}

func (s *Server) checkMembers(members []string) ([]string, string) {
	exts, _ := store.List[store.Extension](s.App.Store, store.KindExtension)
	have := map[string]bool{}
	for _, e := range exts {
		have[e.Number] = true
	}
	out := []string{}
	for _, m := range members {
		m = strings.TrimSpace(m)
		if m == "" || slices.Contains(out, m) {
			continue
		}
		if !have[m] {
			return nil, fmt.Sprintf("there is no extension %s", m)
		}
		out = append(out, m)
	}
	return out, ""
}

func between(v *int, lo, hi, def int, what string) string {
	if *v == 0 {
		*v = def
	}
	if *v < lo || *v > hi {
		return fmt.Sprintf("%s must be %d-%d", what, lo, hi)
	}
	return ""
}

// ---- validation per kind ----

func (s *Server) validateExtension(e, old *store.Extension) string {
	if m := cleanName(&e.Name); m != "" {
		return m
	}
	if m := s.checkNumber(e.Number, e.ID, false); m != "" {
		return m
	}
	if old != nil && old.Number != e.Number {
		if refs := s.references(store.KindExtension, old.Number, old.ID); len(refs) > 0 {
			return fmt.Sprintf("extension %s is used by %s; change those first", old.Number, strings.Join(refs, ", "))
		}
	}
	if e.Secret == "" && old != nil {
		e.Secret = old.Secret
	}
	if e.Secret == "" {
		e.Secret = randomString(20, alnum)
	}
	if !secretRe.MatchString(e.Secret) {
		return "SIP password must be 12-64 letters and digits"
	}
	if e.VMPin == "" && old != nil {
		e.VMPin = old.VMPin
	}
	if e.VMPin == "" {
		e.VMPin = randomString(4, "0123456789")
	}
	if !pinRe.MatchString(e.VMPin) {
		return "voicemail PIN must be 4-8 digits"
	}
	if e.Email != "" && !emailRe.MatchString(e.Email) {
		return "email address does not look right"
	}
	if m := between(&e.RingSeconds, 5, 120, 25, "ring time"); m != "" {
		return m
	}
	if m := between(&e.MaxContacts, 1, 10, 2, "phones per extension"); m != "" {
		return m
	}
	if e.Record == "" {
		e.Record = "none"
	}
	if !slices.Contains([]string{"none", "in", "out", "all"}, e.Record) {
		return "recording must be none, in, out or all"
	}
	if !cidRe.MatchString(e.OutboundCID) {
		return "outbound caller ID is digits, optionally with a leading +"
	}
	if old != nil && old.VMEnabled && !e.VMEnabled {
		if refs := s.references("vm", e.Number, 0); len(refs) > 0 {
			return fmt.Sprintf("voicemail for %s is used by %s; change those first", e.Number, strings.Join(refs, ", "))
		}
	}
	return ""
}

func (s *Server) validateRingGroup(g, _ *store.RingGroup) string {
	if m := cleanName(&g.Name); m != "" {
		return m
	}
	if m := s.checkNumber(g.Number, g.ID, false); m != "" {
		return m
	}
	if g.Strategy == "" {
		g.Strategy = "ringall"
	}
	if g.Strategy != "ringall" && g.Strategy != "hunt" {
		return "strategy must be ringall or hunt"
	}
	var m string
	if g.Members, m = s.checkMembers(g.Members); m != "" {
		return m
	}
	if len(g.Members) == 0 {
		return "add at least one extension"
	}
	if m := between(&g.RingSeconds, 5, 120, 20, "ring time"); m != "" {
		return m
	}
	if g.FailDest == "" {
		g.FailDest = "hangup:"
	}
	if m := s.checkDest(g.FailDest, false); m != "" {
		return "if nobody answers: " + m
	}
	if len(g.CIDPrefix) > 16 || strings.ContainsAny(g.CIDPrefix, "\"<>;,\n\r()") {
		return "caller name prefix: at most 16 characters, no quotes or brackets"
	}
	return ""
}

var queueStrategies = []string{"ringall", "leastrecent", "fewestcalls", "rrmemory", "random", "linear"}

func (s *Server) validateQueue(q, _ *store.Queue) string {
	if m := cleanName(&q.Name); m != "" {
		return m
	}
	if m := s.checkNumber(q.Number, q.ID, false); m != "" {
		return m
	}
	if q.Strategy == "" {
		q.Strategy = "rrmemory"
	}
	if !slices.Contains(queueStrategies, q.Strategy) {
		return "unknown strategy " + q.Strategy
	}
	var m string
	if q.Members, m = s.checkMembers(q.Members); m != "" {
		return m
	}
	if m := between(&q.AgentSeconds, 5, 120, 15, "agent ring time"); m != "" {
		return m
	}
	if q.MaxWait < 0 || q.MaxWait > 7200 || q.MaxCallers < 0 || q.MaxCallers > 1000 || q.Wrapup < 0 || q.Wrapup > 600 {
		return "max wait 0-7200 s, max callers 0-1000, wrap-up 0-600 s"
	}
	if q.FailDest == "" {
		q.FailDest = "hangup:"
	}
	if m := s.checkDest(q.FailDest, false); m != "" {
		return "when the wait is over: " + m
	}
	return ""
}

func (s *Server) validateIVR(v, _ *store.IVR) string {
	if m := cleanName(&v.Name); m != "" {
		return m
	}
	if m := s.checkNumber(v.Number, v.ID, true); m != "" {
		return m
	}
	if v.Prompt != 0 {
		if _, err := store.Get[store.Prompt](s.App.Store, store.KindPrompt, v.Prompt); err != nil {
			return "that greeting no longer exists"
		}
	}
	if v.Options == nil {
		v.Options = map[string]store.Dest{}
	}
	for k, d := range v.Options {
		if len(k) != 1 || !strings.Contains("0123456789*#", k) {
			return fmt.Sprintf("%q is not a phone key", k)
		}
		if d == "" {
			delete(v.Options, k)
			continue
		}
		if m := s.checkDest(d, false); m != "" {
			return "key " + k + ": " + m
		}
		if d == store.Dest(fmt.Sprintf("ivr:%d", v.ID)) && v.ID != 0 {
			return "key " + k + " points back to this menu; use repeats instead"
		}
	}
	if m := between(&v.Timeout, 1, 30, 5, "wait for a key"); m != "" {
		return m
	}
	if m := between(&v.Repeats, 1, 5, 2, "repeats"); m != "" {
		return m
	}
	if m := s.checkDest(v.TimeoutDest, true); m != "" {
		return "no key pressed: " + m
	}
	if m := s.checkDest(v.InvalidDest, true); m != "" {
		return "wrong key: " + m
	}
	return ""
}

func (s *Server) validatePrompt(p, old *store.Prompt) string {
	if old == nil {
		return "upload prompts as audio files"
	}
	p.DurationMS = old.DurationMS
	p.Number = ""
	return cleanName(&p.Name)
}

func validIP(v string) bool {
	if net.ParseIP(v) != nil {
		return true
	}
	_, _, err := net.ParseCIDR(v)
	return err == nil
}

func (s *Server) validateTrunk(t, old *store.Trunk) string {
	if m := cleanName(&t.Name); m != "" {
		return m
	}
	t.Number = ""
	t.Host = strings.TrimSpace(t.Host)
	if t.Kind == "" {
		t.Kind = "sbc"
	}
	if t.Kind != "sbc" && t.Kind != "carrier" {
		return "type must be sbc or carrier"
	}
	if !hostRe.MatchString(t.Host) && net.ParseIP(t.Host) == nil {
		return "host must be an IP address or hostname"
	}
	if t.Port == 0 {
		t.Port = map[string]int{"sbc": 5080, "carrier": 5060}[t.Kind]
	}
	if t.Port < 1 || t.Port > 65535 {
		return "port must be 1-65535"
	}
	if t.Transport == "" {
		t.Transport = "udp"
	}
	if t.Transport != "udp" && t.Transport != "tcp" {
		return "transport must be udp or tcp"
	}
	clean := []string{}
	for _, ip := range t.MatchIPs {
		if ip = strings.TrimSpace(ip); ip == "" {
			continue
		}
		if !validIP(ip) {
			return fmt.Sprintf("%q is not an IP address or CIDR range", ip)
		}
		clean = append(clean, ip)
	}
	t.MatchIPs = clean
	if old != nil && t.AuthPass == "" && t.AuthUser == old.AuthUser {
		t.AuthPass = old.AuthPass // a blank password field means "keep"
	}
	if t.Kind == "sbc" {
		// Ckiiya SBC trusts this PBX by address: no password, no registration.
		t.AuthUser, t.AuthPass, t.Register = "", "", false
	}
	if !safeRe.MatchString(t.AuthUser) || !safeRe.MatchString(t.FromUser) || len(t.AuthPass) > 128 || strings.ContainsAny(t.AuthPass, "\x00\n\r;") {
		return "username or password contains characters that are not allowed"
	}
	if t.FromDomain != "" && !hostRe.MatchString(t.FromDomain) {
		return "from domain must be a hostname"
	}
	if t.Register && (t.AuthUser == "" || t.AuthPass == "") {
		return "registration needs a username and password"
	}
	if !cidRe.MatchString(t.OutboundCID) {
		return "outbound caller ID is digits, optionally with a leading +"
	}
	if t.MaxChannels < 0 || t.MaxChannels > 10000 {
		return "max channels must be 0-10000"
	}
	if old != nil && old.Enabled && !t.Enabled {
		if refs := s.references(store.KindTrunk, "", t.ID); len(refs) > 0 {
			return fmt.Sprintf("this trunk is used by %s; change those first", strings.Join(refs, ", "))
		}
	}
	return ""
}

func (s *Server) validateInbound(ir, _ *store.InboundRoute) string {
	if m := cleanName(&ir.Name); m != "" {
		return m
	}
	ir.Number = ""
	ir.DID = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(ir.DID), " ", ""), "+")
	if !didRe.MatchString(ir.DID) {
		return "number must be digits as the trunk sends them, or a pattern like 25641400XXXX"
	}
	if ir.Trunk != 0 {
		if _, err := store.Get[store.Trunk](s.App.Store, store.KindTrunk, ir.Trunk); err != nil {
			return "that trunk no longer exists"
		}
	}
	routes, _ := store.List[store.InboundRoute](s.App.Store, store.KindInbound)
	for _, o := range routes {
		if o.ID != ir.ID && o.DID == ir.DID && o.Trunk == ir.Trunk {
			if ir.DID == "" {
				return fmt.Sprintf("route %s already takes every other number on that trunk", o.Name)
			}
			return fmt.Sprintf("route %s already handles %s", o.Name, ir.DID)
		}
	}
	return s.checkDest(ir.Dest, false)
}

func (s *Server) validateOutbound(rt, _ *store.OutboundRoute) string {
	if m := cleanName(&rt.Name); m != "" {
		return m
	}
	rt.Number = ""
	pats := []string{}
	for _, p := range rt.Patterns {
		p = strings.ToUpper(strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(p), " ", ""), "_"))
		if p == "" {
			continue
		}
		if !patternRe.MatchString(p) {
			return fmt.Sprintf("%q is not a dial pattern; use digits and X (any digit), Z (1-9), N (2-9), [1-4] or a final .", p)
		}
		pats = append(pats, p)
	}
	if len(pats) == 0 {
		return "add at least one dial pattern"
	}
	rt.Patterns = pats
	if rt.Strip < 0 || rt.Strip > 20 {
		return "strip must be 0-20 digits"
	}
	if !prefixRe.MatchString(rt.Prepend) {
		return "prefix may only contain digits, +, * and #"
	}
	if len(rt.Trunks) == 0 {
		return "pick at least one trunk"
	}
	for _, id := range rt.Trunks {
		if _, err := store.Get[store.Trunk](s.App.Store, store.KindTrunk, id); err != nil {
			return "one of the trunks no longer exists"
		}
	}
	return ""
}

// references lists the objects that point at an extension number ("extension"),
// a voicemail box ("vm"), or an object by id.
func (s *Server) references(kind, number string, id int64) []string {
	all, err := s.App.Store.LoadAll()
	if err != nil {
		return []string{err.Error()}
	}
	var want []store.Dest
	switch kind {
	case store.KindExtension:
		want = []store.Dest{store.Dest("ext:" + number), store.Dest("vm:" + number)}
	case "vm":
		want = []store.Dest{store.Dest("vm:" + number)}
	case store.KindRingGroup:
		want = []store.Dest{store.Dest(fmt.Sprintf("group:%d", id))}
	case store.KindQueue:
		want = []store.Dest{store.Dest(fmt.Sprintf("queue:%d", id))}
	case store.KindIVR:
		want = []store.Dest{store.Dest(fmt.Sprintf("ivr:%d", id))}
	}
	hit := func(d store.Dest) bool { return slices.Contains(want, d) }
	var refs []string
	add := func(k, name string) { refs = append(refs, kindWord[k]+" "+name) }
	for _, g := range all.RingGroups {
		if hit(g.FailDest) || (kind == store.KindExtension && slices.Contains(g.Members, number)) {
			add(store.KindRingGroup, g.Name)
		}
	}
	for _, q := range all.Queues {
		if hit(q.FailDest) || (kind == store.KindExtension && slices.Contains(q.Members, number)) {
			add(store.KindQueue, q.Name)
		}
	}
	for _, v := range all.IVRs {
		used := hit(v.TimeoutDest) || hit(v.InvalidDest) || (kind == store.KindPrompt && v.Prompt == id)
		for _, d := range v.Options {
			used = used || hit(d)
		}
		if used {
			add(store.KindIVR, v.Name)
		}
	}
	for _, ir := range all.Inbound {
		if hit(ir.Dest) || (kind == store.KindTrunk && ir.Trunk == id) {
			add(store.KindInbound, ir.Name)
		}
	}
	for _, rt := range all.Outbound {
		if kind == store.KindTrunk && slices.Contains(rt.Trunks, id) {
			add(store.KindOutbound, rt.Name)
		}
	}
	if kind == store.KindPrompt && s.App.Settings().RecordNotice == id {
		refs = append(refs, "the recording notice in System")
	}
	return refs
}

// ---- generic handlers ----

type objectKind[T any, P interface {
	*T
	store.Object
}] struct {
	kind     string
	noCreate bool // created another way (prompts are uploaded)
	validate func(t, old *T) string
	redact   func(t *T, admin bool)
}

func register[T any, P interface {
	*T
	store.Object
}](s *Server, path string, k objectKind[T, P], view, admin func(string, http.HandlerFunc)) {
	st := s.App.Store
	view("GET /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		list, err := store.List[T, P](st, k.kind)
		if err == nil && k.redact != nil {
			isAdmin := userFrom(r).Role == "admin"
			for i := range list {
				k.redact(&list[i], isAdmin)
			}
		}
		respond(w, list, err)
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		var t T
		if !decode(w, r, &t) {
			return
		}
		b := P(&t)
		var old *T
		if r.Method == http.MethodPut {
			o, err := store.Get[T, P](st, k.kind, pathID(r))
			if err != nil {
				respond(w, nil, err)
				return
			}
			old = &o
			b.SetID(pathID(r))
		} else {
			b.SetID(0)
		}
		if msg := k.validate(&t, old); msg != "" {
			writeErr(w, 400, msg)
			return
		}
		if err := st.Save(k.kind, b); err != nil {
			respond(w, nil, err)
			return
		}
		if k.redact != nil {
			k.redact(&t, true)
		}
		writeJSON(w, 200, map[string]any{"item": t, "apply": s.App.Apply()})
	}
	if !k.noCreate {
		admin("POST /api/"+path, save)
	}
	admin("PUT /api/"+path+"/{id}", save)
	admin("DELETE /api/"+path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := pathID(r)
		t, err := store.Get[T, P](st, k.kind, id)
		if err != nil {
			respond(w, nil, err)
			return
		}
		if refs := s.references(k.kind, P(&t).GetNumber(), id); len(refs) > 0 {
			writeErr(w, 409, fmt.Sprintf("still used by %s; change those first", strings.Join(refs, ", ")))
			return
		}
		if err := st.Delete(k.kind, id); err != nil {
			respond(w, nil, err)
			return
		}
		if k.kind == store.KindPrompt {
			s.deletePromptFile(id)
		}
		writeJSON(w, 200, map[string]any{"ok": true, "apply": s.App.Apply()})
	})
}

func (s *Server) registerObjects(view, admin func(string, http.HandlerFunc)) {
	register(s, "extensions", objectKind[store.Extension, *store.Extension]{kind: store.KindExtension, validate: s.validateExtension,
		redact: func(e *store.Extension, admin bool) {
			if !admin {
				e.Secret, e.VMPin = "", ""
			}
		}}, view, admin)
	register(s, "ringgroups", objectKind[store.RingGroup, *store.RingGroup]{kind: store.KindRingGroup, validate: s.validateRingGroup}, view, admin)
	register(s, "queues", objectKind[store.Queue, *store.Queue]{kind: store.KindQueue, validate: s.validateQueue}, view, admin)
	register(s, "ivrs", objectKind[store.IVR, *store.IVR]{kind: store.KindIVR, validate: s.validateIVR}, view, admin)
	register(s, "prompts", objectKind[store.Prompt, *store.Prompt]{kind: store.KindPrompt, noCreate: true, validate: s.validatePrompt}, view, admin)
	register(s, "trunks", objectKind[store.Trunk, *store.Trunk]{kind: store.KindTrunk, validate: s.validateTrunk,
		redact: func(t *store.Trunk, _ bool) { t.HasPassword, t.AuthPass = t.AuthPass != "", "" }}, view, admin)
	register(s, "inbound", objectKind[store.InboundRoute, *store.InboundRoute]{kind: store.KindInbound, validate: s.validateInbound}, view, admin)
	register(s, "outbound", objectKind[store.OutboundRoute, *store.OutboundRoute]{kind: store.KindOutbound, validate: s.validateOutbound}, view, admin)
}
