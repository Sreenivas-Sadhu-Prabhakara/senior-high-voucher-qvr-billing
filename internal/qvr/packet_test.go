package qvr

import (
	"strings"
	"testing"
)

// Misleading-way #6: the packet must declare it is the tool's own layout, stamp
// DRAFT while a rate is unconfirmed, and keep unbillable grantees out of the
// billable section so a ₱0 line can never read as a clean claim.

func buildClaims(confirmed bool) []Claim {
	r := New()
	if confirmed {
		for i := range r.Rates {
			r.Rates[i].Confirmed = true
		}
	}
	billable := goodVoucher()
	billable.LRN, billable.LastName = "aaa", "Billable"
	dropped := goodVoucher()
	dropped.LRN, dropped.LastName, dropped.Retained = "bbb", "Dropped", false
	r.PutBeneficiary(billable)
	r.PutBeneficiary(dropped)
	return r.Claims(Voucher, "2026-2027")
}

func TestPacketStampsDraftAndSeparates(t *testing.T) {
	period, _ := New().Period("voucher-2026-2027")
	var b strings.Builder
	if err := WritePacketCSV(&b, period, buildClaims(false), Today()); err != nil {
		t.Fatal(err)
	}
	out := b.String()

	if !strings.Contains(out, "DRAFT") {
		t.Error("an unconfirmed packet must be stamped DRAFT")
	}
	if !strings.Contains(out, "OWN WORKING LAYOUT") {
		t.Error("the packet must declare it is the tool's own layout, not the prescribed form")
	}
	if !strings.Contains(out, "BILLABLE") || !strings.Contains(out, "NOT BILLABLE") {
		t.Error("the packet must separate billable from not-billable")
	}
	// The dropped grantee appears only in the not-billable section.
	notBillable := out[strings.Index(out, "NOT BILLABLE"):]
	if !strings.Contains(notBillable, "Dropped") {
		t.Error("the dropped grantee should be listed as not billable")
	}
	billableSection := out[strings.Index(out, "BILLABLE"):strings.Index(out, "NOT BILLABLE")]
	if strings.Contains(billableSection, "Dropped") {
		t.Error("the dropped grantee must not appear in the billable section")
	}
}

func TestPacketConfirmedNotDraft(t *testing.T) {
	period, _ := New().Period("voucher-2026-2027")
	period.Confirmed = true
	var b strings.Builder
	if err := WritePacketCSV(&b, period, buildClaims(true), Today()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "DRAFT — do not file") {
		t.Error("a fully confirmed packet should not carry the do-not-file draft stamp")
	}
}

func TestRosterCSV(t *testing.T) {
	r := New()
	r.PutBeneficiary(goodVoucher())
	var b strings.Builder
	if err := WriteRosterCSV(&b, r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "claimable_php") {
		t.Error("roster CSV should carry the claimable column")
	}
}
