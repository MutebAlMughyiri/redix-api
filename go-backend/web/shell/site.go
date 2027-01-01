// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package shell is the web's shell every page lives in (#161, the base design the owner approved on 21 Nov 2026): the page, the frame,
// the side menu and the tabs, the sign-in, and the parts every feature's pages share - the site and its gate, the details panel, a list's
// search, filters and pages, how a figure is written (findings row 779, place 5).
package shell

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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Version is the web's version, SemVer, raised by hand with each release as pubspec raises the app's (#161 S12).
const Version = "1.13.25"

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

// Site draws the pages.
type Site struct {
	Parts
	assets assets
	// contents are what each built feature's tab shows, by its item's name, each drawn into the site beside its routes; an item with none stands
	// gray until its feature is built (#161 R15).
	Contents map[string]tab
	// Nexts are the lists the web draws a page at a time, by their tab's name (redix-api #235 R5, D3): each draws the page after the row the
	// request's before names, with the tab's search and filter, as the rows it adds under those shown and the mark that asks the next. A before
	// that names no row of the list any more is ErrListChanged.
	Nexts map[string]tab
}

// NewSite is the site drawn from parts, its features' tabs and lists drawn into it beside their routes.
func NewSite(parts Parts) Site {
	return Site{Parts: parts, assets: loadAssets(), Contents: map[string]tab{}, Nexts: map[string]tab{}}
}

// Map draws the shell's own pages on mux: the page itself and its files, the sign-in and sign-out, the tabs and the view, a list's columns and
// next page, a kept file, the legal pages, the project chosen and starred, and the language.
func Map(mux *http.ServeMux, s Site) {
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /web-anyway", s.webAnyway)
	mux.HandleFunc("GET /assets/{file}", s.assets.serve)
	mux.HandleFunc("POST /sign-in", s.askForCode)
	mux.HandleFunc("POST /sign-in/code", s.signIn)
	mux.HandleFunc("POST /sign-in/back", s.backToSignIn)
	mux.HandleFunc("GET /google/start", s.googleStart)
	mux.HandleFunc("GET /google/callback", s.googleCallback)
	mux.HandleFunc("POST /sign-out", s.signOut)
	mux.HandleFunc("GET /tab/{name}", s.viewing(s.openTab))
	mux.HandleFunc("DELETE /tab/{name}", s.viewing(s.closeTab))
	mux.HandleFunc("POST /view", s.keepView)
	mux.HandleFunc("POST /columns/{list}", s.viewing(s.chooseColumns))
	mux.HandleFunc("GET /next/{name}", s.Working(s.nextPage))
	mux.HandleFunc("GET /files/{link}", s.ByLink)
	mux.HandleFunc("GET /attachment/{id}", s.Working(s.attachmentFile))
	mux.HandleFunc("GET /privacy", legal.Privacy())
	mux.HandleFunc("GET /terms", legal.Terms())
	mux.HandleFunc("POST /project/{id}", s.viewing(s.chooseProject))
	mux.HandleFunc("POST /project/{id}/default", s.Working(s.starProject))
	mux.HandleFunc("GET /language/{language}", s.chooseLanguage)
}

// Draw answers status with components, one after another: a page holds a person's data, so no answer is kept by a cache; no other site shows
// it in a frame, where a page laid over it could take a person's click on Approve or Delete (findings row 520); and the page sets no base address,
// sends a form only to the web itself and embeds no plugin (findings row 550). Its files stay free to show in its own frames, as a PDF does. A
// part that fails to draw is kept for the request's log line.
func Draw(w http.ResponseWriter, r *http.Request, status int, components ...templ.Component) {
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

// Failed answers err as the API answers it: a refusal with its own status, such as a list's filter written wrong (findings row 748), and a
// database that failed with 500, its error kept for the request's log line (findings row 726).
func Failed(w http.ResponseWriter, r *http.Request, err error) {
	if refused, ok := errors.AsType[changes.Refusal](err); ok {
		http.Error(w, http.StatusText(refused.Status), refused.Status)
		return
	}
	problem.Failed(r.Context(), err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// NoFileSent is whether err, from web.FormFile, means the request sent no file: none in its form, or no form at all, which the web's
// file forms answer with «الملف مطلوب» (redix-api #107 R4); any other error is a file that could not be read (findings row 690).
func NoFileSent(err error) bool {
	return errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart)
}

// Forbidden answers an action p's caller may not take, as the API answers it: 403, and, when they do not hold needs, the permission the action
// needs, the gate's log line naming it, as the app's routes write it (#120 D6, findings row 762); a finished project or a table unseen writes none,
// as the API's own check of them writes none.
func (s Site) Forbidden(w http.ResponseWriter, r *http.Request, p Page, needs access.Permission) {
	if !p.May(needs) {
		s.Gate.Refused(r, p.Caller, p.Project.ID, needs)
	}
	http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
}

// RefusalOf is why a change was refused, in the words of the screen whose words start with screen, as RefusalKey names them; "" when it was
// kept. The error is the database's.
func RefusalOf(screen string, err error) (string, error) {
	if refused, ok := errors.AsType[changes.Refusal](err); ok {
		return RefusalKey(screen, refused.Code), nil
	}
	return "", err
}

// RefusalKey is the word of the refusal code on the screen whose words start with screen: a finished project's one sentence whatever refused,
// as the app's refusalOf says it (findings row 529); screen's refused for no code; otherwise screen's word for the code.
func RefusalKey(screen, code string) string {
	switch code {
	case "projectFinished":
		return ProjectFinished
	case "":
		return screen + ".refused"
	}
	return screen + "." + code
}
