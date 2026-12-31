// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package statement

import (
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
)

// Money is an amount as a report file prints it (BR-13): a number as fixed.Number.Grouped writes it, 1,234.56, and one it writes with a minus in
// brackets, (120.40), so -0.004 prints 0.00 (redix-api findings row 724).
func Money(amount fixed.Number) string {
	written := amount.Grouped()
	if negative, found := strings.CutPrefix(written, "-"); found {
		return "(" + negative + ")"
	}
	return written
}

// moneyText is a workbook amount as MoneyFormat shows it, for a column's fit.
func moneyText(amount float64) string { return Money(numberOf(amount)) }
