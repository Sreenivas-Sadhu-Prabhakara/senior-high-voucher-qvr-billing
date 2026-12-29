package qvr

import (
	"fmt"
	"sort"
	"strings"
)

// School is who the roster belongs to. It is shown only back to the operator
// and nothing about it leaves the machine.
type School struct {
	Name          string   `json:"name"`
	DepEdSchoolID string   `json:"depedSchoolId"`
	Location      Location `json:"location"`
	Note          string   `json:"note"`
}

// Register is the whole data file: the school, the editable rate table, the
// billing periods and the beneficiary roster.
//
// No running total of anything is stored. Every total is derived by pricing the
// roster afresh, so a correction can never leave a stale sum behind.
type Register struct {
	School        School          `json:"school"`
	Rates         []RateLine      `json:"rates"`
	Periods       []BillingPeriod `json:"periods"`
	Beneficiaries []Beneficiary   `json:"beneficiaries"`
	Seq           int             `json:"seq"`
}

// New starts an empty roster with the seeded (unconfirmed) rate table and
// billing periods, and no beneficiaries.
func New() *Register {
	return &Register{
		School:        School{Location: Elsewhere},
		Rates:         SeedRates(),
		Periods:       SeedPeriods(),
		Beneficiaries: []Beneficiary{},
	}
}

// Normalise cleans every record after loading or before saving.
func (r *Register) Normalise() {
	if r.Beneficiaries == nil {
		r.Beneficiaries = []Beneficiary{}
	}
	if r.Rates == nil {
		r.Rates = []RateLine{}
	}
	if r.Periods == nil {
		r.Periods = []BillingPeriod{}
	}
	for i := range r.Beneficiaries {
		r.Beneficiaries[i].normalise()
	}
	for i := range r.Rates {
		r.Rates[i].normalise()
	}
	for i := range r.Periods {
		r.Periods[i].normalise()
	}
}

// ---------- beneficiaries ----------

// PutBeneficiary adds or updates a beneficiary. A blank ID means a new
// beneficiary and gets the next sequential id; an existing ID updates in place.
func (r *Register) PutBeneficiary(b Beneficiary) (Beneficiary, error) {
	b.normalise()
	if err := b.Validate(); err != nil {
		return Beneficiary{}, err
	}
	if b.ID == "" {
		if len(r.Beneficiaries) >= MaxBeneficiaries {
			return Beneficiary{}, fmt.Errorf("the roster already holds the most this tool keeps (%d)", MaxBeneficiaries)
		}
		r.Seq++
		b.ID = fmt.Sprintf("b%d", r.Seq)
		r.Beneficiaries = append(r.Beneficiaries, b)
		return b, nil
	}
	for i := range r.Beneficiaries {
		if r.Beneficiaries[i].ID == b.ID {
			r.Beneficiaries[i] = b
			return b, nil
		}
	}
	return Beneficiary{}, fmt.Errorf("no beneficiary with id %q to update", b.ID)
}

// RemoveBeneficiary drops a beneficiary by id.
func (r *Register) RemoveBeneficiary(id string) bool {
	for i := range r.Beneficiaries {
		if r.Beneficiaries[i].ID == id {
			r.Beneficiaries = append(r.Beneficiaries[:i], r.Beneficiaries[i+1:]...)
			return true
		}
	}
	return false
}

// ---------- rates ----------

// PutRate adds or updates a rate line.
func (r *Register) PutRate(line RateLine) (RateLine, error) {
	line.normalise()
	if err := line.Validate(); err != nil {
		return RateLine{}, err
	}
	for i := range r.Rates {
		if r.Rates[i].ID == line.ID {
			r.Rates[i] = line
			return line, nil
		}
	}
	r.Rates = append(r.Rates, line)
	return line, nil
}

// RemoveRate drops a rate line by id.
func (r *Register) RemoveRate(id string) bool {
	for i := range r.Rates {
		if r.Rates[i].ID == id {
			r.Rates = append(r.Rates[:i], r.Rates[i+1:]...)
			return true
		}
	}
	return false
}

