// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package ledger names what an entry is and where it stands, as the database keeps them, and how each kind moves its account's money: the one
// owner every package that reads entries asks, so none keeps a copy of its own (EntryKind, EntryStatus, redix-api #87 G4).
package ledger

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// What an entry is (EntryKind).
const (
	Purchase int64 = iota
	ContractorPayment
	Revenue
)

// Kinds names the kinds as the API writes and reads them.
var Kinds = web.Enum{"purchase", "contractorPayment", "revenue"}

// Where an entry stands (EntryStatus).
const (
	Draft int64 = iota
	PendingApproval
	Approved
	Rejected
	Removed
)

// Statuses names the statuses as the API writes and reads them.
var Statuses = web.Enum{"draft", "pendingApproval", "approved", "rejected", "removed"}

// IsExpense says whether an entry of kind is an expense: a purchase or a contractor payment, every kind but revenue (BR-07).
func IsExpense(kind int64) bool { return kind != Revenue }

// Signed is an amount of kind as it moves its account: revenue brings money in, the rest take it out, and an amount below zero the other way
// (EntryKinds.Signed, BR-10, redix-api #193 R36).
func Signed(kind int64, amount fixed.Number) fixed.Number {
	if kind == Revenue {
		return amount
	}
	return -amount
}
