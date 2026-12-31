// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"context"
	"maps"
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
)

// EmailChoice is whether a kind of notification also reaches its person by email, the kind by its name (redix-api #124 R7).
type EmailChoice struct {
	Kind    string `json:"kind"`
	ByEmail bool   `json:"byEmail"`
}

// EmailChoices is a person's choices, every kind with theirs or its default, as GET /me/emails answers them; and whether a code or Google ever
// reached their address, since until then only the welcome is mailed (R10, G6).
type EmailChoices struct {
	IsProven bool          `json:"isProven"`
	Kinds    []EmailChoice `json:"kinds"`
}

// EmailChoicesOf is userID's choices. The error is the database's.
func EmailChoicesOf(ctx context.Context, read *store.Queries, userID uuid.UUID) (EmailChoices, error) {
	user, err := read.UserWithID(ctx, userID)
	if err != nil {
		return EmailChoices{}, err
	}
	chosen, err := chosenOf(ctx, read, userID)
	return EmailChoices{IsProven: user.EmailIsProven, Kinds: listOf(chosen)}, err
}

// SetEmailChoices keeps the change's actor's choices for the kinds named, every other kind as it was, recorded in History, as PUT /me/emails and
// the web's settings do: a row only where a choice differs from its kind's default, so the default lives in one place (D7). unknownKind (400)
// for a name no kind has (UC-077 R2).
func SetEmailChoices(c changes.Change, choices []EmailChoice) error {
	was, err := chosenOf(c.Ctx, c.Q, c.Actor)
	if err != nil {
		return err
	}
	is := maps.Clone(was)
	for _, choice := range choices {
		kind, named := notifications.KindNamed(choice.Kind)
		if !named {
			return changes.Refuse(http.StatusBadRequest, "unknownKind")
		}
		is[kind] = choice.ByEmail
	}
	if err := c.Q.ForgetEmailChoices(c.Ctx, c.Actor); err != nil {
		return err
	}
	for kind, byEmail := range is {
		if byEmail != kind.EmailsByDefault() {
			if err := c.Q.AddEmailChoice(c.Ctx, store.AddEmailChoiceParams{UserID: c.Actor, Kind: int64(kind), ByEmail: byEmail}); err != nil {
				return err
			}
		}
	}
	before, after := history.Changed(fieldsOf(was), fieldsOf(is))
	return record(c, historyaction.Update, history.Change{Table: "Users", RecordID: c.Actor, Before: before, After: after})
}

// chosenOf is every kind and whether userID has it emailed: theirs where they chose, else its default.
func chosenOf(ctx context.Context, read *store.Queries, userID uuid.UUID) (map[notifications.Kind]bool, error) {
	rows, err := read.EmailChoicesOf(ctx, userID)
	if err != nil {
		return nil, err
	}
	chosen := map[notifications.Kind]bool{}
	for _, kind := range notifications.Kinds() {
		chosen[kind] = kind.EmailsByDefault()
	}
	for _, row := range rows {
		chosen[notifications.Kind(row.Kind)] = row.ByEmail
	}
	return chosen, nil
}

// listOf is chosen in the kinds' order, as the screens list them.
func listOf(chosen map[notifications.Kind]bool) []EmailChoice {
	list := make([]EmailChoice, 0, len(chosen))
	for _, kind := range notifications.Kinds() {
		list = append(list, EmailChoice{Kind: kind.Name(), ByEmail: chosen[kind]})
	}
	return list
}

// fieldsOf is what History keeps of the choices: each kind emailed, by its name.
func fieldsOf(chosen map[notifications.Kind]bool) map[string]any {
	fields := map[string]any{}
	for kind, byEmail := range chosen {
		fields["Email_"+kind.Name()] = byEmail
	}
	return fields
}
