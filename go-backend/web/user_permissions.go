// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/partners"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// A person's Permissions: what they hold and the tables they see, each tick kept as it is ticked (UC-008, redix-api #184, #148).

// userPermissionsShown is a person's Permissions as the app's screen shows them (UC-008): the person, found while in the project, the partner
// they sign in as, uuid.Nil for none, the project's tables to tick, partners among them (#184), and why a tick could not be kept.
type userPermissionsShown struct {
	person     users.View
	found      bool
	ownPartner uuid.UUID
	tables     []entries.OfferedCategory
	refusal    string
}

// holds says whether the person holds permission here.
func (s userPermissionsShown) holds(permission access.Permission) bool {
	return slices.Contains(heldHere(s.person).Permissions, permission)
}

// sees says whether the person sees tableID's entries.
func (s userPermissionsShown) sees(tableID uuid.UUID) bool {
	return !slices.Contains(heldHere(s.person).UnseenTables, tableID)
}

// tick is what a permission's tick does on Permissions: it is kept at once, given while ticked and taken while not.
func (s userPermissionsShown) tick(permission access.Permission) templ.Attributes {
	return s.keptAt("/permission/" + string(permission))
}

// alwaysSees says whether the person sees tableID whatever is ticked: every table where they manage the users, and the partner they sign in
// as (#184 D2, D3), whose ticks stand gray.
func (s userPermissionsShown) alwaysSees(tableID uuid.UUID) bool {
	return s.holds(access.ManageUsers) || (tableID == s.ownPartner && tableID != uuid.Nil)
}

// tablesHint is what the tables' heading says under it: what ticking does, and why a gray tick cannot change (#184 D2, D3).
func (s userPermissionsShown) tablesHint(p page) string {
	hint := p.words.Of("users.tablesHint")
	if s.holds(access.ManageUsers) {
		hint = parts(hint, p.words.Of("permissions.managerSeesEveryTable"))
	}
	if s.ownPartner != uuid.Nil {
		hint = parts(hint, p.words.Of("permissions.partnerSeesOwnTable"))
	}
	return hint
}

// tickTables is what an item's or a table's tick does on Permissions: its tables kept at once, all an item's in one request, as the app sends
// them; gray when the person always sees every one of them.
func (s userPermissionsShown) tickTables(tableIDs []uuid.UUID, _ bool) templ.Attributes {
	if !slices.ContainsFunc(tableIDs, func(id uuid.UUID) bool { return !s.alwaysSees(id) }) {
		return templ.Attributes{"disabled": true}
	}
	query := url.Values{}
	for _, id := range tableIDs {
		query.Add("table", id.String())
	}
	return s.keptAt("/tables?" + query.Encode())
}

// keptAt is a tick of the person's Permissions posted to path at once, held while ticked, the page drawn again as they then hold it.
func (s userPermissionsShown) keptAt(path string) templ.Attributes {
	return templ.Attributes{"name": "held", "value": "on", "hx-post": "/user/" + s.person.ID.String() + path, "hx-target": "[id='web.content']"}
}

// userPermissionsOf is userID's Permissions with refusal, the person, the partner they sign in as and the tables read through the rules the
// app's routes answer (users.ListOf, partners.ListOf, entries.SightTablesOf). The error is the database's.
func (s site) userPermissionsOf(ctx context.Context, p page, userID uuid.UUID, refusal string) (userPermissionsShown, error) {
	read := s.Database.Queries()
	listed, err := s.usersOf(ctx, p, "")
	if err != nil {
		return userPermissionsShown{}, err
	}
	known, err := partners.ListOf(ctx, read, p.project.ID, p.caller)
	if err != nil {
		return userPermissionsShown{}, err
	}
	tables, err := entries.SightTablesOf(ctx, read, p.project.ID, p.caller.Access)
	if err != nil {
		return userPermissionsShown{}, err
	}
	person, found := listed.personOf(userID)
	shown := userPermissionsShown{person: person, found: found, tables: tables, refusal: refusal}
	for _, partner := range known {
		if partner.UserID == userID.String() {
			shown.ownPartner = partner.ID
		}
	}
	return shown, nil
}

// userPermissionsTab is a person's Permissions in its tab (UC-008, redix-api #173), opened from their panel in Users.
func (s site) userPermissionsTab(r *http.Request, p page) (templ.Component, error) {
	userID, _ := uuid.Parse(r.URL.Query().Get("user"))
	shown, err := s.userPermissionsOf(r.Context(), p, userID, "")
	return userPermissionsPage(p, shown), err
}

// keepPermission gives the permission named in the path while its tick is held, or takes it, through users.Give and users.Take, the rules the
// app's routes run: taking Read project takes the person out of the project.
func (s site) keepPermission(w http.ResponseWriter, r *http.Request) {
	s.keepTick(w, r, func(c changes.Change, userID uuid.UUID, held bool) error {
		if held {
			return users.Give(c, userID, r.PathValue("permission"))
		}
		return users.Take(c, userID, r.PathValue("permission"))
	})
}

// keepTables ticks the tables in the query for the person while held, or unticks them, through users.SeeTables, all in one change.
func (s site) keepTables(w http.ResponseWriter, r *http.Request) {
	s.keepTick(w, r, func(c changes.Change, userID uuid.UUID, held bool) error {
		var tableIDs []uuid.UUID
		for _, id := range r.URL.Query()["table"] {
			tableID, err := uuid.Parse(id)
			if err != nil {
				return changes.NotFound
			}
			tableIDs = append(tableIDs, tableID)
		}
		return users.SeeTables(c, userID, held, tableIDs)
	})
}

// keepTick keeps one tick of a person's Permissions at once through act, held while ticked, and draws the page again as they now hold it, the
// person beside it in the details panel, as the app's screen keeps each tick; refused, the page says why in the app's words. 403 without
// ManageUsers; 404 for someone not in the project.
func (s site) keepTick(w http.ResponseWriter, r *http.Request, act func(c changes.Change, userID uuid.UUID, held bool) error) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	userID, err := uuid.Parse(r.PathValue("id"))
	if !p.inProject() || err != nil || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	if !p.may(access.ManageUsers) {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	err = changes.Writer{Database: s.Database, Clock: s.Clock}.Run(r.Context(), p.project.ID, p.caller, func(c changes.Change) error {
		return act(c, userID, r.PostForm.Get("held") == "on")
	})
	if errors.Is(err, changes.NotFound) {
		http.NotFound(w, r)
		return
	}
	refusal, err := refusalOf("users", err)
	if err != nil {
		failed(w)
		return
	}
	shown, err := s.userPermissionsOf(r.Context(), p, userID, refusal)
	if err != nil {
		failed(w)
		return
	}
	if !shown.found {
		draw(w, r, http.StatusOK, userPermissionsPage(p, shown), detailsPanel(true))
		return
	}
	draw(w, r, http.StatusOK, userPermissionsPage(p, shown), userBeside(p, shown.person))
}
