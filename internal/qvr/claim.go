package qvr

import "fmt"

// The claimable amount is the lower of the school's actual total fees and the
// voucher or ESC maximum for the pupil's programme, school year, category and
// location — "whichever is lower", under DO 011 s. 2026. Getting that
// comparison wrong over-claims (rejected, or worse) or shorts the school.
//
// A claim is never silently zero. If no rate is loaded for the combination, or
// the fees were never entered, the claim is marked NOT priceable and the
// beneficiary is listed as one that cannot be billed yet — it is never added to
// the billable total as ₱0, because a zero that reads as a clean claim is the
// most dangerous mistake this tool could make.

// Severity of a flag.
type Severity string

const (
	// Reject means the beneficiary would be rejected or cannot be billed, and
	// is excluded from the billable total.
	Reject Severity = "reject"
	// Warn means check this before filing; it does not by itself exclude.
	Warn Severity = "warn"
)

// Flag is one reason a beneficiary needs attention, with the rule behind it
// where there is one.
type Flag struct {
	Code     string   `json:"code"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
	Rule     string   `json:"rule"`
}

// Claim is the computed billing position for one beneficiary.
type Claim struct {
	Beneficiary Beneficiary `json:"beneficiary"`

	MaxAmount  Pesos      `json:"maxAmount"`
	MaxStatus  RateStatus `json:"maxStatus"`
	RateLineID string     `json:"rateLineId"`
	// RateConfirmed is whether the operator has confirmed the amount used.
	RateConfirmed bool `json:"rateConfirmed"`
	// RateYear is the school year whose rate priced the claim, and whether it
	// came from the pupil's Grade 7 entry year (ESC) rather than the billing
	// year.
	RateYear      SchoolYear `json:"rateYear"`
	RateFromEntry bool       `json:"rateFromEntry"`

	Priceable bool  `json:"priceable"`
	Claimable Pesos `json:"claimable"`

	Flags      []Flag      `json:"flags"`
	LookAlikes []LookAlike `json:"lookAlikes"`
	// Billable is true only when the beneficiary is enrolled, retained,
	// fully documented and priceable, with no rejecting flag. The billable
	// total sums these and only these.
	Billable bool `json:"billable"`
}

// ClaimFor prices one beneficiary against the rate table and lists every reason
// it would be rejected or cannot be billed yet.
func ClaimFor(b Beneficiary, rates []RateLine, lookAlikes []LookAlike) Claim {
	c := Claim{Beneficiary: b, Flags: []Flag{}, LookAlikes: lookAlikes}

	ry, fromEntry := b.rateYear()
	look := lookupRate(rates, b.Program, ry, b.Category, b.Location)
	c.MaxAmount = look.Amount
	c.MaxStatus = look.Status
	c.RateLineID = look.LineID
	c.RateConfirmed = look.Confirmed
	c.RateYear = ry
	c.RateFromEntry = fromEntry

	add := func(code string, sev Severity, msg, rule string) {
		c.Flags = append(c.Flags, Flag{Code: code, Severity: sev, Message: msg, Rule: rule})
	}

	// Eligibility of the pupil.
	if !b.Enrolled {
		add("not-enrolled", Reject, "Not recorded as enrolled for this billing period; an unenrolled grantee cannot be billed.", "")
	}
	if !b.Retained {
		add("not-retained", Reject, "Not retained at the billing cut-off. A grantee who dropped out is not billable for the period they left; do not carry them.", "GASTPE billing rests on enrolment and retention evidence")
	}
	if missing := b.missingDocs(); len(missing) > 0 {
		add("missing-documents", Reject,
			fmt.Sprintf("Documentation incomplete — missing: %s. PEAC/DepEd would reject the claim.", joinList(missing)), "")
	}

	// Pricing.
	switch look.Status {
	case RateMissing:
		add("no-rate", Reject,
			fmt.Sprintf("No %s maximum is loaded in this tool for %s, category %s, %s. The claim CANNOT be priced — supply the amount under Rates. It is not zero.",
				b.Program.Label(), ry.orUnset(), orDash(b.Category), b.Location.Label()),
			"DO 011 s. 2026 sets the maximum by school year, location and category")
	case RateAmbiguous:
		add("ambiguous-rate", Reject,
			fmt.Sprintf("More than one rate line matches %s, %s, category %s. Fix the rate table before billing.",
				b.Program.Label(), ry.orUnset(), orDash(b.Category)), "")
	}

	feesEntered := b.ActualFees > 0
	if !feesEntered {
		add("no-fees", Reject, "The school's actual total fees were not entered, so the claim cannot be priced (it is the lower of the fees and the maximum).", "")
	}

	c.Priceable = look.Status == RateFound && feesEntered
	if c.Priceable {
		c.Claimable = Lower(b.ActualFees, c.MaxAmount)
		if b.ActualFees > c.MaxAmount {
			add("capped", Warn,
				fmt.Sprintf("Fees %s exceed the %s maximum %s; the claim is capped at the maximum and the school bears the %s difference.",
					b.ActualFees.String(), b.Program.Label(), c.MaxAmount.String(), (b.ActualFees-c.MaxAmount).String()),
				"The school is paid its actual fees or the maximum, whichever is lower (DO 011 s. 2026)")
		}
		if !c.RateConfirmed {
			add("unconfirmed-rate", Warn,
				"The maximum used has not been confirmed against the current DepEd order; any packet is DRAFT until it is.", "")
		}
		if fromEntry {
			add("esc-entry-rate", Warn,
				fmt.Sprintf("ESC rate taken from the pupil's Grade 7 entry year %s, not the billing year — confirm this is the rate that applies.", ry),
				"The ESC grant is fixed at the pupil's Grade 7 entry year")
		} else if b.Program == ESC {
			add("esc-no-entry-year", Warn,
				"No Grade 7 entry year recorded, so the billing year's ESC rate was used. The ESC rate is fixed at entry — record the entry year to be sure.",
				"The ESC grant is fixed at the pupil's Grade 7 entry year")
		}
	}

	if len(lookAlikes) > 0 {
		reason := lookAlikes[0].Reason
		add("look-alike", Warn,
			fmt.Sprintf("Looks like %d other roster entr%s (%s). Check this is not the same pupil billed twice.",
				len(lookAlikes), plural(len(lookAlikes), "y", "ies"), reason), "")
	}

	c.Billable = c.Priceable && !hasReject(c.Flags)
	return c
}

func hasReject(flags []Flag) bool {
	for _, f := range flags {
		if f.Severity == Reject {
			return true
		}
	}
	return false
}

func joinList(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += "; "
		}
		out += s
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func (sy SchoolYear) orUnset() string {
	if sy == "" {
		return "(no school year)"
	}
	return string(sy)
}
