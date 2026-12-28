// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package statement

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
)

// Number is a number as the app and the report files write it: exactly two decimals and thousands separators, 1,234.50, rounded half away from
// zero from the kept decimals; a quantity, a number column's value and a percent of completion among them (the owner, 28 Dec 2026).
func Number(number fixed.Number) string {
	sign := ""
	if number < 0 {
		sign, number = "-", -number
	}
	cents := (int64(number) + 50) / 100
	return fmt.Sprintf("%s%s.%02d", sign, grouped(cents/100), cents%100)
}

// Money is an amount as a report file prints it (BR-13): a number as Number writes it, 1,234.56, a negative in brackets.
func Money(amount fixed.Number) string {
	if amount < 0 {
		return "(" + Number(-amount) + ")"
	}
	return Number(amount)
}

// grouped is whole with a comma between each three digits.
func grouped(whole int64) string {
	digits := strconv.FormatInt(whole, 10)
	var text strings.Builder
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			text.WriteByte(',')
		}
		text.WriteRune(digit)
	}
	return text.String()
}

// moneyText is a workbook amount as MoneyFormat shows it, for a column's fit.
func moneyText(amount float64) string { return Money(numberOf(amount)) }
