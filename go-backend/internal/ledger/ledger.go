// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package ledger names what an entry is and where it stands, as the database keeps them, and how each kind moves its account's money: the one
// owner every package that reads entries asks, so none keeps a copy of its own (EntryKind, EntryStatus, redix-api #87 G4).
package ledger

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Kind is what an entry is (EntryKind): an expense, a purchase or a contractor payment; revenue; the partners' own money, capital paid in or a
// payout of «توزيعات الأرباح» taken out, which is never revenue (redix-api #226 R4); or a sale of «المبيعات», never revenue either (#229 D2). Like an expense, a payout is kept as typed and its kind takes it
// out: below zero only when it came back, «مرتجع» (the owner, 27 Dec 2026).
type Kind int64

// The kinds, in the order the database keeps them.
const (
	Purchase Kind = iota
	ContractorPayment
	Revenue
	PartnersEquity
	Distribution
	Sale
)

// kinds is what each kind does: the role its own file takes, the sign it moves its account's money by, and whether it is an expense.
var kinds = [...]struct {
	fileRole, sign int64
	expense        bool
}{
	Purchase:          {fileRole: 0, sign: -1, expense: true},
	ContractorPayment: {fileRole: 1, sign: -1, expense: true},
	Revenue:           {fileRole: 2, sign: 1},
	PartnersEquity:    {fileRole: 2, sign: 1},
	Distribution:      {fileRole: 2, sign: -1},
	Sale:              {fileRole: 2, sign: 1},
}

// Kinds names the kinds as the API writes and reads them: a payout and a sale by their sides, the partners' equity and the revenue, as the app
// knows them.
var Kinds = web.Enum{"purchase", "contractorPayment", "revenue", "partnersEquity", "partnersEquity", "revenue"}

// Name is the kind's name, as the API writes it and the web's words key it.
func (k Kind) Name() string { return Kinds[k] }

// MarshalJSON writes the kind by its name.
func (k Kind) MarshalJSON() ([]byte, error) { return Kinds.Write(int64(k)) }

// FileRole is what an entry of the kind's own file is: an invoice, a receipt or another file.
func (k Kind) FileRole() int64 { return kinds[k].fileRole }

// IsExpense says whether an entry of the kind is an expense: a purchase or a contractor payment, neither revenue nor the partners' (BR-07).
func (k Kind) IsExpense() bool { return kinds[k].expense }

// Signed is amount as an entry of the kind moves its account: revenue and capital bring money in, an expense and a payout take it out, and an
// amount below zero the other way (BR-10, redix-api #193 R36).
func (k Kind) Signed(amount fixed.Number) fixed.Number { return amount * fixed.Number(kinds[k].sign) }

// Status is where an entry stands.
type Status int64

// The statuses, in the order the database keeps them.
const (
	Draft Status = iota
	PendingApproval
	Approved
	Rejected
	Removed
)

// Statuses names the statuses as the API writes and reads them.
var Statuses = web.Enum{"draft", "pendingApproval", "approved", "rejected", "removed"}

// Name is the status's name, as the API writes it: "pendingApproval"; the web shows the word keyed by it (redix-api #165).
func (s Status) Name() string { return Statuses[s] }

// Word is the key of the status's word, as the web shows it: entries.pendingApproval.
func (s Status) Word() string { return "entries." + s.Name() }

// MarshalJSON writes the status by its name.
func (s Status) MarshalJSON() ([]byte, error) { return Statuses.Write(int64(s)) }
