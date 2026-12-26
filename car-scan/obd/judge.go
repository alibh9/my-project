package obd

import (
	"fmt"
	"math"
	"strings"
)

// Finding is one line of the Arabic report. Level: "bad", "check" or "ok".
type Finding struct {
	Level string `json:"level"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Judge turns the readings into plain findings. The limits are general rules of
// thumb, so anything short of a stored fault code is worded as something to check.
func Judge(r *Report, litres float64) []Finding {
	var out []Finding
	add := func(level, title, text string, a ...any) {
		out = append(out, Finding{level, title, fmt.Sprintf(text, a...)})
	}
	for _, c := range r.Stored {
		add("bad", "عطل مسجل "+c, "%s", Meaning(c))
	}
	for _, c := range r.Pending {
		if !contains(r.Stored, c) {
			add("check", "عطل تحت المراقبة "+c, "%s السيارة شافته مرة وما ثبّتته للحين.", Meaning(c))
		}
	}
	switch {
	case !r.StoredOK:
		add("check", "الأعطال", "السيارة ما جاوبت على سؤال الأعطال، فما نقدر نقول إنها خالية.")
	case len(r.Stored) == 0 && r.MIL:
		add("check", "لمبة المكينة", "اللمبة شغالة بس ما طلع لنا رقم عطل. يحتاج فحص بجهاز الوكالة.")
	case len(r.Stored) == 0:
		add("ok", "الأعطال", "ما فيه أعطال مسجلة في كمبيوتر المكينة.")
	}

	rpm := r.Idle["rpm"]
	if rpm == nil || rpm.Avg < 300 {
		add("check", "المكينة طافية", "شغّل المكينة وخلها تحمى 10 دقايق وعيد الفحص، لأن قراءات الصرفية ما تنفع وهي طافية.")
		return out
	}

	cool := r.Idle["coolant"]
	if s := r.Rev["coolant"]; s != nil {
		cool = s
	}
	warm := cool != nil && cool.Avg >= 75
	if cool != nil {
		switch {
		case cool.Max > 108:
			add("bad", "الحرارة عالية", "وصلت %.0f درجة. طفّ المكينة وشوف ماي الرديتر والمراوح قبل ما تكمل.", cool.Max)
		case !warm && r.RunTime > 900:
			add("check", "المكينة ما تحمى", "لها %.0f دقيقة شغالة وحرارتها %.0f بس. الأغلب بلف الحرارة (الثرموستات) معلّق مفتوح، وهذا يزيد الصرفية.", r.RunTime/60, cool.Avg)
		case !warm:
			add("check", "المكينة باردة", "حرارتها %.0f درجة. خلها تحمى فوق 80 وعيد الفحص عشان تكون القراءات صحيحة.", cool.Avg)
		default:
			add("ok", "حرارة المكينة", "%.0f درجة، طبيعية.", cool.Avg)
		}
	}

	if warm {
		judgeTrim(r, "1", add)
		judgeTrim(r, "2", add)
		for _, b := range []string{"1", "2"} {
			s := r.Rev["o2b"+b+"s1"]
			if s == nil || s.N < 8 {
				continue
			}
			if s.Max-s.Min < 0.3 {
				add("check", "حساس الأكسجين الأمامي بنك "+b, "واقف بين %.2f و%.2f فولت، والمفروض يتحرك طول الوقت. ممكن تعبان ويخلي المكينة تحرق زيادة.", s.Min, s.Max)
			} else {
				add("ok", "حساس الأكسجين الأمامي بنك "+b, "يتحرك من %.2f لين %.2f فولت، زين.", s.Min, s.Max)
			}
		}
		if m := r.Idle["maf"]; m != nil && litres > 0 && rpm.Avg < 1000 {
			lo, hi := 0.6*litres, 1.8*litres
			if m.Avg < lo || m.Avg > hi {
				add("check", "حساس الهوى MAF", "يقرا %.1f غرام/ث على السلنسيه، والتقريبي لمكينة %.1f لتر بين %.1f و%.1f. نظفه ببخاخ MAF أول قبل ما تبدله.", m.Avg, litres, lo, hi)
			} else {
				add("ok", "حساس الهوى MAF", "%.1f غرام/ث على السلنسيه، ضمن الطبيعي تقريباً.", m.Avg)
			}
		}
	}
	if r.Voltage > 0 {
		if r.Voltage < 13 {
			add("check", "الشحن", "%.1f فولت والمكينة شغالة، والمفروض فوق 13. افحص الدينمو والبطارية.", r.Voltage)
		} else if r.Voltage > 15 {
			add("check", "الشحن", "%.1f فولت، عالي. افحص الدينمو.", r.Voltage)
		} else {
			add("ok", "الشحن", "%.1f فولت، زين.", r.Voltage)
		}
	}
	if len(r.NotReady) > 0 {
		add("check", "فحوصات السيارة ما كملت", "السيارة ما خلصت فحص: %s. هذا يصير إذا انمسحت الأعطال أو انفصلت البطارية من قريب، فممكن يطلع عطل بعد كم يوم سواقة.", strings.Join(r.NotReady, "، "))
	}
	return out
}

func judgeTrim(r *Report, bank string, add func(level, title, text string, a ...any)) {
	total := func(m map[string]*Stat) (float64, bool) {
		s, l := m["stft"+bank], m["ltft"+bank]
		if l == nil {
			return 0, false
		}
		v := l.Avg
		if s != nil {
			v += s.Avg
		}
		return v, true
	}
	idle, ok := total(r.Idle)
	if !ok {
		return
	}
	title, worst, where := "خلطة البترول بنك "+bank, idle, "على السلنسيه"
	rev, hasRev := total(r.Rev)
	if hasRev && math.Abs(rev) > math.Abs(idle) {
		worst, where = rev, "على 2500 لفة"
	}
	switch {
	case worst <= -10:
		add("check", title, "الكمبيوتر ينقص البترول %.0f%% %s، يعني المكينة يوصلها بترول زيادة. هذا يرفع الصرفية: افحص البخاخات وضغط البترول وحساس MAF وحساس الأكسجين.", -worst, where)
	case worst >= 10 && hasRev && idle-rev >= 8:
		add("check", title, "الكمبيوتر يزيد البترول %.0f%% على السلنسيه ويتحسن على 2500 لفة. هذي علامة تهريب هوى: افحص الليات والمنفولد.", idle)
	case worst >= 10:
		add("check", title, "الكمبيوتر يزيد البترول %.0f%% %s، يعني الخلطة ناقصة. افحص حساس MAF وفلتر وضغط البترول وتهريب الهوى.", worst, where)
	default:
		add("ok", title, "التعديل %+.0f%%، طبيعي (المقبول بين -10 و+10).", worst)
	}
}

func contains(a []string, x string) bool {
	for _, v := range a {
		if v == x {
			return true
		}
	}
	return false
}

// Generic SAE codes that bear on fuel use or how the engine runs.
var meanings = map[string]string{
	"P0100": "دائرة حساس الهوى MAF.", "P0101": "حساس الهوى MAF قراءته مو منطقية.", "P0102": "حساس الهوى MAF إشارته ناقصة.", "P0103": "حساس الهوى MAF إشارته عالية.",
	"P0110": "دائرة حساس حرارة الهوى.", "P0115": "دائرة حساس حرارة الماي.", "P0117": "حساس حرارة الماي إشارته ناقصة.", "P0118": "حساس حرارة الماي إشارته عالية.",
	"P0120": "دائرة حساس البوابة.", "P0121": "حساس البوابة قراءته مو منطقية.",
	"P0125": "المكينة ما تحمى كفاية عشان يضبط الخلطة.", "P0128": "المكينة ما توصل حرارتها الطبيعية، الأغلب الثرموستات.",
	"P0130": "دائرة حساس الأكسجين الأمامي بنك 1.", "P0131": "حساس الأكسجين الأمامي بنك 1 فولته ناقص.", "P0132": "حساس الأكسجين الأمامي بنك 1 فولته عالي.", "P0133": "حساس الأكسجين الأمامي بنك 1 بطيء.", "P0134": "حساس الأكسجين الأمامي بنك 1 ما يشتغل.", "P0135": "سخان حساس الأكسجين الأمامي بنك 1.",
	"P0136": "دائرة حساس الأكسجين الخلفي بنك 1.", "P0137": "حساس الأكسجين الخلفي بنك 1 فولته ناقص.", "P0138": "حساس الأكسجين الخلفي بنك 1 فولته عالي.", "P0139": "حساس الأكسجين الخلفي بنك 1 بطيء.", "P0141": "سخان حساس الأكسجين الخلفي بنك 1.",
	"P0150": "دائرة حساس الأكسجين الأمامي بنك 2.", "P0151": "حساس الأكسجين الأمامي بنك 2 فولته ناقص.", "P0152": "حساس الأكسجين الأمامي بنك 2 فولته عالي.", "P0153": "حساس الأكسجين الأمامي بنك 2 بطيء.", "P0154": "حساس الأكسجين الأمامي بنك 2 ما يشتغل.", "P0155": "سخان حساس الأكسجين الأمامي بنك 2.",
	"P0156": "دائرة حساس الأكسجين الخلفي بنك 2.", "P0157": "حساس الأكسجين الخلفي بنك 2 فولته ناقص.", "P0158": "حساس الأكسجين الخلفي بنك 2 فولته عالي.", "P0159": "حساس الأكسجين الخلفي بنك 2 بطيء.", "P0161": "سخان حساس الأكسجين الخلفي بنك 2.",
	"P0171": "الخلطة ناقصة بترول بنك 1.", "P0172": "الخلطة زايدة بترول بنك 1، وهذا يرفع الصرفية.", "P0174": "الخلطة ناقصة بترول بنك 2.", "P0175": "الخلطة زايدة بترول بنك 2، وهذا يرفع الصرفية.",
	"P0300": "تفتفة في أكثر من سلندر.",
	"P0325": "دائرة حساس الدق (Knock).", "P0335": "دائرة حساس الكرنك.", "P0340": "دائرة حساس الكام.",
	"P0400": "مشكلة في نظام EGR.", "P0420": "الكتلايزر بنك 1 ضعيف.", "P0430": "الكتلايزر بنك 2 ضعيف.",
	"P0440": "نظام أبخرة البترول.", "P0442": "تهريب صغير في أبخرة البترول، شوف غطا التانكي.", "P0455": "تهريب كبير في أبخرة البترول، شوف غطا التانكي.",
	"P0500": "حساس السرعة.", "P0505": "نظام السلنسيه.", "P0507": "السلنسيه عالي.",
}

// Meaning explains a code, or says plainly that we do not have it.
func Meaning(c string) string {
	if m, ok := meanings[c]; ok {
		return m
	}
	if len(c) == 5 && strings.HasPrefix(c, "P030") && c[4] >= '1' && c[4] <= '9' {
		return "تفتفة في السلندر رقم " + c[4:] + ". افحص البلك والكويل والبخاخ."
	}
	if len(c) == 5 && (c[1] == '1' || c[1] == '3') {
		return "عطل خاص بالشركة الصانعة، معناه يختلف من سيارة لسيارة، فنبحث عنه لحاله."
	}
	return "ما عندنا شرحه في البرنامج، فنبحث عنه لحاله."
}
