// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// Findings row 346: a number column's value kept as typed, thousands separators and all, is a number in the workbook, as the column accepted
// it, so Excel sums it; a text column's value stays text.
func TestRow346_ANumberTypedWithSeparatorsIsANumberCell(t *testing.T) {
	if cell := cellOf(entries.ReportColumn{DataType: structure.Amount}, "1,000.50"); cell != 1000.5 {
		t.Errorf("an amount typed 1,000.50 is the cell %#v", cell)
	}
	if cell := cellOf(entries.ReportColumn{DataType: structure.Text}, "1,000"); cell != "1,000" {
		t.Errorf("a text typed 1,000 is the cell %#v", cell)
	}
}
