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

// The people of REDIX and of a project: a person as the lists show them, their details, and adding one (UC-007, UC-008, redix-api #148, #190).

// ProjectView is what a person holds in one project (UserProjectView), as the app's and the web's Users read it.
type ProjectView struct {
	ProjectID   uuid.UUID           `json:"projectId"`
	Permissions []access.Permission `json:"permissions"`
	RoleName    string              `json:"roleName"`
	IsInactive  bool                `json:"isInactive"`
	// UnseenTables are the tables the person does not see, those unticked for them (#106, #184).
	UnseenTables []uuid.UUID `json:"unseenTables"`
}

// View is a person and what they hold in their projects (UserView), as the app's and the web's Users read them (redix-api #173).
type View struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"displayName"`
	Mobile      string    `json:"mobile"`
	Email       string    `json:"email"`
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
	return View{ID: user.ID, DisplayName: user.DisplayName, Mobile: user.Mobile, Email: user.Email, LastSeenAt: lastSeenAt, Projects: projects}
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
// and the web's Users (redix-api #173), and how whoever lost their mailbox gets back in (#190 R7). NotFound for no such person; otherProject (403)
// unless caller manages the users of every project they are in, and they are not an admin; then invalidName, invalidMobile, emailInvalid (400),
// mobileTaken or emailTaken (409).
func EditDetails(c changes.Change, caller access.Caller, userID uuid.UUID, displayName, mobile, email string) error {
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
	return change{c}.details(user, displayName, mobile, strings.TrimSpace(email), caller.DeviceID)
}

// EditMine changes the change's actor's own name and mobile (redix-api #190 R2, D12): the rule both doors call, the app's route and the web's
// Settings. Refused as EditDetails refuses a name or a mobile.
func EditMine(c changes.Change, displayName, mobile string) error {
	user, err := c.Q.UserWithID(c.Ctx, c.Actor)
	if err != nil {
		return err
	}
	return change{c}.details(user, displayName, mobile, user.Email, uuid.Nil)
}

// details keeps user's name, their email when none is typed (NameOf), mobile and email, and records them; a new email signs user out of every
// device but keep (ChangeEmail).
func (c change) details(user store.User, displayName, mobile, email string, keep uuid.UUID) error {
	name, phone := strings.TrimSpace(displayName), strings.TrimSpace(mobile)
	if err := refusalOfDetails(c.Ctx, c.Q, name, phone, user.ID); err != nil {
		return err
	}
	if err := RefusalOfEmail(c.Ctx, c.Q, email, user.ID); err != nil {
		return err
	}
	changed := user
	changed.DisplayName, changed.Mobile = NameOf(name, email), phone
	changed, err := ChangeEmail(c.Ctx, c.Q, changed, email, keep)
	if err != nil {
		return err
	}
	return c.record(history.Update, Change(user, changed))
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

// NewPerson is a person as New user types them, the body POST /projects/{projectId}/users (UC-008) reads and the web's New user sends: their email,
// and a name and a mobile only for an account of theirs not made yet (redix-api #190 D11).
type NewPerson struct {
	Email          string              `json:"email"`
	DisplayName    string              `json:"displayName,omitzero"`
	Mobile         string              `json:"mobile,omitzero"`
	Permissions    []access.Permission `json:"permissions,omitzero"`
	RoleName       string              `json:"roleName,omitzero"`
	UnseenTableIDs []uuid.UUID         `json:"unseenTableIds,omitzero"`
}

// Create adds the person whose email is typed to the change's project, an account made for an email none holds (redix-api #190 D11), with
// ReadProject and the permissions ticked, the tables unticked (#184) and a role name (FR-02), as create does:
// the rule both doors call, the app's route and the web's New user (redix-api #173). Refused with invalidRoleName, invalidPermission, unknownTable,
// New's refusals, or alreadyInProject or adminNotAdded (409); it is the person's id.
func Create(c changes.Change, typed NewPerson) (uuid.UUID, error) {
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
	made := changeOf(c)
	userID, err := made.holderOf(typed)
	if err != nil {
		return uuid.Nil, err
	}
	ticked := append([]access.Permission{access.ReadProject}, typed.Permissions...)
	for i, permission := range ticked {
		if !slices.Contains(ticked[:i], permission) {
			if err := made.addPermission(c.ProjectID, userID, permission); err != nil {
				return uuid.Nil, err
			}
		}
	}
	for _, tableID := range typed.UnseenTableIDs {
		if err := made.unsee(c.ProjectID, userID, tableID); err != nil {
			return uuid.Nil, err
		}
	}
	return userID, made.nameRole(c.ProjectID, userID, roleName)
}

// holderOf is the account holding the email typed, made when none does: alreadyInProject or adminNotAdded (409) for one not to be added.
func (c change) holderOf(typed NewPerson) (uuid.UUID, error) {
	found, err := c.Q.UserWithEmail(c.Ctx, strings.TrimSpace(typed.Email))
	if errors.Is(err, sql.ErrNoRows) {
		user, err := New(c.Ctx, c.Q, typed.DisplayName, typed.Mobile, typed.Email, c.Now)
		if err != nil {
			return uuid.Nil, err
		}
		return user.ID, Add(c.Ctx, c.Q, user, c.Actor, c.Now)
	}
	admin, adminErr := c.Q.IsAdmin(c.Ctx, found.ID)
	held, heldErr := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: c.ProjectID, UserID: found.ID})
	if err := errors.Join(err, adminErr, heldErr); err != nil {
		return uuid.Nil, err
	}
	if admin {
		return uuid.Nil, changes.Refuse(http.StatusConflict, "adminNotAdded")
	}
	if len(held) > 0 {
		return uuid.Nil, changes.Refuse(http.StatusConflict, "alreadyInProject")
	}
	return found.ID, nil
}
