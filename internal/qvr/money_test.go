package qvr

import (
	"encoding/json"
	"testing"
)

// Misleading-way #1 (money): a peso amount must be exact centavos, the comma
// must only group thousands, and whatever the tool writes into a form must read
// back through the same parser unchanged.

func TestParsePesosGoodForms(t *testing.T) {
	cases := map[string]Pesos{
		"":            0,
		"0":           0,
		"22500":       2250000,
		"22,500":      2250000,
		"22,500.00":   2250000,
		"22500.50":    2250050,
		"1,234,567":   123456700,
		"100,000":     10000000,
		"₱20,000.00":  2000000,
		"PHP 17,500":  1750000,
		"php17500.5":  1750050,
		"9000.9":      900090,
		" 13,000.00 ": 1300000,
	}
	for in, want := range cases {
		got, err := ParsePesos(in)
		if err != nil {
			t.Errorf("ParsePesos(%q) errored: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("ParsePesos(%q) = %d centavos, want %d", in, got, want)
		}
	}
}

func TestParsePesosRejectsMalformed(t *testing.T) {
	// The 2026-11-28 comma traps: a decimal comma, an Indian grouping and a
	// misplaced group must all be refused, not silently reshaped.
	bad := []string{
		"80,50",       // decimal comma -> must NOT become 8,050
		"1,00,000",    // Indian grouping -> must NOT become 100,000
		"1,5",         // misplaced group
		"12,34,567",   // mixed grouping
		"22,5000",     // group of four
		"22500.555",   // three decimal places
		"1.2.3",       // two decimal points
		"abc",         // not a number
		"12,,500",     // empty group
		"-",           // lone sign
		"1,000,00.00", // trailing short group
	}
	for _, in := range bad {
		if got, err := ParsePesos(in); err == nil {
			t.Errorf("ParsePesos(%q) accepted and returned %d centavos; want an error", in, got)
		}
	}
}

func TestPesosStringRoundTrips(t *testing.T) {
	// Every value the tool prints into a field must parse straight back.
	for _, c := range []Pesos{0, 50, 900090, 2250000, 123456700, 1750050, 10000000} {
		s := c.String()
		back, err := ParsePesos(s)
		if err != nil {
			t.Fatalf("String()=%q from %d did not re-parse: %v", s, c, err)
		}
		if back != c {
			t.Errorf("round trip of %d went out as %q and came back %d", c, s, back)
		}
	}
}

func TestPesosStringFormat(t *testing.T) {
	cases := map[Pesos]string{
		0:         "0.00",
		50:        "0.50",
		900090:    "9,000.90",
		2250000:   "22,500.00",
		123456700: "1,234,567.00",
		-2250000:  "-22,500.00",
	}
	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("Pesos(%d).String() = %q, want %q", in, got, want)
		}
	}
}

func TestLower(t *testing.T) {
	if Lower(2000000, 2250000) != 2000000 {
		t.Error("Lower should pick the smaller amount")
	}
	if Lower(2500000, 2250000) != 2250000 {
		t.Error("Lower should pick the smaller amount when the first is larger")
	}
	if Lower(2250000, 2250000) != 2250000 {
		t.Error("Lower of two equal amounts is that amount")
	}
}

func TestPesosJSONIsCentavos(t *testing.T) {
	raw, err := json.Marshal(Pesos(2250000))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "2250000" {
		t.Errorf("Pesos marshalled as %s, want the integer 2250000", raw)
	}
	var p Pesos
	if err := json.Unmarshal([]byte("2250000"), &p); err != nil || p != 2250000 {
		t.Errorf("unmarshal of centavos gave %d, %v", p, err)
	}
	// A decimal in the data file is a float and must be refused.
	if err := json.Unmarshal([]byte("22500.00"), &p); err == nil {
		t.Error("unmarshal accepted a decimal amount; money must be whole centavos")
	}
	// A hand-edited peso string is accepted.
	if err := json.Unmarshal([]byte(`"22,500.00"`), &p); err != nil || p != 2250000 {
		t.Errorf("unmarshal of a peso string gave %d, %v", p, err)
	}
}
