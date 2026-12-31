package api

import (
	"testing"

	"github.com/CinthoDev/ckiiya-phone/control/internal/store"
)

func TestGroupCallsStatus(t *testing.T) {
	leg := func(id, dst, app, disp string) store.CDR {
		return store.CDR{UniqueID: id, LinkedID: id, StartTS: 100, Direction: "internal", Channel: "PJSIP/2001-0001", DstChannel: dst, LastApp: app, Disposition: disp}
	}
	for _, tc := range []struct {
		name string
		leg  store.CDR
		want string
	}{
		{"phone answered", leg("a", "PJSIP/2002-0002", "Dial", "ANSWERED"), "answered"},
		{"echo test", leg("b", "", "Echo", "ANSWERED"), "answered"},
		{"IVR menu", leg("c", "", "BackGround", "ANSWERED"), "answered"},
		{"voicemail", leg("d", "", "VoiceMail", "ANSWERED"), "voicemail"},
		{"gave up in a queue", leg("e", "", "Queue", "ANSWERED"), "missed"},
		{"no answer", leg("f", "PJSIP/2002-0003", "Dial", "NO ANSWER"), "missed"},
	} {
		got := groupCalls([]store.CDR{tc.leg})
		if len(got) != 1 || got[0].Status != tc.want {
			t.Errorf("%s: got %+v, want status %s", tc.name, got, tc.want)
		}
	}
}
