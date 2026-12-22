// Package proto decodes the public diagnostic protocols found on heavy
// equipment: SAE J1939 (CAN) and SAE J1708/J1587 (older engines).
package proto

import (
	"encoding/binary"
	"strings"
)

// PGNs used by the program.
const (
	PGNAck       = 59392
	PGNRequest   = 59904
	PGNDM1       = 65226 // active codes
	PGNDM2       = 65227 // logged (previously active) codes
	PGNDM3       = 65228 // clear logged codes
	PGNDM11      = 65235 // clear active codes
	PGNSoftware  = 65242
	PGNHours     = 65253
	PGNFuelTotal = 65257
	PGNComponent = 65259
	PGNVIN       = 65260
	Global       = 0xFF
)

// Message is one J1939 message, already reassembled by the adapter driver.
type Message struct {
	PGN  uint32
	Src  byte
	Dst  byte
	Data []byte
}

// Fault is one diagnostic code.
type Fault struct {
	SPN   uint32 `json:"spn"`
	FMI   byte   `json:"fmi"`
	Count int    `json:"count"` // 127 or -1: not available
	// OldFormat marks a code sent with the obsolete SPN conversion method,
	// where the SPN number itself may be misread.
	OldFormat bool `json:"oldFormat"`
	// Kind is "spn" for J1939, "pid" or "sid" for J1587.
	Kind string `json:"kind"`
}

// Lamps are the warning lamps reported with the codes.
type Lamps struct {
	Protect bool `json:"protect"`
	Amber   bool `json:"amber"`
	RedStop bool `json:"redStop"`
	MIL     bool `json:"mil"`
}

// DecodeDM reads a DM1 or DM2 payload. ok is false for a short payload.
func DecodeDM(b []byte) (l Lamps, faults []Fault, ok bool) {
	if len(b) < 2 {
		return l, nil, false
	}
	l = Lamps{Protect: b[0]&3 == 1, Amber: b[0]>>2&3 == 1, RedStop: b[0]>>4&3 == 1, MIL: b[0]>>6&3 == 1}
	for i := 2; i+4 <= len(b); i += 4 {
		d := b[i : i+4]
		spn := uint32(d[0]) | uint32(d[1])<<8 | uint32(d[2]>>5)<<16
		fmi := d[2] & 0x1F
		if spn == 0 && fmi == 0 || spn == 0x7FFFF && fmi == 31 {
			continue // "no code" and padding
		}
		faults = append(faults, Fault{SPN: spn, FMI: fmi, Count: int(d[3] & 0x7F), OldFormat: d[3]&0x80 != 0, Kind: "spn"})
	}
	return l, faults, true
}

// Param describes one live value inside a PGN.
type Param struct {
	ID     string
	PGN    uint32
	Offset int // zero based
	Len    int
	Scale  float64
	Add    float64
	Unit   string
	Ar, En string
	Group  string
	Digits int
}

