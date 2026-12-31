// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"context"
	"net/http"
	"net/url"
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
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

// newUserOf is New user with typed and refusal, the tables to tick read through read by the rule the app's route answers (entries.SightTablesOf).
// The error is the database's.
func newUserOf(ctx context.Context, read *store.Queries, p shell.Page, typed users.NewPerson, refusal string) (newUserShown, error) {
	tables, err := entries.SightTablesOf(ctx, read, p.Project.ID, p.Caller.Access, p.Caller.Language)
	return newUserShown{typed: typed, tables: tables, refusal: refusal}, err
}

// everyMemberTicked is a person as New user's form and a join request's approval open: the seven every member holds ticked (redix-api #208
// R5, Q3).
func everyMemberTicked() users.NewPerson {
	return users.NewPerson{Permissions: slices.Clone(access.EveryMember)}
}

// newUserTab is New user in its tab (UC-008, redix-api #173), opened from Users.
func (s site) newUserTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := newUserOf(r.Context(), s.Database.Queries(), p, everyMemberTicked(), "")
	return newUserPage(p, shown), err
}

// createUser adds the person New user typed through users.Create, the rule the app's route runs: ReadProject and the permissions ticked, the
// tables left unticked unseen (#184), an account made for an email none holds (#190 D11). Kept, the form starts again and the
// person shows in the details panel; refused, the form says why in the app's words. 403 without AddUsers.
func (s site) createUser(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.May(access.AddUsers) {
		s.Forbidden(w, r, p, access.AddUsers)
		return
	}
	shown, err := newUserOf(r.Context(), s.Database.Queries(), p, everyMemberTicked(), "")
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	form := r.PostForm
	typed := users.NewPerson{Email: form.Get("email"), DisplayName: form.Get("name"), Mobile: spelling.WesternDigits(form.Get("mobile")), Ticks: ticksOf(p, form, shown)}
	var created uuid.UUID
	err = s.Writer().Run(r.Context(), p.Project.ID, p.Caller, func(c changes.Change) (err error) {
		created, err = users.Create(c, typed)
		return err
	})
	refusal, err := shell.RefusalOf("users", err)
	switch {
	case err != nil:
		shell.Failed(w, r, err)
		return
	case refusal != "":
		shown.typed, shown.refusal = typed, refusal
		shell.Draw(w, r, http.StatusOK, newUserPage(p, shown))
		return
	}
	listed, err := s.usersOf(r.Context(), p, "")
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	person, _ := listed.personOf(created)
	shell.Draw(w, r, http.StatusOK, newUserPage(p, shown), userBeside(p, person))
}

// ticksOf is what a form holding holdingTicks sends, New user's and a join request's approval (redix-api #202 G2): the role name, the permissions
// ticked and the tables of shown left unticked (#184), none while p's caller may not tick tables, whose ticks are gray and so never sent
// (findings row 683).
func ticksOf(p shell.Page, form url.Values, shown newUserShown) users.Ticks {
	ticks := users.Ticks{RoleName: form.Get("roleName")}
	for _, name := range form["permission"] {
		if permission, known := access.Named(name); known {
			ticks.Permissions = append(ticks.Permissions, permission)
		}
	}
	if !p.May(access.TickTables) {
		return ticks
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
