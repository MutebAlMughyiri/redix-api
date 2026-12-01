// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Routes keeps people and who is in each project: editing a person and resetting their password (UC-007), and a project's members, its users and
// what each may do there (FR-02, BR-29 to BR-33, #120, #126).
type Routes struct {
	database db.DB
	writer   changes.Writer
	// shortest is the shortest password the config file allows (REDIX_Passwords__MinimumLength, #97 D1).
	shortest int
}

// Map routes PUT /users/{userId} and POST /users/{userId}/reset-password for a working session; GET /projects/{projectId}/members for whoever reads
// the project; and the project's users routes for whoever manages its users.
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock, shortest int) {
	u := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}, shortest: shortest}
	u.mapRequests(router, gate)
	router.Handle("PUT", "/users/{userId:guid}", gate.Working(u.edit))
	router.Handle("POST", "/users/{userId:guid}/reset-password", gate.Working(u.resetPassword))
	router.Handle("GET", "/projects/{projectId:guid}/members", gate.Needs(access.ReadProject, u.members))
	manage := func(handler access.Handler) http.HandlerFunc { return gate.Needs(access.ManageUsers, handler) }
	router.Handle("GET", "/projects/{projectId:guid}/users", manage(u.list))
	router.Handle("POST", "/projects/{projectId:guid}/users", manage(u.create))
	router.Handle("POST", "/projects/{projectId:guid}/users/existing", manage(u.addExisting))
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/permissions/{permission}", manage(u.give))
	router.Handle("DELETE", "/projects/{projectId:guid}/users/{userId:guid}/permissions/{permission}", manage(u.take))
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/tables", manage(u.seeTables))
	router.Handle("PUT", "/projects/{projectId:guid}/users/{userId:guid}/role-name", manage(u.setRoleName))
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/disable", manage(u.disable))
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/enable", manage(u.enable))
}

// editUserRequest is the body PUT /users/{userId} (UC-007) reads.
type editUserRequest struct {
	DisplayName string `json:"displayName"`
	Mobile      string `json:"mobile"`
	Email       string `json:"email"`
}

// edit changes a person's name, mobile and email (UC-007): invalidName, invalidMobile, emailInvalid (400) or emailTaken (409).
func (u Routes) edit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request editUserRequest
	if !web.Read(w, r, &request) {
		return
	}
	u.changeUser(w, r, caller, func(c changes.Change, userID uuid.UUID) error {
		return EditDetails(c, caller, userID, request.DisplayName, request.Mobile, request.Email)
	})
}

// resetPasswordRequest is the body POST /users/{userId}/reset-password (UC-007) reads.
type resetPasswordRequest struct {
	TemporaryPassword string `json:"temporaryPassword"`
}

// resetPassword gives a person a temporary password they must change at their next sign-in, signing out every device of theirs (UC-007):
// weakPassword (400) when it does not keep the policy.
func (u Routes) resetPassword(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request resetPasswordRequest
	if !web.Read(w, r, &request) {
		return
	}
	u.changeUser(w, r, caller, func(c changes.Change, userID uuid.UUID) error {
		return ResetTemporary(c, caller, userID, request.TemporaryPassword, u.shortest)
	})
}

// changeUser runs a change to the person the route names and answers them with all their projects (UsersEndpoints.ChangeAsync).
func (u Routes) changeUser(w http.ResponseWriter, r *http.Request, caller access.Caller, act func(c changes.Change, userID uuid.UUID) error) {
	userID := web.ID(r, "userId")
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) error { return act(c, userID) })) {
		u.answer(w, r, http.StatusOK, userID, func(q *store.Queries) ([]store.UserProject, error) { return q.ProjectsOfUser(r.Context(), userID) })
	}
}

// members lists everyone active in the project, by name (ProjectUsersEndpoints.Members).
func (u Routes) members(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	rows, err := u.database.Queries().Members(r.Context(), web.ID(r, "projectId"))
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	var members []memberView
	for _, row := range rows {
		members = append(members, memberView{ID: row.ID, DisplayName: row.DisplayName})
	}
	web.JSON(w, r, http.StatusOK, members)
}

// list is everyone in the project, the inactive last, by name, each with what they hold here (ProjectUsersEndpoints.List).
func (u Routes) list(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ListOf(r.Context(), u.database.Queries(), web.ID(r, "projectId"))
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// create adds a new person to the project with a temporary password, ReadProject and the permissions ticked, the tables unticked and a role name
// (FR-02): invalidRoleName, invalidPermission, unknownTable, the details' and the email's refusals, or usernameTaken (409); 201 with them.
func (u Routes) create(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request NewPerson
	if !web.Read(w, r, &request) {
		return
	}
	var created uuid.UUID
	if !u.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		created, err = Create(c, request, u.shortest)
		return err
	}) {
		return
	}
	w.Header().Set("Location", "/users/"+created.String())
	u.answerInProject(w, r, http.StatusCreated, web.ID(r, "projectId"), created)
}

