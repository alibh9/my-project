package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/alibh9/my-project/moedat-scan/adapter"
	"github.com/alibh9/my-project/moedat-scan/proto"
)

const (
	staleAfter    = 5 * time.Second
	requestPeriod = 10 * time.Second
	sendGap       = 60 * time.Millisecond
)

type nodeKey struct {
	link string
	addr byte
}

type faultSet struct {
	lamps  proto.Lamps
	faults []proto.Fault
	at     time.Time
}

type value struct {
	v  float64
	at time.Time
}

type node struct {
	active, logged *faultSet
	values         map[string]value
	ident          map[string]string
	noLogged       bool // the controller refused the logged-codes request
	clear          string
}

// Session collects everything heard from one connection.
type Session struct {
	conn    adapter.Conn
	name    string
	sim     bool
	started time.Time

	mu       sync.Mutex
	nodes    map[nodeKey]*node
	messages int
	lost     string
	unlocked bool // read-only until the user allows clearing for this connection

	stop chan struct{}
	wg   sync.WaitGroup
}

func newSession(c adapter.Conn, name string, sim bool) *Session {
	s := &Session{conn: c, name: name, sim: sim, started: time.Now(), nodes: map[nodeKey]*node{}, stop: make(chan struct{})}
	s.wg.Add(2)
	go s.receive()
	go s.poll()
	return s
}

func (s *Session) close() {
	close(s.stop)
	s.conn.Close()
	s.wg.Wait()
}

func (s *Session) receive() {
	defer s.wg.Done()
	for ev := range s.conn.Events() {
		s.mu.Lock()
		s.handle(ev, time.Now())
		s.mu.Unlock()
	}
}

func (s *Session) node(link string, addr byte) *node {
	k := nodeKey{link, addr}
	n := s.nodes[k]
	if n == nil {
		n = &node{values: map[string]value{}, ident: map[string]string{}}
		s.nodes[k] = n
	}
	return n
}

func (s *Session) handle(ev adapter.Event, now time.Time) {
	if ev.Err != nil {
		s.lost = ev.Err.Error()
		return
	}
	s.messages++
	if ev.Link == "J1708" {
		if ev.MID != proto.ToolMID {
			s.handleJ1708(s.node("J1708", ev.MID), ev, now)
		}
		return
	}
	m := ev.J1939
	if m.Src >= 0xF9 { // service tools, including this one, and address-less nodes
		return
	}
	n := s.node("J1939", m.Src)
	switch m.PGN {
	case proto.PGNDM1:
		if l, f, ok := proto.DecodeDM(m.Data); ok {
			n.active = &faultSet{l, f, now}
		}
	case proto.PGNDM2:
		if l, f, ok := proto.DecodeDM(m.Data); ok {
			n.logged, n.noLogged = &faultSet{l, f, now}, false
		}
	case proto.PGNAck:
		s.handleAck(n, m.Data)
	case proto.PGNComponent:
		for i, t := range proto.SplitText(m.Data) {
			if i < 4 && t != "" {
				n.ident[[]string{"الشركة", "الموديل", "الرقم التسلسلي", "رقم الوحدة"}[i]] = t
			}
		}
	case proto.PGNVIN:
		if t := proto.SplitText(m.Data)[0]; t != "" {
			n.ident["رقم المعدة"] = t
		}
	case proto.PGNSoftware:
		if len(m.Data) > 1 { // first byte is the field count
			if t := proto.SplitText(m.Data[1:])[0]; t != "" {
				n.ident["رقم البرنامج"] = t
			}
		}
	default:
		for _, p := range proto.Params {
			if p.PGN != m.PGN {
				continue
			}
			if v, ok := p.Decode(m.Data); ok {
				n.values[p.ID] = value{v, now}
			}
		}
	}
}

func (s *Session) handleAck(n *node, b []byte) {
	control, pgn, ok := proto.AckResult(b)
	if !ok {
		return
	}
	switch pgn {
	case proto.PGNDM2:
		if control != 0 {
			n.noLogged = true
		}
	case proto.PGNDM3, proto.PGNDM11:
		switch control {
		case 0:
			if n.clear != "refused" {
				n.clear = "ok"
			}
		default:
			n.clear = "refused"
		}
	}
}

