// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package settings

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// numberOfRowsDialog is Number of rows in the details panel, the person's own (redix-api #235 R9).
func (s site) numberOfRowsDialog(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shell.Draw(w, r, http.StatusOK, numberOfRowsForm(p, strconv.FormatInt(p.Me.NumberOfRows, 10), ""))
}

// keepNumberOfRows keeps the number typed through users.SetNumberOfRows, the rule the app's route runs, 50 for any larger, and closes the
// details panel, Settings showing it, each list reading it from its next page; refused, the form keeps what was typed and says why in the app's
// words. What is no whole number is refused as one not above 0.
func (s site) keepNumberOfRows(w http.ResponseWriter, r *http.Request, p shell.Page) {
	typed := strings.TrimSpace(spelling.WesternDigits(r.PostFormValue("numberOfRows")))
	number, _ := strconv.Atoi(typed)
	err := s.Writer().Run(r.Context(), uuid.Nil, p.Caller, func(c changes.Change) error { return users.SetNumberOfRows(c, number, p.Caller.Paging.Most) })
	refusal, err := shell.RefusalOf("users", err)
	switch {
	case err != nil:
		shell.Failed(w, r, err)
	case refusal != "":
		shell.Draw(w, r, http.StatusOK, numberOfRowsForm(p, typed, refusal))
	default:
		s.saidOfMe(w, r, p)
	}
}

// chooseTheme keeps the appearance chosen in Settings and opens the page again in it, as the language is chosen (#175 D1).
func (s site) chooseTheme(w http.ResponseWriter, r *http.Request) {
	chosen, named := shell.ThemeIn(r.PathValue("theme"))
	if !named {
		http.NotFound(w, r)
		return
	}
	shell.SetPreference(w, shell.ThemeCookie, chosen.Name())
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
