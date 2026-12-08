// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// New user: the form, its ticks and creating the person (UC-007, redix-api #173, #148).

// newUserShown is New user as the app's screen asks it (UC-008): the person typed, the permissions and tables ticked (#184), the project's
// tables to tick, and why it could not be kept.
type newUserShown struct {
	typed   users.NewPerson
	tables  []entries.OfferedLine
	refusal string
}

// holds says whether New user's form has permission ticked: ReadProject always.
func (s newUserShown) holds(permission access.Permission) bool {
	return permission == access.ReadProject || slices.Contains(s.typed.Permissions, permission)
}

// sees says whether New user's form leaves tableID ticked, seen.
func (s newUserShown) sees(tableID uuid.UUID) bool {
	return !slices.Contains(s.typed.UnseenTableIDs, tableID)
}

// newUserOf is New user with typed and refusal, the tables to tick read through the rule the app's route answers (entries.SightTablesOf). The
// error is the database's.
func (s site) newUserOf(ctx context.Context, p page, typed users.NewPerson, refusal string) (newUserShown, error) {
	tables, err := entries.SightTablesOf(ctx, s.Database.Queries(), p.project.ID, p.caller.Access)
	return newUserShown{typed: typed, tables: tables, refusal: refusal}, err
}

// newUserTab is New user in its tab (UC-008, redix-api #173), opened from Users.
func (s site) newUserTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.newUserOf(r.Context(), p, users.NewPerson{}, "")
	return newUserPage(p, shown), err
}

// createUser adds the person New user typed through users.Create, the rule the app's route runs: ReadProject and the permissions ticked, the
// tables left unticked unseen (#184), an account made for an email none holds (#190 D11). Kept, the form starts again and the
// person shows in the details panel; refused, the form says why in the app's words. 403 without ManageUsers.
func (s site) createUser(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	if !p.inProject() || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	if !p.may(access.ManageUsers) {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	shown, err := s.newUserOf(r.Context(), p, users.NewPerson{}, "")
	if err != nil {
		failed(w)
		return
	}
	form := r.PostForm
	typed := users.NewPerson{Email: form.Get("email"), DisplayName: form.Get("name"), Mobile: westernDigits(form.Get("mobile")), Ticks: ticksOf(form, shown)}
	var created uuid.UUID
	err = changes.Writer{Database: s.Database, Clock: s.Clock}.Run(r.Context(), p.project.ID, p.caller, func(c changes.Change) (err error) {
		created, err = users.Create(c, typed)
		return err
	})
	refusal, err := refusalOf("users", err)
	switch {
	case err != nil:
		failed(w)
		return
	case refusal != "":
		shown.typed, shown.refusal = typed, refusal
		draw(w, r, http.StatusOK, newUserPage(p, shown))
		return
	}
	listed, err := s.usersOf(r.Context(), p, "")
	if err != nil {
		failed(w)
		return
	}
	person, _ := listed.personOf(created)
	draw(w, r, http.StatusOK, newUserPage(p, shown), userBeside(p, person))
}

// ticksOf is what a form holding holdingTicks sends, New user's and a join request's approval (redix-api #202 G2): the role name, the permissions
// ticked and the tables of shown left unticked (#184).
func ticksOf(form url.Values, shown newUserShown) users.Ticks {
	ticks := users.Ticks{RoleName: form.Get("roleName")}
	for _, name := range form["permission"] {
		if permission, known := access.Named(name); known {
			ticks.Permissions = append(ticks.Permissions, permission)
		}
	}
	for _, line := range shown.tables {
		for _, item := range line.Items {
			for _, table := range item.Tables {
				if !slices.Contains(form["seen"], table.ID.String()) {
					ticks.UnseenTableIDs = append(ticks.UnseenTableIDs, table.ID)
				}
			}
		}
	}
	return ticks
}

// newUserTableTick is what a table's tick does on New user: it is sent with the form while ticked; an item's ticks its tables (tickGroups).
func newUserTableTick(tableIDs []uuid.UUID, table bool) templ.Attributes {
	if table {
		return templ.Attributes{"name": "seen", "value": tableIDs[0].String(), "data-table": true}
	}
	return templ.Attributes{"data-item": true}
}
