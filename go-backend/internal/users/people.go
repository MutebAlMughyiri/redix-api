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

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/stored"
	"github.com/google/uuid"
)

// The people of REDIX and of a project: a person as the lists show them, their details, and adding one (UC-007, UC-008, redix-api #148, #190).

// ProjectView is what a person holds in one project, as the app's and the web's Users read it.
type ProjectView struct {
	ProjectID   uuid.UUID           `json:"projectId"`
	Permissions []access.Permission `json:"permissions"`
	RoleName    string              `json:"roleName"`
	IsInactive  bool                `json:"isInactive"`
	// UnseenTables are the tables the person does not see, those unticked for them (#106, #184).
	UnseenTables []uuid.UUID `json:"unseenTables"`
}

// View is a person and what they hold in their projects, as the app's and the web's Users read them (redix-api #173).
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

// memberView is someone active in a project, as a picker lists them.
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
// unless caller holds EditUsers in every project they are in (redix-api #208 R3), and they are not an admin; then invalidName, invalidMobile, emailInvalid (400),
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
	return details(c, user, displayName, mobile, strings.TrimSpace(email), caller.DeviceID)
}

// EditMine changes the change's actor's own name and mobile (redix-api #190 R2, D12): the rule both doors call, the app's route and the web's
// Settings. Refused as EditDetails refuses a name or a mobile.
func EditMine(c changes.Change, displayName, mobile string) error {
	user, err := c.Q.UserWithID(c.Ctx, c.Actor)
	if err != nil {
		return err
	}
	return details(c, user, displayName, mobile, user.Email, uuid.Nil)
}

// SetNumberOfRows keeps the change's actor's own number of rows, how many rows every list answered a page at a time reads for them when no take
// is sent, in the app and on the web: typed, and most for any number above it (the owner, 30 Dec 2026, redix-api #235 R9 to R11). The rule both
// doors call, the app's route and the web's Settings; invalidNumberOfRows (400) for a number not above 0. A choice of how to read, as the
// appearance is, so History keeps no line of it.
func SetNumberOfRows(c changes.Change, typed, most int) error {
	if typed <= 0 {
		return changes.Refuse(http.StatusBadRequest, "invalidNumberOfRows")
	}
	return c.Q.SetNumberOfRows(c.Ctx, store.SetNumberOfRowsParams{NumberOfRows: int64(min(typed, most)), ID: c.Actor})
}

// details keeps user's name, their email when none is typed (NameOf), mobile in its one form (MobileOf) and email, and records them; a new
// email signs user out of every device but keep (ChangeEmail).
func details(c changes.Change, user store.User, displayName, mobile, email string, keep uuid.UUID) error {
	name, phone := strings.TrimSpace(displayName), MobileOf(strings.TrimSpace(mobile))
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
	return record(c, history.Update, Change(user, changed))
}

