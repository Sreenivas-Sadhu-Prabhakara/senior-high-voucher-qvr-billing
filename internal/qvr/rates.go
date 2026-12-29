package qvr

import (
	"fmt"
	"strings"
)

// This file is the ONE place the voucher and ESC maximum amounts live. Every
// figure is editable inside the tool, each carries the source it was taken from
// and the school year it is effective for, and every one ships UNCONFIRMED: the
// operator must tick it against the current DepEd order before a billing packet
// built on it stops being stamped DRAFT.
//
// The amounts below were taken on 22 December 2026 from a school guide quoting
// DepEd Order 011 s. 2026 (the revised E-GASTPE guidelines) and a news report
// on the incoming-Grade-7 ESC increase. They are NOT a published table and the
// category letters changed meaning under DO 011 s. 2026, so an amount here is a
// starting point to be checked, never an authority.

// RateLine is one maximum-amount rule: a programme, a school year, the
// categories it applies to, and the ceiling for each location band.
type RateLine struct {
	ID         string     `json:"id"`
	Program    Program    `json:"program"`
	SchoolYear SchoolYear `json:"schoolYear"`
	// Categories are the beneficiary categories this line prices. Empty means
	// it applies to every category (the ESC grant is not split by category in
	// the sources we have). Letters are stored upper case.
	Categories []string `json:"categories"`
	// GradeNote is free text shown to the operator, e.g. "incoming Grade 7".
	GradeNote string `json:"gradeNote"`

	NCR       Pesos `json:"ncr"`
	HUC       Pesos `json:"huc"`
	Elsewhere Pesos `json:"elsewhere"`

	Source        string `json:"source"`
	EffectiveNote string `json:"effectiveNote"`
	// Confirmed is set by the operator once they have checked the amounts
	// against the current DepEd order. An unconfirmed line keeps any packet
	// built on it stamped DRAFT and un-fileable.
	Confirmed bool `json:"confirmed"`
}

// Amount returns the maximum for a location band.
func (l RateLine) Amount(loc Location) Pesos {
	switch loc {
	case NCR:
		return l.NCR
	case HUC:
		return l.HUC
	default:
		return l.Elsewhere
	}
}

// coversCategory reports whether this line prices a given category.
func (l RateLine) coversCategory(category string) bool {
	if len(l.Categories) == 0 {
		return true
	}
	want := strings.ToUpper(strings.TrimSpace(category))
	for _, c := range l.Categories {
		if strings.ToUpper(strings.TrimSpace(c)) == want {
			return true
		}
	}
	return false
}

// normalise cleans a rate line for storage: a trimmed, upper-cased category
// list and a normalised school year.
func (l *RateLine) normalise() {
	l.SchoolYear = l.SchoolYear.Norm()
	cats := l.Categories[:0]
	for _, c := range l.Categories {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c != "" {
			cats = append(cats, c)
		}
	}
	l.Categories = cats
	if l.ID == "" {
		l.ID = rateID(l.Program, l.SchoolYear, l.Categories)
	}
}

// Validate checks a rate line is usable.
func (l RateLine) Validate() error {
	if _, err := ParseProgram(string(l.Program)); err != nil {
		return err
	}
	if !l.SchoolYear.Valid() {
		return fmt.Errorf("%q is not a school year written as 2026-2027", l.SchoolYear)
	}
	for _, c := range l.Categories {
		if len(strings.TrimSpace(c)) == 0 {
			return fmt.Errorf("a category cannot be blank")
		}
	}
	for _, amt := range []Pesos{l.NCR, l.HUC, l.Elsewhere} {
		if amt < 0 {
			return fmt.Errorf("a maximum amount cannot be negative")
		}
		if amt > MaxPesos {
			return fmt.Errorf("a maximum amount is larger than this tool will accept")
		}
	}
	return nil
}

func rateID(p Program, sy SchoolYear, cats []string) string {
	cat := strings.Join(cats, "")
	if cat == "" {
		cat = "all"
	}
	return fmt.Sprintf("%s-%s-%s", p, sy.Norm(), strings.ToLower(cat))
}

// RateStatus is the outcome of looking a rate up.
type RateStatus string

