// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package statement

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
)

// CellKind is how a column's cells are written: as they are, centered, as a day, as an amount centered, the price of one, or as a number column's
// value centered with two decimals, such as an area (the owner, 28 Dec 2026).
type CellKind int

// The cell kinds, in the order CellKind names them.
const (
	Text CellKind = iota
	Centered
	Day
	Price
	Measure
)

// cellKinds is how each CellKind writes its cells (findings row 765): the workbook's number format, "" for none, the text a figure reads as, nil
// for none, and whether centered.
var cellKinds = [...]struct {
	format   string
	text     func(fixed.Number) string
	centered bool
}{Text: {}, Day: {}, Centered: {centered: true}, Price: {MoneyFormat, Money, true}, Measure: {NumberFormat, fixed.Number.Grouped, true}}
