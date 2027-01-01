// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations/wordkey"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// emailsText is what the line under Settings' email says: how many kinds are mailed (redix-api #124).
func emailsText(p Page, choices users.EmailChoices) string {
	on := 0
	for _, choice := range choices.Kinds {
		if choice.ByEmail {
			on++
		}
	}
	return p.Words.Of(wordkey.EmailsLine, strconv.Itoa(on))
}
