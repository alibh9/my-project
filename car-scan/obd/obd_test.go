package obd

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeCar is an ELM327 adapter on an old K-Line car (ISO 9141-2).
type fakeCar struct {
	mu     sync.Mutex
	pids   map[string]string // request -> reply lines, without header and checksum
	proto  string
	asked  []string
	dead   bool // the car does not answer
	rpmUp  int  // after this many rpm requests the driver raises the revs
	rpms   int
	glitch int // this many requests fail before the car answers again
}

func kline(ecu, data string) string {
	b := hexBytes("486B" + ecu + strings.ReplaceAll(data, " ", ""))
	var sum byte
	for _, x := range b {
		sum += x
	}
	return fmt.Sprintf("%X%02X", b, sum)
}

func (f *fakeCar) start(t *testing.T) *Elm {
	t.Helper()
	us, them := net.Pipe()
	go func() {
		r := bufio.NewReader(them)
		for {
			cmd, err := r.ReadString('\r')
			if err != nil {
				return
			}
			fmt.Fprintf(them, "%s\r\n>", f.answer(strings.TrimSpace(cmd)))
		}
	}()
	e := NewElm(us, func(s string) { t.Log(s) })
	t.Cleanup(func() { e.Close(); them.Close() })
	return e
}

func (f *fakeCar) answer(cmd string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, cmd)
	switch {
	case cmd == "ATZ":
		return "\r\r\x00ELM327 v1.5"
	case cmd == "ATDPN":
		return f.proto
	case cmd == "ATRV":
		return "14.1V"
	case cmd == "ATAT1":
		return "?" // cheap copies do not know this one
	case strings.HasPrefix(cmd, "AT"):
		return "OK"
	case f.dead:
		return "SEARCHING...\rUNABLE TO CONNECT"
	}
	if f.glitch > 0 && cmd != "0100" {
		f.glitch--
		return "<DATA ERROR"
	}
	if cmd == "010C" {
		f.rpms++
		if f.rpmUp > 0 && f.rpms > f.rpmUp {
			return kline("10", "41 0C 27 10") // 2500
		}
	}
	d, ok := f.pids[cmd]
	if !ok {
		return "NO DATA"
	}
	var out []string
	for _, l := range strings.Split(d, "|") {
		out = append(out, kline("10", l))
	}
	if cmd == "0100" {
		return "BUS INIT: ...OK\r" + strings.Join(out, "\r")
	}
	return strings.Join(out, "\r")
}

func thirsty() *fakeCar {
	return &fakeCar{proto: "A3", pids: map[string]string{
		"0100": "41 00 1F 9F 98 11",
		"0120": "41 20 00 00 00 00",
		"0101": "41 01 82 07 65 04",
		"0105": "41 05 80",    // 88 C
		"0106": "41 06 78",    // -6.25 %
		"0107": "41 07 70",    // -12.5 %
		"0108": "41 08 80",    // 0
		"0109": "41 09 82",    // +1.6 %
		"010C": "41 0C 0A F0", // 700 rpm
		"010D": "41 0D 00",
		"0110": "41 10 01 90", // 4.00 g/s
		"0114": "41 14 5A FF",
		"03":   "43 01 72 04 20 00 00",
		"07":   "47 01 33 00 00 00 00",
		"0902": "49 02 01 00 00 00 4A|49 02 02 4E 38 41 5A|49 02 03 30 38 57 30|49 02 04 35 57 31 32|49 02 05 33 34 35 36",
	}}
}

func find(r *Report, title string) *Finding {
	for i := range r.Findings {
		if strings.Contains(r.Findings[i].Title, title) {
			return &r.Findings[i]
		}
	}
	return nil
}

