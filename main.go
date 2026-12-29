// Command senior-high-voucher-qvr-billing keeps a participating school's ESC
// grantees and SHS voucher beneficiaries in one roster, prices each one's
// claimable subsidy as the lower of the school's actual fees and the published
// maximum for that programme, school year, category and location, and assembles
// a billing/liquidation packet for a PEAC/DepEd billing period — flagging any
// beneficiary whose documentation would be rejected.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes NO outbound network call of
// any kind: no telemetry, no update check, no connection to any PEAC or DepEd
// system. Pupils' names and learner reference numbers stay in that one file.
//
// Every statutory amount and deadline it ships is a starting point, labelled
// unverified and editable, and a billing packet built on an unconfirmed figure
// is stamped DRAFT until the operator confirms it against the current DepEd
// order. This tool prepares a school's own working documents; it is not the
// prescribed PEAC/DepEd form and files nothing on anyone's behalf.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./senior-high-voucher-qvr-billing-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("senior-high-voucher-qvr-billing: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Senior-High Voucher (QVR) Billing & Liquidation Desk")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