// SetRateConfirmed marks a rate line confirmed or not by the operator.
func (r *Register) SetRateConfirmed(id string, confirmed bool) error {
	for i := range r.Rates {
		if r.Rates[i].ID == id {
			r.Rates[i].Confirmed = confirmed
			return nil
		}
	}
	return fmt.Errorf("no rate line with id %q", id)
}

// ---------- periods ----------

// PutPeriod adds or updates a billing period.
func (r *Register) PutPeriod(p BillingPeriod) (BillingPeriod, error) {
	p.normalise()
	if err := p.Validate(); err != nil {
		return BillingPeriod{}, err
	}
	for i := range r.Periods {
		if r.Periods[i].ID == p.ID {
			r.Periods[i] = p
			return p, nil
		}
	}
	r.Periods = append(r.Periods, p)
	return p, nil
}

// RemovePeriod drops a billing period by id.
func (r *Register) RemovePeriod(id string) bool {
	for i := range r.Periods {
		if r.Periods[i].ID == id {
			r.Periods = append(r.Periods[:i], r.Periods[i+1:]...)
			return true
		}
	}
	return false
}

// SetPeriodConfirmed marks a period's deadlines confirmed or not.
func (r *Register) SetPeriodConfirmed(id string, confirmed bool) error {
	for i := range r.Periods {
		if r.Periods[i].ID == id {
			r.Periods[i].Confirmed = confirmed
			return nil
		}
	}
	return fmt.Errorf("no billing period with id %q", id)
}

// Period returns a period by id.
func (r *Register) Period(id string) (BillingPeriod, bool) {
	for _, p := range r.Periods {
		if p.ID == id {
			return p, true
		}
	}
	return BillingPeriod{}, false
}

// ---------- claims ----------

// Claim prices one beneficiary, with its look-alikes across the whole roster.
func (r *Register) Claim(b Beneficiary) Claim {
	return ClaimFor(b, r.Rates, lookAlikesFor(b, r.Beneficiaries))
}

// Claims prices every beneficiary matching a filter, worst first (rejected
// before billable). An empty program or school year matches all.
func (r *Register) Claims(program Program, sy SchoolYear) []Claim {
	out := []Claim{}
	for _, b := range r.Beneficiaries {
		if program != "" && b.Program != program {
			continue
		}
		if sy != "" && b.SchoolYear.Norm() != sy.Norm() {
			continue
		}
		out = append(out, r.Claim(b))
	}
	sort.SliceStable(out, func(i, j int) bool {
		// Not billable first, then by name, so the problems are read first.
		if out[i].Billable != out[j].Billable {
			return !out[i].Billable
		}
		return out[i].Beneficiary.DisplayName() < out[j].Beneficiary.DisplayName()
	})
	return out
}

// Summary totals a set of claims. The billable total sums claimable over the
// billable claims only; it never includes a beneficiary that cannot be priced.
type Summary struct {
	Count       int   `json:"count"`
	Billable    int   `json:"billable"`
	NotBillable int   `json:"notBillable"`
	CannotPrice int   `json:"cannotPrice"`
	Total       Pesos `json:"total"`
	// Draft is true when the packet cannot be treated as final: a billable
	// claim rests on a rate the operator has not confirmed. DraftReasons says
	// why.
	Draft        bool     `json:"draft"`
	DraftReasons []string `json:"draftReasons"`
}

// Summarise totals a set of claims.
func Summarise(claims []Claim) Summary {
	s := Summary{Count: len(claims), DraftReasons: []string{}}
	unconfirmed := map[string]bool{}
	for _, c := range claims {
		if c.Billable {
			s.Billable++
			s.Total += c.Claimable
			if !c.RateConfirmed {
				s.Draft = true
				if c.RateLineID != "" {
					unconfirmed[c.RateLineID] = true
				}
			}
		} else {
			s.NotBillable++
			if !c.Priceable {
				s.CannotPrice++
			}
		}
	}
	if len(unconfirmed) > 0 {
		ids := make([]string, 0, len(unconfirmed))
		for id := range unconfirmed {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		s.DraftReasons = append(s.DraftReasons,
			"amounts not yet confirmed against the current DepEd order: "+strings.Join(ids, ", "))
	}
	return s
}