func scan(t *testing.T, f *fakeCar, o Options) *Report {
	t.Helper()
	e := f.start(t)
	if err := e.Identify(time.Second); err != nil {
		t.Fatal(err)
	}
	if err := e.ConnectCar(); err != nil {
		t.Fatal(err)
	}
	o.Litres = 3.5
	r, err := Scan(e, "test", o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestOldCarRunningRich(t *testing.T) {
	f := thirsty()
	f.rpmUp = 1 // the idle phase below asks once
	r := scan(t, f, Options{Rev: 50 * time.Millisecond, RevWait: time.Second})
	if got := fmt.Sprint(r.Stored, r.Pending); got != "[P0172 P0420] [P0133]" {
		t.Errorf("codes: %s", got)
	}
	if !r.MIL || r.VIN != "JN8AZ08W05W123456" || r.Protocol != "ISO 9141-2 (K-Line)" {
		t.Errorf("mil %v vin %q protocol %q", r.MIL, r.VIN, r.Protocol)
	}
	if v := r.Idle["ltft1"].Avg; v != -12.5 {
		t.Errorf("ltft1 = %v", v)
	}
	if r.Rev["rpm"] == nil || r.Rev["rpm"].Avg != 2500 {
		t.Errorf("raised revs not recorded: %+v", r.Rev)
	}
	for title, level := range map[string]string{"P0172": "bad", "P0133": "check", "البترول بنك 1": "check", "البترول بنك 2": "ok", "حرارة المكينة": "ok", "MAF": "ok", "الشحن": "ok", "الأكسجين الأمامي بنك 1": "check"} {
		if g := find(r, title); g == nil || g.Level != level {
			t.Errorf("%s: got %+v, want level %s", title, g, level)
		}
	}
	for _, c := range f.asked {
		if !allowed(c) {
			t.Errorf("sent %q", c)
		}
	}
}

func TestDriverDoesNotRev(t *testing.T) {
	r := scan(t, thirsty(), Options{Idle: time.Millisecond, Rev: time.Second, RevWait: 10 * time.Millisecond})
	if r.Rev != nil {
		t.Errorf("rev phase should be skipped: %+v", r.Rev)
	}
}

func TestEngineOff(t *testing.T) {
	f := thirsty()
	f.pids["010C"] = "41 0C 00 00"
	r := scan(t, f, Options{Rev: time.Second, RevWait: time.Second})
	if find(r, "طافية") == nil || find(r, "خلطة") != nil {
		t.Errorf("findings: %+v", r.Findings)
	}
}

func TestSilentCodesAreNotAllClear(t *testing.T) {
	f := thirsty()
	delete(f.pids, "03")
	r := scan(t, f, Options{})
	if g := find(r, "الأعطال"); g == nil || g.Level == "ok" {
		t.Errorf("no answer must not read as no faults: %+v", g)
	}
}

func TestOneBadReplyIsRetried(t *testing.T) {
	f := thirsty()
	f.glitch = 1
	r := scan(t, f, Options{})
	if len(r.Stored) != 2 || r.Idle["rpm"] == nil {
		t.Errorf("report: %+v", r)
	}
}

func TestCarDoesNotAnswer(t *testing.T) {
	e := (&fakeCar{dead: true}).start(t)
	if err := e.ConnectCar(); !errors.Is(err, ErrNoCar) {
		t.Errorf("got %v", err)
	}
}

func TestOnlyReads(t *testing.T) {
	f := thirsty()
	e := f.start(t)
	for _, c := range []string{"04", "0400", "08", "0801", "10C0", "14FF00", "2701", "2E1234", "31FF", "3B01", "ATSH7E0", "ATPP0CSV23", "01 04", "03\r04", ""} {
		if _, err := e.send(c, time.Second); !errors.Is(err, ErrReadOnly) {
			t.Errorf("%q was not blocked: %v", c, err)
		}
	}
	if len(f.asked) != 0 {
		t.Errorf("reached the adapter: %q", f.asked)
	}
}

func TestCANFrames(t *testing.T) {
	// A VIN over three frames, mixed with a frame from the gearbox.
	vin := []string{"7E81014490201314434", "7E9037F0912", "7E82150303052353542", "7E82231323334353637"}
	if got := decodeVIN(parseReplies(vin, 6, "0902"), true); got != "1D4P00R55B1234567" {
		t.Errorf("vin %q", got)
	}
	if rs := parseReplies([]string{vin[0], vin[3]}, 6, "0902"); len(rs) != 0 {
		t.Errorf("a lost frame must drop the message: %+v", rs)
	}
	if got := fmt.Sprint(decodeDTCs(parseReplies([]string{"7E80643020172042000"}, 6, "03"), true)); got != "[P0172 P0420]" {
		t.Errorf("codes %s", got)
	}
	if got := decodeDTCs(parseReplies([]string{"18DAF110024300"}, 7, "03"), true); len(got) != 0 {
		t.Errorf("no codes: %v", got)
	}
	if rs := parseReplies([]string{"486B10410C0AF000"}, 3, "010C"); len(rs) != 0 {
		t.Errorf("bad checksum accepted: %+v", rs)
	}
	for in, want := range map[string]string{"0133": "P0133", "4123": "C0123", "9234": "B1234", "D100": "U1100"} {
		if got := decodeDTCs([]Reply{{"10", hexBytes("43" + in)}}, false); len(got) != 1 || got[0] != want {
			t.Errorf("%s -> %v, want %s", in, got, want)
		}
	}
}
