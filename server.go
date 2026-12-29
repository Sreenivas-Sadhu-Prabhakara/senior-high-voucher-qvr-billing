package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/senior-high-voucher-qvr-billing/internal/qvr"
)

// maxBodyBytes caps every request body.
const maxBodyBytes = 2 << 20 // 2 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no outbound request of any
// kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/claims", s.handleClaims)
	s.mux.HandleFunc("GET /api/packet.csv", s.handlePacket)
	s.mux.HandleFunc("GET /api/roster.csv", s.handleRoster)

	s.mux.HandleFunc("PUT /api/beneficiary", s.handlePutBeneficiary)
	s.mux.HandleFunc("DELETE /api/beneficiary", s.handleDeleteBeneficiary)

	s.mux.HandleFunc("PUT /api/school", s.handlePutSchool)

	s.mux.HandleFunc("PUT /api/rate", s.handlePutRate)
	s.mux.HandleFunc("DELETE /api/rate", s.handleDeleteRate)
	s.mux.HandleFunc("POST /api/rate/confirm", s.handleConfirmRate)

	s.mux.HandleFunc("PUT /api/period", s.handlePutPeriod)
	s.mux.HandleFunc("DELETE /api/period", s.handleDeletePeriod)
	s.mux.HandleFunc("POST /api/period/confirm", s.handleConfirmPeriod)
}

// ---------- reads ----------

type kv struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type stateResponse struct {
	Today       qvr.Date                 `json:"today"`
	DataFile    string                   `json:"dataFile"`
	School      qvr.School               `json:"school"`
	Rates       []qvr.RateLine           `json:"rates"`
	Periods     []qvr.BillingPeriod      `json:"periods"`
	Programs    []kv                     `json:"programs"`
	Locations   []kv                     `json:"locations"`
	SchoolYears []string                 `json:"schoolYears"`
	DefaultDocs map[string][]qvr.DocItem `json:"defaultDocs"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:    qvr.Today(),
		DataFile: s.store.Path(),
		DefaultDocs: map[string][]qvr.DocItem{
			string(qvr.ESC):     qvr.DefaultDocuments(qvr.ESC),
			string(qvr.Voucher): qvr.DefaultDocuments(qvr.Voucher),
		},
	}
	for _, p := range qvr.AllPrograms() {
		out.Programs = append(out.Programs, kv{Value: string(p), Label: p.Label()})
	}
	for _, l := range qvr.AllLocations() {
		out.Locations = append(out.Locations, kv{Value: string(l), Label: l.Label()})
	}

	years := map[string]bool{}
	s.store.Read(func(reg *qvr.Register) {
		out.School = reg.School
		out.Rates = append([]qvr.RateLine{}, reg.Rates...)
		out.Periods = append([]qvr.BillingPeriod{}, reg.Periods...)
		for _, l := range reg.Rates {
			years[string(l.SchoolYear)] = true
		}
		for _, p := range reg.Periods {
			years[string(p.SchoolYear)] = true
		}
		for _, b := range reg.Beneficiaries {
			if b.SchoolYear != "" {
				years[string(b.SchoolYear)] = true
			}
		}
	})
	out.SchoolYears = sortedKeys(years)
	writeJSON(w, http.StatusOK, out)
}

type claimsResponse struct {
	Program     string             `json:"program"`
	SchoolYear  string             `json:"schoolYear"`
	Period      *qvr.BillingPeriod `json:"period"`
	PeriodState qvr.DeadlineState  `json:"periodState"`
	AsOf        qvr.Date           `json:"asOf"`
	Claims      []qvr.Claim        `json:"claims"`
	Summary     qvr.Summary        `json:"summary"`
}

func (s *Server) handleClaims(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	asOf := qvr.Today()
	out := claimsResponse{AsOf: asOf, Claims: []qvr.Claim{}}

	var program qvr.Program
	var sy qvr.SchoolYear
	var fail error
	s.store.Read(func(reg *qvr.Register) {
		if id := strings.TrimSpace(q.Get("period")); id != "" {
			p, ok := reg.Period(id)
			if !ok {
				fail = fmt.Errorf("no billing period with id %q", id)
				return
			}
			out.Period = &p
			out.PeriodState = p.StateOn(asOf)
			program = p.Program
			sy = p.SchoolYear
		} else {
			if raw := strings.TrimSpace(q.Get("program")); raw != "" {
				parsed, err := qvr.ParseProgram(raw)
				if err != nil {
					fail = err
					return
				}
				program = parsed
			}
			sy = qvr.SchoolYear(strings.TrimSpace(q.Get("schoolYear")))
		}
		out.Claims = reg.Claims(program, sy)
	})
	if fail != nil {
		writeError(w, http.StatusBadRequest, fail)
		return
	}
	out.Program = string(program)
	out.SchoolYear = string(sy)
	out.Summary = qvr.Summarise(out.Claims)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePacket(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("period"))
	if id == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("a billing period is needed to assemble a packet"))
		return
	}
	var period qvr.BillingPeriod
	var claims []qvr.Claim
	var ok bool
	s.store.Read(func(reg *qvr.Register) {
		period, ok = reg.Period(id)
		if !ok {
			return
		}
		claims = reg.Claims(period.Program, period.SchoolYear)
	})
	if !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("no billing period with id %q", id))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	// The filename names the period, never a pupil.
	w.Header().Set("Content-Disposition", `attachment; filename="qvr-billing-packet.csv"`)
	_ = qvr.WritePacketCSV(w, period, claims, qvr.Today())
}

func (s *Server) handleRoster(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="qvr-roster.csv"`)
	s.store.Read(func(reg *qvr.Register) {
		_ = qvr.WriteRosterCSV(w, reg)
	})
}

