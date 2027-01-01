// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations/wordkey"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// Page is one drawing of the shell: who asks, in which language, and what its parts show.
type Page struct {
	Words    words
	Language string
	// theme is the appearance the person chose (#175 D1).
	theme  theme
	host   string
	View   View
	assets assets
	// contents are the site's built tabs, the side menu drawing one none opens gray (#161 R15).
	contents map[string]tab
	// Me: the signed-in person; the zero user before anyone signs in.
	Me store.User
	// Searching says whether the tab in front shows its search, and SearchOpened that it was just opened, its field taking the cursor (#180).
	Searching, SearchOpened bool
	// Caller is who is signed in, and what they hold; the zero caller before anyone is.
	Caller access.Caller
	// projects are the projects the caller may read or started, as the app's project list shows them (redix-api #165).
	projects []projects.View
	// Project is the project the caller works in, the one the top bar names; the zero view while they choose one.
	Project projects.View
	// defaultProject is the project the caller's sign-in opens straight into, starred in their list; uuid.Nil when none is (AC-37.1).
	defaultProject uuid.UUID
	// joins are the first page of the caller's join requests waiting or rejected, under their projects in the project menu (redix-api #202 D4),
	// as GET /join-requests/mine answers it (redix-api #235).
	joins []users.JoinRequestView
	// emails are the caller's email choices, counted under Settings' email (redix-api #124).
	emails users.EmailChoices
	// VatRate is the VAT rate in force, 15 for 15%, under Settings' VAT rate (redix-api #198).
	VatRate string
	// in shows the side menu and the tabs: someone is signed in.
	In bool
	// arriving plays the parts' motion once, in the answer to signing in (#161 R6).
	arriving bool
	// Notice is what Register new project's form says above its fields, once, in the answer that brought it: the project waits for the admin.
	Notice string
	// notificationLink is the emailed notification link the page was opened at, which it posts as it loads, to open the notification as its row
	// does; "" for every other page (redix-api #232 R1).
	NotificationLink string
	// details is what the shell's details panel shows when the whole shell is drawn: nothing, or the entry a notification opened.
	Details templ.Component
	// said is what the change that brought the front tab there said, for the tab to show: Ask for permissions' sent, on My permissions.
	Said Said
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

// Page is the shell for r before anyone is known: its language and words, its view, and the host it answers on.
func (s Site) Page(r *http.Request) (Page, error) {
	return s.pageIn(r, languageOf(r))
}

// pageIn is page in language, whatever r asks in: the app's pages through Google speak the app's language, not the phone browser's.
func (s Site) pageIn(r *http.Request, language string) (Page, error) {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	p := Page{Words: s.Words.In(language), Language: language, theme: themeOf(r), host: host, View: viewOf(r, s.Contents), assets: s.assets, contents: s.Contents, Details: templ.NopComponent,
		google: s.Google.Ready(), stores: s.stores(), monitoringURL: s.MonitoringURL}
	p.content = emptyContent(p)
	return p, nil
}

// Open is p for caller, identified, with the tab in front drawn as its content: for the answers that draw the whole shell or bring a tab to the
// front, the only ones that show it (findings row 300). The error is the database's.
func (s Site) Open(r *http.Request, p Page, caller access.Caller) (Page, error) {
	p, err := s.Identify(r, p, caller)
	if err != nil {
		return p, err
	}
	return s.Front(r, p)
}

// Front is p, already identified, with the tab in front drawn as its content: open's second half, which an action that identified the person
// itself asks rather than identifying them again (findings row 381). The error is the database's.
func (s Site) Front(r *http.Request, p Page) (Page, error) {
	var err error
	if p.recordTitles, err = s.recordTitlesOf(r.Context(), p); err != nil {
		return p, err
	}
	tab, opened := s.Contents[p.View.Active]
	switch {
	case !opened:
	case !p.InProject() && !slices.Contains(projectFree, p.View.Active):
		p.content = projectList(p)
	case p.TabRefusal(p.View.Active) != "":
		p.content = RefusedTab(p, p.TabRefusal(p.View.Active))
	default:
		front := p.View.recordOf(r)
		p.Searching, p.SearchOpened = searchOpen(front.URL.Query()), front.URL.Query().Get("opened") == "1"
		p.content, err = tab(front, p)
	}
	return p, err
}

// projectFree are the tabs that show while no project is chosen: the person's own. Every other one shows the project list until one is
// chosen, as the phone opens no project's screen before (findings row 374).
var projectFree = []string{"myHistory", "notifications", "registered", "registerProject", "joinProject"}

// Identify is p for caller: who they are, their projects and the one they work in. Every action starts from it and reads only what it answers
// itself (findings row 300). The error is the database's.
func (s Site) Identify(r *http.Request, p Page, caller access.Caller) (Page, error) {
	var err error
	if p.Me, err = s.Database.Queries().UserWithID(r.Context(), caller.UserID); err != nil {
		return p, err
	}
	p.In, p.Caller = true, caller
	p.Caller.Language = p.Language
	if p.projects, err = projects.List(r.Context(), s.Database.Queries(), s.Book, s.Clock.Now(), caller.UserID); err != nil {
		return p, err
	}
	if p.defaultProject, err = projects.DefaultOf(r.Context(), s.Database.Queries(), caller.UserID, caller.Access); err != nil {
		return p, err
	}
	if p.joins, err = users.JoinRequestsOf(r.Context(), s.Database.Queries(), caller.UserID); err != nil {
		return p, err
	}
	p.joins, _ = paging.PageOf(p.Caller.Paging, p.joins, nil)
	if p.VatRate, err = config.VatRateOf(r.Context(), s.Database.Queries()); err != nil {
		return p, err
	}
	if p.emails, err = users.EmailChoicesOf(r.Context(), s.Database.Queries(), caller.UserID); err != nil {
		return p, err
	}
	p.Project = p.ProjectOf()
	return p, nil
}

// direction is the way p's language reads.
func (p Page) direction() string {
	if p.Language == "ar" {
		return "rtl"
	}
	return "ltr"
}

// Arrow is the web's one arrow, the side menu's: More and My account turn it to point down or up (findings row 314).
const Arrow = "»"

// foldArrow folds the side menu toward its edge: the menu stands on the right in Arabic, on the left in English (#161 R7).
func (p Page) foldArrow() string {
	if p.Language == "ar" {
		return "»"
	}
	return "«"
}

// unfoldArrow brings the side menu back.
func (p Page) unfoldArrow() string {
	if p.Language == "ar" {
		return "«"
	}
	return "»"
}

// shortcut is key's word with the shortcut that does the same, kept whole inside Arabic text.
func (p Page) shortcut(key, keys string) string {
	return p.Words.Of(key) + " \u2068(" + keys + ")\u2069"
}

// closeTip is the tip of a tab's close button: Close, and on the tab in front Alt+W too, which closes it from anywhere (findings rows 308, 319).
func (p Page) closeTip(name string) templ.Attributes {
	if name != p.View.Active {
		return templ.Attributes{"data-tip": p.Words.Of(wordkey.WebClose)}
	}
	return templ.Attributes{"data-tip": p.shortcut(wordkey.WebClose, "Alt+W")}
}

// PostedIDs is the ids a reorder posts in their new order, comma separated, leaving out what is no id (findings row 386).
func PostedIDs(r *http.Request) []uuid.UUID {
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

// SwapOutOfBand marks a part an answer carries beside its content, so htmx puts it in its place by its id.
func SwapOutOfBand(outOfBand bool) templ.Attributes {
	if outOfBand {
		return templ.Attributes{"hx-swap-oob": "true"}
	}
	return templ.Attributes{}
}

// Sees says whether p's caller sees tableID's entries.
func (p Page) Sees(tableID uuid.UUID) bool { return p.Caller.Access.Sees(p.Project.ID, tableID) }