// Params lists the live values, in display order.
var Params = []Param{
	{"190", 61444, 3, 2, 0.125, 0, "rpm", "سرعة المحرك", "Engine speed", "المحرك", 0},
	{"92", 61443, 2, 1, 1, 0, "%", "حمل المحرك", "Engine load", "المحرك", 0},
	{"513", 61444, 2, 1, 1, -125, "%", "عزم المحرك الفعلي", "Actual engine torque", "المحرك", 0},
	{"91", 61443, 1, 1, 0.4, 0, "%", "وضع دواسة أو ذراع السرعة", "Throttle position", "المحرك", 0},
	{"247", PGNHours, 0, 4, 0.05, 0, "h", "ساعات التشغيل", "Total engine hours", "المحرك", 1},
	{"110", 65262, 0, 1, 1, -40, "°C", "حرارة ماء التبريد", "Coolant temperature", "الحرارة", 0},
	{"175", 65262, 2, 2, 0.03125, -273, "°C", "حرارة زيت المحرك", "Engine oil temperature", "الحرارة", 0},
	{"174", 65262, 1, 1, 1, -40, "°C", "حرارة الوقود", "Fuel temperature", "الحرارة", 0},
	{"105", 65270, 2, 1, 1, -40, "°C", "حرارة هواء السحب", "Intake manifold temperature", "الحرارة", 0},
	{"173", 65270, 5, 2, 0.03125, -273, "°C", "حرارة العادم", "Exhaust temperature", "الحرارة", 0},
	{"177", 65272, 4, 2, 0.03125, -273, "°C", "حرارة زيت ناقل الحركة", "Transmission oil temperature", "الحرارة", 0},
	{"1638", 65128, 0, 1, 1, -40, "°C", "حرارة زيت الهيدروليك", "Hydraulic oil temperature", "الحرارة", 0},
	{"171", 65269, 3, 2, 0.03125, -273, "°C", "حرارة الجو", "Ambient temperature", "الحرارة", 0},
	{"100", 65263, 3, 1, 4, 0, "kPa", "ضغط زيت المحرك", "Engine oil pressure", "الضغط", 0},
	{"94", 65263, 0, 1, 4, 0, "kPa", "ضغط تغذية الوقود", "Fuel delivery pressure", "الضغط", 0},
	{"102", 65270, 1, 1, 2, 0, "kPa", "ضغط التيربو", "Boost pressure", "الضغط", 0},
	{"107", 65270, 4, 1, 0.05, 0, "kPa", "انسداد فلتر الهواء", "Air filter restriction", "الضغط", 2},
	{"127", 65272, 3, 1, 16, 0, "kPa", "ضغط زيت ناقل الحركة", "Transmission oil pressure", "الضغط", 0},
	{"108", 65269, 0, 1, 0.5, 0, "kPa", "الضغط الجوي", "Barometric pressure", "الضغط", 1},
	{"183", 65266, 0, 2, 0.05, 0, "L/h", "استهلاك الوقود", "Fuel rate", "الوقود والسوائل", 1},
	{"250", PGNFuelTotal, 4, 4, 0.5, 0, "L", "مجموع الوقود المستهلك", "Total fuel used", "الوقود والسوائل", 0},
	{"96", 65276, 1, 1, 0.4, 0, "%", "مستوى الوقود", "Fuel level", "الوقود والسوائل", 0},
	{"98", 65263, 2, 1, 0.4, 0, "%", "مستوى زيت المحرك", "Engine oil level", "الوقود والسوائل", 0},
	{"111", 65263, 7, 1, 0.4, 0, "%", "مستوى ماء التبريد", "Coolant level", "الوقود والسوائل", 0},
	{"1761", 65110, 0, 1, 0.4, 0, "%", "مستوى اليوريا (DEF)", "DEF level", "الوقود والسوائل", 0},
	{"3719", 64891, 0, 1, 1, 0, "%", "امتلاء فلتر العادم (DPF)", "DPF soot load", "الوقود والسوائل", 0},
	{"168", 65271, 4, 2, 0.05, 0, "V", "جهد البطارية", "Battery voltage", "الكهرباء والحركة", 1},
	{"84", 65265, 1, 2, 1.0 / 256, 0, "km/h", "السرعة", "Travel speed", "الكهرباء والحركة", 1},
	{"523", 61445, 3, 1, 1, -125, "", "الغيار الحالي", "Current gear", "الكهرباء والحركة", 0},
}

// Decode returns the value, or ok=false when the ECM reports it as an
// error, not available, or the message is too short.
func (p Param) Decode(b []byte) (v float64, ok bool) {
	if p.Offset+p.Len > len(b) {
		return 0, false
	}
	d := b[p.Offset : p.Offset+p.Len]
	if d[p.Len-1] > 0xFA { // 0xFB.. are indicator, error and N/A codes
		return 0, false
	}
	var raw uint32
	switch p.Len {
	case 1:
		raw = uint32(d[0])
	case 2:
		raw = uint32(binary.LittleEndian.Uint16(d))
	case 4:
		raw = binary.LittleEndian.Uint32(d)
	}
	return float64(raw)*p.Scale + p.Add, true
}

// SplitText splits a '*'-delimited ASCII field list, dropping junk bytes.
func SplitText(b []byte) []string {
	parts := strings.Split(string(b), "*")
	if n := len(parts); n > 1 && CleanText(parts[n-1]) == "" {
		parts = parts[:n-1]
	}
	for i := range parts {
		parts[i] = CleanText(parts[i])
	}
	return parts
}

// CleanText keeps printable ASCII.
func CleanText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return -1
		}
		return r
	}, s))
}

// AckResult reads an acknowledgment. pgn is the PGN it answers.
func AckResult(b []byte) (control byte, pgn uint32, ok bool) {
	if len(b) < 8 {
		return 0, 0, false
	}
	return b[0], uint32(b[5]) | uint32(b[6])<<8 | uint32(b[7])<<16, true
}
