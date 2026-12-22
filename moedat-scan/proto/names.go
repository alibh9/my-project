package proto

import "fmt"

// Name is a label in Arabic and English.
type Name struct {
	Ar string `json:"ar"`
	En string `json:"en"`
}

var spnNames = map[uint32]Name{
	27: {"وضع صمام EGR", "EGR valve position"}, 51: {"وضع صمام الخانق", "Throttle valve position"},
	84: {"حساس السرعة", "Vehicle speed"}, 91: {"حساس دواسة أو ذراع السرعة", "Throttle position sensor"},
	94: {"ضغط تغذية الوقود", "Fuel delivery pressure"}, 95: {"انسداد فلتر الوقود", "Fuel filter differential pressure"},
	96: {"مستوى الوقود", "Fuel level"}, 97: {"ماء في الوقود", "Water in fuel"},
	98: {"مستوى زيت المحرك", "Engine oil level"}, 99: {"انسداد فلتر الزيت", "Oil filter differential pressure"},
	100: {"ضغط زيت المحرك", "Engine oil pressure"}, 101: {"ضغط علبة المرفق", "Crankcase pressure"},
	102: {"ضغط التيربو", "Boost pressure"}, 103: {"سرعة التيربو", "Turbocharger speed"},
	105: {"حرارة هواء السحب", "Intake manifold temperature"}, 106: {"ضغط دخول الهواء", "Air inlet pressure"},
	107: {"انسداد فلتر الهواء", "Air filter restriction"}, 108: {"الضغط الجوي", "Barometric pressure"},
	109: {"ضغط ماء التبريد", "Coolant pressure"}, 110: {"حرارة ماء التبريد", "Coolant temperature"},
	111: {"مستوى ماء التبريد", "Coolant level"}, 127: {"ضغط زيت ناقل الحركة", "Transmission oil pressure"},
	157: {"ضغط سكة الوقود", "Fuel rail pressure"}, 158: {"جهد مفتاح التشغيل", "Keyswitch voltage"},
	164: {"ضغط التحكم بالبخاخات", "Injection control pressure"}, 167: {"جهد الشحن", "Charging voltage"},
	168: {"جهد البطارية", "Battery voltage"}, 171: {"حرارة الجو", "Ambient temperature"},
	172: {"حرارة الهواء الداخل", "Air inlet temperature"}, 173: {"حرارة العادم", "Exhaust temperature"},
	174: {"حرارة الوقود", "Fuel temperature"}, 175: {"حرارة زيت المحرك", "Engine oil temperature"},
	177: {"حرارة زيت ناقل الحركة", "Transmission oil temperature"}, 190: {"سرعة المحرك", "Engine speed"},
	191: {"سرعة خرج ناقل الحركة", "Transmission output speed"}, 247: {"ساعات التشغيل", "Engine hours"},
	411: {"فرق ضغط EGR", "EGR differential pressure"}, 412: {"حرارة EGR", "EGR temperature"},
	626: {"مساعد التشغيل البارد", "Start aid (ether / intake heater)"}, 627: {"تغذية الكهرباء للكمبيوتر", "ECM power supply"},
	628: {"ذاكرة برنامج الكمبيوتر", "ECM program memory"}, 629: {"كمبيوتر المحرك", "Engine ECM"},
	630: {"ذاكرة المعايرة", "Calibration memory"}, 631: {"وحدة المعايرة", "Calibration module"},
	636: {"حساس دوران المحرك (كام)", "Engine position sensor (cam)"}, 637: {"حساس توقيت المحرك (كرنك)", "Engine timing sensor (crank)"},
	639: {"شبكة J1939", "J1939 network"}, 641: {"مشغل التيربو المتغير", "Variable geometry turbo actuator"},
	647: {"تشغيل المروحة", "Fan clutch output"}, 651: {"بخاخ السلندر 1", "Injector cylinder 1"},
	652: {"بخاخ السلندر 2", "Injector cylinder 2"}, 653: {"بخاخ السلندر 3", "Injector cylinder 3"},
	654: {"بخاخ السلندر 4", "Injector cylinder 4"}, 655: {"بخاخ السلندر 5", "Injector cylinder 5"},
	656: {"بخاخ السلندر 6", "Injector cylinder 6"}, 657: {"بخاخ السلندر 7", "Injector cylinder 7"},
	658: {"بخاخ السلندر 8", "Injector cylinder 8"}, 678: {"تغذية الحساسات 8 فولت", "8 V sensor supply"}, 676: {"ريلي شمعات التسخين", "Glow plug relay"},
	677: {"ريلي السلف", "Starter relay"}, 723: {"حساس سرعة المحرك الثاني", "Secondary engine speed sensor"},
	729: {"سخان هواء السحب", "Intake air heater"}, 970: {"مفتاح إطفاء المحرك الإضافي", "Auxiliary shutdown switch"},
	1075: {"مضخة رفع الوقود", "Electric fuel lift pump"}, 1076: {"مضخة حقن الوقود", "Fuel injection pump"},
	1127: {"ضغط التيربو الأول", "Turbocharger 1 boost pressure"}, 1172: {"حرارة دخول ضاغط التيربو", "Turbo compressor inlet temperature"},
	1188: {"صمام ويست جيت التيربو", "Turbo wastegate actuator"}, 1231: {"شبكة J1939 الثانية", "J1939 network 2"},
	1239: {"تسريب وقود من السكة", "Fuel rail leakage"}, 1347: {"صمام مضخة الوقود", "Fuel pump control valve"},
	1485: {"ريلي تغذية الكمبيوتر", "ECM main relay"}, 1569: {"تخفيض قوة المحرك للحماية", "Engine protection torque derate"},
	1638: {"حرارة زيت الهيدروليك", "Hydraulic oil temperature"}, 1761: {"مستوى اليوريا", "DEF tank level"},
	2791: {"صمام EGR", "EGR valve control"}, 3031: {"حرارة خزان اليوريا", "DEF tank temperature"},
	3216: {"حساس NOx قبل المعالج", "NOx sensor, inlet"}, 3226: {"حساس NOx بعد المعالج", "NOx sensor, outlet"},
	3242: {"حرارة دخول فلتر العادم", "DPF inlet temperature"}, 3246: {"حرارة خروج فلتر العادم", "DPF outlet temperature"},
	3251: {"فرق ضغط فلتر العادم", "DPF differential pressure"}, 3361: {"وحدة حقن اليوريا", "DEF dosing unit"},
	3364: {"جودة اليوريا", "DEF quality"}, 3509: {"تغذية الحساسات 5 فولت رقم 1", "Sensor supply voltage 1"},
	3510: {"تغذية الحساسات 5 فولت رقم 2", "Sensor supply voltage 2"}, 3511: {"تغذية الحساسات 5 فولت رقم 3", "Sensor supply voltage 3"},
	3719: {"امتلاء فلتر العادم بالسخام", "DPF soot load"}, 3720: {"امتلاء فلتر العادم بالرماد", "DPF ash load"},
	4334: {"ضغط اليوريا", "DEF dosing pressure"}, 4364: {"كفاءة معالج SCR", "SCR conversion efficiency"},
	5246: {"تخفيض القوة بسبب نظام العادم", "Emissions operator inducement"},
}

