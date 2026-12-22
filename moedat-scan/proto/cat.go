package proto

import (
	"fmt"
	"strconv"
	"strings"
)

// CatNumber is the number Caterpillar's own data link uses for a part. The
// failure mode (FMI) is the same in both systems.
type CatNumber struct {
	CID uint32 `json:"cid"`
	// Sure is false when the pair comes from general knowledge and was not
	// found in a published cross-reference.
	Sure bool `json:"sure"`
}

var catNumbers = map[uint32]CatNumber{
	651: {1, true}, 652: {2, true}, 653: {3, true}, 654: {4, true}, 655: {5, true}, 656: {6, true},
	637: {261, true}, 639: {247, true}, 723: {342, true}, 105: {172, true}, 108: {274, true},
	657: {7, false}, 658: {8, false}, 91: {91, false}, 94: {94, false}, 100: {100, false},
	102: {273, false}, 110: {110, false}, 157: {1797, false}, 168: {168, false}, 174: {174, false},
	175: {175, false}, 190: {190, false}, 631: {253, false}, 678: {41, false},
}

// CatFor returns the Caterpillar number of a J1939 part.
func CatFor(spn uint32) (CatNumber, bool) {
	n, ok := catNumbers[spn]
	return n, ok
}

// Parts that have a Caterpillar number but no J1939 entry in catNumbers.
var cidNames = map[uint32]Name{
	164: {"ضغط التحكم بالبخاخات", "Injection actuation pressure"}, 248: {"شبكة كاتربيلر CDL", "Cat Data Link"},
	262: {"تغذية الحساسات 5 فولت", "5 V sensor supply"}, 263: {"تغذية الحساسات الرقمية", "Digital sensor supply"},
	268: {"إعداد ناقص أو غلط في الكمبيوتر", "Programmed parameter fault"},
}

// ParseCode reads "168-4" or "0168-04".
func ParseCode(s string) (id uint32, fmi byte, err error) {
	a, b, ok := strings.Cut(strings.TrimSpace(s), "-")
	n, e1 := strconv.ParseUint(strings.TrimSpace(a), 10, 19)
	f, e2 := strconv.ParseUint(strings.TrimSpace(b), 10, 5)
	if !ok || e1 != nil || e2 != nil {
		return 0, 0, fmt.Errorf("اكتب الكود رقمين بينهم شرطة، مثل 168-4")
	}
	return uint32(n), byte(f), nil
}

// CatPart names a part by its Caterpillar number. sure has the meaning of
// CatNumber.Sure.
func CatPart(cid uint32) (n Name, sure, ok bool) {
	if n, ok := cidNames[cid]; ok {
		return n, true, true
	}
	for spn, c := range catNumbers {
		if c.CID == cid {
			n, ok := spnNames[spn]
			return n, c.Sure, ok
		}
	}
	return Name{}, false, false
}
