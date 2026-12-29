package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/senior-high-voucher-qvr-billing/internal/qvr"
)

// A damaged file that opens as empty is the dangerous case: a school's whole
// roster read as a blank one. OpenStore must refuse an empty or unparseable
// file, and must change nothing on disk until a write succeeds.

func TestOpenStoreNewFileIsEmptyRoster(t *testing.T) {
	path := filepath.Join(t.TempDir(), "qvr.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	s.Read(func(r *qvr.Register) { n = len(r.Beneficiaries) })
	if n != 0 {
		t.Errorf("a new roster should be empty, has %d", n)
	}
	// Opening without saving must not create the file.
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("opening a non-existent data file should not create it")
	}
}

func TestOpenStoreRefusesEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "qvr.json")
	if err := os.WriteFile(path, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("an empty data file must be refused, not read as a blank roster")
	}
}

func TestOpenStoreRefusesTruncatedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "qvr.json")
	if err := os.WriteFile(path, []byte(`{"beneficiaries":[{"id":"b1"`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Error("a truncated data file must be refused")
	}
}

func TestWriteThenReadRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "qvr.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(r *qvr.Register) error {
		_, err := r.PutBeneficiary(qvr.Beneficiary{
			Program: qvr.Voucher, LastName: "Cruz", Location: qvr.NCR,
			SchoolYear: "2026-2027", Category: "A", ActualFees: 2000000,
			Enrolled: true, Retained: true,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Reopen from disk and confirm the beneficiary is there.
	s2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	var n int
	s2.Read(func(r *qvr.Register) { n = len(r.Beneficiaries) })
	if n != 1 {
		t.Errorf("after a write and reopen, expected 1 beneficiary, got %d", n)
	}
}