// addExistingUserRequest is the body POST /projects/{projectId}/users/existing (UC-008) reads.
type addExistingUserRequest struct {
	Username string `json:"username"`
}

// addExisting adds a person already in REDIX, by username, to the project with ReadProject: unknownUser (404) for nobody of that name, or an admin.
func (u Routes) addExisting(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request addExistingUserRequest
	if !web.Read(w, r, &request) {
		return
	}
	projectID := web.ID(r, "projectId")
	var userID uuid.UUID
	if !u.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		userID, err = AddExisting(c, request.Username)
		return err
	}) {
		return
	}
	u.answerInProject(w, r, http.StatusOK, projectID, userID)
}

// give ticks a permission for someone in the project: 404 when they are not in it, invalidPermission (400) for one that is not a project's.
func (u Routes) give(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	u.member(w, r, caller, func(c changes.Change, userID uuid.UUID) error { return Give(c, userID, r.PathValue("permission")) })
}

// take removes a permission from someone in the project; taking ReadProject takes them out of it, with every permission, their role name and
// their being inactive. lastManager (409) when it would leave the project with no active manager of its users.
func (u Routes) take(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	u.member(w, r, caller, func(c changes.Change, userID uuid.UUID) error { return Take(c, userID, r.PathValue("permission")) })
}

// seeTablesRequest is the tables one tick changes for someone: all of an item's, or one (findings row 280).
type seeTablesRequest struct {
	Seen     bool        `json:"seen"`
	TableIDs []uuid.UUID `json:"tableIds"`
}

// seeTables ticks the tables tableIds for someone in the project when seen, or unticks them, so they no longer see their entries nor count them
// (#106), all in one request and one transaction, a History line each (findings row 280: an item's tick is one request): 404 for a table that
// is no group, contract or partner of the project (#184), or for someone not in it, and then nothing changes.
func (u Routes) seeTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request seeTablesRequest
	if !web.Read(w, r, &request) {
		return
	}
	u.member(w, r, caller, func(c changes.Change, userID uuid.UUID) error {
		return SeeTables(c, userID, request.Seen, request.TableIDs)
	})
}

// roleNameRequest is the body PUT /projects/{projectId}/users/{userId}/role-name (UC-008) reads.
type roleNameRequest struct {
	RoleName string `json:"roleName"`
}

// setRoleName gives someone in the project a free-text role name, "" taking it away (the owner, 9 Nov 2026): invalidRoleName (400) past 50 characters.
func (u Routes) setRoleName(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request roleNameRequest
	if !web.Read(w, r, &request) {
		return
	}
	u.member(w, r, caller, func(c changes.Change, userID uuid.UUID) error { return NameRole(c, userID, request.RoleName) })
}

// disable makes someone inactive in the project (#126): lastManager (409) when they are its only active manager of users.
func (u Routes) disable(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	u.member(w, r, caller, func(c changes.Change, userID uuid.UUID) error { return Disable(c, userID) })
}

// enable makes someone active in the project again (#126).
func (u Routes) enable(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	u.member(w, r, caller, func(c changes.Change, userID uuid.UUID) error { return Enable(c, userID) })
}

// member runs act on the person the route names in the route's project, through the shared writer, and answers them with what they hold there.
func (u Routes) member(w http.ResponseWriter, r *http.Request, caller access.Caller, act func(c changes.Change, userID uuid.UUID) error) {
	projectID, userID := web.ID(r, "projectId"), web.ID(r, "userId")
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return act(c, userID) }) {
		u.answerInProject(w, r, http.StatusOK, projectID, userID)
	}
}

// inProject is NotFound unless userID is in the change's project.
func inProject(c changes.Change, userID uuid.UUID) error {
	held, err := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: c.ProjectID, UserID: userID})
	if err == nil && len(held) == 0 {
		return changes.NotFound
	}
	return err
}

// answerInProject answers userID with what they hold in projectID (ViewInProjectAsync).
func (u Routes) answerInProject(w http.ResponseWriter, r *http.Request, status int, projectID, userID uuid.UUID) {
	u.answer(w, r, status, userID, func(q *store.Queries) ([]store.UserProject, error) {
		return q.ProjectOfUser(r.Context(), store.ProjectOfUserParams{ProjectID: projectID, UserID: userID})
	})
}

func (u Routes) answer(w http.ResponseWriter, r *http.Request, status int, userID uuid.UUID, projects func(*store.Queries) ([]store.UserProject, error)) {
	read := u.database.Queries()
	user, err := read.UserWithID(r.Context(), userID)
	rows, rowsErr := projects(read)
	seen, seenErr := lastSeenOf(r.Context(), read, userID)
	if errors.Join(err, rowsErr, seenErr) != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, status, viewOf(user, rows, seen))
}

// changeOf is the users' own change from c, the change both doors run.
func changeOf(c changes.Change) change { return change{c} }
