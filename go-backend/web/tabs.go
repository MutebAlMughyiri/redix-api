// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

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
	return p.words.Of(translations.CommonNextRelease)
}

// dailyMenu are the side menu's items used every day, and foldedMenu those used now and then, folded under More until it is opened (the owner,
// 23 Nov 2026, findings row 307); together, sideMenu, in the order the app's drawer lists them (#161, the shell). Expenses and Revenue, each
// side's item reports, are items of their own, and so are «رأس المال», «توزيعات الأرباح» and «المبيعات», after them as in the app's Project
// settings (redix-api #226 R6, #229 D1), and VAT refund stands under More, where the app keeps all three on its Reports screen (findings row
// 316; built the owner, 28 Dec 2026, redix-app #113). The project's files are no item: Export tables, Import a file, Archive and Retrieve stand in More info, in
// the app and here (the owner, 8 Dec 2026).
var (
	dailyMenu = []menuItem{
		{"home", translations.WebHome}, {"entries", translations.EntriesTitle}, {"approvals", translations.ApprovalsTitle}, {"accounts", translations.AccountsTitle},
		{"suppliers", translations.SuppliersTitle}, {"contracts", translations.ContractsTitle}, {"reports", translations.ReportsTitle}, {"expenses", translations.SummaryExpenses},
		{"revenue", translations.SummaryRevenue}, {"capital", translations.ItemsCapital}, {"distributions", translations.ItemsDistributions}, {"sales", translations.ItemsSales},
		{"projectHistory", translations.HistoryProjectTitle}, {"users", translations.UsersTitle},
	}
	foldedMenu = []menuItem{
		{"requests", translations.PermissionRequestsListTitle}, {"joinRequests", translations.JoinRequestsTitle}, {"items", translations.CategoriesItems}, {"columns", translations.ColumnsTitle},
		{"paymentMethods", translations.PaymentMethodsTitle}, {"projectInfo", translations.ProjectInfoTitle},
		{"myPermissions", translations.PermissionsMine}, {"documents", translations.DocumentsTitle}, {"vat", translations.VatTitle},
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
var pageTabs = []menuItem{{"addEntry", translations.EntriesNew}, {"changeEntry", translations.EntriesEdit}, {"approvalHistory", translations.ApprovalsHistory}, {"registerProject", translations.ProjectsNew}, {"reconcile", translations.ReconciliationsEnterTitle}, {"accountHistory", translations.AccountsHistory}, {"itemReport", translations.ContractsItem}, {"periodicReport", translations.ReportsPeriodic}, {"myHistory", translations.HistoryMyTitle}, {"newUser", translations.UsersNew}, {"userPermissions", translations.PermissionsTitle}, {"permissionRequest", translations.PermissionRequestsTitle}, {"notifications", translations.NotificationsTitle}, {"registered", translations.RegisteredTitle}, {"loadFile", translations.ProjectsImportFile}, {"retrieve", translations.ProjectsRetrieve}, {"joinProject", translations.ProjectsJoin}, {"joinRequest", translations.JoinRequestTitle}}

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
