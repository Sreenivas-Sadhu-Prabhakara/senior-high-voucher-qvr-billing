package qvr

import "testing"

// Misleading-way #3: the billable total must sum only billable claims, so an
// unpriceable grantee never slips in as a reassuring ₱0, and the total must not
// depend on the order rows were added.

func TestPutAssignsIDAndValidates(t *testing.T) {
	r := New()
	saved, err := r.PutBeneficiary(goodVoucher())
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID == "" {
		t.Error("a new beneficiary should get an id")
	}
	// Update in place keeps the id.
	saved.FirstName = "Juana"
	again, err := r.PutBeneficiary(saved)
	if err != nil || again.ID != saved.ID {
		t.Fatalf("update changed the id: %v %q", err, again.ID)
	}
	if len(r.Beneficiaries) != 1 {
		t.Errorf("update should not add a row, have %d", len(r.Beneficiaries))
	}
	// A nameless beneficiary is refused.
	if _, err := r.PutBeneficiary(Beneficiary{Program: ESC, Location: NCR, SchoolYear: "2026-2027"}); err == nil {
		t.Error("a nameless beneficiary should be refused")
	}
}

func TestSummariseExcludesUnpriceable(t *testing.T) {
	r := New()
	for i := range r.Rates {
		r.Rates[i].Confirmed = true
	}
	// One billable (claimable 20,000) and one with no rate loaded.
	ok := goodVoucher()
	ok.LRN = "aaa"
	ok.LastName = "Billable"
	bad := goodVoucher()
	bad.LRN = "bbb"
	bad.LastName = "NoRate"
	bad.SchoolYear = "2031-2032" // no rate
	if _, err := r.PutBeneficiary(ok); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutBeneficiary(bad); err != nil {
		t.Fatal(err)
	}

	s := Summarise(r.Claims("", ""))
	if s.Billable != 1 {
		t.Errorf("billable=%d, want 1", s.Billable)
	}
	if s.CannotPrice != 1 {
		t.Errorf("cannotPrice=%d, want 1", s.CannotPrice)
	}
	if s.Total != pesos(20000) {
		t.Errorf("total=%s, want 20,000 (the unpriceable one excluded)", s.Total)
	}
}

func TestSummaryTotalIsOrderIndependent(t *testing.T) {
	build := func(order []Beneficiary) Pesos {
		r := New()
		for i := range r.Rates {
			r.Rates[i].Confirmed = true
		}
		for _, b := range order {
			if _, err := r.PutBeneficiary(b); err != nil {
				t.Fatal(err)
			}
		}
		return Summarise(r.Claims("", "")).Total
	}
	a := goodVoucher()
	a.LRN, a.LastName, a.ActualFees = "a", "Aaa", pesos(20000)
	b := goodVoucher()
	b.LRN, b.LastName, b.ActualFees = "b", "Bbb", pesos(18000)
	fwd := build([]Beneficiary{a, b})
	rev := build([]Beneficiary{b, a})
	if fwd != rev || fwd != pesos(38000) {
		t.Errorf("total depends on insertion order: %s vs %s", fwd, rev)
	}
}

func TestClaimSurfacesDuplicateLRN(t *testing.T) {
	r := New()
	a := goodVoucher()
	a.LRN = "123456789012"
	a.LastName = "One"
	b := goodVoucher()
	b.LRN = "123456789012" // same LRN
	b.LastName = "Two"
	if _, err := r.PutBeneficiary(a); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutBeneficiary(b); err != nil {
		t.Fatal(err)
	}
	for _, c := range r.Claims("", "") {
		if len(c.LookAlikes) == 0 {
			t.Errorf("%s should carry a look-alike for the shared LRN", c.Beneficiary.DisplayName())
		}
	}
}

func TestDraftWhenRateUnconfirmed(t *testing.T) {
	r := New() // seeded rates unconfirmed
	if _, err := r.PutBeneficiary(goodVoucher()); err != nil {
		t.Fatal(err)
	}
	s := Summarise(r.Claims("", ""))
	if !s.Draft {
		t.Error("a billable claim on an unconfirmed rate must make the summary draft")
	}
	if len(s.DraftReasons) == 0 {
		t.Error("draft should name a reason")
	}

	// Confirm the rate and the draft clears.
	for i := range r.Rates {
		r.Rates[i].Confirmed = true
	}
	if Summarise(r.Claims("", "")).Draft {
		t.Error("confirming the rate should clear the draft stamp")
	}
}

func TestRemoveBeneficiary(t *testing.T) {
	r := New()
	saved, _ := r.PutBeneficiary(goodVoucher())
	if !r.RemoveBeneficiary(saved.ID) {
		t.Error("remove should report success")
	}
	if len(r.Beneficiaries) != 0 {
		t.Error("beneficiary not removed")
	}
	if r.RemoveBeneficiary("nope") {
		t.Error("removing a missing id should report false")
	}
}
