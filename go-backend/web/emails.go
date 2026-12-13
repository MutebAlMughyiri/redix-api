// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// emailsDialog is Settings' email in the details panel, for everyone signed in: each kind of notification, ticked when it also reaches them by
// email (redix-api #124 R7).
func (s site) emailsDialog(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	choices, err := users.EmailChoicesOf(r.Context(), s.Database.Queries(), p.caller.UserID)
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, emailsPanel(p, choices, ""))
}

// keepEmails keeps the kinds ticked, every other kind off, through users.SetEmailChoices, the rule PUT /me/emails runs, and draws the panel again,
// the line under Settings' email beside it (UC-077 R2).
func (s site) keepEmails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		failed(w)
		return
	}
	var ticked []users.EmailChoice
	for _, kind := range notifications.Kinds() {
		ticked = append(ticked, users.EmailChoice{Kind: kind.Name(), ByEmail: slices.Contains(r.PostForm["byEmail"], kind.Name())})
	}
	err := s.writer().Run(r.Context(), uuid.Nil, p.caller, func(c changes.Change) error { return users.SetEmailChoices(c, ticked) })
	refusal, err := refusalOf("emails", err)
	choices, readErr := users.EmailChoicesOf(r.Context(), s.Database.Queries(), p.caller.UserID)
	switch {
	case err != nil || readErr != nil:
		failed(w)
	case refusal != "":
		draw(w, r, http.StatusOK, emailsPanel(p, choices, refusal))
	default:
		draw(w, r, http.StatusOK, emailsKept(p, choices))
	}
}

// emailsText is what the line under Settings' email says: how many kinds are mailed (redix-api #124).
func emailsText(p page, choices users.EmailChoices) string {
	on := 0
	for _, choice := range choices.Kinds {
		if choice.ByEmail {
			on++
		}
	}
	return p.words.Of("emails.line", strconv.Itoa(on))
}
