// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// Offering is which of a project's accounts a list holds: every one, or those an expense or a revenue entry may name (Offered).
type Offering int

const (
	// EveryAccount is every account, active or not.
	EveryAccount Offering = iota
	// ForExpense is those an expense may be paid from.
	ForExpense
	// ForRevenue is those revenue may come into.
	ForRevenue
)

// OfferingOn is the accounts an entry of an item on side may name: an expense's those it may be paid from, any other's - revenue and the
// partners' money - those money may come into (redix-api #208 R3, #226 G6). The one owner of which list Add entry offers and which an entry recorded is checked against.
func OfferingOn(side structure.Side) Offering {
	if side == structure.Expenses {
		return ForExpense
	}
	return ForRevenue
}
