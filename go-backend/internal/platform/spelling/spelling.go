// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package spelling is what a search treats alike in Arabic (FR-43): أ إ آ with ا, ة with ه, ى with ي, ؤ with و, ئ with ي, and no
// tashkeel. A table keeps a normalized copy of what is searched beside it, filled when it is saved, and a search normalizes what was typed the
// same way.
package spelling

import (
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
)

var letters = map[rune]rune{'أ': 'ا', 'إ': 'ا', 'آ': 'ا', 'ة': 'ه', 'ى': 'ي', 'ؤ': 'و', 'ئ': 'ي'}

// The tashkeel, fathatan to sukun.
const (
	firstTashkeel = 'ً'
	lastTashkeel  = 'ْ'
)

// Normalize is text with one form of each letter and no tashkeel; anything else stays as it is.
func Normalize(text string) string {
	return strings.Map(func(letter rune) rune {
		if letter >= firstTashkeel && letter <= lastTashkeel {
			return -1
		}
		if one, found := letters[letter]; found {
			return one
		}
		return letter
	}, text)
}

// OneAlef is text with its alef forms as one letter, as Normalize writes them, and nothing else changed: how a list orders names alike (db.Names),
// from the same table a search reads.
func OneAlef(text string) string {
	return strings.Map(func(letter rune) rune {
		if one := letters[letter]; one == 'ا' {
			return one
		}
		return letter
	}, text)
}

// Holds says whether typed, read as this rule reads it, in any case and in either digits, is in one of words, or in amount written plain
// (1234.5) or grouped (1,234.50); true when nothing was typed. An amount of 0 is no amount, so it is never matched (redix-app #104): the one
// way a list searched on the API or on the web matches what was typed (redix-api #235 D7).
func Holds(typed string, amount fixed.Number, words ...string) bool {
	sought := searchable(typed)
	if sought == "" {
		return true
	}
	if amount != 0 {
		words = append(words, plain(amount), grouped(amount))
	}
	return strings.Contains(searchable(strings.Join(words, " ")), sought)
}

func searchable(text string) string {
	return strings.ToLower(Normalize(strings.TrimSpace(WesternDigits(text))))
}

// arabicDigits turns each Arabic digit into its Western one, and the Arabic decimal and thousands separators into a point and a comma.
var arabicDigits = strings.NewReplacer("٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9", "٫", ".", "٬", ",")

// WesternDigits is what a person typed in a number's, a mobile's, a VAT number's or a code's field, its Arabic digits and separators as Western
// ones, which is how the API keeps a number and how the app sends one (westernDigits there; redix-api #107 R6). Other text keeps its digits as
// typed.
func WesternDigits(typed string) string { return arabicDigits.Replace(typed) }

// plain is amount as "0.##" wrote it: no trailing zeros, at most two decimals.
func plain(amount fixed.Number) string {
	written := amount.String()
	written = written[:len(written)-2]
	return strings.TrimSuffix(strings.TrimRight(written, "0"), ".")
}

// grouped is amount as "#,0.00" wrote it: thousands grouped, two decimals.
func grouped(amount fixed.Number) string {
	written := amount.String()
	written = written[:len(written)-2]
	sign := ""
	if strings.HasPrefix(written, "-") {
		sign, written = "-", written[1:]
	}
	whole, decimals, _ := strings.Cut(written, ".")
	var parts []string
	for len(whole) > 3 {
		parts = append([]string{whole[len(whole)-3:]}, parts...)
		whole = whole[:len(whole)-3]
	}
	return sign + strings.Join(append([]string{whole}, parts...), ",") + "." + decimals
}