const (
	// RateFound means exactly one line priced the beneficiary.
	RateFound RateStatus = "found"
	// RateMissing means no line matched — the amount is NOT zero, it is
	// unknown, and the beneficiary cannot be priced until one is supplied.
	RateMissing RateStatus = "missing"
	// RateAmbiguous means more than one line matched and the table must be
	// fixed before any amount can be trusted.
	RateAmbiguous RateStatus = "ambiguous"
)

// RateLookup is the result of pricing one beneficiary against the table.
type RateLookup struct {
	Status     RateStatus
	Amount     Pesos
	LineID     string
	Confirmed  bool
	SchoolYear SchoolYear
	// Matches is how many lines matched, so an ambiguous result can say how
	// many.
	Matches int
}

// lookupRate finds the single line that prices (program, schoolYear, category)
// and returns its amount for the location. It never guesses: no match is
// RateMissing, more than one is RateAmbiguous.
func lookupRate(lines []RateLine, program Program, sy SchoolYear, category string, loc Location) RateLookup {
	out := RateLookup{Status: RateMissing, SchoolYear: sy.Norm()}
	for i := range lines {
		l := lines[i]
		if l.Program != program {
			continue
		}
		if l.SchoolYear.Norm() != sy.Norm() {
			continue
		}
		if !l.coversCategory(category) {
			continue
		}
		out.Matches++
		if out.Matches == 1 {
			out.Amount = l.Amount(loc)
			out.LineID = l.ID
			out.Confirmed = l.Confirmed
		}
	}
	switch out.Matches {
	case 0:
		out.Status = RateMissing
		out.Amount = 0
		out.LineID = ""
		out.Confirmed = false
	case 1:
		out.Status = RateFound
	default:
		out.Status = RateAmbiguous
	}
	return out
}

// SeedRates is the starting table, every line unconfirmed. A new register
// ships these so it is not empty, but the operator must confirm each figure.
func SeedRates() []RateLine {
	const (
		shsGuide = "https://www.schoolfinderph.com/blog/shs-voucher-program-guide"
		g7News   = "https://tribune.net.ph/2026/11/14/grade-12-students-will-receive-18k-grant"
	)
	lines := []RateLine{
		{
			Program:       Voucher,
			SchoolYear:    "2026-2027",
			Categories:    []string{"A", "B", "C"},
			GradeNote:     "SHS voucher maximum, Categories A, B, C",
			NCR:           pesos(22500),
			HUC:           pesos(20000),
			Elsewhere:     pesos(17500),
			Source:        shsGuide,
			EffectiveNote: "School year 2026-2027 (DepEd Order 011 s. 2026, per school guide)",
		},
		{
			Program:       Voucher,
			SchoolYear:    "2026-2027",
			Categories:    []string{"D", "E"},
			GradeNote:     "SHS voucher maximum, Categories D, E",
			NCR:           pesos(18000),
			HUC:           pesos(16000),
			Elsewhere:     pesos(14000),
			Source:        shsGuide,
			EffectiveNote: "School year 2026-2027 (DepEd Order 011 s. 2026, per school guide)",
		},
		{
			Program:       ESC,
			SchoolYear:    "2026-2027",
			Categories:    nil,
			GradeNote:     "ESC grant, current rate (all categories)",
			NCR:           pesos(13000),
			HUC:           pesos(11000),
			Elsewhere:     pesos(9000),
			Source:        shsGuide,
			EffectiveNote: "School year 2026-2027 (DepEd Order 011 s. 2026, per school guide)",
		},
		{
			Program:       ESC,
			SchoolYear:    "2027-2028",
			Categories:    nil,
			GradeNote:     "ESC grant, incoming Grade 7",
			NCR:           pesos(17500),
			HUC:           pesos(14500),
			Elsewhere:     pesos(12000),
			Source:        g7News,
			EffectiveNote: "School year 2027-2028, incoming Grade 7 only (news report)",
		},
	}
	for i := range lines {
		lines[i].normalise()
	}
	return lines
}

// pesos builds a Pesos from a whole number of pesos, for the seeded literals.
func pesos(whole int64) Pesos { return Pesos(whole * 100) }
