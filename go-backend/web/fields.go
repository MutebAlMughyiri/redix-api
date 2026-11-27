// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"strconv"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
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
	return templ.Attributes{"maxlength": strconv.Itoa(users.MobileMaxLength), "pattern": "[+]?[0-9]*"}
}

// codeField is what a code's field holds the browser to, Forgot password's and My email's (AC-02.8, AC-10.4, redix-api #107 R5): the API's
// CodeDigits digits, so a code that cannot be right spends none of the tries the API counts.
func codeField() templ.Attributes {
	digits := strconv.Itoa(auth.CodeDigits)
	return templ.Attributes{"maxlength": digits, "pattern": "[0-9]{" + digits + "}"}
}

// moneyField is what an amount's field holds the browser to, as the API reads one typed (fixed.TypedIn) and keeps it (IsAcceptableMoney): digits,
// thousands commas, at most two decimals once trailing zeros are dropped, and a minus only when signed, where the API takes one - an expense's
// deduction, a count's balance (redix-api #107 R5). Above zero, and a minus choice's sign, only the API checks.
func moneyField(signed bool) templ.Attributes {
	pattern := "[0-9,]+([.][0-9]{1,2}0*)?"
	if signed {
		pattern = "-?" + pattern
	}
	return templ.Attributes{"inputmode": "decimal", "pattern": pattern}
}
