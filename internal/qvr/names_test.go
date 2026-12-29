package qvr

import "testing"

// Misleading-way #5: a pupil typed two ways, or one LRN entered twice, must be
// surfaced as a look-alike, not silently become two clean rows.

func TestLookAlikeSameNameDifferentSpacing(t *testing.T) {
	a := Beneficiary{ID: "b1", LastName: "Dela Cruz", FirstName: "Juan", LRN: "111"}
	b := Beneficiary{ID: "b2", LastName: "dela cruz", FirstName: "JUAN", LRN: "222"}
	all := []Beneficiary{a, b}
	got := lookAlikesFor(a, all)
	if len(got) != 1 || got[0].Reason != "same name" {
		t.Fatalf("expected a same-name look-alike, got %+v", got)
	}
}

func TestLookAlikeSameLRN(t *testing.T) {
	a := Beneficiary{ID: "b1", LastName: "Santos", FirstName: "Mia", LRN: "123456789012"}
	b := Beneficiary{ID: "b2", LastName: "Santos", FirstName: "Maria", LRN: "1234 5678 9012"}
	got := lookAlikesFor(a, []Beneficiary{a, b})
	if len(got) != 1 || got[0].Reason != "same LRN" {
		t.Fatalf("expected a same-LRN look-alike, got %+v", got)
	}
}

func TestNoLookAlike(t *testing.T) {
	a := Beneficiary{ID: "b1", LastName: "Garcia", FirstName: "Jose", LRN: "111"}
	b := Beneficiary{ID: "b2", LastName: "Ramos", FirstName: "Pedro", LRN: "222"}
	if got := lookAlikesFor(a, []Beneficiary{a, b}); len(got) != 0 {
		t.Fatalf("expected no look-alike, got %+v", got)
	}
}

func TestNormKey(t *testing.T) {
	if normKey("Dela Cruz, Juan") != "delacruzjuan" {
		t.Errorf("normKey folded wrongly: %q", normKey("Dela Cruz, Juan"))
	}
	if normKey("1234-5678") != normKey("1234 5678") {
		t.Error("LRN with a dash and with a space should fold the same")
	}
}