func (s *Session) handleJ1708(n *node, ev adapter.Event, now time.Time) {
	for _, f := range proto.SplitJ1587(ev.Body) {
		if f.PID == proto.PIDFaults {
			a, l := proto.DecodeJ1587Faults(f.Data)
			n.active, n.logged = &faultSet{faults: a, at: now}, &faultSet{faults: l, at: now}
			continue
		}
		if id, v, ok := proto.J1587Value(f); ok {
			n.values[id] = value{v, now}
		}
	}
}

// poll asks for the data that controllers do not broadcast by themselves.
func (s *Session) poll() {
	defer s.wg.Done()
	wait := func(d time.Duration) bool {
		select {
		case <-s.stop:
			return false
		case <-time.After(d):
			return true
		}
	}
	if !wait(500 * time.Millisecond) {
		return
	}
	links := map[string]bool{}
	for _, l := range s.conn.Links() {
		links[l] = true
	}
	for {
		if links["J1939"] {
			for _, pgn := range []uint32{proto.PGNDM1, proto.PGNDM2, proto.PGNHours, proto.PGNFuelTotal, proto.PGNComponent, proto.PGNSoftware, proto.PGNVIN} {
				s.request(proto.Global, pgn)
				if !wait(sendGap) {
					return
				}
			}
			// controllers may refuse only requests sent to them directly
			for _, a := range s.addresses("J1939") {
				s.request(a, proto.PGNDM2)
				if !wait(sendGap) {
					return
				}
			}
		}
		if links["J1708"] {
			_ = s.conn.SendJ1708([]byte{proto.PIDRequest, proto.PIDFaults})
		}
		if !wait(requestPeriod) {
			return
		}
	}
}

func (s *Session) request(dst byte, pgn uint32) error {
	return s.conn.SendJ1939(proto.PGNRequest, dst, []byte{byte(pgn), byte(pgn >> 8), byte(pgn >> 16)})
}

func (s *Session) addresses(link string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []byte
	for k := range s.nodes {
		if k.link == link {
			out = append(out, k.addr)
		}
	}
	return out
}

var (
	errReadOnly      = errors.New("البرنامج على وضع القراءة فقط. اسمح بمسح الأكواد أول.")
	errEngineRunning = errors.New("المحرك شغال. طف المحرك وخل السويتش مفتوح، وبعدين امسح.")
	errEngineUnknown = errors.New("ما وصلت سرعة المحرك، فما نقدر نتأكد إنه طافي. تأكد إن السويتش مفتوح وجرب مرة ثانية.")
)

// allowClear leaves or restores read-only mode.
func (s *Session) allowClear(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unlocked = on
}

// clear asks one J1939 controller to erase its codes. It is refused in
// read-only mode, and unless a fresh reading proves that the engine is
// stopped.
func (s *Session) clear(addr byte) error {
	s.mu.Lock()
	if !s.unlocked {
		s.mu.Unlock()
		return errReadOnly
	}
	n := s.nodes[nodeKey{"J1939", addr}]
	known, running := false, false
	for _, o := range s.nodes {
		if v, ok := o.values["190"]; ok && time.Since(v.at) < staleAfter {
			known = true
			running = running || v.v > 0
		}
	}
	if n == nil || running || !known {
		s.mu.Unlock()
		switch {
		case n == nil:
			return fmt.Errorf("ما لقينا كمبيوتر رقم %d", addr)
		case running:
			return errEngineRunning
		}
		return errEngineUnknown
	}
	n.clear = "waiting"
	s.mu.Unlock()
	for _, pgn := range []uint32{proto.PGNDM11, proto.PGNDM3, proto.PGNDM2} {
		if err := s.request(addr, pgn); err != nil {
			return err
		}
		time.Sleep(sendGap)
	}
	return nil
}

// JSON shapes for the page.

type faultView struct {
	proto.Fault
	Code  string `json:"code"`
	Known bool   `json:"known"`
	// Cat is the code in Caterpillar's numbering, when it is known.
	Cat     string     `json:"cat"`
	CatSure bool       `json:"catSure"`
	Part    proto.Name `json:"part"`
	Reason  proto.FMI  `json:"reason"`
}