// mayChange says whether the caller may change userID: not an admin, in at least one project, and every one of them one whose users the caller
// manages.
func mayChange(ctx context.Context, read *store.Queries, caller access.Caller, userID uuid.UUID) (bool, error) {
	if admin, err := read.IsAdmin(ctx, userID); err != nil || admin {
		return false, err
	}
	projects, err := read.ProjectIDsOfUser(ctx, userID)
	if err != nil || len(projects) == 0 {
		return false, err
	}
	for _, projectID := range projects {
		if !caller.Access.Holds(projectID, access.EditUsers) {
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
// and a name and a mobile only for an account of theirs not made yet (redix-api #190 D11), and what they hold.
type NewPerson struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName,omitzero"`
	Mobile      string `json:"mobile,omitzero"`
	Ticks
}

// Ticks is what a person enters a project holding, as New user ticks it and approving a join request does (redix-api #202 G2): the permissions
// besides ReadProject, a role name (FR-02) and the tables left unticked (#184).
type Ticks struct {
	Permissions    []access.Permission `json:"permissions,omitzero"`
	RoleName       string              `json:"roleName,omitzero"`
	UnseenTableIDs []uuid.UUID         `json:"unseenTableIds,omitzero"`
}

// checked is the ticks with the role name trimmed, or their refusal: invalidRoleName, invalidPermission or unknownTable (400), and 403 for one
// the person ticking may not give through its own action - a permission beyond those every member holds needs GrantPermissions, a table left
// unticked TickTables, a role name NameRoles (redix-api #208 R3).
func (t Ticks) checked(c changes.Change) (Ticks, error) {
	roleName, err := roleNameOf(t.RoleName)
	if err != nil {
		return Ticks{}, err
	}
	t.RoleName = roleName
	if slices.ContainsFunc(t.Permissions, func(permission access.Permission) bool { return !permission.InAProject() }) {
		return Ticks{}, changes.Refuse(http.StatusBadRequest, "invalidPermission")
	}
	grants := slices.ContainsFunc(t.Permissions, func(permission access.Permission) bool { return !slices.Contains(access.EveryMember, permission) })
	if grants && !c.Access.Holds(c.ProjectID, access.GrantPermissions) || len(t.UnseenTableIDs) > 0 && !c.Access.Holds(c.ProjectID, access.TickTables) ||
		t.RoleName != "" && !c.Access.Holds(c.ProjectID, access.NameRoles) {
		return Ticks{}, changes.Refusal{Status: http.StatusForbidden}
	}
	known, err := areTables(c, t.UnseenTableIDs)
	if err != nil {
		return Ticks{}, err
	}
	if !known {
		return Ticks{}, changes.Refuse(http.StatusBadRequest, "unknownTable")
	}
	return t, nil
}

// Create adds the person whose email is typed to the change's project, an account made for an email none holds (redix-api #190 D11), holding
// what is ticked, as create does: the rule both doors call, the app's route and the web's New user (redix-api #173); the person is welcomed, by
// the bell and by email (redix-api #124 R3). Refused with invalidRoleName, invalidPermission, unknownTable, New's refusals, or alreadyInProject
// or adminNotAdded (409); it is the person's id.
func Create(c changes.Change, typed NewPerson) (uuid.UUID, error) {
	ticks, err := typed.checked(c)
	if err != nil {
		return uuid.Nil, err
	}
	userID, err := holderOf(c, typed)
	if err != nil {
		return uuid.Nil, err
	}
	if err := join(c, userID, ticks); err != nil {
		return uuid.Nil, err
	}
	return userID, notifications.Tell(c, userID, notifications.AddedToProject)
}

// join puts userID in the change's project holding ReadProject and what ticks gives, already checked: the one way into a project, New user's and
// an approved join request's (redix-api #202).
func join(c changes.Change, userID uuid.UUID, ticks Ticks) error {
	ticked := append([]access.Permission{access.ReadProject}, ticks.Permissions...)
	for i, permission := range ticked {
		if !slices.Contains(ticked[:i], permission) {
			if err := addPermission(c, userID, permission); err != nil {
				return err
			}
		}
	}
	for _, tableID := range ticks.UnseenTableIDs {
		if err := unsee(c, userID, tableID); err != nil {
			return err
		}
	}
	return nameRole(c, userID, ticks.RoleName)
}

// holderOf is the account holding the email typed, made when none does: alreadyInProject or adminNotAdded (409) for one not to be added.
func holderOf(c changes.Change, typed NewPerson) (uuid.UUID, error) {
	found, err := c.Q.UserWithEmail(c.Ctx, strings.TrimSpace(typed.Email))
	if errors.Is(err, sql.ErrNoRows) {
		user, err := New(c.Ctx, c.Q, typed.DisplayName, typed.Mobile, typed.Email, c.Now)
		if err != nil {
			return uuid.Nil, err
		}
		return user.ID, Add(c.Ctx, c.Q, user, c.Actor, c.Now)
	}
	admin, adminErr := c.Q.IsAdmin(c.Ctx, found.ID)
	if err := errors.Join(err, adminErr); err != nil {
		return uuid.Nil, err
	}
	if admin {
		return uuid.Nil, changes.Refuse(http.StatusConflict, "adminNotAdded")
	}
	return found.ID, outside(c, found.ID)
}

// outside is alreadyInProject (409) when userID holds anything in the change's project, active or not: someone is let in once (redix-api #202
// R11).
func outside(c changes.Change, userID uuid.UUID) error {
	held, err := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: c.ProjectID, UserID: userID})
	if err == nil && len(held) > 0 {
		return changes.Refuse(http.StatusConflict, "alreadyInProject")
	}
	return err
}
