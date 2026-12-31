// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package web is REDIX's web front end, the second door into the same rules (redix-api #80, #161): pages this binary draws inside one shell, the
// base design the owner approved on 21 Nov 2026, each calling the owner the app's route calls. Every web file lives in this folder; the backend's
// packages hold none (#161 S14).
package web

import (
	"errors"
	"net/http"
	"runtime/debug"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/legal"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projectfile"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Version is the web's version, SemVer, raised by hand with each release as pubspec raises the app's (#161 S12).
const Version = "1.13.16"

// build is the web's build beside its version, " (b6ef37d)": the commit this program was built from, which Go stamps into every build made in
// the repository, so a tester tells one deploy from the next with no step to forget (the owner, 21 Nov 2026: "add web build number to the login
// page"). "" in a build with no commit stamped.
var build = func() string {
	info, _ := debug.ReadBuildInfo()
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return " (" + setting.Value[:min(7, len(setting.Value))] + ")"
		}
	}
	return ""
}()

// Parts are what the pages run on: the same database, sessions, codes, gate and access book as the app's API.
type Parts struct {
	Database db.DB
	Sessions auth.Sessions
	Codes    auth.Codes
	Gate     *access.Gate
	Book     *access.Book
	Clock    clock.Clock
	Typst    statement.Typst
	Links    attachments.Links
	ByLink   http.HandlerFunc
	// AttachmentsFolder keeps the files people send, the attachment store the app's routes keep them in (NFR-10).
	AttachmentsFolder string
	// Google signs people in with their Google account, on the web and, through the pages GoogleForTheApp draws, on the app (redix-api #188).
	Google auth.Google
	// Stores is REDIX's page in each store the sign-in names, "" for a store that does not list REDIX yet (redix-api #162 R4, R5).
	Stores environment.Stores
	// MonitoringURL is the Grafana Shared settings › Monitoring opens in a tab of its own, for whoever holds SeeMonitoring (redix-api #151 D11).
	MonitoringURL string
	// Importer brings project files in one at a time, the same one the app's route asks, so a web import queues behind an app's (redix-api #232).
	Importer projectfile.Importer
	// Words is every language's words, read as the server started, the same Book the app's bundle reads (findings row 763).
	Words translations.Book
}

// site draws the pages.
type site struct {
	Parts
	assets assets
	// contents are what each built feature's tab shows, by its item's name, each drawn into the site beside its routes; an item with none stands
	// gray until its feature is built (#161 R15).
	contents map[string]tab
	// nexts are the lists the web draws a page at a time, by their tab's name (redix-api #235 R5, D3): each draws the page after the row the
	// request's before names, with the tab's search and filter, as the rows it adds under those shown and the mark that asks the next. A before
	// that names no row of the list any more is errListChanged.
	nexts map[string]tab
}

// newSite is the site drawn from parts, its features' tabs and lists drawn into it beside their routes.
func newSite(parts Parts) site {
	return site{Parts: parts, assets: loadAssets(), contents: map[string]tab{}, nexts: map[string]tab{}}
}

