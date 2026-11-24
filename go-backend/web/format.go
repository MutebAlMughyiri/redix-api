// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
)

// parts is the non-empty of values, each apart from the next by a middle dot, as the app's partsLine joins them.
func parts(values ...string) string {
	return strings.Join(slices.DeleteFunc(values, func(value string) bool { return value == "" }), " · ")
}

// money is an amount as the app and the report files write it (BR-13): 1,234.56, a negative in brackets.
func money(total fixed.Total) string { return statement.Money(total.Number()) }

// share is part's share of whole as a whole percent, for a category's bar.
func share(part, whole fixed.Total) int {
	if whole.Number() == 0 {
		return 0
	}
	return int(part.Number() * 100 / whole.Number())
}
