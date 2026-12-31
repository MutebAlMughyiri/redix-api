// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Side is the side of the summary a main category or an item is on (FR-38, redix-api #193 R21, R33): expenses, revenue, or partners' equity, which
// holds the two items built into every project and nothing else (redix-api #226 D0, findings row 610). What can be recorded in an item is its
// tables' to say.
type Side int64

// The sides, as the database keeps them.
const (
	Expenses Side = iota
	Revenue
	PartnersEquity
)

var sides = web.Enum{"expenses", "revenue", "partnersEquity"}

// OwnSides are the sides a main category or an item the owner adds is on: partners' equity holds the built-in items alone.
var OwnSides = []Side{Expenses, Revenue}

// MarshalJSON writes the side by its name.
func (s Side) MarshalJSON() ([]byte, error) { return sides.Write(int64(s)) }

// UnmarshalJSON reads the side by its name or its number.
func (s *Side) UnmarshalJSON(data []byte) error {
	value, err := sides.Read(data)
	*s = Side(value)
	return err
}

// Name is the side by its name, as the API writes it: "revenue".
func (s Side) Name() string { return sides[s] }

// Word is the key of the side's word: categories.sideExpenses.
func (s Side) Word() string { return sides.Word("categories.side", int64(s)) }

// SideNamed is the side name names, and whether one does.
func SideNamed(name string) (Side, bool) {
	value, err := sides.Parse(name)
	return Side(value), err == nil
}
