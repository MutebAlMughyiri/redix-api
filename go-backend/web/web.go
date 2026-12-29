// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package web is REDIX's web front end, the second door into the same rules (redix-api #80, #161): pages this binary draws inside one shell, the
// base design the owner approved on 21 Nov 2026, each calling the owner the app's route calls. Every web file lives in this folder; the backend's
// packages hold none (#161 S14).
package web

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/legal"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Version is the web's version, SemVer, raised by hand with each release as pubspec raises the app's (#161 S12).
const Version = "1.6.0"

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
	// Paging is how many rows a page of the entries or a history holds, read as the server starts (redix-api #212 R4, R7, D3).
	Paging config.Paging
	// Stores is REDIX's page in each store the sign-in names, "" for a store that does not list REDIX yet (redix-api #162 R4, R5).
	Stores environment.Stores
	// MonitoringURL is the Grafana Shared settings › Monitoring opens in a tab of its own, for whoever holds SeeMonitoring (redix-api #151 D11).
	MonitoringURL string
}

// site draws the pages.
type site struct {
	Parts
	assets assets
	words  *wordBook
}

// wordBook is each language's words as the database holds them, read at the first page that asks and kept: words change only by a migration,
// which restarts the server (findings row 380). A failed read keeps nothing.
type wordBook struct {
	lock       sync.Mutex
	byLanguage map[string]words
}

// of is language's words, read from read the first time.
func (b *wordBook) of(ctx context.Context, read *store.Queries, language string) (words, error) {
	b.lock.Lock()
	defer b.lock.Unlock()
	if found, kept := b.byLanguage[language]; kept {
		return found, nil
	}
	found, err := translations.Words(ctx, read, language)
	if err != nil {
		return nil, err
	}
	b.byLanguage[language] = found
	return found, nil
}

// newSite is the site drawn from parts.
func newSite(parts Parts) site {
	return site{Parts: parts, assets: loadAssets(), words: &wordBook{byLanguage: map[string]words{}}}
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
	mux.HandleFunc("GET /tab/{name}", s.openTab)
	mux.HandleFunc("DELETE /tab/{name}", s.closeTab)
	mux.HandleFunc("POST /view", s.keepView)
	mux.HandleFunc("POST /columns/{list}", s.chooseColumns)
	mux.HandleFunc("GET /details/entry/{id}", s.working(s.entryDetails))
	mux.HandleFunc("POST /entry/{id}/{action}", s.working(s.entryAction))
	mux.HandleFunc("POST /entry", s.working(s.recordEntry))
	mux.HandleFunc("POST /entry/supplier", s.working(s.quickAddSupplier))
	mux.HandleFunc("POST /entry/{id}", s.working(s.changeEntry))
	mux.HandleFunc("GET /entry-figures", s.working(s.entryFigures))
	mux.HandleFunc("GET /entries-count", s.working(s.entriesCount))
	mux.HandleFunc("GET /entries-more", s.working(s.entriesMore))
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
	mux.HandleFunc("GET /report-file/periodic/{number}/{format}", s.working(s.periodicFile))
	mux.HandleFunc("GET /report-file/{kind}/{id}/{format}", s.working(s.reportFile))
	mux.HandleFunc("GET /vat-file/{format}", s.working(s.vatFile))
	mux.HandleFunc("GET /files/{link}", s.ByLink)
	mux.HandleFunc("GET /attachment/{id}", s.working(s.attachmentFile))
	mux.HandleFunc("GET /details/document/{id}", s.workingIn("documents", s.documentDetails))
	mux.HandleFunc("POST /document/new/add", s.working(s.addDocument))
	mux.HandleFunc("POST /document/{id}/remove", s.working(s.removeDocument))
	mux.HandleFunc("POST /load-file/{step}", s.loadFile)
	mux.HandleFunc("GET /project-file/tables", s.working(s.tablesFile))
	mux.HandleFunc("GET /project-file/archive", s.working(s.archiveFile))
	mux.HandleFunc("POST /retrieve/{step}", s.retrieveArchive)
	mux.HandleFunc("GET /project-history", s.historyMore("projectHistory", s.projectHistoryOf))
	mux.HandleFunc("GET /my-history", s.historyMore("myHistory", s.myHistoryOf))
	mux.HandleFunc("GET /details/user/{id}", s.workingIn("users", s.userDetails))
	mux.HandleFunc("POST /users/new", s.inProjectForm(s.createUser))
	mux.HandleFunc("POST /user/{id}/permission/{permission}", s.keepPermission)
	mux.HandleFunc("POST /user/{id}/tables", s.keepTables)
	mux.HandleFunc("POST /permission-request/withdraw", s.working(s.withdrawRequest))
	mux.HandleFunc("GET /popup/structure/{kind}/{id}", s.shaper(access.SeeStructure, s.structurePopup))
	mux.HandleFunc("POST /structure/{kind}/{id}/{action}", s.keepStructure)
	mux.HandleFunc("POST /structure/reorder", s.reorderStructure)
	mux.HandleFunc("POST /structure/category/{id}/reorder", s.reorderStructure)
	mux.HandleFunc("GET /popup/table/{item}/{id}", s.shaper(access.SeeStructure, s.tablePopup))
	mux.HandleFunc("POST /table/{item}/{id}/{action}", s.keepTable)
	mux.HandleFunc("POST /table/{item}/reorder", s.shaper(access.EditTables, s.reorderTables))
	mux.HandleFunc("GET /details/column/{id}", s.shaper(access.SeeStructure, s.columnDetails))
	mux.HandleFunc("GET /popup/column/{id}", s.shaper(access.SeeStructure, s.columnPopup))
	mux.HandleFunc("POST /column/{id}/{action}", s.keepColumn)
	mux.HandleFunc("POST /column/reorder", s.shaper(access.EditColumns, s.reorderColumns))
	mux.HandleFunc("POST /column/{id}/choices/reorder", s.shaper(access.EditColumns, s.reorderColumns))
	mux.HandleFunc("GET /details/payment-method/{id}", s.workingIn("paymentMethods", s.methodDetails))
	mux.HandleFunc("GET /details/project-info/{asking}", s.working(s.projectInfoDetails))
	mux.HandleFunc("GET /notifications/count", s.notificationsButton)
	mux.HandleFunc("GET /theme/{theme}", s.chooseTheme)
	mux.HandleFunc("GET /details/my-details", s.working(s.myDetailsDialog))
	mux.HandleFunc("POST /my-details", s.working(s.keepMyDetails))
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
	mux.HandleFunc("GET /details/join-request/{id}/reject", s.joinRejectDialog)
	mux.HandleFunc("POST /join-request/{id}/approve", s.approveJoin)
	mux.HandleFunc("POST /join-request/{id}/reject", s.rejectJoin)
	mux.HandleFunc("POST /user/{id}/{action}", s.working(s.keepUser))
	mux.HandleFunc("POST /project/{id}", s.chooseProject)
	mux.HandleFunc("POST /project/{id}/default", s.working(s.starProject))
	mux.HandleFunc("GET /language/{language}", s.chooseLanguage)
	return http.NewCrossOriginProtection().Handler(mux)
}

