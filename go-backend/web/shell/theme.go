// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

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

// Name is the appearance by its name, as its cookie, its address and the page's data-theme hold it.
func (t theme) Name() string { return themeNames[t] }

// word is the key of the appearance's word.
func (t theme) word() string { return themeWords[t] }

// ThemeIn is the appearance text names, and whether it names one.
func ThemeIn(text string) (theme, bool) {
	chosen, err := themeNames.Parse(text)
	return theme(chosen), err == nil
}

// themeOf is the appearance r's person chose, the system's for none.
func themeOf(r *http.Request) theme {
	if chosen, err := r.Cookie(ThemeCookie); err == nil {
		if chosen, named := ThemeIn(chosen.Value); named {
			return chosen
		}
	}
	return themeSystem
}

// ThemeCookie keeps the appearance a person chose in Settings, light or dark; none follows the system, as the app's choice does (#175 D1).
const ThemeCookie = "redix_theme"
