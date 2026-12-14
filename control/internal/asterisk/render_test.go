package asterisk

import (
	"strings"
	"testing"

	"github.com/CinthoDev/ckiiya-phone/control/internal/config"
	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
)

func ext(id int64, num string) store.Extension {
	return store.Extension{Base: store.Base{ID: id, Name: "Ext " + num, Number: num}, Secret: "s3cretS3cret" + num, VMEnabled: true, VMPin: "1234", RingSeconds: 20, Record: "none", MaxContacts: 2, Enabled: true}
}

func sample() Input {
	s := config.Defaults()
	s.SipIP = "10.0.0.5"
	return Input{Settings: s, AMISecret: "amisecret", All: store.All{
		Extensions: []store.Extension{ext(1, "2001"), ext(2, "2002")},
		RingGroups: []store.RingGroup{{Base: store.Base{ID: 3, Name: "Sales", Number: "600"}, Strategy: "ringall", Members: []string{"2001", "2002", "9999"}, RingSeconds: 20, FailDest: "vm:2001"}},
		Queues:     []store.Queue{{Base: store.Base{ID: 4, Name: "Support", Number: "700"}, Strategy: "rrmemory", Members: []string{"2002"}, AgentSeconds: 15, FailDest: "hangup:"}},
		IVRs:       []store.IVR{{Base: store.Base{ID: 5, Name: "Main", Number: "500"}, Options: map[string]store.Dest{"1": "group:3", "2": "queue:4"}, Timeout: 5, Repeats: 2, TimeoutDest: "ext:2001", InvalidDest: "hangup:"}},
		Trunks: []store.Trunk{
			{Base: store.Base{ID: 6, Name: "Ckiiya SBC"}, Kind: "sbc", Host: "10.0.0.2", Port: 5080, Transport: "udp", Enabled: true},
			{Base: store.Base{ID: 7, Name: "Carrier"}, Kind: "carrier", Host: "sip.example.net", Port: 5060, Transport: "udp", AuthUser: "acct", AuthPass: "pw", Register: true, Enabled: true},
		},
		Inbound:  []store.InboundRoute{{Base: store.Base{ID: 8, Name: "Main"}, DID: "256414000100", Trunk: 6, Dest: "ivr:5"}},
		Outbound: []store.OutboundRoute{{Base: store.Base{ID: 9, Name: "UG"}, Priority: 1, Patterns: []string{"0XXXXXXXXX"}, Strip: 1, Prepend: "256", Trunks: []int64{6, 7}, Enabled: true}},
	}}
}

// section returns the lines of the first [name] block of an ini file.
func section(conf, name string) string {
	i := strings.Index(conf, "["+name+"]")
	if i < 0 {
		return ""
	}
	rest := conf[i+len(name)+2:]
	if j := strings.Index(rest, "\n["); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

func TestRenderSBCTrunkNeedsNoSetup(t *testing.T) {
	files, _ := Render(DefaultPaths("/data"), sample())
	pj := files["pjsip.conf"]
	ep := section(pj, "ckp-trunk-6")
	for _, want := range []string{"type = endpoint", "context = ckp-from-ckp-trunk-6", "send_connected_line = no"} {
		if !strings.Contains(ep, want) {
			t.Errorf("SBC trunk endpoint lacks %q:\n%s", want, ep)
		}
	}
	if strings.Contains(ep, "outbound_auth") {
		t.Errorf("SBC trunk should not authenticate:\n%s", ep)
	}
	if !strings.Contains(pj, "contact = sip:10.0.0.2:5080") {
		t.Errorf("SBC trunk does not point at the SBC's private port")
	}
	if !strings.Contains(pj, "match = 10.0.0.2") {
		t.Errorf("calls from the SBC are not identified by its address")
	}
	if strings.Contains(pj, "ckp-trunk-6-reg") {
		t.Errorf("SBC trunk should not register")
	}
	// The carrier trunk does authenticate and register.
	if !strings.Contains(pj, "[ckp-trunk-7-auth]") || !strings.Contains(pj, "[ckp-trunk-7-reg]") {
		t.Errorf("carrier trunk lacks auth or registration")
	}
}

func TestRenderDialplan(t *testing.T) {
	files, warn := Render(DefaultPaths("/data"), sample())
	x := files["extensions.conf"]
	for _, want := range []string{
		"Local/2001@ckp-agent&Local/2002@ckp-agent",                        // ring group members
		"exten => _0XXXXXXXXX,",                                            // outbound pattern
		"Set(NUM=256${ARG1:1})",                                            // strip 1, prepend 256
		"Dial(PJSIP/${NUM}@ckp-trunk-6,", "Dial(PJSIP/${NUM}@ckp-trunk-7,", // failover order
		"exten => 256414000100,", // the DID
		"Queue(ckp-q-700",        // queue
	} {
		if !strings.Contains(x, want) {
			t.Errorf("extensions.conf lacks %q", want)
		}
	}
	found := false
	for _, w := range warn {
		if strings.Contains(w, "9999") {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning for the ring group member that is not an extension: %v", warn)
	}
	if !strings.Contains(files["queues.conf"], "[ckp-q-700]") {
		t.Errorf("queues.conf lacks the queue")
	}
	if !strings.Contains(files["voicemail.conf"], "2001 => 1234") {
		t.Errorf("voicemail.conf lacks box 2001:\n%s", files["voicemail.conf"])
	}
}

func TestRenderManagerOnlyLocal(t *testing.T) {
	files, _ := Render(DefaultPaths("/data"), sample())
	m := files["manager.conf"]
	if !strings.Contains(m, "bindaddr = 127.0.0.1") {
		t.Errorf("AMI must only listen on 127.0.0.1:\n%s", m)
	}
	if !strings.Contains(m, "amisecret") {
		t.Errorf("AMI secret missing")
	}
}

func TestRenderIsStable(t *testing.T) {
	a, _ := Render(DefaultPaths("/data"), sample())
	b, _ := Render(DefaultPaths("/data"), sample())
	for name, body := range a {
		if b[name] != body {
			t.Errorf("%s differs between two renders of the same input; reloads would never settle", name)
		}
	}
}

func TestExten(t *testing.T) {
	for in, want := range map[string]string{"2001": "2001", "0XXXXXXXXX": "_0XXXXXXXXX", "00.": "_00.", "_9X.": "_9X."} {
		if got := Exten(in); got != want {
			t.Errorf("Exten(%q) = %q, want %q", in, got, want)
		}
	}
}
