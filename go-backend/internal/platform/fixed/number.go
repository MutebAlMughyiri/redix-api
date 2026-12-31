// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package fixed owns the numbers kept with four decimals: every amount, price and quantity (BR-13).
package fixed

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// scale is ten to the four decimals every figure keeps.
const scale = 10000

// Number is a number with four decimals, kept as an integer count of ten-thousandths, so adding never loses a halala.
type Number int64

// String writes the number with its four decimals: 700.0000, -12.5000.
func (n Number) String() string {
	sign, value := "", int64(n)
	if value < 0 {
		sign, value = "-", -value
	}
	return fmt.Sprintf("%s%d.%04d", sign, value/scale, value%scale)
}

// Plain writes the number as a person types it back into a field: no trailing zeros and no point when it is whole, as 700, 12.5, -0.0001. The
// one writer of a figure a form starts with, Add entry's, the count's and a contract's (redix-api #170).
func (n Number) Plain() string { return strings.TrimSuffix(strings.TrimRight(n.String(), "0"), ".") }

// TwoDecimals writes the number with exactly two decimals and no separators, a half rounded away from zero, as 1500.00: a number or money
// column's value as its entry is typed again (the owner, 28 Dec 2026).
func (n Number) TwoDecimals() string { return big.NewRat(int64(n), scale).FloatString(2) }

// Grouped writes the number as the app, the web and the report files show it: exactly two decimals and thousands separators, 1,234.50, rounded
// half away from zero from the kept decimals; a quantity, a number column's value and a percent of completion among them (the owner, 28 Dec
// 2026), and what a search matches an amount by (redix-api #235 D7). Its sign is the rounded value's, so one that rounds to nothing, -0.004,
// writes 0.00, never a zero drawn as a negative (NFR-04, redix-api findings row 724). The one writer of a grouped number.
func (n Number) Grouped() string {
	sign, value := "", int64(n)
	if value < 0 {
		sign, value = "-", -value
	}
	cents := (value + 50) / 100
	if cents == 0 {
		sign = ""
	}
	digits := strconv.FormatInt(cents/100, 10)
	var whole strings.Builder
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			whole.WriteByte(',')
		}
		whole.WriteRune(digit)
	}
	return fmt.Sprintf("%s%s.%02d", sign, whole.String(), cents%100)
}

// Parse reads a decimal such as "700", "12.5" or "-0.0001"; more than four decimals round half away from zero.
func Parse(text string) (Number, error) {
	text = strings.TrimSpace(text)
	if number, ok := plain(text); ok {
		return number, nil
	}
	rat, ok := new(big.Rat).SetString(text)
	if !ok {
		return 0, fmt.Errorf("fixed: %q is not a number", text)
	}
	rat.Mul(rat, big.NewRat(scale, 1))
	whole := new(big.Int).Quo(rat.Num(), rat.Denom())
	rest := new(big.Rat).Sub(rat, new(big.Rat).SetInt(whole))
	if rest.Abs(rest).Cmp(big.NewRat(1, 2)) >= 0 {
		whole.Add(whole, big.NewInt(int64(rat.Sign())))
	}
	if !whole.IsInt64() {
		return beyond(rat.Sign()), errTooLarge
	}
	return Number(whole.Int64()), nil
}

// plain reads text written as every stored and sent figure is, digits with an optional minus and at most four decimals, such as "-12.5", without
// Parse's rational arithmetic, which took most of the time an Excel report spends reading its figures (redix-api #232, step 10a). false for any
// other text, which Parse reads the long way, so both give the same number.
func plain(text string) (Number, bool) {
	digits, negative := strings.CutPrefix(text, "-")
	whole, decimals, _ := strings.Cut(digits, ".")
	if whole == "" || len(decimals) > 4 || strings.HasSuffix(digits, ".") || strings.ContainsFunc(whole+decimals, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0, false
	}
	count, err := strconv.ParseInt(whole+decimals+"0000"[len(decimals):], 10, 64)
	if negative {
		count = -count
	}
	return Number(count), err == nil
}

// errTooLarge is a figure larger than the largest Number.
var errTooLarge = errors.New("fixed: the number is past what is kept")

// beyond is the number that stands for one past what is kept, on the side of sign: its last decimals make it no acceptable amount, so a request
// typing such a number is refused by its rule's own code - invalidAmount, invalidValue.
func beyond(sign int) Number {
	if sign < 0 {
		return math.MinInt64
	}
	return math.MaxInt64
}

// MarshalJSON writes the number as a JSON number with four decimals.
func (n Number) MarshalJSON() ([]byte, error) { return []byte(n.String()), nil }

// UnmarshalJSON reads a JSON number; one past what is kept reads as beyond, for the request's rule to refuse.
func (n *Number) UnmarshalJSON(data []byte) error {
	parsed, err := Parse(string(data))
	*n = parsed
	if errors.Is(err, errTooLarge) {
		return nil
	}
	return err
}

// Scan reads the integer the column keeps.
func (n *Number) Scan(src any) error {
	value, ok := src.(int64)
	if !ok {
		return fmt.Errorf("fixed: cannot read %T", src)
	}
	*n = Number(value)
	return nil
}

// Value is the integer the column keeps.
func (n Number) Value() (driver.Value, error) { return int64(n), nil }

// Float is the number as a double, as a workbook keeps a number.
func (n Number) Float() float64 { return float64(n) / scale }

// IsAcceptableMoney says whether the number may be an amount of money: at most two decimals; every number kept is within the largest amount.
func (n Number) IsAcceptableMoney() bool { return n%100 == 0 }

// Percent is part as a percentage of whole, to two decimals, a half rounded away from zero as Parse rounds; 0 for a whole of nothing.
func Percent(part, whole Number) Number {
	if whole == 0 {
		return 0
	}
	percent, _ := Parse(new(big.Rat).Mul(big.NewRat(int64(part), int64(whole)), big.NewRat(100, 1)).FloatString(2))
	return percent
}

// TypedIn is value read as a number a person typed: digits with a sign, a point and thousands separators. The one reader of typed text, an
// entry's column's and the web's amount (redix-api #166).
func TypedIn(value string) (Number, bool) {
	var number Number
	var cleaned []byte
	for _, letter := range []byte(value) {
		if letter != ',' && letter != ' ' {
			cleaned = append(cleaned, letter)
		}
	}
	if len(cleaned) == 0 || slices.ContainsFunc(cleaned, func(letter byte) bool { return letter == 'e' || letter == 'E' }) {
		return number, false
	}
	return number, number.UnmarshalJSON(cleaned) == nil
}
