package qvr

import (
	"encoding/csv"
	"fmt"
	"io"
)

// The billing and liquidation packet comes out as one CSV. Its column layout is
// THIS TOOL'S OWN working layout — it is NOT the PEAC/DepEd prescribed billing
// or liquidation form, and the preamble says so in the file itself. Check it
// against the current prescribed form before you file anything. The layout
// lives in exactly one place: the header slices below.
//
// The packet is split into the claims that are billable and the ones that are
// not, so an unbillable grantee can never be read as a clean ₱0 line. If any
// amount it rests on is unconfirmed, the first line stamps the whole packet
// DRAFT.

var packetBillableHeader = []string{
	"lrn", "last_name", "first_name", "program", "grade", "category", "location",
	"school_year", "rate_school_year", "actual_fees_php", "maximum_php", "claimable_php",
	"rate_line", "rate_confirmed", "notes",
}

var packetRejectedHeader = []string{
	"lrn", "last_name", "first_name", "program", "school_year",
	"status", "reasons",
}

// WritePacketCSV writes the packet for one billing period's claims.
func WritePacketCSV(w io.Writer, period BillingPeriod, claims []Claim, asOf Date) error {
	out := csv.NewWriter(w)
	summary := Summarise(claims)

	stamp := "FINAL once every amount is confirmed and checked against the prescribed form"
	if summary.Draft {
		stamp = "DRAFT — do not file: see the draft reasons below"
	}

	preamble := [][]string{
		{"Open MSME — Senior-High Voucher (QVR) Billing & Liquidation Desk"},
		{"THIS IS THIS TOOL'S OWN WORKING LAYOUT, NOT THE PRESCRIBED PEAC/DepEd FORM."},
		{"Check every column against the current prescribed billing/liquidation form before filing."},
		{"status", stamp},
		{"period", period.Label},
		{"programme", period.Program.Label()},
		{"school year", string(period.SchoolYear)},
		{"create billing statements by", period.CreateBy.String()},
		{"submit to PEAC by", period.SubmitBy.String()},
		{"deadlines confirmed", yesNo(period.Confirmed)},
		{"as of", asOf.String()},
		{"billable grantees", fmt.Sprintf("%d", summary.Billable)},
		{"not billable", fmt.Sprintf("%d", summary.NotBillable)},
		{"of which cannot be priced", fmt.Sprintf("%d", summary.CannotPrice)},
		{"total claimable (PHP, billable only)", summary.Total.String()},
	}
	for _, reason := range summary.DraftReasons {
		preamble = append(preamble, []string{"draft reason", reason})
	}
	preamble = append(preamble, []string{}, []string{"BILLABLE"})
	if err := writeRows(out, preamble); err != nil {
		return err
	}

	if err := out.Write(packetBillableHeader); err != nil {
		return err
	}
	for _, c := range claims {
		if !c.Billable {
			continue
		}
		b := c.Beneficiary
		row := []string{
			b.LRN, b.LastName, b.FirstName, string(b.Program), b.GradeLevel, b.Category,
			b.Location.Label(), string(b.SchoolYear), string(c.RateYear),
			b.ActualFees.String(), c.MaxAmount.String(), c.Claimable.String(),
			c.RateLineID, yesNo(c.RateConfirmed), b.Notes,
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}

	if err := writeRows(out, [][]string{{}, {"NOT BILLABLE — excluded from the total above"}}); err != nil {
		return err
	}
	if err := out.Write(packetRejectedHeader); err != nil {
		return err
	}
	for _, c := range claims {
		if c.Billable {
			continue
		}
		b := c.Beneficiary
		status := "rejected"
		if !c.Priceable {
			status = "cannot be priced"
		}
		row := []string{
			b.LRN, b.LastName, b.FirstName, string(b.Program), string(b.SchoolYear),
			status, flagReasons(c.Flags),
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}

	out.Flush()
	return out.Error()
}

// WriteRosterCSV writes the whole roster with each grantee's priced claim, for
// the operator to review in a spreadsheet. Same layout caveat as the packet.
func WriteRosterCSV(w io.Writer, r *Register) error {
	out := csv.NewWriter(w)
	header := []string{
		"id", "lrn", "last_name", "first_name", "program", "grade", "category",
		"location", "school_year", "entry_year", "actual_fees_php",
		"enrolled", "retained", "maximum_php", "claimable_php", "billable", "flags",
	}
	if err := writeRows(out, [][]string{
		{"Open MSME QVR Billing Desk — roster review (this tool's own layout, not a prescribed form)"},
		{},
	}); err != nil {
		return err
	}
	if err := out.Write(header); err != nil {
		return err
	}
	for _, b := range r.Beneficiaries {
		c := r.Claim(b)
		row := []string{
			b.ID, b.LRN, b.LastName, b.FirstName, string(b.Program), b.GradeLevel, b.Category,
			b.Location.Label(), string(b.SchoolYear), string(b.EntryYear), b.ActualFees.String(),
			yesNo(b.Enrolled), yesNo(b.Retained), c.MaxAmount.String(), c.Claimable.String(),
			yesNo(c.Billable), flagReasons(c.Flags),
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func writeRows(out *csv.Writer, rows [][]string) error {
	for _, row := range rows {
		if err := out.Write(row); err != nil {
			return err
		}
	}
	return nil
}

func flagReasons(flags []Flag) string {
	parts := make([]string, 0, len(flags))
	for _, f := range flags {
		parts = append(parts, string(f.Severity)+": "+f.Message)
	}
	return joinList(parts)
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
