// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// A person's Permissions: what they hold and the tables they see, each tick kept as it is ticked (UC-008, redix-api #184, #148).

// userPermissionsShown is a person's Permissions as the app's screen shows them (UC-008): the person, found while in the project, the
// project's tables to tick (#184), why a tick could not be kept, why the caller may not tick a table, "" while they may, and why they lack a
// permission, which says whether they may give or take one (redix-api #208 R3).
type userPermissionsShown struct {
	person      users.View
	found       bool
	tables      []entries.OfferedLine
	refusal     string
	tickRefusal string
	lacking     func(access.Permission) string
}

// holds says whether the person holds permission here.
func (s userPermissionsShown) holds(permission access.Permission) bool {
	return slices.Contains(heldHere(s.person).Permissions, permission)
}

// sees says whether the person sees tableID's entries.
func (s userPermissionsShown) sees(tableID uuid.UUID) bool {
	return !slices.Contains(heldHere(s.person).UnseenTables, tableID)
}

// tick is what a permission's tick does on Permissions: it is kept at once, given while ticked and taken while not; gray with its reason while
// the caller may not grant permissions (redix-api #208 R3), or, Read project's, may not remove users (findings row 669), as users.TakeAsks says.
func (s userPermissionsShown) tick(permission access.Permission) templ.Attributes {
	tick := s.keptAt("/permission/" + string(permission))
	maps.Copy(tick, shell.Gray(s.lacking(users.TakeAsks(permission))))
	return tick
}

// tablesHint is what the tables' heading says under it: what ticking does, and why a gray tick cannot change (#184 D2).
func (s userPermissionsShown) tablesHint(p shell.Page) string {
	hint := p.Words.Of(translations.UsersTablesHint)
	if s.holds(access.TickTables) {
		hint = shell.PartsLine(hint, p.Words.Of(translations.PermissionsManagerSeesEveryTable))
	}
	return hint
}

// tickTables is what an item's or a table's tick does on Permissions: its tables kept at once, all an item's in one request, as the app sends
// them; gray for someone who ticks tables, who sees every table whatever is ticked (#184 D2, redix-api #208 D6), and with its reason while
// the caller may not tick tables.
func (s userPermissionsShown) tickTables(tableIDs []uuid.UUID, _ bool) templ.Attributes {
	if s.holds(access.TickTables) {
		return templ.Attributes{"disabled": true}
	}
	query := url.Values{}
	for _, id := range tableIDs {
		query.Add("table", id.String())
	}
	tick := s.keptAt("/tables?" + query.Encode())
	maps.Copy(tick, shell.Gray(s.tickRefusal))
	return tick
}

// keptAt is a tick of the person's Permissions posted to path at once, held while ticked, the page drawn again as they then hold it.
func (s userPermissionsShown) keptAt(path string) templ.Attributes {
	return templ.Attributes{"name": "held", "value": "on", "hx-post": "/user/" + s.person.ID.String() + path, "hx-target": "[id='web.content']"}
}

// userPermissionsOf is userID's Permissions with refusal, the person and the tables read through the rules the app's routes
// answer (users.ListOf, entries.SightTablesOf). The error is the database's.
func (s site) userPermissionsOf(ctx context.Context, p shell.Page, userID uuid.UUID, refusal string) (userPermissionsShown, error) {
	read := s.Database.Queries()
	listed, err := s.usersOf(ctx, p, "")
	if err != nil {
		return userPermissionsShown{}, err
	}
	tables, err := entries.SightTablesOf(ctx, read, p.Project.ID, p.Caller.Access, p.Caller.Language)
	if err != nil {
		return userPermissionsShown{}, err
	}
	person, found := listed.personOf(userID)
	return userPermissionsShown{person: person, found: found, tables: tables, refusal: refusal, tickRefusal: p.Lacking(access.TickTables),
		lacking: p.Lacking}, nil
}

// userPermissionsTab is a person's Permissions in its tab (UC-008, redix-api #173), opened from their panel in Users.
func (s site) userPermissionsTab(r *http.Request, p shell.Page) (templ.Component, error) {
	userID, _ := uuid.Parse(r.URL.Query().Get("user"))
	shown, err := s.userPermissionsOf(r.Context(), p, userID, "")
	return userPermissionsPage(p, shown), err
}

// keepPermission gives the permission named in the path while its tick is held, or takes it, through users.Give and users.Take, the rules the
// app's routes run: taking Read project takes the person out of the project, which asks RemoveUsers (findings row 669).
func (s site) keepPermission(w http.ResponseWriter, r *http.Request, p shell.Page) {
	named, _ := access.Named(r.PathValue("permission"))
	s.keepTick(w, r, p, users.TakeAsks(named), func(c changes.Change, userID uuid.UUID, held bool) error {
		if held {
			return users.Give(c, userID, r.PathValue("permission"))
		}
		return users.Take(c, userID, r.PathValue("permission"))
	})
}

// keepTables ticks the tables in the query for the person while held, or unticks them, through users.SeeTables, all in one change.
func (s site) keepTables(w http.ResponseWriter, r *http.Request, p shell.Page) {
	s.keepTick(w, r, p, access.TickTables, func(c changes.Change, userID uuid.UUID, held bool) error {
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
// needs, GrantPermissions or TickTables (redix-api #208 R3); 404 for someone not in the project.
func (s site) keepTick(w http.ResponseWriter, r *http.Request, p shell.Page, needs access.Permission, act func(c changes.Change, userID uuid.UUID, held bool) error) {
	userID, err := uuid.Parse(r.PathValue("id"))
	if !p.InProject() || err != nil || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	if !p.May(needs) {
		s.Forbidden(w, r, p, needs)
		return
	}
	err = s.Writer().Run(r.Context(), p.Project.ID, p.Caller, func(c changes.Change) error {
		return act(c, userID, r.PostForm.Get("held") == "on")
	})
	if errors.Is(err, changes.NotFound) {
		http.NotFound(w, r)
		return
	}
	refusal, err := shell.RefusalOf("users", err)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shown, err := s.userPermissionsOf(r.Context(), p, userID, refusal)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if !shown.found {
		shell.Draw(w, r, http.StatusOK, userPermissionsPage(p, shown), shell.DetailsPanel(true))
		return
	}
	shell.Draw(w, r, http.StatusOK, userPermissionsPage(p, shown), userBeside(p, shown.person))
}
