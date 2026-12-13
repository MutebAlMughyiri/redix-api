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

// Routes keeps people and who is in each project: editing a person (UC-007) and oneself (redix-api #190 D12), and a project's members, its users and
// what each may do there (FR-02, BR-29 to BR-33, #120, #126).
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes PUT /users/{userId}, PUT /me, and GET and PUT /me/daily-notice and /me/emails for a signed-in person; GET /projects/{projectId}/members for whoever reads the project; and the
// project's users routes, each for whoever holds its own permission (redix-api #208 R3).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	u := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	u.mapRequests(router, gate)
	u.mapJoins(router, gate)
	// Changes a person's name, mobile and email.
	router.Handle("PUT", "/users/{userId:guid}", gate.SignedIn(u.edit))
	// Changes the caller's own name and mobile.
	router.Handle("PUT", "/me", gate.SignedIn(u.editMine))
	// Answers whether the caller is told of the day's withdrawals, and at what time (redix-api #121).
	router.Handle("GET", "/me/daily-notice", gate.SignedIn(u.dailyNotice))
	// Keeps whether the caller is told of the day's withdrawals, and at what time, HH:mm.
	router.Handle("PUT", "/me/daily-notice", gate.SignedIn(u.setDailyNotice))
	// Answers which kinds of notification also reach the caller by email, every kind with theirs or its default, and whether their email is
	// proven (redix-api #124).
	router.Handle("GET", "/me/emails", gate.SignedIn(u.emailChoices))
	// Keeps which kinds of notification also reach the caller by email, for the kinds named.
	router.Handle("PUT", "/me/emails", gate.SignedIn(u.setEmailChoices))
	// Lists everyone active in the project, by name.
	router.Handle("GET", "/projects/{projectId:guid}/members", gate.Needs(access.ReadProject, u.members))
	// Lists everyone in the project, inactive ones last, by name, each with what they hold here.
	router.Handle("GET", "/projects/{projectId:guid}/users", gate.Needs(access.SeeUsers, u.list))
	// Adds a person to the project by their email, an account made for one no account holds, with the permissions, tables and role name given.
	router.Handle("POST", "/projects/{projectId:guid}/users", gate.Needs(access.AddUsers, u.create))
	// Gives someone in the project a permission.
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/permissions/{permission}", gate.Needs(access.GrantPermissions, u.give))
	// Takes a permission from someone in the project; taking ReadProject takes them out of the project.
	router.Handle("DELETE", "/projects/{projectId:guid}/users/{userId:guid}/permissions/{permission}", gate.Needs(access.GrantPermissions, u.take))
	// Sets whether someone in the project sees the tables named, by seen true or false, all in one request; a table they do not see hides its entries
	// from them.
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/tables", gate.Needs(access.TickTables, u.seeTables))
	// Gives someone in the project a free-text role name, up to 50 characters; an empty one takes it away.
	router.Handle("PUT", "/projects/{projectId:guid}/users/{userId:guid}/role-name", gate.Needs(access.NameRoles, u.setRoleName))
	// Makes someone inactive in the project; its only active holder of GrantPermissions cannot be.
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/disable", gate.Needs(access.DisableUsers, u.disable))
	// Makes someone active in the project again.
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/enable", gate.Needs(access.DisableUsers, u.enable))
}

// editUserRequest is the body PUT /users/{userId} (UC-007) reads.
type editUserRequest struct {
	DisplayName string `json:"displayName"`
	Mobile      string `json:"mobile"`
	Email       string `json:"email"`
}

// edit changes a person's name, mobile and email (UC-007): invalidName, invalidMobile, emailInvalid (400), mobileTaken or emailTaken
// (409).
func (u Routes) edit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request editUserRequest
	if !web.Read(w, r, &request) {
		return
	}
	u.changeUser(w, r, caller, func(c changes.Change, userID uuid.UUID) error {
		return EditDetails(c, caller, userID, request.DisplayName, request.Mobile, request.Email)
	})
}

