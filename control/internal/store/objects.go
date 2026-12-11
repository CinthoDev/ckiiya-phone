package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Kinds of PBX object.
const (
	KindExtension = "extension"
	KindRingGroup = "ringgroup"
	KindQueue     = "queue"
	KindIVR       = "ivr"
	KindPrompt    = "prompt"
	KindTrunk     = "trunk"
	KindInbound   = "inbound"
	KindOutbound  = "outbound"
)

// Base is shared by every object. Number is empty for objects nobody dials.
type Base struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Number    string `json:"number"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

func (b *Base) base() *Base       { return b }
func (b *Base) SetID(id int64)    { b.ID = id }
func (b *Base) GetNumber() string { return b.Number }

// Object is implemented by every PBX object type through its embedded Base.
type Object interface {
	base() *Base
	SetID(int64)
	GetNumber() string
}

// Dest is where a call goes: "ext:2104", "vm:2104", "group:600",
// "queue:700", "ivr:5", "hangup:". IVR menus are addressed by id because an
// IVR may have no internal number.
type Dest string

// Extension is a phone (or softphone) that registers with a SIP account.
type Extension struct {
	Base
	Secret      string `json:"secret,omitempty"`
	Email       string `json:"email"`
	VMEnabled   bool   `json:"vm_enabled"`
	VMPin       string `json:"vm_pin,omitempty"`
	RingSeconds int    `json:"ring_seconds"`
	Record      string `json:"record"` // none | in | out | all
	OutboundCID string `json:"outbound_cid"`
	MaxContacts int    `json:"max_contacts"`
	Enabled     bool   `json:"enabled"`
}

// RingGroup rings several extensions together (ringall) or one after the other (hunt).
type RingGroup struct {
	Base
	Strategy    string   `json:"strategy"` // ringall | hunt
	Members     []string `json:"members"`  // extension numbers
	RingSeconds int      `json:"ring_seconds"`
	FailDest    Dest     `json:"fail_dest"`
	Record      bool     `json:"record"`
	CIDPrefix   string   `json:"cid_prefix"`
}

// Queue holds callers until an agent is free.
type Queue struct {
	Base
	Strategy         string   `json:"strategy"` // ringall | leastrecent | fewestcalls | rrmemory | random | linear
	Members          []string `json:"members"`  // extension numbers
	AgentSeconds     int      `json:"agent_seconds"`
	MaxWait          int      `json:"max_wait"`    // seconds before the fail destination; 0 = forever
	MaxCallers       int      `json:"max_callers"` // 0 = unlimited
	AnnouncePosition bool     `json:"announce_position"`
	Wrapup           int      `json:"wrapup"`
	FailDest         Dest     `json:"fail_dest"`
	Record           bool     `json:"record"`
}

// IVR is a voice menu: a greeting and a destination per key.
type IVR struct {
	Base
	Prompt      int64           `json:"prompt"` // prompt id; 0 = none
	Options     map[string]Dest `json:"options"`
	Timeout     int             `json:"timeout"` // seconds to wait for a key
	Repeats     int             `json:"repeats"`
	TimeoutDest Dest            `json:"timeout_dest"`
	InvalidDest Dest            `json:"invalid_dest"`
	DirectDial  bool            `json:"direct_dial"` // callers may dial an extension number
}

// Prompt is an uploaded recording, kept as 8 kHz mono 16-bit WAV.
type Prompt struct {
	Base
	DurationMS int64 `json:"duration_ms"`
}

// Trunk is a SIP connection to the outside: Ckiiya SBC, or a carrier directly.
type Trunk struct {
	Base
	Kind        string   `json:"kind"` // sbc | carrier
	Host        string   `json:"host"`
	Port        int      `json:"port"`
	Transport   string   `json:"transport"` // udp | tcp
	MatchIPs    []string `json:"match_ips"` // extra source addresses accepted as this trunk
	AuthUser    string   `json:"auth_user"`
	AuthPass    string   `json:"auth_pass,omitempty"`
	Register    bool     `json:"register"`
	FromUser    string   `json:"from_user"`
	FromDomain  string   `json:"from_domain"`
	OutboundCID string   `json:"outbound_cid"` // default caller ID for calls out this trunk
	MaxChannels int      `json:"max_channels"`
	Enabled     bool     `json:"enabled"`
	HasPassword bool     `json:"has_password"` // set when the password is left out of a reply
}

// InboundRoute sends calls arriving on a trunk for a DID to a destination.
type InboundRoute struct {
	Base
	DID   string `json:"did"`   // digits as the trunk sends them; empty = any number
	Trunk int64  `json:"trunk"` // 0 = any trunk
	Dest  Dest   `json:"dest"`
}

// OutboundRoute sends dialled numbers matching a pattern to trunks, in order.
type OutboundRoute struct {
	Base
	Priority int      `json:"priority"`
	Patterns []string `json:"patterns"` // Asterisk patterns, e.g. 0XXXXXXXXX
	Strip    int      `json:"strip"`
	Prepend  string   `json:"prepend"`
	Trunks   []int64  `json:"trunks"`
	Enabled  bool     `json:"enabled"`
}

func dataOf(o Object) ([]byte, error) {
	// Base fields have their own columns; marshal the rest.
	b := *o.base()
	*o.base() = Base{}
	defer func() { *o.base() = b }()
	return json.Marshal(o)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// List returns all objects of one kind, ordered by number then name.
func List[T any, P interface {
	*T
	Object
}](s *Store, kind string) ([]T, error) {
	rows, err := s.DB.Query(`SELECT id,name,COALESCE(number,''),data,created_at,updated_at FROM objects WHERE kind=?
		ORDER BY number IS NULL, length(number), number, name`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var t T
		var data string
		var b Base
		if err := rows.Scan(&b.ID, &b.Name, &b.Number, &data, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &t); err != nil {
			return nil, err
		}
		*P(&t).base() = b
		out = append(out, t)
	}
	return out, rows.Err()
}

// Get loads one object of a kind by id.
func Get[T any, P interface {
	*T
	Object
}](s *Store, kind string, id int64) (T, error) {
	var t T
	var data string
	var b Base
	err := s.DB.QueryRow(`SELECT id,name,COALESCE(number,''),data,created_at,updated_at FROM objects WHERE kind=? AND id=?`, kind, id).
		Scan(&b.ID, &b.Name, &b.Number, &data, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal([]byte(data), &t); err != nil {
		return t, err
	}
	*P(&t).base() = b
	return t, nil
}

// Save inserts (ID 0) or updates an object.
func (s *Store) Save(kind string, o Object) error {
	data, err := dataOf(o)
	if err != nil {
		return err
	}
	b := o.base()
	now := time.Now().Unix()
	b.UpdatedAt = now
	if b.ID == 0 {
		b.CreatedAt = now
		res, err := s.DB.Exec(`INSERT INTO objects(kind,name,number,data,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
			kind, b.Name, nullable(b.Number), string(data), now, now)
		if err != nil {
			return err
		}
		b.ID, _ = res.LastInsertId()
		return nil
	}
	res, err := s.DB.Exec(`UPDATE objects SET name=?,number=?,data=?,updated_at=? WHERE id=? AND kind=?`,
		b.Name, nullable(b.Number), string(data), now, b.ID, kind)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return s.DB.QueryRow(`SELECT created_at FROM objects WHERE id=?`, b.ID).Scan(&b.CreatedAt)
}

