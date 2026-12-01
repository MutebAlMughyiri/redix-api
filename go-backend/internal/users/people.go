// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/stored"
	"github.com/google/uuid"
)

// The people of REDIX and of a project: a person as the lists show them, their details and temporary password, and adding one
// (UC-007, UC-008, redix-api #148).

// ProjectView is what a person holds in one project (UserProjectView), as the app's and the web's Users read it.
type ProjectView struct {
	ProjectID   uuid.UUID           `json:"projectId"`
	Permissions []access.Permission `json:"permissions"`
	RoleName    string              `json:"roleName"`
	IsInactive  bool                `json:"isInactive"`
	// UnseenTables are the tables the person does not see: the groups, contracts and partners unticked for them (#106, #184).
	UnseenTables []uuid.UUID `json:"unseenTables"`
}

// View is a person and what they hold in their projects (UserView), as the app's and the web's Users read them (redix-api #173).
type View struct {
	ID                 uuid.UUID `json:"id"`
	Username           string    `json:"username"`
	DisplayName        string    `json:"displayName"`
	Mobile             string    `json:"mobile"`
	Email              string    `json:"email"`
	MustChangePassword bool      `json:"mustChangePassword"`
	// LastSeenAt is when they were last seen, on a phone or the web: their latest sign-in or renewal, moment.Never before their first
	// (redix-api #182).
	LastSeenAt moment.Moment `json:"lastSeenAt"`
	Projects   []ProjectView `json:"projects"`
}