// editMineRequest is the body PUT /me (UC-010) reads.
type editMineRequest struct {
	DisplayName string `json:"displayName"`
	Mobile      string `json:"mobile"`
}

// editMine changes the signed-in person's own name and mobile (redix-api #190 R2, D12): invalidName, invalidMobile (400) or mobileTaken (409); 204.
func (u Routes) editMine(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request editMineRequest
	if !web.Read(w, r, &request) {
		return
	}
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) error { return EditMine(c, request.DisplayName, request.Mobile) })) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// dailyNotice answers the caller's day's notice setting (UC-076 R6).
func (u Routes) dailyNotice(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	notice, err := DailyNoticeOf(r.Context(), u.database.Queries(), caller.UserID)
	web.Reply(w, r, notice, err)
}

// setDailyNotice keeps the caller's day's notice setting; invalidTime (400) for a time that is not HH:mm (UC-076 R6).
func (u Routes) setDailyNotice(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var notice DailyNotice
	if !web.Read(w, r, &notice) {
		return
	}
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) error { return SetDailyNotice(c, notice) })) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// emailChoices answers the caller's email choices (UC-077 R2).
func (u Routes) emailChoices(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	choices, err := EmailChoicesOf(r.Context(), u.database.Queries(), caller.UserID)
	web.Reply(w, r, choices, err)
}

// emailChoicesRequest is the body PUT /me/emails reads: the kinds whose choice changes.
type emailChoicesRequest struct {
	Kinds []EmailChoice `json:"kinds"`
}

// setEmailChoices keeps the caller's email choices; unknownKind (400) for a kind that is not one (UC-077 R2).
func (u Routes) setEmailChoices(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request emailChoicesRequest
	if !web.Read(w, r, &request) {
		return
	}
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) error { return SetEmailChoices(c, request.Kinds) })) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// changeUser runs a change to the person the route names and answers them with all their projects.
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
	web.Reply(w, r, views, err)
}

// create adds a person to the project by their email, an account made for one none holds (redix-api #190 D11), with ReadProject and the permissions
// ticked, the tables unticked and a role name (FR-02): invalidRoleName, invalidPermission, unknownTable, invalidName, invalidMobile, emailInvalid
// (400), mobileTaken, alreadyInProject or adminNotAdded (409); 201 with them.
func (u Routes) create(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request NewPerson
	if !web.Read(w, r, &request) {
		return
	}
	var created uuid.UUID
	if !u.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		created, err = Create(c, request)
		return err
	}) {
		return
	}
	w.Header().Set("Location", "/users/"+created.String())
	u.answerInProject(w, r, http.StatusCreated, web.ID(r, "projectId"), created)
}

// give ticks a permission for someone in the project: 404 when they are not in it, invalidPermission (400) for one that is not a project's.
func (u Routes) give(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	u.member(w, r, caller, func(c changes.Change, userID uuid.UUID) error { return Give(c, userID, r.PathValue("permission")) })
}

// take removes a permission from someone in the project; taking ReadProject takes them out of it, with every permission, their role name and
// their being inactive. lastManager (409) when it would leave the project with no active holder of GrantPermissions (#208 D7).
func (u Routes) take(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	u.member(w, r, caller, func(c changes.Change, userID uuid.UUID) error { return Take(c, userID, r.PathValue("permission")) })
}

// seeTablesRequest is the tables one tick changes for someone: all of an item's, or one (findings row 280).
type seeTablesRequest struct {
	Seen     bool        `json:"seen"`
	TableIDs []uuid.UUID `json:"tableIds"`
}

// seeTables ticks the tables tableIds for someone in the project when seen, or unticks them, so they no longer see their entries nor count them
// (#106), all in one request and one transaction, a History line each (findings row 280: an item's tick is one request): 404 for a table
// the project does not hold (#184), or for someone not in it, and then nothing changes.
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

// disable makes someone inactive in the project (#126): lastManager (409) when they are its only active holder of GrantPermissions (#208 D7).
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
