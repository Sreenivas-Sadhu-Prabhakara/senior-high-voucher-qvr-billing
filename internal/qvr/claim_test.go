package qvr

import "testing"

// A billable, fully-documented voucher beneficiary with every field set.
func goodVoucher() Beneficiary {
	return Beneficiary{
		Program:    Voucher,
		LRN:        "123456789012",
		LastName:   "Dela Cruz",
		FirstName:  "Juan",
		GradeLevel: "11",
		Category:   "A",
		Location:   NCR,
		SchoolYear: "2026-2027",
		ActualFees: pesos(20000),
		Enrolled:   true,
		Retained:   true,
		Documents:  []DocItem{{Name: "a", Present: true}, {Name: "b", Present: true}},
	}
}

func confirmedRates() []RateLine {
	rs := SeedRates()
	for i := range rs {
		rs[i].Confirmed = true
	}
	return rs
}

func hasFlag(c Claim, code string) bool {
	for _, f := range c.Flags {
		if f.Code == code {
			return true
		}
	}
	return false
}

// Misleading-way #1 (pricing): claimable is the LOWER of fees and the maximum.
func TestClaimableIsLowerOfFeesAndMax(t *testing.T) {
	rates := confirmedRates() // voucher A/B/C NCR 2026-2027 = 22,500

	// fees below the maximum -> fees
	below := goodVoucher()
	below.ActualFees = pesos(20000)
	if c := ClaimFor(below, rates, nil); c.Claimable != pesos(20000) || !c.Billable {
		t.Fatalf("fees below max: claimable=%s billable=%v", c.Claimable, c.Billable)
	}

	// fees equal to the maximum -> the maximum, no cap warning
	equal := goodVoucher()
	equal.ActualFees = pesos(22500)
	c := ClaimFor(equal, rates, nil)
	if c.Claimable != pesos(22500) {
		t.Fatalf("fees equal to max: claimable=%s", c.Claimable)
	}
	if hasFlag(c, "capped") {
		t.Error("fees equal to max should not flag as capped")
	}

	// fees above the maximum -> capped at the maximum, school bears the excess
	above := goodVoucher()
	above.ActualFees = pesos(25000)
	c = ClaimFor(above, rates, nil)
	if c.Claimable != pesos(22500) {
		t.Fatalf("fees above max: claimable=%s, want 22,500", c.Claimable)
	}
	if !hasFlag(c, "capped") {
		t.Error("fees above max should flag as capped")
	}
	if !c.Billable {
		t.Error("a capped claim is still billable")
	}
}

// Misleading-way #2/#3: no rate loaded must be MISSING, never a reassuring ₱0,
// and never billable.
func TestNoRateIsMissingNotZero(t *testing.T) {
	b := goodVoucher()
	b.SchoolYear = "2030-2031" // no rate loaded for this year
	c := ClaimFor(b, confirmedRates(), nil)
	if c.MaxStatus != RateMissing {
		t.Fatalf("status=%v, want missing", c.MaxStatus)
	}
	if c.Priceable {
		t.Error("a claim with no rate must not be priceable")
	}
	if c.Billable {
		t.Error("a claim with no rate must not be billable")
	}
	if c.Claimable != 0 {
		t.Error("an unpriceable claim carries 0, but must not be counted as a ₱0 claim")
	}
	if !hasFlag(c, "no-rate") {
		t.Error("missing rate must raise the no-rate flag")
	}
}

// Misleading-way #3: documentation and retention gaps must reject loudly.
func TestRejectsOnEligibilityGaps(t *testing.T) {
	rates := confirmedRates()

	notEnrolled := goodVoucher()
	notEnrolled.Enrolled = false
	if c := ClaimFor(notEnrolled, rates, nil); c.Billable || !hasFlag(c, "not-enrolled") {
		t.Error("an unenrolled grantee must be rejected")
	}

	dropped := goodVoucher()
	dropped.Retained = false
	if c := ClaimFor(dropped, rates, nil); c.Billable || !hasFlag(c, "not-retained") {
		t.Error("a non-retained grantee must be rejected")
	}

	undocumented := goodVoucher()
	undocumented.Documents = []DocItem{{Name: "a", Present: true}, {Name: "b", Present: false}}
	c := ClaimFor(undocumented, rates, nil)
	if c.Billable || !hasFlag(c, "missing-documents") {
		t.Error("an undocumented grantee must be rejected")
	}
}

// Misleading-way #1: fees never entered cannot be priced (not a ₱0 claim).
func TestNoFeesCannotPrice(t *testing.T) {
	b := goodVoucher()
	b.ActualFees = 0
	c := ClaimFor(b, confirmedRates(), nil)
	if c.Priceable || c.Billable {
		t.Error("with no fees entered the claim cannot be priced or billed")
	}
	if !hasFlag(c, "no-fees") {
		t.Error("missing fees must raise the no-fees flag")
	}
}

// Misleading-way #2: the ESC rate is fixed at the pupil's Grade 7 entry year,
// not the billing year.
func TestESCRateFromEntryYear(t *testing.T) {
	rates := confirmedRates()
	// ESC 2026-2027 NCR = 13,000; ESC 2027-2028 incoming-G7 NCR = 17,500.
	b := Beneficiary{
		Program:    ESC,
		LastName:   "Reyes",
		FirstName:  "Ana",
		GradeLevel: "9",
		Location:   NCR,
		SchoolYear: "2027-2028", // billing year
		EntryYear:  "2026-2027", // entered G7 in 2026-2027
		ActualFees: pesos(50000),
		Enrolled:   true,
		Retained:   true,
	}
	c := ClaimFor(b, rates, nil)
	if c.RateYear != "2026-2027" || !c.RateFromEntry {
		t.Fatalf("ESC rate year=%s fromEntry=%v, want the entry year 2026-2027", c.RateYear, c.RateFromEntry)
	}
	if c.MaxAmount != pesos(13000) {
		t.Fatalf("ESC max=%s, want the entry-year rate 13,000 not the 2027-2028 rate", c.MaxAmount)
	}
	if c.Claimable != pesos(13000) {
		t.Fatalf("ESC claimable=%s, want 13,000", c.Claimable)
	}

	// With no entry year the billing year's rate is used, and that is flagged.
	b.EntryYear = ""
	c = ClaimFor(b, rates, nil)
	if c.RateYear != "2027-2028" {
		t.Errorf("without an entry year ESC should fall back to the billing year, got %s", c.RateYear)
	}
	if !hasFlag(c, "esc-no-entry-year") {
		t.Error("ESC without an entry year must warn")
	}
}

// Misleading-way #2 (DRAFT gating): an unconfirmed rate warns and keeps the
// packet draft, even for an otherwise billable grantee.
func TestUnconfirmedRateWarns(t *testing.T) {
	c := ClaimFor(goodVoucher(), SeedRates(), nil) // seeded rates are unconfirmed
	if !c.Billable {
		t.Error("an unconfirmed rate does not by itself make a grantee unbillable")
	}
	if c.RateConfirmed {
		t.Error("seeded rate should be unconfirmed")
	}
	if !hasFlag(c, "unconfirmed-rate") {
		t.Error("an unconfirmed rate must warn")
	}
}