// PID numbers below 256 share their meaning with J1939 for these entries.
var pidNames = []uint32{84, 91, 94, 96, 98, 100, 102, 105, 110, 111, 168, 171, 172, 174, 175, 190}

var sidNames = map[uint32]Name{ // engine controllers (MID 128, 175)
	1: {"بخاخ السلندر 1", "Injector cylinder 1"}, 2: {"بخاخ السلندر 2", "Injector cylinder 2"},
	3: {"بخاخ السلندر 3", "Injector cylinder 3"}, 4: {"بخاخ السلندر 4", "Injector cylinder 4"},
	5: {"بخاخ السلندر 5", "Injector cylinder 5"}, 6: {"بخاخ السلندر 6", "Injector cylinder 6"},
	21: {"حساس توقيت المحرك", "Engine position sensor"}, 22: {"حساس التوقيت", "Timing sensor"},
}

// sidCommon applies to every controller.
var sidCommon = map[uint32]Name{
	231: {"شبكة J1939", "J1939 data link"}, 232: {"تغذية الحساسات 5 فولت", "5 V sensor supply"},
	240: {"ذاكرة البرنامج", "Program memory"}, 250: {"شبكة J1708", "J1708 data link"},
	251: {"تغذية الكهرباء", "Power supply"}, 253: {"ذاكرة المعايرة", "Calibration memory"},
	254: {"الكمبيوتر نفسه", "Controller"},
}

// FaultName returns the part a code points to; ok=false when unknown.
func FaultName(f Fault, src byte) (Name, bool) {
	switch f.Kind {
	case "sid":
		if n, ok := sidCommon[f.SPN]; ok {
			return n, true
		}
		if src == 128 || src == 175 {
			n, ok := sidNames[f.SPN]
			return n, ok
		}
		return Name{}, false
	case "pid":
		for _, p := range pidNames {
			if p == f.SPN {
				return spnNames[p], true
			}
		}
		return Name{}, false
	}
	n, ok := spnNames[f.SPN]
	return n, ok
}

// FMI describes a failure mode and where to start looking.
type FMI struct {
	Name
	Check string `json:"check"`
}

