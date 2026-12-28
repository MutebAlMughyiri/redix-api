// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"database/sql"
	"errors"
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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// page is one drawing of the shell: who asks, in which language, and what its parts show.
type page struct {
	words    words
	language string
	// theme is the appearance the person chose, light or dark, or "" for the system's (#175 D1).
	theme  string
	host   string
	view   view
	assets assets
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
	// joins are the caller's join requests waiting or rejected, under their projects in the project menu (redix-api #202 D4).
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
	found, err := s.words.of(r.Context(), s.Database.Queries(), language)
	if err != nil {
		return page{}, err
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	p := page{words: found, language: language, theme: themeOf(r), host: host, view: viewOf(r), assets: s.assets, details: templ.NopComponent,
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
	tab, opened := contents[p.view.Active]
	switch {
	case !opened:
	case !p.inProject() && !slices.Contains(projectFree, p.view.Active):
		p.content = projectList(p)
	case p.tabRefusal(p.view.Active) != "":
		p.content = refusedTab(p, p.tabRefusal(p.view.Active))
	default:
		front := p.view.recordOf(r)
		p.searching, p.searchOpened = searchOpen(front.URL.Query()), front.URL.Query().Get("opened") == "1"
		p.content, err = tab(s, front, p)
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
		return templ.Attributes{"data-tip": p.words.Of("web.close")}
	}
	return templ.Attributes{"data-tip": p.shortcut("web.close", "Alt+W")}
}

// menuItem is an item of the side menu: its tab's name and its title's word.
type menuItem struct{ name, title string }

// tab draws a built feature's tab for p's caller in their project. The error is the database's.
type tab func(s site, r *http.Request, p page) (templ.Component, error)

// built says whether a feature opens item's tab; an item none opens stands gray (#161 R15).
func (item menuItem) built() bool {
	_, built := contents[item.name]
	return built
}

// itemRefusal is why p's caller may not open item, or "" while they may: the permission they lack, or, for an item parked until its feature
// is built, that it comes in the next release (redix-api #208 R1, findings row 536). The side menu draws a refused item gray with it.
func (p page) itemRefusal(item menuItem) string {
	if refusal := p.tabRefusal(item.name); refusal != "" || item.built() {
		return refusal
	}
	return p.words.Of("common.nextRelease")
}

// dailyMenu are the side menu's items used every day, and foldedMenu those used now and then, folded under More until it is opened (the owner,
// 23 Nov 2026, findings row 307); together, sideMenu, in the order the app's drawer lists them (#161, the shell). Expenses and Revenue, each
// side's item reports, are items of their own, and so are «رأس المال», «توزيعات الأرباح» and «المبيعات», after them as in the app's Project
// settings (redix-api #226 R6, #229 D1), and VAT refund stands under More, where the app keeps all three on its Reports screen (findings row
// 316; built the owner, 28 Dec 2026, redix-app #113). The project's files are no item: Export tables, Import a file, Archive and Retrieve stand in More info, in
// the app and here (the owner, 8 Dec 2026).
var (
	dailyMenu = []menuItem{
		{"home", "web.home"}, {"entries", "entries.title"}, {"approvals", "approvals.title"}, {"accounts", "accounts.title"},
		{"suppliers", "suppliers.title"}, {"contracts", "contracts.title"}, {"reports", "reports.title"}, {"expenses", "summary.expenses"},
		{"revenue", "summary.revenue"}, {"capital", "items.capital"}, {"distributions", "items.distributions"}, {"sales", "items.sales"},
		{"projectHistory", "history.projectTitle"}, {"users", "users.title"},
	}
	foldedMenu = []menuItem{
		{"requests", "permissionRequests.listTitle"}, {"joinRequests", "joinRequests.title"}, {"items", "categories.items"}, {"columns", "columns.title"},
		{"paymentMethods", "paymentMethods.title"}, {"projectInfo", "projectInfo.title"},
		{"myPermissions", "permissions.mine"}, {"documents", "documents.title"}, {"vat", "vat.title"},
	}
	sideMenu = slices.Concat(dailyMenu, foldedMenu)
)

// foldedOpen says whether More opens with the page: when the tab in front is one of its items, so the item stays in sight. More is always
// drawn: My permissions, under it, needs no permission.
func (p page) foldedOpen() bool {
	return slices.ContainsFunc(foldedMenu, func(item menuItem) bool { return item.name == p.view.Active })
}

// tabNeeds is what a tab needs, of the side menu or opened from a page: any one of its permissions, the first named in its reason; a tab missing
// here needs none (redix-api #208 R1).
var tabNeeds = map[string][]access.Permission{
	"addEntry": {access.RecordEntries, access.RecordRevenue, access.RecordPartnersEquity}, "approvals": {access.SeeApprovals}, "approvalHistory": {access.SeeApprovalHistory},
	"accounts": {access.SeeAccounts}, "accountHistory": {access.SeeAccountHistory}, "reconcile": {access.ReconcileAccounts},
	"suppliers": {access.SeeSuppliers}, "contracts": {access.SeeContracts}, "reports": {access.SeeReports}, "periodicReport": {access.SeeReports},
	"expenses": {access.SeeExpenses}, "revenue": {access.SeeRevenue}, "capital": {access.SeePartnersEquity},
	"distributions": {access.SeePartnersEquity}, "sales": {access.SeeRevenue}, "itemReport": {access.SeeItemReports, access.SeeContractReports},
	"vat": {access.SeeVat}, "projectHistory": {access.SeeProjectHistory}, "users": {access.SeeUsers}, "newUser": {access.AddUsers},
	"userPermissions": {access.SeeUsers}, "requests": {access.SeePermissionRequests}, "joinRequests": {access.SeeJoinRequests},
	"joinRequest": {access.SeeJoinRequests}, "items": {access.SeeStructure}, "columns": {access.SeeStructure},
	"paymentMethods": {access.SeePaymentMethods}, "documents": {access.SeeDocuments}, "loadFile": {access.ImportProjectFile},
	"retrieve": {access.RetrieveProject},
}

// tabRefusal is why p's caller may not open the tab named name, «يحتاج صلاحية «...»», or "" while they may (redix-api #208 R1, R9): the side
// menu draws its item gray with it, and the tab, asked for by its address, shows it alone. Before a project is chosen there is none: every
// project's tab shows the project list (findings row 374).
func (p page) tabRefusal(name string) string {
	needs := tabNeeds[name]
	if !p.inProject() || len(needs) == 0 || slices.ContainsFunc(needs, p.may) {
		return ""
	}
	return p.lacking(needs[0])
}

// pageTabs are the tabs a page opens that the side menu does not list: Add entry, from Entries' button, and an entry's Change, from the
// details panel (redix-api #166); the approval history, from Approvals (#167); Register new project, from the project menu (#164); the count
// of the actual balances and the account history, from Accounts (#168); an item's or a contract's
// report, from a side's item reports, and a periodic report, from Reports (#171); My history, from My account in the status bar (#172,
// findings row 306); New user and a person's Permissions, from Users, and Ask for permissions, from My permissions (#173); Notifications, from
// the top bar, and Registered projects, from Settings' list in My account (#175, findings row 321); Import a file and Retrieve, from More info
// (the owner, 8 Dec 2026); Access existing project, from the project menu, and a join request, from Join requests (redix-api #202).
var pageTabs = []menuItem{{"addEntry", "entries.new"}, {"changeEntry", "entries.edit"}, {"approvalHistory", "approvals.history"}, {"registerProject", "projects.new"}, {"reconcile", "reconciliations.enterTitle"}, {"accountHistory", "accounts.history"}, {"itemReport", "contracts.item"}, {"periodicReport", "reports.periodic"}, {"myHistory", "history.myTitle"}, {"newUser", "users.new"}, {"userPermissions", "permissions.title"}, {"permissionRequest", "permissionRequests.title"}, {"notifications", "notifications.title"}, {"registered", "registered.title"}, {"loadFile", "projects.importFile"}, {"retrieve", "projects.retrieve"}, {"joinProject", "projects.join"}, {"joinRequest", "joinRequest.title"}}

// contents are what each built feature's tab shows, by its item's name; an item with none stands gray until its feature is built (#161 R15).
var contents = map[string]tab{
	"home":              site.homeTab,
	"entries":           site.entriesTab,
	"addEntry":          site.addEntryTab,
	"approvals":         site.approvalsTab,
	"accounts":          site.accountsTab,
	"suppliers":         site.suppliersTab,
	"contracts":         site.contractsTab,
	"reports":           site.reportsTab,
	"expenses":          site.expensesTab,
	"revenue":           site.revenueTab,
	"capital":           site.capitalTab,
	"distributions":     site.distributionsTab,
	"sales":             site.salesTab,
	"itemReport":        site.itemReportTab,
	"periodicReport":    site.periodicReportTab,
	"projectHistory":    site.projectHistoryTab,
	"myHistory":         site.myHistoryTab,
	"users":             site.usersTab,
	"newUser":           site.newUserTab,
	"userPermissions":   site.userPermissionsTab,
	"vat":               site.vatTab,
	"myPermissions":     site.myPermissionsTab,
	"items":             site.itemsTab,
	"columns":           site.columnsTab,
	"paymentMethods":    site.paymentMethodsTab,
	"projectInfo":       site.projectInfoTab,
	"notifications":     site.notificationsTab,
	"registered":        site.registeredTab,
	"permissionRequest": site.askTab,
	"requests":          site.requestsTab,
	"reconcile":         site.countTab,
	"accountHistory":    site.accountHistoryTab,
	"approvalHistory":   site.approvalHistoryTab,
	"registerProject":   site.registerTab,
	"changeEntry":       site.changeEntryTab,
	"documents":         site.documentsTab,
	"loadFile":          site.loadFileTab,
	"retrieve":          site.retrieveTab,
	"joinProject":       site.joinTab,
	"joinRequests":      site.joinRequestsTab,
	"joinRequest":       site.joinRequestTab,
}

// tabTitle is what an open tab is called: the name of the record a record tab shows, when it names one, otherwise its page's word.
func (p page) tabTitle(item menuItem) string {
	if title := p.recordTitles[item.name]; title != "" {
		return title
	}
	return p.words.Of(item.title)
}

// recordTitlesOf names the item an open item's report shows, by its item or its contract's, which its tab is called instead of «البند» (the
// owner, 23 Nov 2026), a built-in one in the reader's language (findings row 660). A record not in the project - the tab kept from another project - is called by its page's word. The error is the
// database's.
func (s site) recordTitlesOf(ctx context.Context, p page) (map[string]string, error) {
	record, _ := url.ParseQuery(p.view.Records["itemReport"])
	read := s.Database.Queries()
	itemID, _ := uuid.Parse(record.Get("item"))
	if contractID, _ := uuid.Parse(record.Get("contract")); contractID != uuid.Nil {
		contract, err := read.ContractOf(ctx, store.ContractOfParams{ID: contractID, ProjectID: p.project.ID})
		if err != nil {
			return nil, ignoreMissing(err)
		}
		itemID = contract.ItemTable.ItemID
	}
	if itemID == uuid.Nil {
		return nil, nil
	}
	item, _, found, err := structure.ViewOf(ctx, read, p.project.ID, itemID, p.caller.Language)
	if err != nil || !found {
		return nil, err
	}
	return map[string]string{"itemReport": item.Name}, nil
}

// ignoreMissing is the error given, but none for a row not found.
func ignoreMissing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

// openTabs are the open tabs' items, in the order they were opened.
func (p page) openTabs() []menuItem {
	var open []menuItem
	for _, name := range p.view.Tabs {
		for _, item := range slices.Concat(sideMenu, pageTabs) {
			if item.name == name {
				open = append(open, item)
			}
		}
	}
	return open
}

// lineDragged moves a line the person drags (dragLine): the part beside it takes the pointer's distance from the start or the end, as data-edge
// says in the page's direction, of the box data-within names, between data-least and data-most pixels and leaving the content 320; it is set on
// the shell as the CSS variable data-width and in the View menu's field data-keeps (#161 R10).
const lineDragged = `if (!this.hasPointerCapture(event.pointerId)) return; ` +
	`const box = this.closest(this.dataset.within).getBoundingClientRect(), fromLeft = (this.dataset.edge === 'start') !== (getComputedStyle(this).direction === 'rtl'); ` +
	`const along = fromLeft ? event.clientX - box.left : box.right - event.clientX; ` +
	`const width = Math.round(Math.max(+this.dataset.least, Math.min(+this.dataset.most, box.width - 320, along))); ` +
	`this.closest('.shell').style.setProperty(this.dataset.width, width + 'px'); document.getElementById(this.dataset.keeps).value = width`

// shellKeys is the shell's one keydown handler (see document): Alt+1, Alt+W, / and Esc. It and the lists' handlers below are constants of our own, holding no
// person's data, so the templates write them as trusted script.
const shellKeys = `if (event.altKey && event.code === 'Digit1' && document.getElementById('web.view.sideMenu')) { event.preventDefault(); ` +
	`document.getElementById('web.view.sideMenu').click() } ` +
	`const front = event.altKey && event.code === 'KeyW' && document.querySelector('.tab[aria-selected=true] .close'); ` +
	`if (front) { event.preventDefault(); front.click() } ` +
	`const search = event.key === '/' && !event.target.closest('input, textarea, select, [contenteditable]') && document.querySelector('[id="web.content"] .search-toggle[aria-expanded="false"]'); ` +
	`if (search) { event.preventDefault(); search.click() } ` +
	`const details = document.getElementById('web.details'); ` +
	`if (event.key === 'Escape' && details && details.hasChildNodes() && !document.querySelector(':popover-open, dialog[open]')) { event.preventDefault(); ` +
	closeDetails + `; const shown = document.querySelector('.grid [aria-selected=true]'); if (shown) shown.focus() }`

// closeDetails is the one way the details panel closes - its ✕, a form's Cancel, Esc: it empties the panel and forgets the row the tab in front
// had selected, so the panel stops following it until a row is chosen again (the owner, 23 Nov 2026, findings row 325: "Follow, until closed").
const closeDetails = `document.getElementById('web.details').replaceChildren(); ` +
	`const shut = document.querySelector('.tab[aria-selected=true]'); if (shut && window.selected) delete window.selected[shut.id]`

// selectRow defines select, which marks one row of a list as the selected one and, when the details panel shows it, keeps it as the selection of
// the tab in front, so the panel comes back to it when that tab does (findings row 293); both of a list's handlers start with it. A row that
// opens a tab of its own - an item's report, a periodic report - is not kept, or bringing its list back would open that tab again (findings
// row 326).
const selectRow = `window.selected = window.selected || {}; ` +
	`window.select = window.select || (row => { row.closest('tbody').querySelectorAll('[aria-selected=true]').forEach(other => ` +
	`other.setAttribute('aria-selected', 'false')); row.setAttribute('aria-selected', 'true'); ` +
	`const front = document.querySelector('.tab[aria-selected=true]'), address = row.getAttribute('hx-get'); ` +
	`if (front && address.startsWith('/details/')) window.selected[front.id] = address }); `

// followSelection is the shell's one settle handler (see document): when a tab's content comes from /tab/ - the tab brought to the front, or its
// filters changed -, the row that tab last selected is selected again and shown, so the one details panel always shows what the tab in front
// has selected (the owner, 23 Nov 2026, findings row 293: "one view panel and changed based on selected"). A list redrawn beside the panel
// after a change is not a tab arriving, and the panel keeps what it says.
const followSelection = selectRow + `const path = event.detail.pathInfo && event.detail.pathInfo.requestPath; ` +
	`if (event.target.id !== 'web.content' || !path || !path.startsWith('/tab/')) return; ` +
	`const front = document.querySelector('.tab[aria-selected=true]'), address = front && window.selected[front.id]; ` +
	`const row = address && [...event.target.querySelectorAll('tr[hx-get]')].find(each => each.getAttribute('hx-get') === address); ` +
	`if (row) { select(row); row.click() }`

// listKeys are a list's own keys, which every list of the shell carries (the base design): a click or Enter shows a row in the details panel;
// Up, Down, Home and End move the selection, and the panel follows it while it is open.
const listKeys = selectRow + `const row = event.target.closest('tr[hx-get]'); if (!row) return; ` +
	`const rows = [...this.querySelectorAll('tr[hx-get]')], at = rows.indexOf(row); ` +
	`if (event.key === 'Enter') { event.preventDefault(); row.click(); return } ` +
	`const next = rows[{ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: rows.length - 1}[event.key]]; if (!next) return; ` +
	`event.preventDefault(); next.focus(); if (document.getElementById('web.details').hasChildNodes()) { next.click() } else { select(next) }`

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

// searchGroup is what a list's search keeps of a group's members, and whether the group shows, as the app's ListSearch.groupOf: every member
// when the group's own name holds the text, otherwise the members that hold it, a group keeping none hidden; nothing typed keeps everything.
func searchGroup[T any](text, name string, members []T, textOf func(T) string) ([]T, bool) {
	if searchHolds(text, name) {
		return members, true
	}
	kept := slices.DeleteFunc(slices.Clone(members), func(member T) bool { return !searchHolds(text, textOf(member)) })
	return kept, len(kept) > 0
}

// listSelects marks the row a click shows as the selected one.
const listSelects = selectRow + `const row = event.target.closest('tr[hx-get]'); if (row) select(row)`

// sayFailure writes in the status bar's failure line why a request after signing in came back refused or failed, which htmx swaps nowhere
// (htmxConfig) - the permission taken since the page was drawn, the thing gone, no connection or the server failing - and hides it again once one
// succeeds (findings row 690). Before signing in there is no line: each form there says its own.
const sayFailure = `const line = document.getElementById('web.failure'), status = event.detail.xhr.status; if (!line) return; ` +
	`line.hidden = event.detail.successful; line.textContent = status === 0 ? line.dataset.noConnection : status === 403 ? line.dataset.forbidden : ` +
	`status === 404 ? line.dataset.notFound : line.dataset.failed`

// sayNoConnection is what a sign-in form shows when its request never reached the server: its refusal line says the form's no-connection word
// (findings row 386).
const sayNoConnection = `const message = this.querySelector('.refusal'); message.textContent = this.dataset.noConnection; message.hidden = false`

// countCodeDown counts down, in a code form's codeTimer line, the minutes its code may still be typed (the owner, 11 Dec 2026); once they are out
// the line says the code has expired, as a refusal, and the form's submit grays until another code's form takes its place. It stops when its line
// is gone. Sign-in and My email both run it (redix-api findings row 508).
const countCodeDown = `const timer = this.querySelector('[data-seconds]'), ends = Date.now() + timer.dataset.seconds * 1000; ` +
	`const tick = () => { const left = Math.ceil((ends - Date.now()) / 1000); ` +
	`if (left > 0 && timer.isConnected) { timer.textContent = timer.dataset.expiresIn.replace('{0}', Math.floor(left / 60) + ':' + String(left % 60).padStart(2, '0')); return } ` +
	`clearInterval(ticking); if (!timer.isConnected) return; ` +
	`timer.textContent = timer.dataset.expired; timer.className = 'refusal'; this.querySelector('[type="submit"]').disabled = true }; ` +
	`const ticking = setInterval(tick, 1000); tick()`

// foldGroup folds a category's row open onto its items, or shut, on a side's item reports (the owner's redesign, 23 Nov 2026); foldKeys does it
// for Enter and Space.
const foldGroup = `const group = this.closest('tbody'); group.toggleAttribute('data-open'); this.setAttribute('aria-expanded', group.hasAttribute('data-open'))`

const foldKeys = `if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); this.click() }`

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
