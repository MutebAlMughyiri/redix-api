// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// The attributes a form's field holds the browser to, each the API's rule for what it takes, so the browser refuses before it sends what the API
// would refuse, the API staying the second layer (the owner, 23 Nov 2026; redix-api #107 R5). One owner per kind of field, which every form with
// such a field asks.

// newPassword is what a new password's field holds the browser to, the API's users.KeepsPolicy (UC-007, redix-api #107 R5): at least the
// instance's shortest, a letter and a digit. That it is not the username only the API checks.
func (p page) newPassword() templ.Attributes {
	return templ.Attributes{"minlength": strconv.Itoa(p.passwordMinimum), "pattern": `(?=.*\p{L})(?=.*\p{Nd}).*`}
}

// mobileField is what a mobile's field holds the browser to, a person's on New user, Edit and registration (UC-007, redix-api #107 R5): at most
// users.MobileMaxLength characters, digits after one plus, as the API's users.IsAcceptableMobile.
func mobileField() templ.Attributes {
	return templ.Attributes{"maxlength": strconv.Itoa(users.MobileMaxLength), "pattern": "[+]?" + digits + "*"}
}

// codeField is what a code's field holds the browser to, Forgot password's and My email's (AC-02.8, AC-56.1, redix-api #107 R5): the API's
// CodeDigits digits, so a code that cannot be right spends none of the tries the API counts.
func codeField() templ.Attributes {
	length := strconv.Itoa(auth.CodeDigits)
	return templ.Attributes{"maxlength": length, "pattern": digits + "{" + length + "}"}
}

// refusedWhen marks a field the save was refused for, aria-invalid="true", which a screen reader announces and the stylesheet draws in the
// refusal's color, as the app marks the field (redix-api #107 R2); nothing for one that was not.
func refusedWhen(refused bool) templ.Attributes {
	if refused {
		return templ.Attributes{"aria-invalid": "true"}
	}
	return templ.Attributes{}
}

// moneyField is what an amount's field holds the browser to, as the API reads one typed (fixed.TypedIn) and keeps it (IsAcceptableMoney): digits,
// thousands commas, at most two decimals once trailing zeros are dropped, and a minus only when signed, where the API takes one - an expense's
// deduction, a count's balance (redix-api #107 R5). Above zero, and a minus choice's sign, only the API checks.
func moneyField(signed bool) templ.Attributes {
	pattern := "[0-9٠-٩,٬]+([.٫]" + digits + "{1,2}[0٠]*)?"
	if signed {
		pattern = "-?" + pattern
	}
	return templ.Attributes{"inputmode": "decimal", "pattern": pattern}
}

// digits is a digit as a pattern takes it, Western or Arabic, as a person types it on either keyboard (redix-api #107 R6).
const digits = "[0-9٠-٩]"

// arabicDigits turns each Arabic digit into its Western one, and the Arabic decimal and thousands separators into a point and a comma.
var arabicDigits = strings.NewReplacer("٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9", "٫", ".", "٬", ",")

// westernDigits is what a person typed in a number's, a mobile's, a VAT number's or a code's field, its Arabic digits and separators as Western
// ones, which is how the API keeps a number and how the app sends one (westernDigits there; redix-api #107 R6). Other text keeps its digits as
// typed.
func westernDigits(typed string) string { return arabicDigits.Replace(typed) }

// typedIn is a number a person typed in a form's field, read as the API reads one (fixed.TypedIn), in either digits.
func typedIn(typed string) (fixed.Typed, bool) { return fixed.TypedIn(westernDigits(typed)) }
