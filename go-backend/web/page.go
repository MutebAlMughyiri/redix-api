// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// page is one drawing of the shell: who asks, in which language, and what its parts show.
type page struct {
	words    words
	language string
	// theme is the appearance the person chose (#175 D1).
	theme  theme
	host   string
	view   view
	assets assets
	// contents are the site's built tabs, the side menu drawing one none opens gray (#161 R15).
	contents map[string]tab
	// me: the signed-in person; the zero user before anyone signs in.
	me store.User
	// searching says whether the tab in front shows its search, and searchOpened that it was just opened, its field taking the cursor (#180).
	searching, searchOpened bool
	// caller is who is signed in, and what they hold; the zero caller before anyone is.
	caller access.Caller
	// projects are the projects the caller may read or started, as the app's project list shows them (redix-api #165).
	projects []projects.View
	// project is the project the caller works in, the one the top bar names; the zero view while they choose one.
	project projects.View
	// defaultProject is the project the caller's sign-in opens straight into, starred in their list; uuid.Nil when none is (AC-37.1).
	defaultProject uuid.UUID
	// joins are the first page of the caller's join requests waiting or rejected, under their projects in the project menu (redix-api #202 D4),
	// as GET /join-requests/mine answers it (redix-api #235).
	joins []users.JoinRequestView
	// emails are the caller's email choices, counted under Settings' email (redix-api #124).
	emails users.EmailChoices
	// vatRate is the VAT rate in force, 15 for 15%, under Settings' VAT rate (redix-api #198).
	vatRate string
	// in shows the side menu and the tabs: someone is signed in.
	in bool
	// arriving plays the parts' motion once, in the answer to signing in (#161 R6).
	arriving bool
	// notice is what Register new project's form says above its fields, once, in the answer that brought it: the project waits for the admin.
	notice string
	// notificationLink is the emailed notification link the page was opened at, which it posts as it loads, to open the notification as its row
	// does; "" for every other page (redix-api #232 R1).
	notificationLink string
	// details is what the shell's details panel shows when the whole shell is drawn: nothing, or the entry a notification opened.
	details templ.Component
	// said is what the change that brought the front tab there said, for the tab to show: Ask for permissions' sent, on My permissions.
	said said
	// recordTitles name what the open record tabs show, which their titles say instead of their page's word: an item's report, its item (the
	// owner, 23 Nov 2026).
	recordTitles map[string]string
	// google offers signing in with Google, where the instance is set up for it (redix-api #188 R7).
	google bool
	// stores are the stores the sign-in names, each a link once it lists REDIX (redix-api #162).
	stores []storeLink
	// monitoringURL is the Grafana Shared settings › Monitoring opens (redix-api #151).
	monitoringURL string
	content       templ.Component
}

// words are one language's words by key (translations); a key with no word shows itself, so a missing word is seen, never hidden.
type words map[string]string

// Of is key's word, each {n} in it filled with fill[n] (translations.Fill).
func (w words) Of(key string, fill ...string) string {
	word, found := w[key]
	if !found {
		return key
	}
	return translations.Fill(word, fill...)
}

// languageCookie keeps the language a person chose (#80 D11).
const languageCookie = "redix_language"

// languageOf is the language r asks in: the one its person chose, else the browser's, Arabic for any but English (web.Language).
func languageOf(r *http.Request) string {
	if chosen, err := r.Cookie(languageCookie); err == nil && slices.Contains(web.Languages, chosen.Value) {
		return chosen.Value
	}
	return web.Language(r)
}

// page is the shell for r before anyone is known: its language and words, its view, and the host it answers on.
func (s site) page(r *http.Request) (page, error) {
	return s.pageIn(r, languageOf(r))
}

// pageIn is page in language, whatever r asks in: the app's pages through Google speak the app's language, not the phone browser's.
func (s site) pageIn(r *http.Request, language string) (page, error) {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	p := page{words: s.Words.In(language), language: language, theme: themeOf(r), host: host, view: viewOf(r, s.contents), assets: s.assets, contents: s.contents, details: templ.NopComponent,
		google: s.Google.Ready(), stores: s.stores(), monitoringURL: s.MonitoringURL}
	p.content = emptyContent(p)
	return p, nil
}

// open is p for caller, identified, with the tab in front drawn as its content: for the answers that draw the whole shell or bring a tab to the
// front, the only ones that show it (findings row 300). The error is the database's.
func (s site) open(r *http.Request, p page, caller access.Caller) (page, error) {
	p, err := s.identify(r, p, caller)
	if err != nil {
		return p, err
	}
	return s.front(r, p)
}