var fmis = map[byte]FMI{
	0:  {Name{"القراءة أعلى من الحد، خطير", "Above normal, most severe"}, "أوقف المعدة وتأكد من القراءة بعداد خارجي قبل ما تكمل شغل."},
	1:  {Name{"القراءة أقل من الحد، خطير", "Below normal, most severe"}, "أوقف المعدة وتأكد من القراءة بعداد خارجي قبل ما تكمل شغل."},
	2:  {Name{"القراءة متذبذبة أو غير صحيحة", "Erratic or incorrect data"}, "افحص الفيشة والأسلاك من الارتخاء والصدأ والاحتكاك."},
	3:  {Name{"الجهد أعلى من الطبيعي", "Voltage above normal"}, "غالباً سلك مقطوع أو فيشة مفصولة أو سلك لامس الكهرباء. ابدأ من فيشة القطعة."},
	4:  {Name{"الجهد أقل من الطبيعي", "Voltage below normal"}, "غالباً سلك لامس البودي. افصل القطعة وشوف إذا تغير الكود."},
	5:  {Name{"التيار أقل من الطبيعي", "Current below normal"}, "غالباً دائرة مفتوحة. افحص الفيشة ومقاومة الملف."},
	6:  {Name{"التيار أعلى من الطبيعي", "Current above normal"}, "غالباً تماس. افحص السلك ومقاومة الملف."},
	7:  {Name{"القطعة الميكانيكية ما تستجيب صح", "Mechanical system not responding"}, "افحص القطعة نفسها من التعليق أو الكسر قبل الكهرباء."},
	8:  {Name{"تردد أو نبضة غير طبيعية", "Abnormal frequency or pulse"}, "افحص الحساس ومسافته والأسلاك."},
	9:  {Name{"تحديث البيانات غير طبيعي", "Abnormal update rate"}, "انقطاع بالاتصال بين الكمبيوترات. افحص أسلاك الشبكة وكهرباء الكمبيوتر الثاني."},
	10: {Name{"تغير القراءة غير طبيعي", "Abnormal rate of change"}, "افحص الحساس والفيشة من الارتخاء."},
	11: {Name{"السبب غير محدد", "Root cause not known"}, "شوف الأكواد الثانية معاه أولاً."},
	12: {Name{"القطعة أو الكمبيوتر خربان", "Bad device or component"}, "افحص الكهرباء والأرضي قبل ما تبدل القطعة."},
	13: {Name{"خارج المعايرة", "Out of calibration"}, "القطعة تحتاج معايرة، وهذي تنعمل ببرنامج الوكيل."},
	14: {Name{"تعليمات خاصة", "Special instructions"}, "ارجع لكتاب صيانة المعدة لنفس الكود."},
	15: {Name{"أعلى من الطبيعي، تنبيه خفيف", "Above normal, least severe"}, "راقب القراءة وافحص السبب قريب."},
	16: {Name{"أعلى من الطبيعي، تنبيه متوسط", "Above normal, moderately severe"}, "خفف الحمل وافحص السبب."},
	17: {Name{"أقل من الطبيعي، تنبيه خفيف", "Below normal, least severe"}, "راقب القراءة وافحص سبب النقص قريب."},
	18: {Name{"أقل من الطبيعي، تنبيه متوسط", "Below normal, moderately severe"}, "خفف الحمل وافحص سبب النقص."},
	19: {Name{"بيانات خاطئة من الشبكة", "Received network data in error"}, "العطل عند الكمبيوتر اللي يرسل القراءة. شوف أكواده."},
	20: {Name{"القراءة تنحرف للأعلى", "Data drifted high"}, "قارن الحساس بعداد خارجي."},
	21: {Name{"القراءة تنحرف للأسفل", "Data drifted low"}, "قارن الحساس بعداد خارجي."},
	31: {Name{"الحالة موجودة", "Condition exists"}, "ارجع لكتاب صيانة المعدة لنفس الكود."},
}

// DescribeFMI never fails; unknown modes get a generic text.
func DescribeFMI(f byte) FMI {
	if d, ok := fmis[f]; ok {
		return d
	}
	return FMI{Name{fmt.Sprintf("نوع عطل رقم %d", f), fmt.Sprintf("FMI %d", f)}, "ارجع لكتاب صيانة المعدة لنفس الكود."}
}

var addrNames = map[byte]Name{
	0: {"كمبيوتر المحرك", "Engine"}, 1: {"كمبيوتر المحرك الثاني", "Engine 2"}, 3: {"كمبيوتر ناقل الحركة", "Transmission"},
	11: {"كمبيوتر الفرامل", "Brakes"}, 23: {"شاشة العدادات", "Instrument cluster"}, 61: {"كمبيوتر نظام العادم", "Exhaust emission controller"},
}

var midNames = map[byte]Name{
	128: {"كمبيوتر المحرك", "Engine"}, 130: {"كمبيوتر ناقل الحركة", "Transmission"},
	136: {"كمبيوتر الفرامل", "Brakes"}, 140: {"شاشة العدادات", "Instrument cluster"}, 175: {"كمبيوتر المحرك الثاني", "Engine 2"},
}

// ControllerName names a controller by its bus address.
func ControllerName(link string, a byte) Name {
	m := addrNames
	if link == "J1708" {
		m = midNames
	}
	if n, ok := m[a]; ok {
		return n
	}
	return Name{fmt.Sprintf("كمبيوتر رقم %d", a), fmt.Sprintf("Controller %d", a)}
}
