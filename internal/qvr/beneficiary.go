package qvr

import (
	"fmt"
	"strings"
)

// Caps keep a slipped digit or a pasted document out of the data file.
const (
	// MaxBeneficiaries caps the roster. A GASTPE school has hundreds of
	// grantees, not millions; the cap stops a broken edit from filling the disk.
	MaxBeneficiaries = 20000
	// MaxTextLen caps every free-text field.
	MaxTextLen = 300
	// MaxDocItems caps one beneficiary's document checklist.
	MaxDocItems = 40
)

// DocItem is one piece of documentation PEAC/DepEd would expect for a
// beneficiary, and whether the school has it in hand. The names are a working
// checklist the operator edits — this tool does not ship the prescribed
// document list of any DepEd order, and says so.
type DocItem struct {
	Name    string `json:"name"`
	Present bool   `json:"present"`
}

// Beneficiary is one ESC grantee or SHS voucher recipient on the roster, for
// one billing school year.
//
// The LRN and the pupil's name are personal data about a minor. They stay in
// the local data file, are shown only back to the operator, and never appear in
// a log line or an exported filename.
type Beneficiary struct {
	ID      string  `json:"id"`
	Program Program `json:"program"`

	LRN       string `json:"lrn"` // Learner Reference Number
	LastName  string `json:"lastName"`
	FirstName string `json:"firstName"`

	GradeLevel string   `json:"gradeLevel"`
	Category   string   `json:"category"` // A–E under DO 011 s. 2026
	Location   Location `json:"location"`

	// SchoolYear is the year being billed.
	SchoolYear SchoolYear `json:"schoolYear"`
	// EntryYear is the school year the pupil entered Grade 7. For an ESC
	// grantee it fixes which ESC rate applies — the rate is set at entry, not
	// at the current year. Left blank, the billing year's rate is used and the
	// claim is flagged to check.
	EntryYear SchoolYear `json:"entryYear"`

	// ActualFees is the school's actual total fees for the pupil for the year.
	// The claim is the lower of this and the voucher/ESC maximum, so a fee that
	// was never entered (zero) cannot be priced.
	ActualFees Pesos `json:"actualFees"`

	Enrolled bool `json:"enrolled"` // enrolled for this billing period
	Retained bool `json:"retained"` // still in attendance at the billing cut-off

	Documents []DocItem `json:"documents"`
	Notes     string    `json:"notes"`
}

// DisplayName is "Last, First", or whichever part is present.
func (b Beneficiary) DisplayName() string {
	last := strings.TrimSpace(b.LastName)
	first := strings.TrimSpace(b.FirstName)
	switch {
	case last != "" && first != "":
		return last + ", " + first
	case last != "":
		return last
	case first != "":
		return first
	default:
		return "(no name)"
	}
}

// missingDocs lists the documents not yet in hand.
func (b Beneficiary) missingDocs() []string {
	var out []string
	for _, d := range b.Documents {
		if !d.Present {
			out = append(out, d.Name)
		}
	}
	return out
}

// rateYear is the school year whose rate prices this beneficiary: the entry
// year for an ESC grantee who recorded one, otherwise the billing year.
func (b Beneficiary) rateYear() (sy SchoolYear, fromEntry bool) {
	if b.Program == ESC && b.EntryYear.Valid() {
		return b.EntryYear.Norm(), true
	}
	return b.SchoolYear.Norm(), false
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > MaxTextLen {
		return s[:MaxTextLen]
	}
	return s
}

// normalise cleans a beneficiary for storage.
func (b *Beneficiary) normalise() {
	b.LRN = clip(b.LRN)
	b.LastName = clip(b.LastName)
	b.FirstName = clip(b.FirstName)
	b.GradeLevel = clip(b.GradeLevel)
	b.Category = strings.ToUpper(clip(b.Category))
	b.Notes = clip(b.Notes)
	b.SchoolYear = b.SchoolYear.Norm()
	b.EntryYear = b.EntryYear.Norm()
	if b.Documents == nil {
		b.Documents = []DocItem{}
	}
	for i := range b.Documents {
		b.Documents[i].Name = clip(b.Documents[i].Name)
	}
}

// Validate checks a beneficiary before it is stored.
func (b Beneficiary) Validate() error {
	if _, err := ParseProgram(string(b.Program)); err != nil {
		return err
	}
	if _, err := ParseLocation(string(b.Location)); err != nil {
		return err
	}
	if strings.TrimSpace(b.LastName) == "" && strings.TrimSpace(b.FirstName) == "" {
		return fmt.Errorf("a grantee needs a name")
	}
	if !b.SchoolYear.Valid() {
		return fmt.Errorf("%q is not a school year written as 2026-2027", b.SchoolYear)
	}
	if b.EntryYear != "" && !b.EntryYear.Valid() {
		return fmt.Errorf("%q is not a school year written as 2026-2027", b.EntryYear)
	}
	if b.ActualFees < 0 {
		return fmt.Errorf("the school fees cannot be negative")
	}
	if b.ActualFees > MaxPesos {
		return fmt.Errorf("the school fees are larger than this tool will accept")
	}
	if len(b.Documents) > MaxDocItems {
		return fmt.Errorf("a beneficiary cannot carry more than %d documents", MaxDocItems)
	}
	return nil
}

// DefaultDocuments is a working document checklist for a new beneficiary. It is
// this tool's own list of the kinds of evidence a billing/liquidation packet
// usually rests on — NOT the prescribed document list of any DepEd order. The
// operator edits it to match what PEAC actually asks of them.
func DefaultDocuments(p Program) []DocItem {
	names := []string{
		"Enrolment / registration record for the school year",
		"Proof of retention / attendance at the billing cut-off",
	}
	switch p {
	case Voucher:
		names = append(names, "QVR (Qualified Voucher Recipient) certificate")
	case ESC:
		names = append(names, "ESC certificate / ESC-GA number")
	}
	names = append(names, "Signed billing / liquidation form")
	out := make([]DocItem, 0, len(names))
	for _, n := range names {
		out = append(out, DocItem{Name: n})
	}
	return out
}
