// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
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

// theme is an appearance Settings offers, as the app's (#175 D1): the system's, light or dark.
type theme int64

// The appearances, in the app's order.
const (
	themeSystem theme = iota
	themeLight
	themeDark
)

var themeNames = web.Enum{"system", "light", "dark"}

// themeWords is each appearance's word, as the app's segments name them.
var themeWords = [...]string{themeSystem: translations.SharedSettingsThemeSystem, themeLight: translations.SharedSettingsThemeLight,
	themeDark: translations.SharedSettingsThemeDark}

// themes are the appearances Settings offers, in the app's order.
var themes = []theme{themeSystem, themeLight, themeDark}

// name is the appearance by its name, as its cookie, its address and the page's data-theme hold it.
func (t theme) name() string { return themeNames[t] }

// word is the key of the appearance's word.
func (t theme) word() string { return themeWords[t] }

// themeIn is the appearance text names, and whether it names one.
func themeIn(text string) (theme, bool) {
	chosen, err := themeNames.Parse(text)
	return theme(chosen), err == nil
}

// themeOf is the appearance r's person chose, the system's for none.
func themeOf(r *http.Request) theme {
	if chosen, err := r.Cookie(themeCookie); err == nil {
		if chosen, named := themeIn(chosen.Value); named {
			return chosen
		}
	}
	return themeSystem
}

// chooseTheme keeps the appearance chosen in Settings and opens the page again in it, as the language is chosen (#175 D1).
func (s site) chooseTheme(w http.ResponseWriter, r *http.Request) {
	chosen, named := themeIn(r.PathValue("theme"))
	if !named {
		http.NotFound(w, r)
		return
	}
	setPreference(w, themeCookie, chosen.name())
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