// memberView is someone active in a project, as a picker lists them (MemberView).
type memberView struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"displayName"`
}

func viewOf(user store.User, rows []store.UserProject, lastSeenAt moment.Moment) View {
	var projects []ProjectView
	for _, row := range rows {
		var names []string
		var unseen []uuid.UUID
		stored.Read([]byte(row.Permissions), &names)
		stored.Read([]byte(row.UnseenTables), &unseen)
		var permissions []access.Permission
		for _, name := range names {
			if permission, ok := access.Named(name); ok {
				permissions = append(permissions, permission)
			}
		}
		slices.SortFunc(permissions, func(a, b access.Permission) int { return a.Number() - b.Number() })
		projects = append(projects, ProjectView{ProjectID: row.ProjectID, Permissions: permissions, RoleName: row.RoleName,
			IsInactive: row.IsInactive, UnseenTables: unseen})
	}
	return View{ID: user.ID, Username: user.Username, DisplayName: user.DisplayName, Mobile: user.Mobile, Email: user.Email, MustChangePassword: user.MustChangePassword,
		LastSeenAt: lastSeenAt, Projects: projects}
}

// lastSeenOf is when userID was last seen, on any device, or moment.Never before their first sign-in (redix-api #182).
func lastSeenOf(ctx context.Context, read *store.Queries, userID uuid.UUID) (moment.Moment, error) {
	seen, err := read.LastSeenOf(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return moment.Never, nil
	}
	return seen, err
}

// EditDetails changes the person userID's name, mobile and email as caller, as edit does (UC-007): the rule both doors call, the app's route
// and the web's Users (redix-api #173). Refused as changeOfUser says, then invalidName, invalidMobile, emailInvalid (400) or emailTaken (409).
func EditDetails(c changes.Change, caller access.Caller, userID uuid.UUID, displayName, mobile, email string) error {
	name, mobile, email := strings.TrimSpace(displayName), strings.TrimSpace(mobile), strings.TrimSpace(email)
	return changeOfUser(c, caller, userID, history.Update, func(user store.User) (int, string, error) {
		if refusal := RefusalOfDetails(name, mobile); refusal != "" {
			return http.StatusBadRequest, refusal, nil
		}
		return RefusalOfEmail(c.Ctx, c.Q, email, user.ID)
	}, func(user store.User) (store.User, error) {
		if err := c.Q.SetDetails(c.Ctx, store.SetDetailsParams{ID: user.ID, DisplayName: name, Mobile: mobile}); err != nil {
			return user, err
		}
		user.DisplayName, user.Mobile = name, mobile
		return ChangeEmail(c.Ctx, c.Q, user, email)
	})
}

// ResetTemporary gives the person userID the temporary password, which they must change at their next sign-in, signing out every device of
// theirs, as resetPassword does (UC-007): the rule both doors call, the app's route and the web's Users (redix-api #173). Refused as
// changeOfUser says, then weakPassword (400) for one that does not keep the policy.
func ResetTemporary(c changes.Change, caller access.Caller, userID uuid.UUID, password string, shortest int) error {
	return changeOfUser(c, caller, userID, history.ResetPassword, func(user store.User) (int, string, error) {
		if !KeepsPolicy(password, user.Username, shortest) {
			return http.StatusBadRequest, "weakPassword", nil
		}
		return 0, "", nil
	}, func(user store.User) (store.User, error) {
		return ResetPassword(c.Ctx, c.Q, user, password, true)
	})
}

// changeOfUser changes the person userID through apply and records it as action: NotFound for no such person; otherProject (403) unless caller
// manages the users of every project they are in, and they are not an admin; then refusalOf's refusal, a status with its code.
func changeOfUser(c changes.Change, caller access.Caller, userID uuid.UUID, action history.Action, refusalOf func(store.User) (int, string, error),
	apply func(store.User) (store.User, error)) error {
	user, err := changes.Found(c.Q.UserWithID(c.Ctx, userID))
	if err != nil {
		return err
	}
	mayChange, err := mayChange(c.Ctx, c.Q, caller, user.ID)
	if err != nil {
		return err
	}
	if !mayChange {
		return changes.Refuse(http.StatusForbidden, "otherProject")
	}
	status, refusal, err := refusalOf(user)
	if err != nil {
		return err
	}
	if refusal != "" {
		return changes.Refuse(status, refusal)
	}
	changed, err := apply(user)
	if err != nil {
		return err
	}
	return changeOf(c).record(action, Change(user, changed))
}

// mayChange says whether the caller may change userID: not an admin, in at least one project, and every one of them one whose users the caller
// manages (UsersEndpoints.MayChangeAsync).
func mayChange(ctx context.Context, read *store.Queries, caller access.Caller, userID uuid.UUID) (bool, error) {
	if admin, err := read.IsAdmin(ctx, userID); err != nil || admin {
		return false, err
	}
	projects, err := read.ProjectIDsOfUser(ctx, userID)
	if err != nil || len(projects) == 0 {
		return false, err
	}
	for _, projectID := range projects {
		if !caller.Access.Holds(projectID, access.ManageUsers) {
			return false, nil
		}
	}
	return true, nil
}

// ListOf is everyone in projectID, the inactive last, by name, each with what they hold there, as list answers them: the rule both doors call, the
// app's route and the web's Users (redix-api #173). The error is the database's.
func ListOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]View, error) {
	people, err := read.UsersInProject(ctx, projectID)
	held, heldErr := read.UsersOfProject(ctx, projectID)
	if err := errors.Join(err, heldErr); err != nil {
		return nil, err
	}
	sightings, err := read.LastSeenInProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	lastSeen := map[uuid.UUID]moment.Moment{}
	for _, sighting := range sightings {
		lastSeen[sighting.UserID] = sighting.LastSeenAt
	}
	var views []View
	for _, person := range people {
		mine := slices.DeleteFunc(slices.Clone(held), func(row store.UserProject) bool { return row.UserID != person.ID })
		views = append(views, viewOf(person, mine, cmp.Or(lastSeen[person.ID], moment.Never)))
	}
	return views, nil
}

// NewPerson is a new person as New user types them, the body POST /projects/{projectId}/users (UC-008) reads and the web's New user sends.
type NewPerson struct {
	DisplayName       string              `json:"displayName"`
	Username          string              `json:"username"`
	Mobile            string              `json:"mobile"`
	Email             string              `json:"email"`
	TemporaryPassword string              `json:"temporaryPassword"`
	Permissions       []access.Permission `json:"permissions,omitzero"`
	RoleName          string              `json:"roleName,omitzero"`
	UnseenTableIDs    []uuid.UUID         `json:"unseenTableIds,omitzero"`
}

// Create adds the new person typed to the change's project with a temporary password, ReadProject and the permissions ticked, the tables -
// groups, contracts and partners (#184) - unticked and a role name (FR-02), as create does: the rule both doors call, the app's route and the
// web's New user (redix-api #173). Refused with invalidRoleName, invalidPermission, unknownTable, the details' and the email's refusals, or
// usernameTaken (409); it is the new person's id.
func Create(c changes.Change, typed NewPerson, shortest int) (uuid.UUID, error) {
	roleName := strings.TrimSpace(typed.RoleName)
	if utf8.RuneCountInString(roleName) > RoleNameMaxLength {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, "invalidRoleName")
	}
	if slices.ContainsFunc(typed.Permissions, func(permission access.Permission) bool { return !permission.InAProject() }) {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, "invalidPermission")
	}
	for _, tableID := range typed.UnseenTableIDs {
		known, err := isTable(c, c.ProjectID, tableID)
		if err != nil {
			return uuid.Nil, err
		}
		if !known {
			return uuid.Nil, changes.Refuse(http.StatusBadRequest, "unknownTable")
		}
	}
	user, status, refusal, err := New(c.Ctx, c.Q, typed.DisplayName, typed.Username, typed.Mobile, typed.TemporaryPassword, true, c.Now, shortest)
	if err != nil {
		return uuid.Nil, err
	}
	if refusal != "" {
		return uuid.Nil, changes.Refuse(status, refusal)
	}
	user.Email = strings.TrimSpace(typed.Email)
	if status, refusal, err := RefusalOfEmail(c.Ctx, c.Q, user.Email, uuid.Nil); err != nil || refusal != "" {
		if err != nil {
			return uuid.Nil, err
		}
		return uuid.Nil, changes.Refuse(status, refusal)
	}
	made := changeOf(c)
	if err := Add(c.Ctx, c.Q, user, c.Actor, c.Now); err != nil {
		return uuid.Nil, err
	}
	ticked := append([]access.Permission{access.ReadProject}, typed.Permissions...)
	for i, permission := range ticked {
		if !slices.Contains(ticked[:i], permission) {
			if err := made.addPermission(c.ProjectID, user.ID, permission); err != nil {
				return uuid.Nil, err
			}
		}
	}
	for _, tableID := range typed.UnseenTableIDs {
		if err := made.unsee(c.ProjectID, user.ID, tableID); err != nil {
			return uuid.Nil, err
		}
	}
	return user.ID, made.nameRole(c.ProjectID, user.ID, roleName)
}

// AddExisting adds the person already in REDIX called username to the change's project with ReadProject, as addExisting does (UC-008): the
// rule both doors call, the app's route and the web's Users (redix-api #173). unknownUser (404) for nobody of that name, or an admin; someone
// already in the project stays as they are.
func AddExisting(c changes.Change, username string) (uuid.UUID, error) {
	found, err := c.Q.NonAdminNamed(c.Ctx, strings.TrimSpace(username))
	if err != nil {
		return uuid.Nil, err
	}
	if len(found) == 0 {
		return uuid.Nil, changes.Refuse(http.StatusNotFound, "unknownUser")
	}
	held, err := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: c.ProjectID, UserID: found[0].ID})
	if err != nil || len(held) > 0 {
		return found[0].ID, err
	}
	return found[0].ID, changeOf(c).addPermission(c.ProjectID, found[0].ID, access.ReadProject)
}
