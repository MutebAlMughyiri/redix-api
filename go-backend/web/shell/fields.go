// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// The attributes a form's field holds the browser to, each the API's rule for what it takes, so the browser refuses before it sends what the API
// would refuse, the API staying the second layer (the owner, 23 Nov 2026; redix-api #107 R5). One owner per kind of field, which every form with
// such a field asks.

// MobileField is what a mobile's field holds the browser to, a person's on New user, Edit and My name and mobile (UC-007, redix-api #107 R5): at most
// users.MobileMaxLength characters, digits after one plus, as the API's users.IsAcceptableMobile.
func MobileField() templ.Attributes {
	return templ.Attributes{"maxlength": strconv.Itoa(users.MobileMaxLength), "pattern": "[+]?" + digits + "*"}
}

// CodeField is what a code's field holds the browser to, the sign-in's and My email's (UC-002, AC-56.1, redix-api #107 R5): the API's
// CodeDigits digits, so a code that cannot be right spends none of the tries the API counts.
func CodeField() templ.Attributes {
	length := strconv.Itoa(auth.CodeDigits)
	return templ.Attributes{"maxlength": length, "pattern": digits + "{" + length + "}"}
}

// RefusedWhen marks a field the save was refused for, aria-invalid="true", which a screen reader announces and the stylesheet draws in the
// refusal's color, as the app marks the field (redix-api #107 R2); nothing for one that was not.
func RefusedWhen(refused bool) templ.Attributes {
	if refused {
		return templ.Attributes{"aria-invalid": "true"}
	}
	return templ.Attributes{}
}

// MoneyField is what an amount's field holds the browser to, as the API reads one typed (fixed.TypedIn) and keeps it (IsAcceptableMoney): digits,
// thousands commas, at most two decimals once trailing zeros are dropped, and a minus only when signed, where the API takes one - an expense's
// deduction, a count's balance (redix-api #107 R5). Above zero, and a minus choice's sign, only the API checks.
func MoneyField(signed bool) templ.Attributes {
	pattern := "[0-9٠-٩,٬]+([.٫]" + digits + "{1,2}[0٠]*)?"
	if signed {
		pattern = "-?" + pattern
	}
	return templ.Attributes{"inputmode": "decimal", "pattern": pattern}
}

// digits is a digit as a pattern takes it, Western or Arabic, as a person types it on either keyboard (redix-api #107 R6).
const digits = "[0-9٠-٩]"

// TypedIn is a number a person typed in a form's field, read as the API reads one (fixed.TypedIn), in either digits.
func TypedIn(typed string) (fixed.Number, bool) { return fixed.TypedIn(spelling.WesternDigits(typed)) }

// ParsedForm reads the form r posted, a file among it or none, as Add entry sends it.
func ParsedForm(r *http.Request) error {
	if err := r.ParseMultipartForm(32 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return err
	}
	return nil
}
