package adapter

import (
	"encoding/binary"
	"math"
	"math/rand"
	"sync"
	"time"

	"github.com/alibh9/my-project/moedat-scan/proto"
)

// sim is a made-up machine for practice without hardware.
type sim struct {
	events  chan Event
	quit    chan struct{}
	done    chan struct{}
	once    sync.Once
	mu      sync.Mutex
	replies []proto.Message
	active  []byte
	logged  []byte
	running bool
}

// OpenSim starts the simulated machine. With running=false the engine is
// stopped, which is the state that allows clearing codes.
func OpenSim(running bool) Conn {
	s := &sim{events: make(chan Event, 64), quit: make(chan struct{}), done: make(chan struct{}), running: running,
		active: []byte{0x04, 0xFF, 94, 0, 18, 3, 0x8B, 2, 5, 1},
		logged: []byte{0x00, 0xFF, 100, 0, 1, 1, 168, 0, 17, 5},
	}
	go s.run()
	return s
}

func (s *sim) run() {
	defer close(s.done)
	defer close(s.events)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for t := 0.0; ; t += 0.2 {
		select {
		case <-s.quit:
			return
		case <-tick.C:
		}
		s.mu.Lock()
		msgs := append(s.replies, s.live(t)...)
		s.replies = nil
		s.mu.Unlock()
		for _, m := range msgs {
			select {
			case s.events <- Event{Link: "J1939", J1939: m}:
			case <-s.quit:
				return
			}
		}
	}
}

func blank() []byte { return []byte{255, 255, 255, 255, 255, 255, 255, 255} }

func (s *sim) live(t float64) []proto.Message {
	rpm, oil, fuel := 0.0, 0.0, 0.0
	if s.running {
		rpm = 1500 + 300*math.Sin(t/6) + rand.Float64()*8
		oil, fuel = 300+rpm/20, 8+rpm/150
	}
	msg := func(pgn uint32, set func(b []byte)) proto.Message {
		b := blank()
		set(b)
		return proto.Message{PGN: pgn, Dst: proto.Global, Data: b}
	}
	le := binary.LittleEndian
	return []proto.Message{
		msg(61444, func(b []byte) { b[2] = byte(125 + rpm/40); le.PutUint16(b[3:], uint16(rpm*8)) }),
		msg(61443, func(b []byte) { b[1] = byte(rpm / 10); b[2] = byte(rpm / 30) }),
		msg(65262, func(b []byte) { b[0] = 88 + 40; b[1] = 45 + 40; le.PutUint16(b[2:], uint16((95+273)*32)) }),
		msg(65263, func(b []byte) { b[0] = byte(rpm / 8); b[3] = byte(oil / 4) }),
		msg(65266, func(b []byte) { le.PutUint16(b, uint16(fuel*20)) }),
		msg(65270, func(b []byte) { b[1] = byte(rpm / 25); b[2] = 52 + 40 }),
		msg(65271, func(b []byte) { le.PutUint16(b[4:], uint16(27.6*20)) }),
		msg(65276, func(b []byte) { b[1] = 155 }),
		{PGN: proto.PGNDM1, Dst: proto.Global, Data: append([]byte(nil), s.active...)},
	}
}

func (s *sim) SendJ1939(pgn uint32, dst byte, data []byte) error {
	if pgn != proto.PGNRequest || len(data) < 3 || dst != 0 && dst != proto.Global {
		return nil
	}
	want := uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16
	s.mu.Lock()
	defer s.mu.Unlock()
	reply := func(pgn uint32, b []byte) {
		s.replies = append(s.replies, proto.Message{PGN: pgn, Dst: proto.Global, Data: b})
	}
	ack := func() {
		reply(proto.PGNAck, []byte{0, 255, 255, 255, 0xF9, data[0], data[1], data[2]})
	}
	switch want {
	case proto.PGNDM2:
		reply(want, append([]byte(nil), s.logged...))
	case proto.PGNDM3:
		s.logged = []byte{0, 255, 0, 0, 0, 0}
		ack()
	case proto.PGNDM11:
		s.active = []byte{0, 255, 0, 0, 0, 0}
		ack()
	case proto.PGNHours:
		b := blank()
		binary.LittleEndian.PutUint32(b, 5230*20)
		reply(want, b)
	case proto.PGNComponent:
		reply(want, []byte("CTRPL*SIMULATOR*TEST00001**"))
	case proto.PGNSoftware:
		reply(want, []byte("\x01DEMO-SW-1*"))
	}
	return nil
}

func (s *sim) SendJ1708([]byte) error { return nil }
func (s *sim) Events() <-chan Event   { return s.events }
func (s *sim) Links() []string        { return []string{"J1939"} }
func (s *sim) Problems() []string     { return nil }
func (s *sim) Close() {
	s.once.Do(func() { close(s.quit) })
	<-s.done
}
