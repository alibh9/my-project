package proto

// J1587 PIDs used by the program.
const (
	PIDRequest = 0
	PIDFaults  = 194
	// ToolMID is the off-board diagnostics tool address.
	ToolMID = 172
)

// J1587Field is one PID with its data.
type J1587Field struct {
	PID  int
	Data []byte
}

// SplitJ1587 separates a message body (after the MID) into PIDs. The data
// length follows from the PID: 0-127 one byte, 128-191 two bytes, 192-253
// length prefixed. Page 2 messages (255) are skipped.
func SplitJ1587(b []byte) []J1587Field {
	var out []J1587Field
	for i := 0; i < len(b); {
		pid := int(b[i])
		i++
		n := 1
		switch {
		case pid >= 254:
			return out
		case pid >= 192:
			if i >= len(b) {
				return out
			}
			n = int(b[i])
			i++
		case pid >= 128:
			n = 2
		}
		if i+n > len(b) {
			return out
		}
		out = append(out, J1587Field{pid, b[i : i+n]})
		i += n
	}
	return out
}

// DecodeJ1587Faults reads PID 194 data into active and logged codes.
func DecodeJ1587Faults(b []byte) (active, logged []Fault) {
	for i := 0; i+2 <= len(b); {
		id, c := uint32(b[i]), b[i+1]
		i += 2
		f := Fault{SPN: id, FMI: c & 0x0F, Count: -1, Kind: "pid"}
		if c&0x10 != 0 {
			f.Kind = "sid"
		}
		if c&0x20 == 0 { // expansion page: numbers continue from 256
			f.SPN += 256
		}
		if c&0x80 != 0 && i < len(b) {
			f.Count = int(b[i])
			i++
		}
		if c&0x40 != 0 {
			logged = append(logged, f)
		} else {
			active = append(active, f)
		}
	}
	return active, logged
}

type j1587Param struct {
	pid   int
	id    string // matching entry in Params
	scale float64
	add   float64
}

const psi = 6.894757

var j1587Params = []j1587Param{
	{84, "84", 0.5 * 1.609344, 0},
	{91, "91", 0.4, 0},
	{92, "92", 0.5, 0},
	{94, "94", 0.5 * psi, 0},
	{96, "96", 0.5, 0},
	{100, "100", 0.5 * psi, 0},
	{102, "102", 0.125 * psi, 0},
	{105, "105", 5.0 / 9, -160.0 / 9},
	{110, "110", 5.0 / 9, -160.0 / 9},
	{168, "168", 0.05, 0},
	{190, "190", 0.25, 0},
}

// J1587Value converts a field into a live value of the Params table.
func J1587Value(f J1587Field) (id string, v float64, ok bool) {
	for _, p := range j1587Params {
		if p.pid != f.PID {
			continue
		}
		raw := 0
		for i := len(f.Data) - 1; i >= 0; i-- {
			raw = raw<<8 | int(f.Data[i])
		}
		return p.id, float64(raw)*p.scale + p.add, true
	}
	return "", 0, false
}