// ---------- writes ----------

func (s *Server) handlePutBeneficiary(w http.ResponseWriter, r *http.Request) {
	var in qvr.Beneficiary
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved qvr.Beneficiary
	if err := s.store.Write(func(reg *qvr.Register) error {
		var err error
		saved, err = reg.PutBeneficiary(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var claim qvr.Claim
	s.store.Read(func(reg *qvr.Register) { claim = reg.Claim(saved) })
	writeJSON(w, http.StatusOK, claim)
}

func (s *Server) handleDeleteBeneficiary(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(reg *qvr.Register) error {
		if !reg.RemoveBeneficiary(id) {
			return fmt.Errorf("no beneficiary with id %q", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handlePutSchool(w http.ResponseWriter, r *http.Request) {
	var in qvr.School
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, err := qvr.ParseLocation(string(in.Location)); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *qvr.Register) error {
		reg.School = in
		reg.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutRate(w http.ResponseWriter, r *http.Request) {
	var in qvr.RateLine
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// A rate the operator edited is theirs now: it is no longer the seeded,
	// unconfirmed figure unless they say so, but confirming is a separate,
	// deliberate step, so an edit leaves Confirmed as sent.
	var saved qvr.RateLine
	if err := s.store.Write(func(reg *qvr.Register) error {
		var err error
		saved, err = reg.PutRate(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteRate(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(reg *qvr.Register) error {
		if !reg.RemoveRate(id) {
			return fmt.Errorf("no rate line with id %q", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handleConfirmRate(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("id"))
	confirmed := q.Get("confirmed") != "false"
	if err := s.store.Write(func(reg *qvr.Register) error {
		return reg.SetRateConfirmed(id, confirmed)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "confirmed": confirmed})
}

func (s *Server) handlePutPeriod(w http.ResponseWriter, r *http.Request) {
	var in qvr.BillingPeriod
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved qvr.BillingPeriod
	if err := s.store.Write(func(reg *qvr.Register) error {
		var err error
		saved, err = reg.PutPeriod(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeletePeriod(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err := s.store.Write(func(reg *qvr.Register) error {
		if !reg.RemovePeriod(id) {
			return fmt.Errorf("no billing period with id %q", id)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": id})
}

func (s *Server) handleConfirmPeriod(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("id"))
	confirmed := q.Get("confirmed") != "false"
	if err := s.store.Write(func(reg *qvr.Register) error {
		return reg.SetPeriodConfirmed(id, confirmed)
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "confirmed": confirmed})
}

// ---------- plumbing ----------

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	// simple insertion sort keeps the import list small; the set is tiny.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j-1] > out[j]; j-- {
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}
