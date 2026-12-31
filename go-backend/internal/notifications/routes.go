// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package notifications

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Map routes what the signed-in person was told, for them alone (UC-036, FR-20), in their words from book.
func Map(router *web.Router, gate *access.Gate, database db.DB, book translations.Book) {
	// Lists what the caller was told, newest first, about projects they still have, a page at a time after the notification before names, take of
	// them; text keeps those whose words or project's name holds it.
	router.Handle("GET", "/notifications", gate.SignedIn(func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		page, kept, err := PageOf(r.Context(), database.Queries(), book, caller, r.URL.Query())
		switch {
		case err != nil:
			problem.Unexpected(w, r, err)
		case !kept:
			problem.Refuse(w, r, http.StatusConflict, "listChanged")
		default:
			web.JSON(w, r, http.StatusOK, page)
		}
	}))
	// Counts what the caller was told and has not seen, about projects they still have: the bell's count.
	router.Handle("GET", "/notifications/unread", gate.SignedIn(func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		unread, err := UnreadOf(r.Context(), database.Queries(), caller.UserID)
		web.Reply(w, r, map[string]int64{"unread": unread}, err)
	}))
	// Marks one of the caller's notifications as seen.
	router.Handle("POST", "/notifications/{id:guid}/read", gate.SignedIn(func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		marked, err := MarkRead(r.Context(), database, web.ID(r, "id"), caller.UserID)
		switch {
		case err != nil:
			problem.Unexpected(w, r, err)
		case !marked:
			problem.Status(w, r, http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
}
