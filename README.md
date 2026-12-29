# Senior-High Voucher (QVR) Billing & Liquidation Desk

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source
tools for micro and small businesses in India and the Philippines.

A single-binary desktop tool for a participating private school in DepEd's GASTPE/ESC and SHS
Voucher Program. It keeps every ESC grantee and SHS voucher beneficiary in one roster, prices each
one's claimable subsidy, and assembles a billing and liquidation packet for a PEAC/DepEd billing
period — flagging any beneficiary whose documentation would be rejected before you file.

It runs on your own machine, stores everything in one local JSON file, and makes **no outbound
network call of any kind**.

## What it does

- **A roster** of ESC grantees (junior high, G7–G10) and SHS voucher beneficiaries (senior high,
  G11–G12), each with programme, category, location band, school year, actual school fees, and an
  enrolment and retention status.
- **Prices each claim** as the **lower of your actual total school fees and the published maximum**
  for that programme, school year, category and location — "whichever is lower", under DepEd Order
  011 s. 2026. For an **ESC** grantee the rate is taken from the pupil's **Grade 7 entry year**, not
  the billing year.
- **Assembles a billing/liquidation packet** (CSV) for a billing period, splitting the billable
  grantees from the ones that are not, with the claimable total summed from the billable ones only.
- **Flags rejectable documentation**: a grantee who is not enrolled, not retained, missing a
  document, has no maximum loaded, or has no fees entered is listed as **not billable** and never
  counted as a ₱0 claim. A pupil typed twice (same name or LRN) is surfaced as a possible duplicate.

### How the amount is worked out (exact, no rounding)

Money is held as whole centavos — never a binary float — and the claim is the **lower** of two exact
figures, so nothing is rounded. If the fees exceed the maximum, the claim is capped at the maximum
and the school bears the difference (shown as a check).

| Your actual fees | Maximum for the band | Claimable |
|------------------|----------------------|-----------|
| ₱20,000.00       | ₱22,500.00           | **₱20,000.00** (your fees) |
| ₱22,500.00       | ₱22,500.00           | **₱22,500.00** |
| ₱25,000.00       | ₱22,500.00           | **₱22,500.00** (capped; school bears ₱2,500.00) |

## Who it's for

Private junior and senior high schools in DepEd's GASTPE/ESC and SHS Voucher Program — the people
who prepare PEAC billing and liquidation, where errors or late liquidation delay reimbursements the
school's cash flow depends on.

## The named rules it implements

Every statutory **amount and deadline below ships UNVERIFIED and editable**. The figures were taken
on **22 December 2026** from the sources named; several are secondary (press reports and a school
guide quoting the order, a single scanned memorandum), because the signed texts were not available.
Confirm each against the current DepEd order before you rely on it — a billing packet built on an
unconfirmed figure is stamped **DRAFT** inside the tool until you confirm it.

| Rule | What this tool does with it | Source | Source date |
|------|-----------------------------|--------|-------------|
| **RA 8545**, the GASTPE law (as amended) | Named as the programme's basis alongside RA 12327; not itself a figure in the tool. | Government Assistance to Students and Teachers in Private Education Act | foundational |
| **RA 12327**, Basic Education Voucher Assistance Act (signed Nov 2026) | Cited beside RA 8545; grade levels kept as data so Kindergarten–G6 can be added later. The tool never offers to withhold a pupil's records over a late voucher payment — RA 12327 forbids it. Its exact start date and whether it repeals parts of RA 8545 are **not settled** and are not asserted here. | Manila Times report | 2026‑11‑21 — https://www.manilatimes.net/2026/11/21/news/national/marcos-signs-basic-education-voucher-law/2475003 |
| **DepEd Order 011 s. 2026**, revised E-GASTPE guidelines (replaces DO 020 s. 2023) | Supplies the seeded SHS voucher and ESC maximums by school year, location band and category (A–E, whose meaning changed under this order). Claim = lower of actual fees and the maximum. | School guide quoting the order | 2026 — https://www.schoolfinderph.com/blog/shs-voucher-program-guide |
| **DO 011 s. 2026** — incoming Grade 7 ESC increase (SY 2027-2028) | Seeded as a separate ESC rate line for SY 2027-2028. | News report | 2026‑11‑14 — https://tribune.net.ph/2026/11/14/grade-12-students-will-receive-18k-grant |
| **DepEd Memorandum 031 s. 2026**, E-GASTPE billing timelines | Seeded as the SY 2026-2027 billing periods (create by 7 Oct 2026, submit by 14 Oct 2026). DepEd sets fresh dates each year, so the tool refuses a deadline that does not belong to its school year. **One source only** — mark it checked for your year. | Scanned DepEd memorandum | 2026‑05‑18 — https://deped-muntinlupa.com/wp-content/uploads/2026/05/NUM-2026-223.pdf |

### Seeded amounts (all UNVERIFIED until you confirm them)

| Programme | School year | Category | Metro Manila | Other HUC | Elsewhere |
|-----------|-------------|----------|--------------|-----------|-----------|
| SHS voucher | 2026-2027 | A, B, C | ₱22,500 | ₱20,000 | ₱17,500 |
| SHS voucher | 2026-2027 | D, E | ₱18,000 | ₱16,000 | ₱14,000 |
| ESC grant | 2026-2027 | all | ₱13,000 | ₱11,000 | ₱9,000 |
| ESC grant (incoming G7) | 2027-2028 | all | ₱17,500 | ₱14,500 | ₱12,000 |

## Install & run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o senior-high-voucher-qvr-billing .
./senior-high-voucher-qvr-billing

# or run it straight from the source directory
go run .

# choose a different port or data file
./senior-high-voucher-qvr-billing -addr 127.0.0.1:8137 -data ~/qvr.json

# run the tests
go test ./...
```

Then open <http://127.0.0.1:8080/>. It binds to the loopback address, so it is not reachable from
your network unless you deliberately change `-addr`.

## What it stores

One JSON file, at the path given by `-data`, written with owner-only permissions and written
atomically (to a temporary file, then renamed into place) so an interrupted write cannot corrupt what
you had. It holds pupils' names, their learner reference numbers (LRNs) and your billing figures.
Back it up by copying that file. **Only the owner of that file can read it.** No name or LRN ever
appears in a log line or an export filename, and nothing leaves this machine.

## Scope & accuracy — what it does NOT do

- It is **not** the prescribed PEAC/DepEd billing or liquidation form. The exported packet uses
  **this tool's own working column layout** (kept in one file, `internal/qvr/packet.go`) and says so
  in the file itself. Check every column against the current prescribed form before filing.
- It **files nothing** on your behalf and is connected to **no** DepEd or PEAC system.
- It makes no verdict about anyone's compliance or eligibility; it shows the rule behind each flag
  and marks unsourced figures unverified.
- It knows only what you type in: a grantee you did not add cannot appear, and a figure you did not
  confirm is treated as a draft.
- The Teachers' Salary Subsidy, and any Kindergarten–G6 voucher once DepEd issues the RA 12327 rules,
  are out of scope today — add their amounts and billing periods as data when the rules are published.

## License

MIT. See [LICENSE](LICENSE).
