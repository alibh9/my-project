package obd

import (
	"errors"
	"fmt"
	"time"
)

// Sensor is one live value the car can report.
type Sensor struct {
	PID    byte
	Key    string
	Name   string
	Unit   string
	size   int
	decode func(d []byte) float64
}

func pct(d []byte) float64  { return float64(d[0]) * 100 / 255 }
func trim(d []byte) float64 { return float64(d[0])*100/128 - 100 }
func word(d []byte) float64 { return float64(int(d[0])<<8 | int(d[1])) }
func temp(d []byte) float64 { return float64(d[0]) - 40 }
func o2v(d []byte) float64  { return float64(d[0]) / 200 }

// Sensors are the values that matter for fuel use, most telling first.
var Sensors = []Sensor{
	{0x0C, "rpm", "دوران المكينة", "لفة/د", 2, func(d []byte) float64 { return word(d) / 4 }},
	{0x05, "coolant", "حرارة ماي الرديتر", "°م", 1, temp},
	{0x06, "stft1", "تعديل البترول السريع (بنك 1)", "%", 1, trim},
	{0x07, "ltft1", "تعديل البترول الطويل (بنك 1)", "%", 1, trim},
	{0x08, "stft2", "تعديل البترول السريع (بنك 2)", "%", 1, trim},
	{0x09, "ltft2", "تعديل البترول الطويل (بنك 2)", "%", 1, trim},
	{0x10, "maf", "حساس الهوى MAF", "غرام/ث", 2, func(d []byte) float64 { return word(d) / 100 }},
	{0x14, "o2b1s1", "حساس الأكسجين بنك 1 (أمامي)", "فولت", 1, o2v},
	{0x15, "o2b1s2", "حساس الأكسجين بنك 1 (خلفي)", "فولت", 1, o2v},
	{0x18, "o2b2s1", "حساس الأكسجين بنك 2 (أمامي)", "فولت", 1, o2v},
	{0x19, "o2b2s2", "حساس الأكسجين بنك 2 (خلفي)", "فولت", 1, o2v},
	{0x04, "load", "الحمل على المكينة", "%", 1, pct},
	{0x0B, "map", "ضغط المنفولد", "kPa", 1, func(d []byte) float64 { return float64(d[0]) }},
	{0x0E, "timing", "توقيت الشرارة", "°", 1, func(d []byte) float64 { return float64(d[0])/2 - 64 }},
	{0x0F, "iat", "حرارة الهوى الداخل", "°م", 1, temp},
	{0x11, "throttle", "فتحة البوابة", "%", 1, pct},
	{0x0D, "speed", "السرعة", "كم/س", 1, func(d []byte) float64 { return float64(d[0]) }},
}

// Stat summarises one sensor over a phase of the check.
type Stat struct {
	Key  string  `json:"key"`
	Name string  `json:"name"`
	Unit string  `json:"unit"`
	Avg  float64 `json:"avg"`
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	N    int     `json:"n"`
}

type Report struct {
	Time      string           `json:"time"`
	Adapter   string           `json:"adapter"`
	Port      string           `json:"port"`
	Protocol  string           `json:"protocol"`
	VIN       string           `json:"vin,omitempty"`
	Voltage   float64          `json:"voltage,omitempty"`
	MIL       bool             `json:"mil"`
	MILKnown  bool             `json:"mil_known"`
	NotReady  []string         `json:"not_ready,omitempty"`
	Stored    []string         `json:"stored"`
	Pending   []string         `json:"pending"`
	StoredOK  bool             `json:"stored_ok"` // the car answered the question; an empty list means no codes
	PendingOK bool             `json:"pending_ok"`
	RunTime   float64          `json:"run_time_s,omitempty"`
	Extra     map[string]int   `json:"extra,omitempty"`
	Idle      map[string]*Stat `json:"idle"`
	Rev       map[string]*Stat `json:"rev,omitempty"`
	Findings  []Finding        `json:"findings"`
}

