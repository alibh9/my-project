package proto

import (
	"math"
	"testing"
)

func TestDecodeDM(t *testing.T) {
	// amber lamp; SPN 110 FMI 3 x5; SPN 520192 (19 bits) FMI 31, count n/a; padding
	b := []byte{0x04, 0xFF, 110, 0, 3, 5, 0x00, 0xF0, 7<<5 | 31, 127, 0xFF, 0xFF, 0xFF, 0xFF}
	l, f, ok := DecodeDM(b)
	if !ok || !l.Amber || l.RedStop || l.MIL || l.Protect {
		t.Fatalf("lamps %+v ok=%v", l, ok)
	}
	want := []Fault{{SPN: 110, FMI: 3, Count: 5, Kind: "spn"}, {SPN: 520192, FMI: 31, Count: 127, Kind: "spn"}}
	if len(f) != 2 || f[0] != want[0] || f[1] != want[1] {
		t.Fatalf("faults %+v", f)
	}
	if _, f, ok := DecodeDM([]byte{0, 255, 0, 0, 0, 0, 255, 255}); !ok || len(f) != 0 {
		t.Fatalf("no-code message gave %+v", f)
	}
	if _, _, ok := DecodeDM([]byte{0}); ok {
		t.Fatal("short message accepted")
	}
}

func param(id string) Param {
	for _, p := range Params {
		if p.ID == id {
			return p
		}
	}
	panic(id)
}

func TestParams(t *testing.T) {
	for _, c := range []struct {
		id   string
		b    []byte
		want float64
	}{
		{"190", []byte{255, 255, 125, 0x80, 0x3E, 255, 255, 255}, 2000},
		{"110", []byte{130, 255, 255, 255, 255, 255, 255, 255}, 90},
		{"100", []byte{255, 255, 255, 100, 255, 255, 255, 255}, 400},
		{"247", []byte{0x20, 0x4E, 0, 0, 255, 255, 255, 255}, 1000},
	} {
		if v, ok := param(c.id).Decode(c.b); !ok || math.Abs(v-c.want) > 1e-6 {
			t.Errorf("SPN %s = %v %v, want %v", c.id, v, ok, c.want)
		}
	}
	for _, b := range [][]byte{{255}, {0xFE}, {}} { // n/a, error, missing
		if v, ok := param("110").Decode(b); ok {
			t.Errorf("% x decoded as %v", b, v)
		}
	}
}

func TestJ1587(t *testing.T) {
	// RPM 1500, then faults: PID 110 FMI 3 active x2, SID 1 FMI 5 logged
	f := SplitJ1587([]byte{190, 0x70, 0x17, 194, 5, 110, 0xA3, 2, 1, 0x75})
	if len(f) != 2 {
		t.Fatalf("fields %+v", f)
	}
	if id, v, ok := J1587Value(f[0]); id != "190" || v != 1500 || !ok {
		t.Errorf("rpm %v %v", id, v)
	}
	a, l := DecodeJ1587Faults(f[1].Data)
	if len(a) != 1 || a[0] != (Fault{SPN: 110, FMI: 3, Count: 2, Kind: "pid"}) {
		t.Errorf("active %+v", a)
	}
	if len(l) != 1 || l[0] != (Fault{SPN: 1, FMI: 5, Count: -1, Kind: "sid"}) {
		t.Errorf("logged %+v", l)
	}
	if got := SplitJ1587([]byte{194, 9, 1}); len(got) != 0 {
		t.Errorf("truncated message gave %+v", got)
	}
}
