// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

// numberOfRowsDialog is Number of rows in the details panel, the person's own (redix-api #235 R9).
func (s site) numberOfRowsDialog(w http.ResponseWriter, r *http.Request, p page) {
	draw(w, r, http.StatusOK, numberOfRowsForm(p, strconv.FormatInt(p.me.NumberOfRows, 10), ""))
}

// keepNumberOfRows keeps the number typed through users.SetNumberOfRows, the rule the app's route runs, 50 for any larger, and closes the
// details panel, Settings showing it, each list reading it from its next page; refused, the form keeps what was typed and says why in the app's
// words. What is no whole number is refused as one not above 0.
func (s site) keepNumberOfRows(w http.ResponseWriter, r *http.Request, p page) {
	typed := strings.TrimSpace(spelling.WesternDigits(r.PostFormValue("numberOfRows")))
	number, _ := strconv.Atoi(typed)
	err := s.writer().Run(r.Context(), uuid.Nil, p.caller, func(c changes.Change) error { return users.SetNumberOfRows(c, number, p.caller.Paging.Most) })
	refusal, err := refusalOf("users", err)
	switch {
	case err != nil:
		failed(w, r, err)
	case refusal != "":
		draw(w, r, http.StatusOK, numberOfRowsForm(p, typed, refusal))
	default:
		s.saidOfMe(w, r, p)
	}
}

// themeCookie keeps the appearance a person chose in Settings, light or dark; none follows the system, as the app's choice does (#175 D1).
const themeCookie = "redix_theme"

// themes are the appearances Settings offers, as the app's: the system's, light and dark.
var themes = []string{"system", "light", "dark"}

// themeOf is the appearance r's person chose: light or dark, or "" for the system's.
func themeOf(r *http.Request) string {
	if chosen, err := r.Cookie(themeCookie); err == nil && (chosen.Value == "light" || chosen.Value == "dark") {
		return chosen.Value
	}
	return ""
}

// themeWord is the word of an appearance, as the app's segments name them.
func themeWord(theme string) string {
	return map[string]string{"system": translations.SharedSettingsThemeSystem, "light": translations.SharedSettingsThemeLight, "dark": translations.SharedSettingsThemeDark}[theme]
}

// chooseTheme keeps the appearance chosen in Settings and opens the page again in it, as the language is chosen (#175 D1).
func (s site) chooseTheme(w http.ResponseWriter, r *http.Request) {
	theme := r.PathValue("theme")
	if !slices.Contains(themes, theme) {
		http.NotFound(w, r)
		return
	}
	setPreference(w, themeCookie, theme)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