var protocolNames = map[byte]string{
	1: "J1850 PWM", 2: "J1850 VPW", 3: "ISO 9141-2 (K-Line)", 4: "KWP2000 (K-Line, slow)", 5: "KWP2000 (K-Line, fast)",
	6: "CAN 11/500", 7: "CAN 29/500", 8: "CAN 11/250", 9: "CAN 29/250",
}

// Progress tells the page what is going on.
type Progress struct {
	Step    string
	Percent int
	Live    map[string]float64
}

type Options struct {
	Idle    time.Duration // how long to watch the engine idling
	Rev     time.Duration // how long to watch it at raised revs
	RevWait time.Duration // how long to wait for the driver to raise them
	Litres  float64       // engine size, for the air flow check
	OnStep  func(Progress)
}

type scanner struct {
	e     *Elm
	o     Options
	main  string // address of the engine's control unit
	avail map[byte]bool
}

// Scan reads everything from a connected car. It returns an error only when the
// connection is lost; anything the car does not support is left empty.
func Scan(e *Elm, port string, o Options) (*Report, error) {
	if o.OnStep == nil {
		o.OnStep = func(Progress) {}
	}
	s := &scanner{e: e, o: o, avail: map[byte]bool{}}
	r := &Report{Time: time.Now().Format("2006-01-02 15:04"), Adapter: e.Version, Port: port,
		Protocol: protocolNames[e.Protocol], Extra: map[string]int{}}
	can := e.Protocol >= 6

	o.OnStep(Progress{Step: "أشوف شنو السيارة تقدر تعطينا", Percent: 10})
	for base := 0; base <= 0x40; base += 0x20 {
		d, err := s.pid(byte(base), 4)
		if fatal(err) {
			return nil, err
		}
		if err != nil {
			break
		}
		for i := 0; i < 32; i++ {
			if d[i/8]&(0x80>>(i%8)) != 0 {
				s.avail[byte(base+i+1)] = true
			}
		}
		if !s.avail[byte(base+0x20)] {
			break
		}
	}

	o.OnStep(Progress{Step: "أقرا الأعطال", Percent: 18})
	var err error
	if r.Stored, r.StoredOK, err = s.codes("03", can); err != nil {
		return nil, err
	}
	if r.Pending, r.PendingOK, err = s.codes("07", can); err != nil {
		return nil, err
	}
	if d, err := s.pid(0x01, 4); err == nil {
		r.MIL, r.MILKnown = d[0]&0x80 != 0, true
		r.NotReady = notReady(d)
	} else if fatal(err) {
		return nil, err
	}
	vin, err := e.Query("0902")
	if fatal(err) {
		return nil, err
	}
	r.VIN = decodeVIN(vin, can)
	if s.avail[0x1F] {
		if d, err := s.pid(0x1F, 2); err == nil {
			r.RunTime = word(d)
		}
	}
	for pid, key := range map[byte]string{0x21: "km_with_light", 0x31: "km_since_clear"} {
		if s.avail[pid] {
			if d, err := s.pid(pid, 2); err == nil {
				r.Extra[key] = int(word(d))
			}
		}
	}
	r.Voltage, _ = e.Voltage()

	if r.Idle, err = s.watch(o.Idle, "أقرا الحساسات والمكينة على السلنسيه، لا تدعس", 25, 60); err != nil {
		return nil, err
	}
	if rpm := r.Idle["rpm"]; rpm != nil && rpm.Avg > 300 && o.Rev > 0 {
		up, err := s.waitForRevs()
		if err != nil {
			return nil, err
		}
		if up {
			if r.Rev, err = s.watch(o.Rev, "ممتاز، خلك على 2500 لفة", 70, 95); err != nil {
				return nil, err
			}
		}
	}
	r.Findings = Judge(r, o.Litres)
	return r, nil
}