// front is p, already identified, with the tab in front drawn as its content: open's second half, which an action that identified the person
// itself asks rather than identifying them again (findings row 381). The error is the database's.
func (s site) front(r *http.Request, p page) (page, error) {
	var err error
	if p.recordTitles, err = s.recordTitlesOf(r.Context(), p); err != nil {
		return p, err
	}
	tab, opened := s.contents[p.view.Active]
	switch {
	case !opened:
	case !p.inProject() && !slices.Contains(projectFree, p.view.Active):
		p.content = projectList(p)
	case p.tabRefusal(p.view.Active) != "":
		p.content = refusedTab(p, p.tabRefusal(p.view.Active))
	default:
		front := p.view.recordOf(r)
		p.searching, p.searchOpened = searchOpen(front.URL.Query()), front.URL.Query().Get("opened") == "1"
		p.content, err = tab(front, p)
	}
	return p, err
}

// projectFree are the tabs that show while no project is chosen: the person's own. Every other one shows the project list until one is
// chosen, as the phone opens no project's screen before (findings row 374).
var projectFree = []string{"myHistory", "notifications", "registered", "registerProject", "joinProject"}

// identify is p for caller: who they are, their projects and the one they work in. Every action starts from it and reads only what it answers
// itself (findings row 300). The error is the database's.
func (s site) identify(r *http.Request, p page, caller access.Caller) (page, error) {
	var err error
	if p.me, err = s.Database.Queries().UserWithID(r.Context(), caller.UserID); err != nil {
		return p, err
	}
	p.in, p.caller = true, caller
	p.caller.Language = p.language
	if p.projects, err = projects.List(r.Context(), s.Database.Queries(), s.Book, s.Clock.Now(), caller.UserID); err != nil {
		return p, err
	}
	if p.defaultProject, err = projects.DefaultOf(r.Context(), s.Database.Queries(), caller.UserID, caller.Access); err != nil {
		return p, err
	}
	if p.joins, err = users.JoinRequestsOf(r.Context(), s.Database.Queries(), caller.UserID); err != nil {
		return p, err
	}
	p.joins, _ = paging.PageOf(p.caller.Paging, p.joins, nil)
	if p.vatRate, err = config.VatRateOf(r.Context(), s.Database.Queries()); err != nil {
		return p, err
	}
	if p.emails, err = users.EmailChoicesOf(r.Context(), s.Database.Queries(), caller.UserID); err != nil {
		return p, err
	}
	p.project = p.projectOf()
	return p, nil
}

// direction is the way p's language reads.
func (p page) direction() string {
	if p.language == "ar" {
		return "rtl"
	}
	return "ltr"
}

// arrow is the web's one arrow, the side menu's: More and My account turn it to point down or up (findings row 314).
const arrow = "»"

// foldArrow folds the side menu toward its edge: the menu stands on the right in Arabic, on the left in English (#161 R7).
func (p page) foldArrow() string {
	if p.language == "ar" {
		return "»"
	}
	return "«"
}

// unfoldArrow brings the side menu back.
func (p page) unfoldArrow() string {
	if p.language == "ar" {
		return "«"
	}
	return "»"
}

// shortcut is key's word with the shortcut that does the same, kept whole inside Arabic text.
func (p page) shortcut(key, keys string) string {
	return p.words.Of(key) + " \u2068(" + keys + ")\u2069"
}

// closeTip is the tip of a tab's close button: Close, and on the tab in front Alt+W too, which closes it from anywhere (findings rows 308, 319).
func (p page) closeTip(name string) templ.Attributes {
	if name != p.view.Active {
		return templ.Attributes{"data-tip": p.words.Of(translations.WebClose)}
	}
	return templ.Attributes{"data-tip": p.shortcut(translations.WebClose, "Alt+W")}
}

// postedIDs is the ids a reorder posts in their new order, comma separated, leaving out what is no id (findings row 386).
func postedIDs(r *http.Request) []uuid.UUID {
	var ids []uuid.UUID
	for id := range strings.SplitSeq(r.PostFormValue("ids"), ",") {
		if parsed, err := uuid.Parse(id); err == nil {
			ids = append(ids, parsed)
		}
	}
	return ids
}

// logoSVG is REDIX's mark, written once: drawn in the top bar, and the browser tab's icon.
const logoSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" aria-hidden="true"><rect width="1024" height="1024" fill="#0E6B68"/>` +
	`<g stroke="#FFFFFF" fill="none"><path d="M276 430 L512 250 L748 430" stroke-width="76" stroke-linecap="round" stroke-linejoin="round"/>` +
	`<path d="M410 444 V780" stroke-width="96"/><path d="M410 492 H560 A104 104 0 0 1 560 700 H410" stroke-width="96"/>` +
	`<path d="M536 700 L640 780" stroke-width="96"/></g></svg>`

// logoIcon is the browser tab's icon: the logo inside the page, so no request asks for /favicon.ico.
var logoIcon = templ.SafeURL("data:image/svg+xml," + url.PathEscape(logoSVG))

// swapOutOfBand marks a part an answer carries beside its content, so htmx puts it in its place by its id.
func swapOutOfBand(outOfBand bool) templ.Attributes {
	if outOfBand {
		return templ.Attributes{"hx-swap-oob": "true"}
	}
	return templ.Attributes{}
}

// sees says whether p's caller sees tableID's entries.
func (p page) sees(tableID uuid.UUID) bool { return p.caller.Access.Sees(p.project.ID, tableID) }
