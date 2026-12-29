package qvr

import "testing"

// Misleading-way #4: a billing period must refuse a deadline that belongs to a
// different school year, so last year's dates cannot be carried into a new one.

func TestPeriodRefusesReusedDates(t *testing.T) {
	p := BillingPeriod{
		Program:    Voucher,
		SchoolYear: "2027-2028",
		CreateBy:   MustParseDate("2026-10-07"), // last year's date
		SubmitBy:   MustParseDate("2026-10-14"),
	}
	if err := p.Validate(); err == nil {
		t.Error("a 2026 deadline on a 2027-2028 period must be refused")
	}
}

func TestPeriodAcceptsOwnYearDates(t *testing.T) {
	p := BillingPeriod{
		Program:    Voucher,
		SchoolYear: "2027-2028",
		CreateBy:   MustParseDate("2027-10-07"),
		SubmitBy:   MustParseDate("2027-10-14"),
	}
	if err := p.Validate(); err != nil {
		t.Errorf("dates within the school year should be accepted: %v", err)
	}
}

func TestPeriodSubmitBeforeCreateRefused(t *testing.T) {
	p := BillingPeriod{
		Program:    ESC,
		SchoolYear: "2026-2027",
		CreateBy:   MustParseDate("2026-10-14"),
		SubmitBy:   MustParseDate("2026-10-07"),
	}
	if err := p.Validate(); err == nil {
		t.Error("submit-by before create-by must be refused")
	}
}

func TestPeriodStateOn(t *testing.T) {
	p := BillingPeriod{
		Program:    ESC,
		SchoolYear: "2026-2027",
		CreateBy:   MustParseDate("2026-10-07"),
		SubmitBy:   MustParseDate("2026-10-14"),
	}
	if s := p.StateOn(MustParseDate("2026-09-01")); s != Upcoming {
		t.Errorf("before create-by should be upcoming, got %v", s)
	}
	if s := p.StateOn(MustParseDate("2026-10-10")); s != CreatePast {
		t.Errorf("between the two should be createPast, got %v", s)
	}
	if s := p.StateOn(MustParseDate("2026-11-01")); s != SubmitPast {
		t.Errorf("after submit-by should be past, got %v", s)
	}
	empty := BillingPeriod{Program: ESC, SchoolYear: "2026-2027"}
	if s := empty.StateOn(Today()); s != NoDates {
		t.Errorf("no dates should be none, got %v", s)
	}
}

func TestSeededPeriodsUnconfirmed(t *testing.T) {
	ps := SeedPeriods()
	if len(ps) == 0 {
		t.Fatal("expected seeded periods")
	}
	for _, p := range ps {
		if p.Confirmed {
			t.Errorf("seeded period %s ships confirmed; it must ship unconfirmed", p.ID)
		}
		if err := p.Validate(); err != nil {
			t.Errorf("seeded period %s does not validate: %v", p.ID, err)
		}
	}
}
