// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package server wires every domain's routes into one router: the one the binary serves, and the one the replays of .NET's recorded answers drive
// (redix-api #140), so the two can never differ; and next to it the web's pages, on the same rules (#161).
package server

import (
	"log/slog"
	"net/http"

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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/legal"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/partners"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/limits"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projectfile"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/settings"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/sync"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/templates"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	site "github.com/MutebAlMughyiri/redix-api/go-backend/web"
)

// Parts are what the routes run on.
type Parts struct {
	Database          db.DB
	Clock             clock.Clock
	SigningKey        []byte
	Sender            email.Sender
	EmailCodesPerHour int
	// RegistrationsPerHour is how often one address may register a project an hour (REDIX_Registration__PermitsPerHour).
	RegistrationsPerHour int
	// SignIn is how signing in holds: the session timeout, the lock and the shortest password, each instance's config file's (NFR-09, #97 D1).
	SignIn environment.SignIn
	// Documented serves the OpenAPI document and Swagger UI, as Dev and QA do (redix-api #142 R4).
	Documented bool
	WebFolder  string
	// AttachmentsFolder keeps the files people send (REDIX_Attachments__Folder, NFR-10).
	AttachmentsFolder string
	// TypstPath is the typst binary that makes the report PDFs (REDIX_Typst__Path, #140 D2).
	TypstPath string
	Log       *slog.Logger
	// Google signs people in with their Google account, where the instance names its client (redix-api #188 R7).
	Google auth.Google
}

// Doors are the two ways into REDIX, on one set of rules (redix-api #161 S14): the app's API, answering JSON, and the web's pages, answering HTML.
// Both stand on the same sessions, gate and access book, so a change either makes is seen by both.
type Doors struct {
	API   *web.Router
	Pages http.Handler
}

// Routes is every route of the API, and every page of the web, on parts.
func Routes(parts Parts) Doors {
	database, now := parts.Database, parts.Clock
	links := attachments.NewLinks(parts.SigningKey, now)
	tokens := credentials.NewTokens(parts.SigningKey, now)
	book := access.NewBook(database)
	gate := access.NewGate(tokens, database, book, parts.Log)
	sessions := auth.NewSessions(database, tokens, book, now, parts.SignIn)
	codes, emailCodes := auth.NewCodes(database, now, parts.Sender, parts.Log, parts.SignIn.PasswordMinimumLength), limits.PerHour(parts.EmailCodesPerHour, now)
	registrations := limits.PerHour(parts.RegistrationsPerHour, now)

	router := web.NewRouter(parts.WebFolder)
	// Healthy while the API runs and reaches its database, otherwise 503 Unhealthy (UC-001).
	router.Handle("GET", "/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		if database.Read.PingContext(r.Context()) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("Unhealthy"))
			return
		}
		_, _ = w.Write([]byte("Healthy"))
	})
	translations.Map(router, database)
	legal.Map(router)
	if parts.Documented {
		apidoc.Map(router)
	}
	config.Map(router, database, fixedLimits(parts.SignIn, parts.Google))
	auth.MapSessions(router, gate, sessions)
	auth.MapCodes(router, gate, codes, emailCodes)
	auth.MapGoogle(router, sessions, codes)
	users.Map(router, gate, database, now, parts.SignIn.PasswordMinimumLength)
	projects.Map(router, gate, database, book, now, registrations, parts.SignIn.PasswordMinimumLength)
	structure.Map(router, gate, database, now)
	templates.Map(router, gate, database, now)
	settings.Map(router, gate, database, now)
	suppliers.Map(router, gate, database, now)
	accounts.Map(router, gate, database, now)
	contracts.Map(router, gate, database, now)
	entries.Map(router, gate, database, now)
	notifications.Map(router, gate, database)
	partners.Map(router, gate, database, now)
	attachments.Map(router, gate, database, now, parts.AttachmentsFolder, links)
	documents.Map(router, gate, database, now, parts.AttachmentsFolder)
	reports.Map(router, gate, database, now, links, statement.Typst{Path: parts.TypstPath})
	projectfile.Map(router, gate, database, now)
	archive.Map(router, gate, database, now)
	sync.Map(router, gate)
	pages := site.Parts{SignIn: parts.SignIn, Database: database, Sessions: auth.NewSessions(database, tokens, book, now, parts.SignIn.ForTheWeb()), Codes: codes, EmailCodes: emailCodes, Registrations: registrations, Gate: gate, Book: book,
		Clock: now, Typst: statement.Typst{Path: parts.TypstPath}, Links: links, ByLink: attachments.ByLink(database, parts.AttachmentsFolder, links),
		AttachmentsFolder: parts.AttachmentsFolder, Google: parts.Google}
	start, callback := site.GoogleForTheApp(pages)
	// The app's first step of signing in with Google, opened in the phone's browser with the app's id, the PKCE challenge of a verifier only it
	// holds and its language: on to Google's page (redix-api #188 R3, R8); 404 where the instance offers no Google sign-in (R7).
	router.Handle("GET", "/auth/google/start", start)
	// Google's return for the app: a page that sends the browser on to the app's own link with a code good once for 2 minutes, or the refusal,
	// googleNoAccount or googleFailed (redix-api #188 R4, R8, D9).
	router.Handle("GET", "/auth/google/callback", callback)
	return Doors{API: router, Pages: site.Routes(pages)}
}

// fixedLimits is every limit a check holds to that is no configuration value, by the key GET /config answers it under, so the app checks a
// field against the API's own number before it sends (redix-api #107 R8): the API's constants, and the shortest password signIn, the
// instance's config file, sets; how many lines a history's page holds, so the app knows a full page from the last (#97 row 6); and googleSignIn,
// 1 where the instance offers signing in with Google, so the app shows its button only there (redix-api #188 R7).
func fixedLimits(signIn environment.SignIn, google auth.Google) map[string]int {
	googleSignIn := 0
	if google.Ready() {
		googleSignIn = 1
	}
	return map[string]int{
		"entryDescriptionMaxLength":   entries.DescriptionMaxLength,
		"nameMaxLength":               naming.MaxLength,
		"transferNotesMaxLength":      accounts.NotesMaxLength,
		"personNameMaxLength":         users.NameMaxLength,
		"usernameMaxLength":           users.UsernameMaxLength,
		"mobileMaxLength":             users.MobileMaxLength,
		"emailMaxLength":              users.EmailMaxLength,
		"roleNameMaxLength":           users.RoleNameMaxLength,
		"permissionReasonMaxLength":   users.ReasonMaxLength,
		"passwordMinimumLength":       signIn.PasswordMinimumLength,
		"codeDigits":                  auth.CodeDigits,
		"projectDescriptionMaxLength": projects.DescriptionMaxLength,
		"projectReasonMaxLength":      projects.ReasonMaxLength,
		"approvalReasonMaxLength":     entries.ApprovalReasonMaxLength,
		"contractNotesMaxLength":      contracts.NotesMaxLength,
		"vatNumberMaxLength":          suppliers.VatNumberMaxLength,
		"documentNameMaxLength":       documents.NameMaxLength,
		"documentGroupMaxLength":      documents.GroupMaxLength,
		"columnValueMaxLength":        structure.ValueMaxLength,
		"historyPageSize":             entries.PageSize,
		"googleSignIn":                googleSignIn,
	}
}