// Routes is every page of the web, behind Go's own cross-origin check, which refuses a form another site posts (#161 R17).
func Routes(parts Parts) http.Handler {
	s := newSite(parts)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /web-anyway", s.webAnyway)
	mux.HandleFunc("GET /assets/{file}", s.assets.serve)
	mux.HandleFunc("POST /sign-in", s.askForCode)
	mux.HandleFunc("POST /sign-in/code", s.signIn)
	mux.HandleFunc("POST /sign-in/back", s.backToSignIn)
	mux.HandleFunc("GET /google/start", s.googleStart)
	mux.HandleFunc("GET /google/callback", s.googleCallback)
	mux.HandleFunc("POST /register", s.working(s.register))
	mux.HandleFunc("POST /register/units", s.registerUnits)
	mux.HandleFunc("POST /sign-out", s.signOut)
	mux.HandleFunc("GET /tab/{name}", s.viewing(s.openTab))
	mux.HandleFunc("DELETE /tab/{name}", s.viewing(s.closeTab))
	mux.HandleFunc("POST /view", s.keepView)
	mux.HandleFunc("POST /columns/{list}", s.viewing(s.chooseColumns))
	mux.HandleFunc("GET /details/entry/{id}", s.working(s.entryDetails))
	mux.HandleFunc("POST /entry/{id}/{action}", s.working(s.entryAction))
	mux.HandleFunc("POST /entry", s.working(s.recordEntry))
	mux.HandleFunc("POST /entry/supplier", s.working(s.quickAddSupplier))
	mux.HandleFunc("POST /entry/{id}", s.working(s.changeEntry))
	mux.HandleFunc("GET /entry-figures", s.working(s.entryFigures))
	mux.HandleFunc("GET /entries-count", s.working(s.entriesCount))
	mux.HandleFunc("GET /next/{name}", s.working(s.nextPage))
	mux.HandleFunc("POST /approvals/approve", s.inProjectForm(s.approveSelected))
	mux.HandleFunc("GET /approval-history", s.historyMore("approvalHistory", s.approvalHistoryOf))
	mux.HandleFunc("GET /details/account/{id}", s.workingIn("accounts", s.accountDetails))
	mux.HandleFunc("POST /account/{id}/{action}", s.working(s.accountAction))
	mux.HandleFunc("GET /details/account/new", s.working(s.newAccountForm))
	mux.HandleFunc("POST /account", s.working(s.keepAccount))
	mux.HandleFunc("POST /account/{id}/edit", s.working(s.keepAccount))
	mux.HandleFunc("GET /details/transfer", s.working(s.transferDetails))
	mux.HandleFunc("POST /transfer", s.inProjectForm(s.transfer))
	mux.HandleFunc("GET /count-figures", s.working(s.countFigures))
	mux.HandleFunc("POST /count", s.inProjectForm(s.keepCount))
	mux.HandleFunc("GET /account-history", s.historyMore("accountHistory", s.accountHistoryOf))
	mux.HandleFunc("GET /details/supplier/{id}", s.workingIn("suppliers", s.supplierDetailsPanel))
	mux.HandleFunc("GET /details/supplier/new", s.working(s.newSupplierForm))
	mux.HandleFunc("POST /supplier", s.working(s.keepSupplier))
	mux.HandleFunc("POST /supplier/{id}/{action}", s.working(s.keepSupplier))
	mux.HandleFunc("GET /details/contract/{id}", s.workingIn("contracts", s.contractDetails))
	mux.HandleFunc("GET /details/contract/new", s.working(s.newContractForm))
	mux.HandleFunc("POST /contract", s.working(s.keepContract))
	mux.HandleFunc("POST /contract/{id}/{action}", s.working(s.keepContract))
	mux.HandleFunc("POST /reports/issue", s.inProjectForm(s.issueReport))
	for _, format := range reports.Formats {
		mux.HandleFunc("GET /report-file/periodic/{number}/"+format.Path(), s.working(s.periodicFile(format)))
		mux.HandleFunc("GET /report-file/{kind}/{id}/"+format.Path(), s.working(s.reportFile(format)))
	}
	mux.HandleFunc("GET /vat-file/xlsx", s.working(s.vatFile(s.vatWorkbook)))
	mux.HandleFunc("GET /vat-file/zip", s.working(s.vatFile(s.vatFiles)))
	mux.HandleFunc("GET /files/{link}", s.ByLink)
	mux.HandleFunc("GET /attachment/{id}", s.working(s.attachmentFile))
	mux.HandleFunc("GET /details/document/{id}", s.workingIn("documents", s.documentDetails))
	mux.HandleFunc("POST /document/new/add", s.working(s.addDocument))
	mux.HandleFunc("POST /document/{id}/remove", s.working(s.removeDocument))
	mux.HandleFunc("POST /load-file/{step}", s.working(s.loadFile))
	mux.HandleFunc("GET /project-file/tables", s.working(s.tablesFile))
	mux.HandleFunc("GET /project-file/archive", s.working(s.archiveFile))
	mux.HandleFunc("POST /retrieve/{step}", s.working(s.retrieveArchive))
	mux.HandleFunc("GET /project-history", s.historyMore("projectHistory", s.projectHistoryOf))
	mux.HandleFunc("GET /my-history", s.historyMore("myHistory", s.myHistoryOf))
	mux.HandleFunc("GET /details/user/{id}", s.workingIn("users", s.userDetails))
	mux.HandleFunc("POST /users/new", s.inProjectForm(s.createUser))
	mux.HandleFunc("POST /user/{id}/permission/{permission}", s.working(s.keepPermission))
	mux.HandleFunc("POST /user/{id}/tables", s.working(s.keepTables))
	mux.HandleFunc("POST /permission-request/withdraw", s.working(s.withdrawRequest))
	mux.HandleFunc("GET /popup/structure/{kind}/{id}", s.shaper(access.SeeStructure, s.structurePopup))
	mux.HandleFunc("POST /structure/{kind}/{id}/{action}", s.working(s.keepStructure))
	mux.HandleFunc("POST /structure/reorder", s.working(s.reorderStructure))
	mux.HandleFunc("POST /structure/category/{id}/reorder", s.working(s.reorderStructure))
	mux.HandleFunc("GET /popup/table/{item}/{id}", s.shaper(access.SeeStructure, s.tablePopup))
	mux.HandleFunc("POST /table/{item}/{id}/{action}", s.working(s.keepTable))
	mux.HandleFunc("POST /table/{item}/reorder", s.shaper(access.EditTables, s.reorderTables))
	mux.HandleFunc("GET /details/column/{id}", s.shaper(access.SeeStructure, s.columnDetails))
	mux.HandleFunc("GET /popup/column/{id}", s.shaper(access.SeeStructure, s.columnPopup))
	mux.HandleFunc("POST /column/{id}/{action}", s.working(s.keepColumn))
	mux.HandleFunc("POST /column/reorder", s.shaper(access.EditColumns, s.reorderColumns))
	mux.HandleFunc("POST /column/{id}/choices/reorder", s.shaper(access.EditColumns, s.reorderColumns))
	mux.HandleFunc("GET /details/payment-method/{id}", s.workingIn("paymentMethods", s.methodDetails))
	mux.HandleFunc("GET /details/project-info/{asking}", s.working(s.projectInfoDetails))
	mux.HandleFunc("GET /notifications/count", s.notificationsButton)
	mux.HandleFunc("GET /theme/{theme}", s.chooseTheme)
	mux.HandleFunc("GET /details/my-details", s.working(s.myDetailsDialog))
	mux.HandleFunc("POST /my-details", s.working(s.keepMyDetails))
	mux.HandleFunc("GET /details/number-of-rows", s.working(s.numberOfRowsDialog))
	mux.HandleFunc("POST /number-of-rows", s.working(s.keepNumberOfRows))
	mux.HandleFunc("GET /details/my-email", s.working(s.myEmailDialog))
	mux.HandleFunc("POST /my-email", s.working(s.askToConfirmEmail))
	mux.HandleFunc("POST /my-email/confirm", s.working(s.confirmEmail))
	mux.HandleFunc("GET /details/vat-rate", s.working(s.vatRateDialog))
	mux.HandleFunc("POST /vat-rate", s.working(s.keepVatRate))
	mux.HandleFunc("GET /details/emails", s.working(s.emailsDialog))
	mux.HandleFunc("POST /emails", s.working(s.keepEmails))
	mux.HandleFunc("GET /details/registered/{id}/reject", s.working(s.rejectProjectDialog))
	mux.HandleFunc("POST /registered/{id}/{action}", s.working(s.decideRegistered))
	mux.HandleFunc("GET /privacy", legal.Privacy())
	mux.HandleFunc("GET /terms", legal.Terms())
	mux.HandleFunc("GET /notification/{id}/open", s.notificationLink)
	mux.HandleFunc("POST /notification/{id}/open", s.working(s.openNotification))
	mux.HandleFunc("POST /project-info/{asking}", s.working(s.keepProjectInfo))
	mux.HandleFunc("POST /payment-method/{id}/{action}", s.working(s.keepMethod))
	mux.HandleFunc("GET /details/permission-request", s.inProjectForm(s.askDialog))
	mux.HandleFunc("POST /permission-request", s.inProjectForm(s.sendRequest))
	mux.HandleFunc("GET /details/permission-request/{id}/reject", s.working(s.rejectDialog))
	mux.HandleFunc("POST /permission-request/{id}/{action}", s.working(s.decideRequest))
	mux.HandleFunc("POST /join", s.working(s.askToJoin))
	mux.HandleFunc("DELETE /join-request/{id}", s.working(s.removeJoinRequest))
	mux.HandleFunc("GET /details/join-request/{id}/reject", s.working(s.joinRejectDialog))
	mux.HandleFunc("POST /join-request/{id}/approve", s.working(s.approveJoin))
	mux.HandleFunc("POST /join-request/{id}/reject", s.working(s.rejectJoin))
	mux.HandleFunc("POST /user/{id}/{action}", s.working(s.keepUser))
	mux.HandleFunc("POST /project/{id}", s.viewing(s.chooseProject))
	mux.HandleFunc("POST /project/{id}/default", s.working(s.starProject))
	mux.HandleFunc("GET /language/{language}", s.chooseLanguage)
	s.contents["home"] = s.homeTab
	s.contents["entries"] = s.entriesTab
	s.contents["addEntry"] = s.addEntryTab
	s.contents["approvals"] = s.approvalsTab
	s.contents["accounts"] = s.accountsTab
	s.contents["suppliers"] = s.suppliersTab
	s.contents["contracts"] = s.contractsTab
	s.contents["reports"] = s.reportsTab
	s.contents["expenses"] = s.expensesTab
	s.contents["revenue"] = s.revenueTab
	s.contents["capital"] = s.capitalTab
	s.contents["distributions"] = s.distributionsTab
	s.contents["sales"] = s.salesTab
	s.contents["itemReport"] = s.itemReportTab
	s.contents["periodicReport"] = s.periodicReportTab
	s.contents["projectHistory"] = s.projectHistoryTab
	s.contents["myHistory"] = s.myHistoryTab
	s.contents["users"] = s.usersTab
	s.contents["newUser"] = s.newUserTab
	s.contents["userPermissions"] = s.userPermissionsTab
	s.contents["vat"] = s.vatTab
	s.contents["myPermissions"] = s.myPermissionsTab
	s.contents["items"] = s.itemsTab
	s.contents["columns"] = s.columnsTab
	s.contents["paymentMethods"] = s.paymentMethodsTab
	s.contents["projectInfo"] = s.projectInfoTab
	s.contents["notifications"] = s.notificationsTab
	s.contents["registered"] = s.registeredTab
	s.contents["permissionRequest"] = s.askTab
	s.contents["requests"] = s.requestsTab
	s.contents["reconcile"] = s.countTab
	s.contents["accountHistory"] = s.accountHistoryTab
	s.contents["approvalHistory"] = s.approvalHistoryTab
	s.contents["registerProject"] = s.registerTab
	s.contents["changeEntry"] = s.changeEntryTab
	s.contents["documents"] = s.documentsTab
	s.contents["loadFile"] = s.loadFileTab
	s.contents["retrieve"] = s.retrieveTab
	s.contents["joinProject"] = s.joinTab
	s.contents["joinRequests"] = s.joinRequestsTab
	s.contents["joinRequest"] = s.joinRequestTab
	s.nexts["suppliers"] = s.suppliersNext
	s.nexts["documents"] = s.documentsNext
	s.nexts["contracts"] = s.contractsNext
	s.nexts["approvals"] = s.approvalsNext
	s.nexts["notifications"] = s.notificationsNext
	s.nexts["reports"] = s.reportsNext
	s.nexts["joinRequests"] = s.joinRequestsNext
	s.nexts["requests"] = s.requestsNext
	s.nexts["registered"] = s.registeredNext
	s.nexts["entries"] = s.entriesNext
	return http.NewCrossOriginProtection().Handler(mux)
}

