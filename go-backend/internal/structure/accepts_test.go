// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure_test

import (
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// Findings row 346, redix-api #193 R15: a column of numbers or money accepts what a person types - thousands separators included - read by
// fixed.TypedIn, the reader the workbook uses too, and refuses a negative, an exponent and more than two decimals; one of dates a date alone, one of a
// list an offered choice's id alone, one of text at most 1,000 characters.
func TestRow346_R193_R15_AColumnAcceptsWhatItHolds(t *testing.T) {
	offered, stopped := uuid.New(), uuid.New()
	choices := []structure.Choice{{ID: offered, Name: "أحمر", IsOffered: true}, {ID: stopped, Name: "أزرق"}}
	numbers := map[string]bool{"1,000": true, "1,000.25": true, " 15 ": true, "-5": false, "1e3": false, "1.234": false, "": false, "abc": false}
	for holds, values := range map[structure.Holds]map[string]bool{
		structure.Number: numbers,
		structure.Money:  numbers,
		structure.Date:   {"2026-11-16": true, "16-11-2026": false, "2026-11-6": false, "": false},
		structure.List:   {offered.String(): true, stopped.String(): false, "أحمر": false},
		structure.Text:   {"نص": true},
	} {
		for value, want := range values {
			if got := (structure.Column{Holds: holds, Choices: choices}).Accepts(value); got != want {
				t.Errorf("%s of %q accepted: %v, want %v", holds.Name(), value, got, want)
			}
		}
	}
}
