// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure_test

import (
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// Findings row 346: a number column accepts what a person types - thousands separators included - read by fixed.TypedIn, the reader the
// workbook uses too, and refuses a negative, an exponent and more than two decimals.
func TestRow346_ANumberColumnAcceptsWhatIsTypedAsTheWorkbookReadsIt(t *testing.T) {
	number := store.ItemColumn{DataType: int64(structure.Number)}
	for value, want := range map[string]bool{"1,000": true, "1,000.25": true, " 15 ": true, "-5": false, "1e3": false, "1.234": false, "": false, "abc": false} {
		if got := structure.Accepts(number, value); got != want {
			t.Errorf("%q accepted: %v, want %v", value, got, want)
		}
	}
}
