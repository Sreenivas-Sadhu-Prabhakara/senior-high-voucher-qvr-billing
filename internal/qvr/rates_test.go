package qvr

import "testing"

// Misleading-way #2: the rate lookup must find exactly one line, report MISSING
// when none matches, and AMBIGUOUS when more than one does — never guess.

func TestLookupFound(t *testing.T) {
	rates := SeedRates()
	// Voucher A/B/C 2026-2027: NCR 22,500 / HUC 20,000 / Elsewhere 17,500.
	got := lookupRate(rates, Voucher, "2026-2027", "B", HUC)
	if got.Status != RateFound {
		t.Fatalf("status=%v", got.Status)
	}
	if got.Amount != pesos(20000) {
		t.Fatalf("amount=%s, want 20,000", got.Amount)
	}
	// Category D is on the D/E line: Elsewhere 14,000.
	got = lookupRate(rates, Voucher, "2026-2027", "D", Elsewhere)
	if got.Status != RateFound || got.Amount != pesos(14000) {
		t.Fatalf("category D elsewhere: %v %s", got.Status, got.Amount)
	}
}

func TestLookupMissing(t *testing.T) {
	rates := SeedRates()
	// Category Z is on no line.
	if got := lookupRate(rates, Voucher, "2026-2027", "Z", NCR); got.Status != RateMissing {
		t.Errorf("unknown category should be missing, got %v amount %s", got.Status, got.Amount)
	}
	// A school year with no line.
	if got := lookupRate(rates, Voucher, "2040-2041", "A", NCR); got.Status != RateMissing {
		t.Errorf("unknown year should be missing, got %v", got.Status)
	}
}

func TestLookupESCAllCategories(t *testing.T) {
	rates := SeedRates()
	// ESC line has no categories, so any category matches.
	for _, cat := range []string{"", "A", "E", "whatever"} {
		got := lookupRate(rates, ESC, "2026-2027", cat, Elsewhere)
		if got.Status != RateFound || got.Amount != pesos(9000) {
			t.Errorf("ESC elsewhere category %q: %v %s", cat, got.Status, got.Amount)
		}
	}
}

func TestLookupAmbiguous(t *testing.T) {
	rates := SeedRates()
	// Add a second voucher line that also covers category A in 2026-2027.
	rates = append(rates, RateLine{
		ID: "dup", Program: Voucher, SchoolYear: "2026-2027",
		Categories: []string{"A"}, NCR: pesos(99999),
	})
	if got := lookupRate(rates, Voucher, "2026-2027", "A", NCR); got.Status != RateAmbiguous {
		t.Errorf("two matching lines should be ambiguous, got %v", got.Status)
	}
}

func TestRateValidate(t *testing.T) {
	good := RateLine{Program: Voucher, SchoolYear: "2026-2027", NCR: pesos(100)}
	if err := good.Validate(); err != nil {
		t.Errorf("good line rejected: %v", err)
	}
	bad := RateLine{Program: "nope", SchoolYear: "2026-2027"}
	if err := bad.Validate(); err == nil {
		t.Error("bad programme should be rejected")
	}
	badYear := RateLine{Program: ESC, SchoolYear: "2026-2030"}
	if err := badYear.Validate(); err == nil {
		t.Error("a two-year gap is not a school year")
	}
	negative := RateLine{Program: ESC, SchoolYear: "2026-2027", NCR: -1}
	if err := negative.Validate(); err == nil {
		t.Error("a negative maximum should be rejected")
	}
}

func TestSeededRatesAreUnconfirmed(t *testing.T) {
	for _, l := range SeedRates() {
		if l.Confirmed {
			t.Errorf("seeded rate %s ships confirmed; it must ship unconfirmed", l.ID)
		}
		if l.Source == "" {
			t.Errorf("seeded rate %s has no source", l.ID)
		}
	}
}