func (s *Store) Delete(kind string, id int64) error {
	res, err := s.DB.Exec(`DELETE FROM objects WHERE kind=? AND id=?`, kind, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// NumberOwner reports which object uses an internal number, if any.
func (s *Store) NumberOwner(number string) (kind, name string, id int64, err error) {
	err = s.DB.QueryRow(`SELECT kind,name,id FROM objects WHERE number=?`, number).Scan(&kind, &name, &id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", 0, nil
	}
	return
}

// All is every PBX object, loaded together for rendering the configuration.
type All struct {
	Extensions []Extension
	RingGroups []RingGroup
	Queues     []Queue
	IVRs       []IVR
	Prompts    []Prompt
	Trunks     []Trunk
	Inbound    []InboundRoute
	Outbound   []OutboundRoute
}

func (s *Store) LoadAll() (All, error) {
	var a All
	var err error
	if a.Extensions, err = List[Extension](s, KindExtension); err != nil {
		return a, err
	}
	if a.RingGroups, err = List[RingGroup](s, KindRingGroup); err != nil {
		return a, err
	}
	if a.Queues, err = List[Queue](s, KindQueue); err != nil {
		return a, err
	}
	if a.IVRs, err = List[IVR](s, KindIVR); err != nil {
		return a, err
	}
	if a.Prompts, err = List[Prompt](s, KindPrompt); err != nil {
		return a, err
	}
	if a.Trunks, err = List[Trunk](s, KindTrunk); err != nil {
		return a, err
	}
	if a.Inbound, err = List[InboundRoute](s, KindInbound); err != nil {
		return a, err
	}
	if a.Outbound, err = List[OutboundRoute](s, KindOutbound); err != nil {
		return a, err
	}
	return a, nil
}
