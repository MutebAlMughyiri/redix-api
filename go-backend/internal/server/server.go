// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package server wires every domain's routes into one router, the one the binary serves (redix-api #140), and next to it the web's pages, on
// the same rules (#161).
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/apidoc"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/archive"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/documents"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/email"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/histories"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/legal"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projectfile"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/push"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/sync"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	site "github.com/MutebAlMughyiri/redix-api/go-backend/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// Parts are what the routes run on.
type Parts struct {
	Database   db.DB
	Clock      clock.Clock
	SigningKey []byte
	Sender     email.Sender
	// Mails are the code mails' templates at the mail provider, as the instance's settings name them (redix-api #191).
	Mails email.Mails
	// SessionIdle is how long a session lasts unused on a phone, and WebSessionIdle on the web (NFR-09).
	SessionIdle, WebSessionIdle time.Duration
	// Documented serves the OpenAPI document and Swagger UI, as Dev and QA do (redix-api #142 R4).
	Documented bool
	// AttachmentsFolder keeps the files people send (REDIX_Attachments__Folder, NFR-10).
	AttachmentsFolder string
	// Typst makes the report PDFs (REDIX_Typst__Path, #140 D2), keeping the periodic reports' (findings row 665).
	Typst statement.Typst
	// Google signs people in with their Google account, where the instance names its client (redix-api #188 R7).
	Google auth.Google
	// Telegram carries a mobile's sign-in code, where the instance names its bot (redix-api #215 R3, D3).
	Telegram auth.Telegram
	// Stores is REDIX's page in each store the web's sign-in names (redix-api #162).
	Stores environment.Stores
	// MonitoringURL is the Grafana the web's Shared settings › Monitoring opens (redix-api #151 D11).
	MonitoringURL string
	// PageMost is the most rows one read of a list may ask, read as the server starts (redix-api #212 D3), which every caller's paging holds.
	PageMost int
	// Words is every language's words, read as the server starts (findings row 763).
	Words translations.Book
	Log   *slog.Logger
}

// Doors are the two ways into REDIX, on one set of rules (redix-api #161 S14): the app's API, answering JSON, and the web's pages, answering HTML.
// Both stand on the same sessions, gate and access book, so a change either makes is seen by both.
type Doors struct {
	API   *web.Router
	Pages http.Handler
}

// Routes is every route of the API, and every page of the web, on parts: GET /health among them (UC-001), and the app's two Google sign-in
// pages (redix-api #188 R3, R7, R8, D9).
func Routes(parts Parts) Doors {
	database, now := parts.Database, parts.Clock
	links := attachments.NewLinks(parts.SigningKey, now)
	tokens := credentials.NewTokens(parts.SigningKey, now)
	book := access.NewBook(database, now)
	gate := access.NewGate(tokens, database, book, parts.Log, parts.PageMost)
	codes := auth.NewCodes(database, now, parts.Sender, parts.Mails, parts.Telegram, parts.Log)
	sessions := auth.NewSessions(database, tokens, book, now, codes, parts.SessionIdle)

	router := web.NewRouter()
	mapPlatform(router, parts, codes)
	auth.MapSessions(router, gate, sessions)
	auth.MapCodes(router, gate, codes)
	auth.MapGoogle(router, sessions)
	importer := projectfile.NewImporter(database, now, parts.Words)
	mapBusiness(router, gate, book, links, importer, parts)
	pages := shell.Parts{Database: database, Sessions: auth.NewSessions(database, tokens, book, now, codes, parts.WebSessionIdle),
		Codes: codes, Gate: gate, Book: book, Clock: now, Typst: parts.Typst, Links: links,
		ByLink: attachments.ByLink(database, parts.AttachmentsFolder, links), AttachmentsFolder: parts.AttachmentsFolder, Google: parts.Google,
		Stores: parts.Stores, MonitoringURL: parts.MonitoringURL, Importer: importer, Words: parts.Words}
	start, callback := shell.GoogleForTheApp(pages)
	// Starts the app's sign-in with Google: opened in the phone's browser with the app's id, a PKCE challenge and its language, it sends the browser
	// on to Google. Not found where the instance offers no Google sign-in.
	router.Handle("GET", "/auth/google/start", start)
	// Google's return for the app: a page sending the browser on to the app's own link with a code good once for 2 minutes, or with none when the
	// sign-in did not finish.
	router.Handle("GET", "/auth/google/callback", callback)
	return Doors{API: router, Pages: site.Routes(pages)}
}

