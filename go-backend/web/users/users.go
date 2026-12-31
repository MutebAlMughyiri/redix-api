// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// usersShown is Users as the app's screen shows it (UC-008): everyone in the project, the inactive last, by name, each with what they hold here,
// and the search typed.
type usersShown struct {
	all      []users.View
	text     string
	location *time.Location
}

// lastSeen is when person last signed in, in the project's time as the web says a moment, or that they have not yet, as the app's row says
// it (redix-api #182).
func (s usersShown) lastSeen(p shell.Page, person users.View) string {
	if person.LastSeenAt.Equal(moment.Never.Time) {
		return p.Words.Of(translations.UsersNeverSignedIn)
	}
	return p.Words.Of(translations.UsersLastSeen, shell.MomentText(person.LastSeenAt, s.location))
}

// heldHere is what person holds in the project Users lists: the one line of theirs users.ListOf answers.
func heldHere(person users.View) users.ProjectView { return person.Projects[0] }

// shown is what the search keeps: as the app's, it finds a person's name, email, mobile and role name.
func (s usersShown) shown() []users.View {
	return slices.DeleteFunc(slices.Clone(s.all), func(person users.View) bool {
		return !shell.SearchHolds(s.text, person.DisplayName, person.Email, person.Mobile, heldHere(person).RoleName)
	})
}

// personOf is the person userID, and whether the project holds them.
func (s usersShown) personOf(userID uuid.UUID) (users.View, bool) {
	return shell.Found(s.all, userID, func(person users.View) uuid.UUID { return person.ID })
}

// permissionCount is how many permissions person holds here, as the app's row counts them.
func permissionCount(p shell.Page, person users.View) string {
	return p.Words.Of(translations.PermissionsCount, strconv.Itoa(len(heldHere(person).Permissions)))
}

// usersOf is Users for p's caller with the search text, through the rule the app's route answers (users.ListOf). The error is the database's.
func (s site) usersOf(ctx context.Context, p shell.Page, text string) (usersShown, error) {
	read := s.Database.Queries()
	all, err := users.ListOf(ctx, read, p.Project.ID)
	return usersShown{all: all, text: strings.TrimSpace(text), location: p.Location()}, err
}

// usersTab is Users in its tab (UC-008, redix-api #173), for whoever sees users (#208 R3).
func (s site) usersTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.usersOf(r.Context(), p, r.URL.Query().Get("text"))
	return usersList(p, shown), err
}

// userTyped is a person as Edit's form types them.
type userTyped struct {
	name, mobile, email, roleName string
}

// userTypedOf is person as Edit's form starts, to change them.
func userTypedOf(person users.View) userTyped {
	return userTyped{name: person.DisplayName, mobile: person.Mobile, email: person.Email, roleName: heldHere(person).RoleName}
}

// userDetails is a person in the details panel, or one of its forms for ?asking=edit; 403 without SeeUsers, 404 for someone not in the project
// or Edit without EditUsers.
func (s site) userDetails(w http.ResponseWriter, r *http.Request, p shell.Page) {
	asking := r.URL.Query().Get("asking")
	if !p.InProject() || asking == "edit" && !p.May(access.EditUsers) {
		http.NotFound(w, r)
		return
	}
	shown, err := s.usersOf(r.Context(), p, "")
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	userID, _ := uuid.Parse(r.PathValue("id"))
	person, found := shown.personOf(userID)
	if !found {
		http.NotFound(w, r)
		return
	}
	if asking == "edit" {
		shell.Draw(w, r, http.StatusOK, userForm(p, person, userTypedOf(person), ""))
		return
	}
	shell.Draw(w, r, http.StatusOK, userPanel(p, person, shell.Said{Asking: asking}))
}

// userNeeds is the permission each of a person's actions asks (redix-api #208 R3).
var userNeeds = map[string]access.Permission{"edit": access.EditUsers, "disable": access.DisableUsers, "enable": access.DisableUsers}

// keepUser runs what the panel asks of a person through the rules the app's routes run: Edit - the name, mobile and email when one changed
// (users.EditDetails), then the role name when it changed (users.NameRole), as the app's dialog sends them -, Disable (users.Disable) and Enable
// (users.Enable), in one change. The panel shows the person and Users beside it follows; refused, the panel says why in the app's words. 403
// without the action's own permission (userNeeds), EditUsers alone for an Edit that renames the role too (the owner, 31 Dec 2026, redix-api #230); as the app's
// routes, a finished project's users stay manageable.
func (s site) keepUser(w http.ResponseWriter, r *http.Request, p shell.Page) {
	action := r.PathValue("action")
	if !p.InProject() || r.ParseForm() != nil || !slices.Contains([]string{"edit", "disable", "enable"}, action) {
		http.NotFound(w, r)
		return
	}
	if !p.May(userNeeds[action]) {
		s.Forbidden(w, r, p, userNeeds[action])
		return
	}
	shown, err := s.usersOf(r.Context(), p, "")
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	userID, _ := uuid.Parse(r.PathValue("id"))
	person, found := shown.personOf(userID)
	if !found {
		http.NotFound(w, r)
		return
	}
	typed := userTyped{name: r.PostFormValue("name"), mobile: spelling.WesternDigits(r.PostFormValue("mobile")), email: r.PostFormValue("email"), roleName: r.PostFormValue("roleName")}
	was := userTypedOf(person)
	err = s.Writer().Run(r.Context(), p.Project.ID, p.Caller, func(c changes.Change) error {
		return userActed(c, p.Caller, action, userID, typed, was)
	})
	refusal, err := shell.RefusalOf("users", err)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if refusal != "" {
		if action == "edit" {
			shell.Draw(w, r, http.StatusOK, userForm(p, person, typed, refusal))
		} else {
			shell.Draw(w, r, http.StatusOK, userPanel(p, person, shell.Said{Refusal: refusal}))
		}
		return
	}
	if shown, err = s.usersOf(r.Context(), p, ""); err != nil {
		shell.Failed(w, r, err)
		return
	}
	person, _ = shown.personOf(userID)
	shell.Draw(w, r, http.StatusOK, userPanel(p, person, shell.Said{}), shell.ContentBeside(p, "users", usersList(p, shown)))
}

// userActed runs action on the user userID through the rules the app's routes run: an edit changes the details that differ from was and
// the role name when it differs too; disable and enable end and bring back the user's membership.
func userActed(c changes.Change, caller access.Caller, action string, userID uuid.UUID, typed, was userTyped) error {
	var err error
	switch action {
	case "edit":
		if typed.name != was.name || typed.mobile != was.mobile || typed.email != was.email {
			err = users.EditDetails(c, caller, userID, typed.name, typed.mobile, typed.email)
		}
		if err == nil && strings.TrimSpace(typed.roleName) != was.roleName {
			err = users.NameRole(c, userID, typed.roleName)
		}
	case "disable":
		err = users.Disable(c, userID)
	case "enable":
		err = users.Enable(c, userID)
	}
	return err
}
