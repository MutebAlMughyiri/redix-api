// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package access

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Caller is who is asking, and what they may do.
type Caller struct {
	credentials.Session
	Access Access
	// Language is the language the caller reads in: the app's as its request asks it, a web page's as it is drawn (findings row 660).
	Language string
	// Paging is how the caller's lists are read a page at a time: their own number of rows when no take is sent, pageMost at most, on every
	// paged route, in the app and on the web (the owner, 30 Dec 2026, redix-api #235 R9, R10).
	Paging paging.Paging
}

// SeesEntry says whether the caller sees an entry of projectID in tableID that enteredBy entered: a draft only its own person's (BR-42), and any
// other only in a table they see (BR-31, #184). What the entries screens show, and whether a supplier an entry holds is answered (findings row 652).
func (c Caller) SeesEntry(projectID, tableID, enteredBy uuid.UUID, isDraft bool) bool {
	return (!isDraft || enteredBy == c.UserID) && c.Access.Sees(projectID, tableID)
}

// Handler answers a request from a known caller.
type Handler func(w http.ResponseWriter, r *http.Request, caller Caller)

// Gate decides whether a request may reach its handler: 401 when no open session sends it,
// 403 when the session may not do this. A route open to anyone is mapped without it.
type Gate struct {
	tokens credentials.Tokens
	read   *store.Queries
	book   *Book
	log    *slog.Logger
	most   int
}

// NewGate checks tokens with tokens, devices and access in database through book, and writes each refusal of a permission to log (#120 D6).
func NewGate(tokens credentials.Tokens, database db.DB, book *Book, log *slog.Logger, pageMost int) *Gate {
	return &Gate{tokens: tokens, read: database.Queries(), book: book, log: log, most: pageMost}
}

// SignedIn lets through anyone signed in on an open device, the policy of every route not open to all.
func (g *Gate) SignedIn(next Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if caller, ok := g.caller(w, r); ok {
			next(w, r, caller)
		}
	}
}

// Needs lets through a signed-in caller who holds permission in the route's {projectId}, or everywhere when the route names no project (FR-03).
func (g *Gate) Needs(permission Permission, next Handler) http.HandlerFunc {
	return g.SignedIn(g.Holding(permission, next))
}

// Holding lets next answer only a caller who holds permission in the route's {projectId}, or everywhere when the route names no project: Needs's
// check, which a route asking a second permission puts inside Needs, as a report's file asks to see the report and to download it (findings rows 522,
// 527).
func (g *Gate) Holding(permission Permission, next Handler) Handler {
	return func(w http.ResponseWriter, r *http.Request, caller Caller) {
		projectID, _ := uuid.Parse(r.PathValue("projectId"))
		if !caller.Access.Holds(projectID, permission) {
			g.Refused(r, caller, projectID, permission)
			problem.Status(w, r, http.StatusForbidden)
			return
		}
		next(w, r, caller)
	}
}

// Refused writes the one log line of an action refused for a permission the caller does not hold in projectID: who, where, the path and the
// permission (#120 D6), the app's routes through Holding and the web's pages alike (findings row 762).
func (g *Gate) Refused(r *http.Request, caller Caller, projectID uuid.UUID, permission Permission) {
	g.log.Info("refused", "userId", caller.UserID, "projectId", projectID, "path", r.URL.Path, "permission", permission)
}

// Changes lets through a signed-in caller who holds permission in the route's {projectId}, as Needs does, unless the project is finished: a finished
// project is read-only, and every change to it answers projectFinished (409, AC-04.1).
func (g *Gate) Changes(permission Permission, next Handler) http.HandlerFunc {
	return g.Needs(permission, func(w http.ResponseWriter, r *http.Request, caller Caller) {
		projectID, _ := uuid.Parse(r.PathValue("projectId"))
		finished, err := g.read.ProjectIsFinished(r.Context(), projectID)
		if err != nil {
			problem.Unexpected(w, r, err)
			return
		}
		if finished {
			problem.Refuse(w, r, http.StatusConflict, "projectFinished")
			return
		}
		next(w, r, caller)
	})
}

// Whole lets next answer only someone who sees every table of the route's {projectId}: the VAT statement and the actual-balances check are one
// document for everyone (#106 R12, BRS BR-26); 403 for anyone narrowed. The periodic report is not: it asks its permissions alone (findings row 498).
func Whole(next Handler) Handler {
	return func(w http.ResponseWriter, r *http.Request, caller Caller) {
		projectID, _ := uuid.Parse(r.PathValue("projectId"))
		if !caller.Access.SeesEveryTable(projectID) {
			problem.Status(w, r, http.StatusForbidden)
			return
		}
		next(w, r, caller)
	}
}

// caller is the session the request's bearer token speaks for, on a device still open, with its access; otherwise it answers 401 with a Bearer
// challenge, naming an invalid token when one was sent. A database that cannot say whether the device is open answers 500, never 401: the app
// signs its person out on a 401, and a failing database must not. Who asked, and in which project, go on the request's Facts for its log line and
// any incident (redix-api #150).
func (g *Gate) caller(w http.ResponseWriter, r *http.Request) (Caller, bool) {
	scheme, token, sent := strings.Cut(r.Header.Get("Authorization"), " ")
	if !sent || !strings.EqualFold(scheme, "Bearer") || token == "" {
		g.challenge(w, r, "Bearer")
		return Caller{}, false
	}
	caller, err := g.Check(r.Context(), token)
	if errors.Is(err, ErrDatabase) {
		problem.Unexpected(w, r, err)
		return Caller{}, false
	}
	if err != nil {
		g.challenge(w, r, `Bearer error="invalid_token"`)
		return Caller{}, false
	}
	caller.Language = web.Language(r)
	facts := problem.FactsOf(r.Context())
	facts.UserID, facts.ProjectID = caller.UserID.String(), r.PathValue("projectId")
	return caller, true
}

// ErrDatabase says the database could not tell whether a session is open, or what it holds: a failure, never a refusal.
var ErrDatabase = errors.New("access: the database could not tell whether the session is open")

// Check is the caller token speaks for, on a device still open, with what it holds: the one check every door makes, the app's with the token
// from its header and the web's with the token from its cookie (redix-api #161 S3). A token not valid now, its device closed included, is
// credentials' ErrNotValid; a database that cannot tell is ErrDatabase.
func (g *Gate) Check(ctx context.Context, token string) (Caller, error) {
	session, err := g.tokens.Check(token)
	if err != nil {
		return Caller{}, err
	}
	rows, err := g.read.NumberOfRowsWhileOpen(ctx, store.NumberOfRowsWhileOpenParams{DeviceID: session.DeviceID, UserID: session.UserID})
	if errors.Is(err, sql.ErrNoRows) {
		return Caller{}, credentials.ErrNotValid
	}
	if err != nil {
		return Caller{}, fmt.Errorf("%w: %w", ErrDatabase, err)
	}
	held, err := g.book.Of(ctx, session.UserID)
	if err != nil {
		return Caller{}, fmt.Errorf("%w: %w", ErrDatabase, err)
	}
	return Caller{Session: session, Access: held, Paging: paging.Paging{Size: int(rows), Most: g.most}}, nil
}

func (g *Gate) challenge(w http.ResponseWriter, r *http.Request, header string) {
	w.Header().Set("WWW-Authenticate", header)
	problem.Status(w, r, http.StatusUnauthorized)
}