func fatal(err error) bool {
	return errors.Is(err, ErrClosed) || errors.Is(err, ErrTimeout) || errors.Is(err, ErrNoCar)
}

// pid reads one service-01 value from the engine's control unit.
func (s *scanner) pid(pid byte, size int) ([]byte, error) {
	rs, err := s.e.Query(fmt.Sprintf("01%02X", pid))
	if err != nil {
		return nil, err
	}
	if s.main == "" { // the engine unit is the usual address, else the first to answer
		s.main = rs[0].ECU
		for _, r := range rs {
			if r.ECU == "10" || r.ECU == "7E8" || r.ECU == "18DAF110" {
				s.main = r.ECU
			}
		}
	}
	for _, r := range rs {
		if r.ECU == s.main && len(r.Data) >= 2+size {
			return r.Data[2:], nil
		}
	}
	return nil, ErrNoData
}

func (s *scanner) codes(service string, can bool) ([]string, bool, error) {
	rs, err := s.e.Query(service)
	if fatal(err) {
		return nil, false, err
	}
	if err != nil {
		return []string{}, false, nil
	}
	return decodeDTCs(rs, can), true, nil
}

func notReady(d []byte) []string {
	var out []string
	add := func(supported, incomplete bool, name string) {
		if supported && incomplete {
			out = append(out, name)
		}
	}
	add(d[1]&1 != 0, d[1]&0x10 != 0, "التفتفة")
	add(d[1]&2 != 0, d[1]&0x20 != 0, "نظام البترول")
	add(d[1]&4 != 0, d[1]&0x40 != 0, "القطع العامة")
	if d[1]&8 != 0 { // diesel: the other bits mean something else
		return out
	}
	for bit, name := range []string{"الكتلايزر", "تسخين الكتلايزر", "أبخرة البترول", "الهوى الثانوي", "", "حساس الأكسجين", "سخان حساس الأكسجين", "EGR"} {
		if name != "" {
			add(d[2]&(1<<bit) != 0, d[3]&(1<<bit) != 0, name)
		}
	}
	return out
}

func (s *scanner) waitForRevs() (bool, error) {
	end := time.Now().Add(s.o.RevWait)
	for time.Now().Before(end) {
		d, err := s.pid(0x0C, 2)
		if fatal(err) {
			return false, err
		}
		live := map[string]float64{}
		if err == nil {
			live["rpm"] = word(d) / 4
			if live["rpm"] > 2000 {
				return true, nil
			}
		}
		s.o.OnStep(Progress{Step: "الحين ادعس شوي شوي لين 2500 لفة وثبّت (القير على P)", Percent: 65, Live: live})
	}
	return false, nil
}

func (s *scanner) watch(d time.Duration, step string, from, to int) (map[string]*Stat, error) {
	stats, live := map[string]*Stat{}, map[string]float64{}
	start := time.Now()
	for round := 0; round == 0 || time.Since(start) < d; round++ {
		got := false
		for _, sn := range Sensors {
			if !s.avail[sn.PID] {
				continue
			}
			b, err := s.pid(sn.PID, sn.size)
			if fatal(err) {
				return nil, err
			}
			if err != nil {
				continue
			}
			got = true
			v := sn.decode(b)
			live[sn.Key] = v
			st := stats[sn.Key]
			if st == nil {
				st = &Stat{Key: sn.Key, Name: sn.Name, Unit: sn.Unit, Min: v, Max: v}
				stats[sn.Key] = st
			}
			st.Avg += v
			st.N++
			st.Min, st.Max = min(st.Min, v), max(st.Max, v)
			frac := min(1, float64(time.Since(start))/float64(max(d, 1)))
			shown := map[string]float64{}
			for k, x := range live {
				shown[k] = x
			}
			s.o.OnStep(Progress{Step: step, Percent: from + int(frac*float64(to-from)), Live: shown})
		}
		if !got {
			break
		}
	}
	for _, st := range stats {
		st.Avg /= float64(st.N)
	}
	return stats, nil
}
