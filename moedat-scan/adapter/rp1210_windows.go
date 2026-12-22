package adapter

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/alibh9/my-project/moedat-scan/proto"
)

const (
	toolAddress = 0xF9 // off-board diagnostic tool 1

	cmdAllFiltersPass = 3
	cmdProtectAddress = 19

	noClient = -1
)

var errClosed = errors.New("الاتصال مقفول")

type outgoing struct {
	link string
	msg  []byte
}

// rpConn owns the driver. Every DLL call happens on the run goroutine,
// which is locked to one OS thread because several drivers require it.
type rpConn struct {
	connect, disconnect, send, read, command, errMsg *syscall.LazyProc

	j1939, j1708 int
	links        []string
	problems     []string

	events chan Event
	out    chan outgoing
	quit   chan struct{}
	done   chan struct{}
	once   sync.Once
}

// Open loads the driver of d and connects to J1939 and J1708.
func Open(d Device) (Conn, error) {
	dll := syscall.NewLazyDLL(d.Driver + ".dll")
	if err := dll.Load(); err != nil {
		return nil, fmt.Errorf("تعريف الوصلة %s ما انفتح: %w", d.Driver, err)
	}
	c := &rpConn{
		connect: dll.NewProc("RP1210_ClientConnect"), disconnect: dll.NewProc("RP1210_ClientDisconnect"),
		send: dll.NewProc("RP1210_SendMessage"), read: dll.NewProc("RP1210_ReadMessage"),
		command: dll.NewProc("RP1210_SendCommand"), errMsg: dll.NewProc("RP1210_GetErrorMsg"),
		j1939: noClient, j1708: noClient,
		events: make(chan Event, 256), out: make(chan outgoing, 64),
		quit: make(chan struct{}), done: make(chan struct{}),
	}
	for _, p := range []*syscall.LazyProc{c.connect, c.disconnect, c.send, c.read, c.command, c.errMsg} {
		if err := p.Find(); err != nil {
			return nil, fmt.Errorf("تعريف الوصلة %s ناقص: %w", d.Driver, err)
		}
	}
	ready := make(chan error, 1)
	go c.run(d, ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return c, nil
}

func (c *rpConn) run(d Device, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(c.done)
	defer close(c.events)

	var err error
	// Baud=Auto is RP1210C; older drivers accept only the plain name.
	if c.j1939, err = c.open(d.ID, "J1939:Baud=Auto", "J1939"); err != nil {
		c.problems = append(c.problems, "J1939: "+err.Error())
	} else {
		if err := c.claimAddress(); err != nil {
			c.problems = append(c.problems, "J1939: "+err.Error())
		}
		c.links = append(c.links, "J1939")
	}
	if c.j1708, err = c.open(d.ID, "J1708"); err != nil {
		c.problems = append(c.problems, "J1708: "+err.Error())
	} else {
		c.links = append(c.links, "J1708")
	}
	defer func() {
		for _, id := range []int{c.j1939, c.j1708} {
			if id != noClient {
				c.disconnect.Call(uintptr(id))
			}
		}
	}()
	if len(c.links) == 0 {
		ready <- errors.New(strings.Join(c.problems, " | "))
		return
	}
	ready <- nil

	buf := make([]byte, 4096)
	for {
		select {
		case <-c.quit:
			return
		case o := <-c.out:
			id := c.j1939
			if o.link == "J1708" {
				id = c.j1708
			}
			// not notified, not blocking: a silent bus must not hang the loop
			c.send.Call(uintptr(id), uintptr(unsafe.Pointer(&o.msg[0])), uintptr(len(o.msg)), 0, 0)
			runtime.KeepAlive(o.msg)
		default:
		}
		busy := false
		for _, l := range []struct {
			link string
			id   int
		}{{"J1939", c.j1939}, {"J1708", c.j1708}} {
			if l.id == noClient {
				continue
			}
			r, _, _ := c.read.Call(uintptr(l.id), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
			n := int(int16(uint16(r)))
			if n < 0 {
				// drivers return the error code negated
				if !c.deliver(Event{Err: errors.New(c.errorText(-n))}) {
					return
				}
				return
			}
			if n == 0 {
				continue
			}
			busy = true
			if ev, ok := parse(l.link, buf[:n]); ok && !c.deliver(ev) {
				return
			}
		}
		if !busy {
			time.Sleep(5 * time.Millisecond)
		}
	}
}

func (c *rpConn) deliver(ev Event) bool {
	select {
	case c.events <- ev:
		return true
	case <-c.quit:
		return false
	}
}

func parse(link string, b []byte) (Event, bool) {
	if link == "J1708" { // timestamp 4, MID, data
		if len(b) < 6 {
			return Event{}, false
		}
		return Event{Link: link, MID: b[4], Body: append([]byte(nil), b[5:]...)}, true
	}
	// timestamp 4, PGN 3, priority, source, destination, data
	if len(b) < 10 {
		return Event{}, false
	}
	return Event{Link: link, J1939: proto.Message{
		PGN: uint32(b[4]) | uint32(b[5])<<8 | uint32(b[6])<<16,
		Src: b[8], Dst: b[9], Data: append([]byte(nil), b[10:]...),
	}}, true
}

func (c *rpConn) open(device int, names ...string) (int, error) {
	var last error
	for _, n := range names {
		s := append([]byte(n), 0)
		r, _, _ := c.connect.Call(0, uintptr(device), uintptr(unsafe.Pointer(&s[0])), 0, 0, 0)
		runtime.KeepAlive(s)
		id := int(uint16(r))
		if id >= 128 {
			last = errors.New(c.errorText(id))
			continue
		}
		// without this command the driver delivers nothing
		if st, _, _ := c.command.Call(cmdAllFiltersPass, uintptr(id), 0, 0); uint16(st) != 0 {
			last = errors.New(c.errorText(int(uint16(st))))
			c.disconnect.Call(uintptr(id))
			continue
		}
		return id, nil
	}
	return noClient, last
}

// claimAddress reserves the tool's address, needed before sending.
func (c *rpConn) claimAddress() error {
	// NAME: identity 1, function 129 (off-board diagnostic tool)
	cmd := []byte{toolAddress, 1, 0, 0, 0, 0, 129, 0, 0, 0}
	st, _, _ := c.command.Call(cmdProtectAddress, uintptr(c.j1939), uintptr(unsafe.Pointer(&cmd[0])), uintptr(len(cmd)))
	runtime.KeepAlive(cmd)
	if code := int(uint16(st)); code != 0 {
		return errors.New(c.errorText(code))
	}
	return nil
}

func (c *rpConn) errorText(code int) string {
	b := make([]byte, 256)
	c.errMsg.Call(uintptr(code), uintptr(unsafe.Pointer(&b[0])))
	s, _, _ := strings.Cut(string(b), "\x00")
	s = proto.CleanText(s)
	return strings.TrimSpace(fmt.Sprintf("خطأ %d %s", code, s))
}

func (c *rpConn) Events() <-chan Event { return c.events }
func (c *rpConn) Links() []string      { return c.links }
func (c *rpConn) Problems() []string   { return c.problems }

func (c *rpConn) SendJ1939(pgn uint32, dst byte, data []byte) error {
	if c.j1939 == noClient {
		return errors.New("شبكة J1939 مو مفتوحة")
	}
	return c.queue(outgoing{"J1939", append([]byte{byte(pgn), byte(pgn >> 8), byte(pgn >> 16), 6, toolAddress, dst}, data...)})
}

func (c *rpConn) SendJ1708(body []byte) error {
	if c.j1708 == noClient {
		return errors.New("شبكة J1708 مو مفتوحة")
	}
	return c.queue(outgoing{"J1708", append([]byte{8, proto.ToolMID}, body...)})
}

func (c *rpConn) queue(o outgoing) error {
	select {
	case <-c.done:
		return errClosed
	case c.out <- o:
		return nil
	case <-time.After(time.Second):
		return errors.New("الوصلة ما ترد")
	}
}

func (c *rpConn) Close() {
	c.once.Do(func() { close(c.quit) })
	<-c.done
}
