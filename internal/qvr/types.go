package qvr

import (
	"fmt"
	"strconv"
	"strings"
)

// Program is the subsidy scheme a beneficiary is under. The GASTPE programme
// has two student streams, and they are priced from different tables on
// different school years, so they are kept apart. The letters are the values
// stored and sent; a label is shown. A select in the UI always carries an
// explicit value, and an unknown value is refused here rather than trusted.
type Program string

const (
	// ESC is the Education Service Contracting grant for junior high school
	// (Grades 7 to 10).
	ESC Program = "esc"
	// Voucher is the Senior High School (SHS) voucher for Grades 11 and 12.
	Voucher Program = "voucher"
)

// Label is the programme's name as a school would say it.
func (p Program) Label() string {
	switch p {
	case ESC:
		return "ESC grant (junior high, G7–G10)"
	case Voucher:
		return "SHS voucher (senior high, G11–G12)"
	default:
		return string(p)
	}
}

// ParseProgram validates a programme code.
func ParseProgram(raw string) (Program, error) {
	switch Program(strings.ToLower(strings.TrimSpace(raw))) {
	case ESC:
		return ESC, nil
	case Voucher:
		return Voucher, nil
	default:
		return "", fmt.Errorf("%q is not a programme: use esc or voucher", raw)
	}
}

// AllPrograms is every programme, for the UI to list.
func AllPrograms() []Program { return []Program{ESC, Voucher} }

// Location is the maximum-amount band a school falls in. The three bands are
// the ones the published voucher and ESC tables are quoted against.
type Location string

const (
	// NCR is Metro Manila (the National Capital Region).
	NCR Location = "ncr"
	// HUC is a highly urbanised city outside Metro Manila.
	HUC Location = "huc"
	// Elsewhere is every other city or municipality.
	Elsewhere Location = "elsewhere"
)

// Label is the band's name.
func (l Location) Label() string {
	switch l {
	case NCR:
		return "Metro Manila (NCR)"
	case HUC:
		return "Other highly urbanised city"
	case Elsewhere:
		return "Elsewhere"
	default:
		return string(l)
	}
}

// ParseLocation validates a location band.
func ParseLocation(raw string) (Location, error) {
	switch Location(strings.ToLower(strings.TrimSpace(raw))) {
	case NCR:
		return NCR, nil
	case HUC:
		return HUC, nil
	case Elsewhere:
		return Elsewhere, nil
	default:
		return "", fmt.Errorf("%q is not a location band: use ncr, huc or elsewhere", raw)
	}
}

// AllLocations is every band, for the UI to list.
func AllLocations() []Location { return []Location{NCR, HUC, Elsewhere} }

// SchoolYear is a GASTPE school year written "2026-2027". It is kept as a
// string because that is how DepEd writes it and how a rate line is keyed, and
// parsed only to validate it and to check a deadline belongs to it.
type SchoolYear string

// Years returns the two calendar years a school year spans, and whether the
// string is well formed. "2026-2027" -> 2026, 2027, true.
func (sy SchoolYear) Years() (start, end int, ok bool) {
	parts := strings.Split(strings.TrimSpace(string(sy)), "-")
	if len(parts) != 2 {
		return 0, 0, false
	}
	a, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	b, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	if b != a+1 || a < 2000 || a > 2100 {
		return 0, 0, false
	}
	return a, b, true
}

// Valid reports whether the school year is well formed.
func (sy SchoolYear) Valid() bool {
	_, _, ok := sy.Years()
	return ok
}

// Covers reports whether a calendar day could belong to this school year — its
// year is one of the two the school year spans. It is what stops last year's
// billing deadlines from being carried, unchanged, into a new school year: a
// deadline dated 2026 does not belong to school year 2027-2028.
func (sy SchoolYear) Covers(d Date) bool {
	start, end, ok := sy.Years()
	if !ok || d.Zero() {
		return false
	}
	return d.Year == start || d.Year == end
}

// Norm trims and standardises a school year string for storage and comparison.
func (sy SchoolYear) Norm() SchoolYear {
	start, end, ok := sy.Years()
	if !ok {
		return SchoolYear(strings.TrimSpace(string(sy)))
	}
	return SchoolYear(fmt.Sprintf("%d-%d", start, end))
}
