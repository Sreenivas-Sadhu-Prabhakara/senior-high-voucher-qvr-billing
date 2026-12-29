package qvr

import (
	"fmt"
	"strings"
)

// A billing period is one PEAC/DepEd billing window for one programme and one
// school year. DepEd sets fresh dates for every school year, so last year's
// dates are wrong for this year — and carrying them unchanged is a known way to
// miss the filing window. Validate refuses a deadline whose calendar year does
// not belong to the period's school year, so a 2027-2028 period cannot keep a
// 2026 deadline.
//
// The dates DepEd publishes change each year and the copy this tool was built
// from was a single scanned memorandum, so a seeded period ships UNCONFIRMED
// and labelled "check current rules".
type BillingPeriod struct {
	ID         string     `json:"id"`
	Label      string     `json:"label"`
	Program    Program    `json:"program"`
	SchoolYear SchoolYear `json:"schoolYear"`

	// CreateBy is the date billing statements must be created by; SubmitBy is
	// the date they must reach the PEAC Regional Secretariat by.
	CreateBy Date `json:"createBy"`
	SubmitBy Date `json:"submitBy"`

	Source    string `json:"source"`
	Confirmed bool   `json:"confirmed"`
}

func (p *BillingPeriod) normalise() {
	p.Label = clip(p.Label)
	p.Source = clip(p.Source)
	p.SchoolYear = p.SchoolYear.Norm()
	if p.ID == "" {
		p.ID = strings.ToLower(fmt.Sprintf("%s-%s", p.Program, p.SchoolYear.Norm()))
	}
}

// Validate checks a billing period, including the reuse-of-dates guard.
func (p BillingPeriod) Validate() error {
	if _, err := ParseProgram(string(p.Program)); err != nil {
		return err
	}
	if !p.SchoolYear.Valid() {
		return fmt.Errorf("%q is not a school year written as 2026-2027", p.SchoolYear)
	}
	if !p.CreateBy.Zero() && !p.SchoolYear.Covers(p.CreateBy) {
		return fmt.Errorf("the create-by date %s is not in school year %s — DepEd sets fresh dates each year, so last year's dates cannot be reused",
			p.CreateBy, p.SchoolYear)
	}
	if !p.SubmitBy.Zero() && !p.SchoolYear.Covers(p.SubmitBy) {
		return fmt.Errorf("the submit-by date %s is not in school year %s — DepEd sets fresh dates each year, so last year's dates cannot be reused",
			p.SubmitBy, p.SchoolYear)
	}
	if !p.CreateBy.Zero() && !p.SubmitBy.Zero() && p.SubmitBy.Before(p.CreateBy) {
		return fmt.Errorf("the submit-by date %s is before the create-by date %s", p.SubmitBy, p.CreateBy)
	}
	return nil
}

// DeadlineState describes where a period's dates sit relative to a day.
type DeadlineState string

const (
	// NoDates means neither deadline is recorded.
	NoDates DeadlineState = "none"
	// Upcoming means both deadlines are still ahead.
	Upcoming DeadlineState = "upcoming"
	// CreatePast means the create-by date has passed but the submit-by has not.
	CreatePast DeadlineState = "createPast"
	// SubmitPast means the submit-by deadline has passed.
	SubmitPast DeadlineState = "past"
)

// StateOn reports the deadline state as of a day.
func (p BillingPeriod) StateOn(asOf Date) DeadlineState {
	if p.CreateBy.Zero() && p.SubmitBy.Zero() {
		return NoDates
	}
	if !p.SubmitBy.Zero() && p.SubmitBy.Before(asOf) {
		return SubmitPast
	}
	if !p.CreateBy.Zero() && p.CreateBy.Before(asOf) {
		return CreatePast
	}
	return Upcoming
}

// SeedPeriods is the starting set of billing periods, taken on 22 December 2026
// from a single scanned DepEd Memorandum (031 s. 2026) for school year
// 2026-2027. Every one ships unconfirmed and must be checked against the
// current memorandum.
func SeedPeriods() []BillingPeriod {
	const src = "https://deped-muntinlupa.com/wp-content/uploads/2026/05/NUM-2026-223.pdf"
	periods := []BillingPeriod{
		{
			Label:      "ESC billing, SY 2026-2027",
			Program:    ESC,
			SchoolYear: "2026-2027",
			CreateBy:   MustParseDate("2026-10-07"),
			SubmitBy:   MustParseDate("2026-10-14"),
			Source:     src,
		},
		{
			Label:      "SHS voucher billing, SY 2026-2027",
			Program:    Voucher,
			SchoolYear: "2026-2027",
			CreateBy:   MustParseDate("2026-10-07"),
			SubmitBy:   MustParseDate("2026-10-14"),
			Source:     src,
		},
	}
	for i := range periods {
		periods[i].normalise()
	}
	return periods
}