// mapPlatform routes what every client reads before and beside the business: the API's health, its words, its legal pages, its clock, its
// document where the instance is documented, and its configuration.
func mapPlatform(router *web.Router, parts Parts, codes auth.Codes) {
	database, now := parts.Database, parts.Clock
	// Answers Healthy while the API runs and reaches its database, otherwise 503 Unhealthy.
	router.Handle("GET", "/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		if database.Read.PingContext(r.Context()) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("Unhealthy"))
			return
		}
		_, _ = w.Write([]byte("Healthy"))
	})
	translations.Map(router, parts.Words)
	legal.Map(router)
	clock.Map(router, now)
	if parts.Documented {
		apidoc.Map(router)
	}
	config.Map(router, database, fixedLimits(parts.Google, codes), fixedLists())
}

// mapBusiness routes each domain of the business, every route through the gate.
func mapBusiness(router *web.Router, gate *access.Gate, book *access.Book, links attachments.Links, importer projectfile.Importer, parts Parts) {
	database, now, words := parts.Database, parts.Clock, parts.Words
	users.Map(router, gate, database, now)
	projects.Map(router, gate, database, book, now)
	structure.Map(router, gate, database, now)
	paymentmethods.Map(router, gate, database, now)
	suppliers.Map(router, gate, database, now)
	accounts.Map(router, gate, database, now)
	contracts.Map(router, gate, database, now)
	entries.Map(router, gate, database, now, words)
	histories.Map(router, gate, database)
	notifications.Map(router, gate, database, words)
	push.Map(router, gate, database)
	attachments.Map(router, gate, database, now, parts.AttachmentsFolder, links)
	documents.Map(router, gate, database, now, parts.AttachmentsFolder)
	reports.Map(router, gate, database, now, parts.AttachmentsFolder, links, parts.Typst, words)
	projectfile.Map(router, gate, database, importer, words)
	archive.Map(router, gate, database, now)
	sync.Map(router, gate, database)
}

// fixedLimits is every limit a check holds to that is no configuration value, by the key GET /config answers it under, so the app checks a
// field against the API's own number before it sends (redix-api #107 R8); googleSignIn, 1 where the instance offers signing in with Google, so
// the app shows its button only there (redix-api #188 R7); telegramSignIn, 1 where the instance sends a mobile's code by Telegram, so the app
// says so only there (redix-api #215 R3, R4); and how many minutes a code may be typed, so the app reopens at the code screen only
// while it may (findings row 445). How many rows a page holds is no limit here: it is each person's own number of rows (redix-api #235 R9).
func fixedLimits(google auth.Google, codes auth.Codes) map[string]int {
	return map[string]int{
		"entryDescriptionMaxLength":   entries.DescriptionMaxLength,
		"nameMaxLength":               naming.MaxLength,
		"transferNotesMaxLength":      accounts.NotesMaxLength,
		"personNameMaxLength":         users.NameMaxLength,
		"mobileMaxLength":             users.MobileMaxLength,
		"emailMaxLength":              users.EmailMaxLength,
		"roleNameMaxLength":           users.RoleNameMaxLength,
		"permissionReasonMaxLength":   naming.ReasonMaxLength,
		"codeDigits":                  auth.CodeDigits,
		"codeLifetimeMinutes":         int(auth.CodeLifetime / time.Minute),
		"projectDescriptionMaxLength": projects.DescriptionMaxLength,
		"projectReasonMaxLength":      naming.ReasonMaxLength,
		"projectLocationMaxLength":    projects.LocationMaxLength,
		"approvalReasonMaxLength":     naming.ReasonMaxLength,
		"contractNotesMaxLength":      contracts.NotesMaxLength,
		"vatNumberMaxLength":          suppliers.VatNumberMaxLength,
		"documentNameMaxLength":       documents.NameMaxLength,
		"documentGroupMaxLength":      documents.GroupMaxLength,
		"columnValueMaxLength":        structure.ValueMaxLength,
		"googleSignIn":                oneWhere(google.Ready()),
		"telegramSignIn":              oneWhere(codes.ByTelegram()),
	}
}

// fixedLists is every list the app shows as the API keeps it, by the key GET /config answers it under: everyMember, the permissions every member
// holds, which the form adding a person ticks (redix-api #208 R5), and quickRejectionReasons, the words a rejection offers to pick (findings rows
// 645, 646).
func fixedLists() map[string][]string {
	everyMember := make([]string, 0, len(access.EveryMember))
	for _, permission := range access.EveryMember {
		everyMember = append(everyMember, permission.Name())
	}
	return map[string][]string{"everyMember": everyMember, "quickRejectionReasons": entries.QuickRejectionReasons}
}

// oneWhere is 1 where on, 0 where not, as GET /config answers whether the instance offers a way to sign in.
func oneWhere(on bool) int {
	if on {
		return 1
	}
	return 0
}
