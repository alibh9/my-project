package proto

import "testing"

func TestCatNumbers(t *testing.T) {
	seen := map[uint32]uint32{}
	for spn, c := range catNumbers {
		if _, ok := spnNames[spn]; !ok {
			t.Errorf("SPN %d has a Cat number but no name", spn)
		}
		if other, dup := seen[c.CID]; dup {
			t.Errorf("CID %d is used by SPN %d and %d", c.CID, spn, other)
		}
		if _, dup := cidNames[c.CID]; dup {
			t.Errorf("CID %d is named twice", c.CID)
		}
		seen[c.CID] = spn
	}
	if n, sure, ok := CatPart(1); !ok || !sure || n.En != "Injector cylinder 1" {
		t.Errorf("CID 1: %+v %v %v", n, sure, ok)
	}
	if _, _, ok := CatPart(99999); ok {
		t.Error("unknown CID was named")
	}
}

func TestParseCode(t *testing.T) {
	if id, fmi, err := ParseCode(" 0168-04 "); err != nil || id != 168 || fmi != 4 {
		t.Errorf("%d %d %v", id, fmi, err)
	}
	for _, s := range []string{"", "168", "a-1", "168-32", "168--4"} {
		if _, _, err := ParseCode(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}