// draw answers status with components, one after another: a page holds a person's data, so no answer is kept by a cache; no other site shows
// it in a frame, where a page laid over it could take a person's click on Approve or Delete (findings row 520); and the page sets no base address,
// sends a form only to the web itself and embeds no plugin (findings row 550). Its files stay free to show in its own frames, as a PDF does.
// It is gzipped for a browser that takes it: a tab's answer was up to 52 KB, three round trips to arrive on dev, and gzipped every one fits in
// the first (the owner, 29 Dec 2026, redix-api #232). The stream is closed before draw returns, so an answer flushed after it is whole.
func draw(w http.ResponseWriter, r *http.Request, status int, components ...templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
	w.Header().Set("Vary", "Accept-Encoding")
	page := io.Writer(w)
	if takesGzip(r) {
		w.Header().Set("Content-Encoding", "gzip")
		zipped := gzip.NewWriter(w)
		defer func() { _ = zipped.Close() }()
		page = zipped
	}
	w.WriteHeader(status)
	for _, component := range components {
		_ = component.Render(r.Context(), page)
	}
}

// takesGzip is whether the browser said it takes a gzipped answer: every page draw answers and every file assets serves.
func takesGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

// failed answers a database that failed, as the API answers it: 500, its error kept for the request's log line (findings row 726).
func failed(w http.ResponseWriter, r *http.Request, err error) {
	problem.Failed(r.Context(), err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// noFileSent is whether err, from attachments.FormFile, means the request sent no file: none in its form, or no form at all, which the web's
// file forms answer with «الملف مطلوب» (redix-api #107 R4); any other error is a file that could not be read (findings row 690).
func noFileSent(err error) bool {
	return errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart)
}

// forbidden answers an action the caller does not hold the permission for, as the API answers it: 403.
func forbidden(w http.ResponseWriter) {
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
		return "projects.projectFinished"
	case "":
		return screen + ".refused"
	}
	return screen + "." + code
}
