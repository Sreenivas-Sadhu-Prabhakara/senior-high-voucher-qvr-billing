package qvr

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Pesos is an amount of Philippine money held as an exact whole number of
// centavos. Government subsidy money is reconciled to the centavo, so it is
// never a binary float: 22,500.00 is stored as 2250000 and never as a value a
// float cannot represent. Every amount in this tool is a Pesos.
//
// The claimable amount is the lower of two exact figures, so no rounding is
// applied anywhere in the arithmetic. Parsing a typed amount is the only place
// a fraction of a centavo could arise, and that is refused rather than rounded.
type Pesos int64

// MaxPesos caps a typed amount at one hundred million pesos, far beyond any
// one pupil's annual fees and small enough that a slipped digit is caught
// rather than stored.
const MaxPesos Pesos = 100_000_000_00

// Centavos is the raw value, used by callers that need the integer.
func (p Pesos) Centavos() int64 { return int64(p) }

// Lower returns the smaller of two amounts. The claim is always the lower of
// the actual school fees and the voucher or ESC maximum, so this is the one
// operation the pricing rule turns on.
func Lower(a, b Pesos) Pesos {
	if a < b {
		return a
	}
	return b
}

// String renders the amount with an international thousands separator and two
// decimal places, e.g. 2250000 -> "22,500.00". A value the tool writes into a
// form field is written through this, and it must read back through ParsePesos
// unchanged, so the two are tested together.
func (p Pesos) String() string {
	neg := p < 0
	n := int64(p)
	if neg {
		n = -n
	}
	whole := n / 100
	frac := n % 100

	// Group the whole part in threes from the right (international grouping).
	digits := fmt.Sprintf("%d", whole)
	var grouped strings.Builder
	lead := len(digits) % 3
	if lead == 0 {
		lead = 3
	}
	grouped.WriteString(digits[:lead])
	for i := lead; i < len(digits); i += 3 {
		grouped.WriteByte(',')
		grouped.WriteString(digits[i : i+3])
	}

	sign := ""
	if neg {
		sign = "-"
	}
	return fmt.Sprintf("%s%s.%02d", sign, grouped.String(), frac)
}

// ParsePesos reads a typed peso amount into exact centavos.
//
// It accepts a leading ₱ or "PHP", an optional international thousands grouping
// (commas every three digits, 1,234,567), and up to two decimal places after a
// decimal point. It refuses anything else — a decimal comma (80,50), an Indian
// grouping (1,00,000), a misplaced group (1,5 or 12,34,567) and three or more
// decimal places — with a message naming what was typed, rather than silently
// stripping characters and turning 1,5 into 15. An empty string is zero, which
// the caller treats as "not entered".
func ParsePesos(raw string) (Pesos, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₱")
	if up := strings.ToUpper(s); strings.HasPrefix(up, "PHP") {
		s = strings.TrimSpace(s[3:])
	}
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, nil
	}

	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}

	whole := s
	frac := ""
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		whole = s[:dot]
		frac = s[dot+1:]
		if strings.ContainsRune(frac, '.') {
			return 0, fmt.Errorf("%q has more than one decimal point", raw)
		}
	}
	if whole == "" {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}

	// Validate the grouping of the whole part. Commas, if present, must appear
	// as a well-formed international thousands separator: the first group is one
	// to three digits, every later group is exactly three.
	if err := checkGrouping(whole, raw); err != nil {
		return 0, err
	}
	digits := strings.ReplaceAll(whole, ",", "")
	if digits == "" || !allDigits(digits) {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}

	// The fractional part is centavos: zero, one or two digits, no grouping.
	if frac != "" {
		if !allDigits(frac) {
			return 0, fmt.Errorf("%q is not an amount", raw)
		}
		if len(frac) > 2 {
			return 0, fmt.Errorf("%q has more than two decimal places; peso amounts go to the centavo", raw)
		}
	}
	for len(frac) < 2 {
		frac += "0"
	}

	var pesos, centavos int64
	if _, err := fmt.Sscanf(digits, "%d", &pesos); err != nil {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if _, err := fmt.Sscanf(frac, "%d", &centavos); err != nil {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}

	total := pesos*100 + centavos
	if total/100 != pesos { // overflow guard before the cap check
		return 0, fmt.Errorf("%q is too large", raw)
	}
	value := Pesos(total)
	if neg {
		value = -value
	}
	if value > MaxPesos || value < -MaxPesos {
		return 0, fmt.Errorf("%q is larger than this tool will accept", raw)
	}
	return value, nil
}

// checkGrouping rejects a comma used as anything but a well-formed
// international thousands separator.
func checkGrouping(whole, raw string) error {
	if !strings.Contains(whole, ",") {
		return nil
	}
	groups := strings.Split(whole, ",")
	for i, g := range groups {
		if g == "" || !allDigits(g) {
			return fmt.Errorf("%q is not an amount; a comma may only group thousands as 1,234,567", raw)
		}
		if i == 0 {
			if len(g) < 1 || len(g) > 3 {
				return fmt.Errorf("%q has a misplaced comma; group thousands as 1,234,567", raw)
			}
		} else if len(g) != 3 {
			return fmt.Errorf("%q has a misplaced comma; group thousands as 1,234,567", raw)
		}
	}
	return nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// MarshalJSON writes the amount as a whole number of centavos, so the data
// file is exact and unambiguous and never carries a float.
func (p Pesos) MarshalJSON() ([]byte, error) { return json.Marshal(int64(p)) }

// UnmarshalJSON reads centavos as a number, and also a peso string for a file
// edited by hand.
func (p *Pesos) UnmarshalJSON(raw []byte) error {
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		if strings.ContainsAny(n.String(), ".eE") {
			return errors.New("an amount in the data file must be a whole number of centavos, not a decimal")
		}
		v, err := n.Int64()
		if err != nil {
			return fmt.Errorf("could not read an amount from %s", string(raw))
		}
		*p = Pesos(v)
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("could not read an amount from %s", string(raw))
	}
	parsed, err := ParsePesos(s)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}