type valueView struct {
	ID     string     `json:"id"`
	Name   proto.Name `json:"name"`
	Group  string     `json:"group"`
	Value  float64    `json:"value"`
	Digits int        `json:"digits"`
	Unit   string     `json:"unit"`
	Stale  bool       `json:"stale"`
}

type nodeView struct {
	Link     string            `json:"link"`
	Addr     byte              `json:"addr"`
	Name     proto.Name        `json:"name"`
	Ident    map[string]string `json:"ident"`
	Lamps    proto.Lamps       `json:"lamps"`
	Active   []faultView       `json:"active"` // null: nothing heard yet
	Logged   []faultView       `json:"logged"`
	NoLogged bool              `json:"noLogged"`
	Stale    bool              `json:"stale"` // active codes no longer refreshed
	Clear    string            `json:"clear"`
	Values   []valueView       `json:"values"`
}

type stateView struct {
	Connected bool       `json:"connected"`
	Sim       bool       `json:"sim"`
	Adapter   string     `json:"adapter"`
	Links     []string   `json:"links"`
	Problems  []string   `json:"problems"`
	Lost      string     `json:"lost"`
	Unlocked  bool       `json:"unlocked"`
	Seconds   int        `json:"seconds"`
	Messages  int        `json:"messages"`
	Nodes     []nodeView `json:"nodes"`
}

// maybeCat is true for Caterpillar controllers and for unnamed ones.
func maybeCat(make string) bool {
	m := strings.ToUpper(make)
	return m == "" || strings.HasPrefix(m, "CAT") || m == "CTRPL"
}

func viewFaults(set *faultSet, addr byte, cat bool) []faultView {
	if set == nil {
		return nil
	}
	out := []faultView{}
	for _, f := range set.faults {
		v := faultView{Fault: f, Code: fmt.Sprintf("%d-%d", f.SPN, f.FMI), Reason: proto.DescribeFMI(f.FMI)}
		v.Part, v.Known = proto.FaultName(f, addr)
		if c, ok := proto.CatFor(f.SPN); ok && cat && f.Kind == "spn" {
			v.Cat, v.CatSure = fmt.Sprintf("%d-%d", c.CID, f.FMI), c.Sure
		}
		out = append(out, v)
	}
	return out
}

func (s *Session) view(now time.Time) stateView {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := stateView{Connected: s.lost == "", Sim: s.sim, Adapter: s.name, Links: s.conn.Links(), Problems: s.conn.Problems(),
		Lost: s.lost, Unlocked: s.unlocked, Seconds: int(now.Sub(s.started).Seconds()), Messages: s.messages, Nodes: []nodeView{}}
	for k, n := range s.nodes {
		cat := maybeCat(n.ident["الشركة"])
		v := nodeView{Link: k.link, Addr: k.addr, Name: proto.ControllerName(k.link, k.addr), Ident: n.identCopy(),
			Active: viewFaults(n.active, k.addr, cat), Logged: viewFaults(n.logged, k.addr, cat), NoLogged: n.noLogged, Clear: n.clear, Values: []valueView{}}
		if n.active != nil {
			v.Lamps = n.active.lamps
			v.Stale = now.Sub(n.active.at) > 3*requestPeriod
		}
		for _, p := range proto.Params {
			if x, ok := n.values[p.ID]; ok {
				limit := staleAfter
				if p.PGN == proto.PGNHours || p.PGN == proto.PGNFuelTotal {
					limit = 3 * requestPeriod
				}
				v.Values = append(v.Values, valueView{p.ID, proto.Name{Ar: p.Ar, En: p.En}, p.Group, x.v, p.Digits, p.Unit, now.Sub(x.at) > limit})
			}
		}
		st.Nodes = append(st.Nodes, v)
	}
	sort.Slice(st.Nodes, func(a, b int) bool {
		x, y := st.Nodes[a], st.Nodes[b]
		if x.Link != y.Link {
			return x.Link > y.Link // J1939 first
		}
		return x.Addr < y.Addr
	})
	return st
}

func (n *node) identCopy() map[string]string {
	out := make(map[string]string, len(n.ident))
	for k, v := range n.ident {
		out[k] = v
	}
	return out
}
