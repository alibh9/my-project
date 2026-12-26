// Package obd talks to an ELM327-style adapter and reads a car's standard
// OBD2 data. It is read-only: Query refuses every service that could change
// something in the car, including service 04 (clear fault codes).
package obd

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

var (
	ErrTimeout  = errors.New("adapter did not answer in time")
	ErrNoData   = errors.New("no data")
	ErrNoCar    = errors.New("adapter could not reach the car")
	ErrReadOnly = errors.New("blocked: this program only reads")
	ErrClosed   = errors.New("adapter connection lost")
)

// readServices are the OBD2 services that only read.
var readServices = map[string]bool{"01": true, "02": true, "03": true, "07": true, "09": true, "0A": true}

// setupCommands are the adapter's own commands we use. None of them reaches the car.
var setupCommands = map[string]bool{
	"ATZ": true, "ATI": true, "ATE0": true, "ATL0": true, "ATS0": true, "ATH1": true,
	"ATAT1": true, "ATSP0": true, "ATDPN": true, "ATRV": true, "ATPC": true,
}

type Elm struct {
	rw       io.ReadWriteCloser
	in       chan byte
	log      func(string)
	Version  string
	Protocol byte // ELM protocol number: 1-2 J1850, 3 ISO 9141-2, 4-5 KWP2000, 6-9 CAN
}

func NewElm(rw io.ReadWriteCloser, log func(string)) *Elm {
	if log == nil {
		log = func(string) {}
	}
	e := &Elm{rw: rw, in: make(chan byte, 8192), log: log}
	go func() {
		defer close(e.in)
		buf := make([]byte, 256)
		for {
			n, err := rw.Read(buf)
			for _, b := range buf[:n] {
				e.in <- b
			}
			if err != nil {
				return
			}
		}
	}()
	return e
}

func (e *Elm) Close() error { return e.rw.Close() }

func allowed(cmd string) bool {
	if strings.HasPrefix(cmd, "AT") {
		return setupCommands[cmd]
	}
	return len(cmd) >= 2 && len(cmd) <= 6 && len(cmd)%2 == 0 && isHex(cmd) && readServices[cmd[:2]]
}

// send writes one command and returns the reply lines up to the '>' prompt.
func (e *Elm) send(cmd string, timeout time.Duration) ([]string, error) {
	if !allowed(cmd) {
		return nil, fmt.Errorf("%w: %q", ErrReadOnly, cmd)
	}
	for drained := false; !drained; {
		select {
		case _, ok := <-e.in:
			if !ok {
				return nil, ErrClosed
			}
		default:
			drained = true
		}
	}
	if _, err := e.rw.Write([]byte(cmd + "\r")); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrClosed, err)
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	var sb strings.Builder
	for {
		select {
		case b, ok := <-e.in:
			if !ok {
				return nil, ErrClosed
			}
			if b == '>' {
				var lines []string
				for _, l := range strings.FieldsFunc(sb.String(), func(r rune) bool { return r == '\r' || r == '\n' }) {
					l = strings.TrimSpace(l)
					if l != "" && l != cmd {
						lines = append(lines, l)
					}
				}
				e.log(fmt.Sprintf("%s -> %s", cmd, strings.Join(lines, " | ")))
				return lines, nil
			}
			if b != 0 { // the ELM327 data sheet says to ignore stray NULs
				sb.WriteByte(b)
			}
		case <-deadline.C:
			e.log(fmt.Sprintf("%s -> timeout, had %q", cmd, sb.String()))
			return nil, ErrTimeout
		}
	}
}

// Identify checks that an ELM327-style adapter is on the other end.
func (e *Elm) Identify(timeout time.Duration) error {
	lines, err := e.send("ATZ", timeout)
	if err != nil {
		return err
	}
	for _, l := range lines {
		u := strings.ToUpper(l)
		if strings.Contains(u, "ELM") || strings.Contains(u, "OBD") || strings.Contains(u, "STN") {
			e.Version = l
			return nil
		}
	}
	return fmt.Errorf("not an ELM327 adapter: %q", lines)
}

// ConnectCar sets the adapter up and lets it find the car's protocol. Old cars
// need a slow K-Line wake-up, so the first request may take many seconds.
func (e *Elm) ConnectCar() error {
	for _, c := range []string{"ATE0", "ATL0", "ATS0", "ATH1", "ATAT1", "ATSP0"} {
		if _, err := e.send(c, 3*time.Second); err != nil {
			return err
		}
	}
	var last error
	for try := 0; try < 2; try++ {
		lines, err := e.send("0100", 40*time.Second)
		if err != nil {
			return err
		}
		if hasReply(lines) {
			p, err := e.send("ATDPN", 3*time.Second)
			if err != nil {
				return err
			}
			if len(p) == 0 {
				return errors.New("adapter did not say which protocol it uses")
			}
			s := strings.TrimPrefix(strings.ToUpper(p[len(p)-1]), "A")
			if len(s) != 1 || s < "1" || s > "9" {
				return fmt.Errorf("unsupported protocol %q", p)
			}
			e.Protocol = s[0] - '0'
			return nil
		}
		last = fmt.Errorf("%w: %s", ErrNoCar, strings.Join(lines, " "))
		e.send("ATPC", 5*time.Second)
	}
	return last
}

func hasReply(lines []string) bool {
	for _, l := range lines {
		if h := strings.ReplaceAll(l, " ", ""); isHex(h) && strings.Contains(h, "4100") {
			return true
		}
	}
	return false
}

// Query sends one OBD2 request and returns the reply of each control unit,
// keyed by its address, starting with the service byte (e.g. 41 0C ...).
func (e *Elm) Query(cmd string) ([]Reply, error) {
	if strings.HasPrefix(cmd, "AT") {
		return nil, fmt.Errorf("%w: %q", ErrReadOnly, cmd)
	}
	replies, err := e.query(cmd)
	for try := 0; try < 2 && errors.Is(err, ErrNoCar); try++ { // cheap adapters drop a reply now and then
		replies, err = e.query(cmd)
	}
	return replies, err
}

func (e *Elm) query(cmd string) ([]Reply, error) {
	lines, err := e.send(cmd, 12*time.Second)
	if err != nil {
		return nil, err
	}
	replies := parseReplies(lines, e.Protocol, cmd)
	if len(replies) > 0 {
		return replies, nil
	}
	all := strings.ToUpper(strings.Join(lines, " "))
	if strings.Contains(all, "UNABLE") || strings.Contains(all, "ERROR") || strings.Contains(all, "STOPPED") {
		return nil, fmt.Errorf("%w: %s", ErrNoCar, all)
	}
	return nil, ErrNoData
}

// Voltage reads the battery voltage at the car's socket.
func (e *Elm) Voltage() (float64, bool) {
	lines, err := e.send("ATRV", 3*time.Second)
	if err != nil || len(lines) == 0 {
		return 0, false
	}
	var v float64
	if _, err := fmt.Sscanf(lines[len(lines)-1], "%f", &v); err != nil || v < 5 || v > 32 {
		return 0, false
	}
	return v, true
}
