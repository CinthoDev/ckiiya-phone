// Package config holds the system-wide settings edited from the UI.
package config

import (
	"fmt"
	"net"
	"reflect"
	"strconv"
	"strings"
)

// Settings are stored as key/value rows; the `key` tag names the row.
type Settings struct {
	// Network
	SipIP     string `json:"sip_ip" key:"sip_ip"`         // local address to bind; empty = all
	SipPort   int    `json:"sip_port" key:"sip_port"`     // phones and trunks
	TCP       bool   `json:"tcp" key:"tcp"`               // also listen on TCP
	PublicIP  string `json:"public_ip" key:"public_ip"`   // advertised address for phones outside the LAN
	LocalNets string `json:"local_nets" key:"local_nets"` // comma separated; no NAT rewrite for these
	RTPMin    int    `json:"rtp_min" key:"rtp_min"`
	RTPMax    int    `json:"rtp_max" key:"rtp_max"`

	// Calls
	Codecs       string `json:"codecs" key:"codecs"`             // comma separated, in order of preference
	CountryCode  string `json:"country_code" key:"country_code"` // e.g. 256, for number display and routes
	Language     string `json:"language" key:"language"`
	Tone         string `json:"tone" key:"tone"` // indications zone
	OperatorExt  string `json:"operator_ext" key:"operator_ext"`
	RecordNotice int64  `json:"record_notice" key:"record_notice"` // prompt id played to callers before a recorded call; 0 = none
	UserAgent    string `json:"user_agent" key:"user_agent"`

	// Voicemail
	VMMaxMessages int `json:"vm_max_messages" key:"vm_max_messages"`
	VMMaxSeconds  int `json:"vm_max_seconds" key:"vm_max_seconds"`

	// Housekeeping
	CDRDays       int `json:"cdr_days" key:"cdr_days"`
	RecordingDays int `json:"recording_days" key:"recording_days"`
}

func Defaults() Settings {
	return Settings{
		SipPort: 5060, TCP: true, LocalNets: "10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16",
		RTPMin: 10000, RTPMax: 20000,
		Codecs: "alaw, ulaw, g722", CountryCode: "256", Language: "en", Tone: "uk",
		VMMaxMessages: 100, VMMaxSeconds: 180,
		CDRDays: 365, RecordingDays: 90,
	}
}

// FromMap overlays stored values on top of defaults.
func FromMap(m map[string]string) Settings {
	s := Defaults()
	v := reflect.ValueOf(&s).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		raw, ok := m[t.Field(i).Tag.Get("key")]
		if !ok {
			continue
		}
		f := v.Field(i)
		switch f.Kind() {
		case reflect.String:
			f.SetString(raw)
		case reflect.Int, reflect.Int64:
			if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
				f.SetInt(n)
			}
		case reflect.Bool:
			f.SetBool(raw == "1" || raw == "true")
		}
	}
	return s
}

func (s Settings) ToMap() map[string]string {
	m := map[string]string{}
	v := reflect.ValueOf(s)
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		m[t.Field(i).Tag.Get("key")] = fmt.Sprint(v.Field(i).Interface())
	}
	return m
}

// KnownCodecs are the codecs Asterisk is built with that make sense for phones.
var KnownCodecs = map[string]bool{"alaw": true, "ulaw": true, "g722": true, "gsm": true, "g726": true}

var tones = map[string]bool{"uk": true, "us": true, "za": true}

func (s Settings) CodecList() []string {
	out := []string{}
	for _, c := range strings.Split(s.Codecs, ",") {
		if c = strings.TrimSpace(strings.ToLower(c)); c != "" {
			out = append(out, c)
		}
	}
	return out
}

func (s Settings) LocalNetList() []string {
	out := []string{}
	for _, n := range strings.Split(s.LocalNets, ",") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func (s *Settings) Validate() error {
	if s.SipIP != "" && net.ParseIP(s.SipIP) == nil {
		return fmt.Errorf("SIP address must be an IP address, or empty for all")
	}
	if s.PublicIP != "" && net.ParseIP(s.PublicIP) == nil {
		return fmt.Errorf("public IP must be an IP address")
	}
	if s.SipPort < 1 || s.SipPort > 65535 {
		return fmt.Errorf("SIP port must be between 1 and 65535")
	}
	if s.SipPort == 5038 || s.SipPort == 8088 {
		return fmt.Errorf("SIP port %d is used internally", s.SipPort)
	}
	if s.RTPMin < 1024 || s.RTPMax > 65535 || s.RTPMax-s.RTPMin < 100 {
		return fmt.Errorf("RTP range must be within 1024-65535 and hold at least 100 ports")
	}
	if s.SipPort >= s.RTPMin && s.SipPort <= s.RTPMax {
		return fmt.Errorf("SIP port must be outside the RTP range")
	}
	for _, n := range s.LocalNetList() {
		if _, _, err := net.ParseCIDR(n); err != nil {
			return fmt.Errorf("%q is not a network in CIDR form, like 10.0.0.0/8", n)
		}
	}
	codecs := s.CodecList()
	if len(codecs) == 0 {
		return fmt.Errorf("pick at least one codec")
	}
	for _, c := range codecs {
		if !KnownCodecs[c] {
			return fmt.Errorf("unknown codec %q; use alaw, ulaw, g722, gsm or g726", c)
		}
	}
	s.Codecs = strings.Join(codecs, ", ")
	for _, r := range s.CountryCode {
		if r < '0' || r > '9' {
			return fmt.Errorf("country code is digits only, like 256")
		}
	}
	if len(s.CountryCode) > 4 {
		return fmt.Errorf("country code is at most 4 digits")
	}
	if s.Language != "en" {
		return fmt.Errorf("only English prompts are installed")
	}
	if !tones[s.Tone] {
		return fmt.Errorf("unknown tone set %q", s.Tone)
	}
	if s.VMMaxMessages < 1 || s.VMMaxMessages > 9999 || s.VMMaxSeconds < 10 || s.VMMaxSeconds > 3600 {
		return fmt.Errorf("voicemail limits: 1-9999 messages, 10-3600 seconds each")
	}
	if s.CDRDays < 1 || s.RecordingDays < 1 {
		return fmt.Errorf("retention must be at least one day")
	}
	if len(s.UserAgent) > 64 {
		return fmt.Errorf("product name header must be at most 64 characters")
	}
	for _, r := range s.UserAgent + s.OperatorExt {
		if r == '"' || r == '\n' || r == '\r' || r == ';' || r == ',' {
			return fmt.Errorf("text settings may not contain quotes, commas, semicolons or newlines")
		}
	}
	return nil
}

// DetectIP returns the address the host would use to reach the internet.
func DetectIP() string {
	c, err := net.Dial("udp", "192.0.2.1:9") // TEST-NET; no packet is sent for UDP dial
	if err != nil {
		return "127.0.0.1"
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}