// draw answers status with components, one after another: a page holds a person's data, so no answer is kept by a cache; no other site shows
// it in a frame, where a page laid over it could take a person's click on Approve or Delete (findings row 520); and the page sets no base address,
// sends a form only to the web itself and embeds no plugin (findings row 550). Its files stay free to show in its own frames, as a PDF does. A
// part that fails to draw is kept for the request's log line.
func draw(w http.ResponseWriter, r *http.Request, status int, components ...templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
	w.WriteHeader(status)
	for _, component := range components {
		if err := component.Render(r.Context(), w); err != nil {
			problem.Failed(r.Context(), err)
		}
	}
}

// failed answers err as the API answers it: a refusal with its own status, such as a list's filter written wrong (findings row 748), and a
// database that failed with 500, its error kept for the request's log line (findings row 726).
func failed(w http.ResponseWriter, r *http.Request, err error) {
	if refused, ok := errors.AsType[changes.Refusal](err); ok {
		http.Error(w, http.StatusText(refused.Status), refused.Status)
		return
	}
	problem.Failed(r.Context(), err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// noFileSent is whether err, from web.FormFile, means the request sent no file: none in its form, or no form at all, which the web's
// file forms answer with «الملف مطلوب» (redix-api #107 R4); any other error is a file that could not be read (findings row 690).
func noFileSent(err error) bool {
	return errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart)
}

// forbidden answers an action p's caller may not take, as the API answers it: 403, and, when they do not hold needs, the permission the action
// needs, the gate's log line naming it, as the app's routes write it (#120 D6, findings row 762); a finished project or a table unseen writes none,
// as the API's own check of them writes none.
func (s site) forbidden(w http.ResponseWriter, r *http.Request, p page, needs access.Permission) {
	if !p.may(needs) {
		s.Gate.Refused(r, p.caller, p.project.ID, needs)
	}
	http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
}

// refusalOf is why a change was refused, in the words of the screen whose words start with screen, as refusalKey names them; "" when it was
// kept. The error is the database's.
func refusalOf(screen string, err error) (string, error) {
	if refused, ok := errors.AsType[changes.Refusal](err); ok {
		return refusalKey(screen, refused.Code), nil
	}
	return "", err
}

// refusalKey is the word of the refusal code on the screen whose words start with screen: a finished project's one sentence whatever refused,
// as the app's refusalOf says it (findings row 529); screen's refused for no code; otherwise screen's word for the code.
func refusalKey(screen, code string) string {
	switch code {
	case "projectFinished":
		return projectFinished
	case "":
		return screen + ".refused"
	}
	return screen + "." + code
}
