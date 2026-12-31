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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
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

// Map routes PUT /users/{userId}, PUT /me, GET and PUT /me/emails, and PUT /me/number-of-rows for a signed-in person; GET /projects/{projectId}/members for whoever reads the project; and the
// project's users routes, each for whoever holds its own permission (redix-api #208 R3).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	u := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	u.mapRequests(router, gate)
	u.mapJoins(router, gate)
	// Changes a person's name, mobile and email.
	router.Handle("PUT", "/users/{userId:guid}", gate.SignedIn(u.edit))
	// Changes the caller's own name and mobile.
	router.Handle("PUT", "/me", gate.SignedIn(u.editMine))
	// Answers which kinds of notification also reach the caller by email, every kind with theirs or its default, and whether their email is
	// proven (redix-api #124).
	router.Handle("GET", "/me/emails", gate.SignedIn(u.emailChoices))
	// Keeps which kinds of notification also reach the caller by email, for the kinds named.
	router.Handle("PUT", "/me/emails", gate.SignedIn(u.setEmailChoices))
	// Keeps the caller's own number of rows, how many rows each of their lists reads at a time.
	router.Handle("PUT", "/me/number-of-rows", gate.SignedIn(u.setNumberOfRows))
	// Lists everyone active in the project, by name.
	router.Handle("GET", "/projects/{projectId:guid}/members", gate.Needs(access.ReadProject, u.members))
	// Lists everyone in the project, inactive ones last, by name, each with what they hold here.
	router.Handle("GET", "/projects/{projectId:guid}/users", gate.Needs(access.SeeUsers, u.list))
	// Adds a person to the project by their email, an account made for one no account holds, with the permissions, tables and role name given.
	router.Handle("POST", "/projects/{projectId:guid}/users", gate.Needs(access.AddUsers, u.create))
	// Gives someone in the project a permission.
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/permissions/{permission}", gate.Needs(access.GrantPermissions, u.give))
	// Takes a permission from someone in the project, which asks GrantPermissions; taking ReadProject takes them out of the project, which asks
	// RemoveUsers instead (findings row 669), as users.TakeAsks says.
	router.Handle("DELETE", "/projects/{projectId:guid}/users/{userId:guid}/permissions/{permission}", gate.Needs(access.ReadProject, u.take))
	// Sets whether someone in the project sees the tables named, by seen true or false, all in one request; a table they do not see hides its entries
	// from them.
	router.Handle("POST", "/projects/{projectId:guid}/users/{userId:guid}/tables", gate.Needs(access.TickTables, u.seeTables))
	// Gives someone in the project a free-text role name, up to 50 characters; an empty one takes it away. Renaming is editing the person, so it
	// takes EditUsers alone (the owner, 31 Dec 2026, redix-api #230).
	router.Handle("PUT", "/projects/{projectId:guid}/users/{userId:guid}/role-name", gate.Needs(access.EditUsers, u.setRoleName))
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

// numberOfRowsRequest is the body PUT /me/number-of-rows reads.
type numberOfRowsRequest struct {
	NumberOfRows int `json:"numberOfRows"`
}

// setNumberOfRows keeps the caller's own number of rows, pageMost for any number above it (redix-api #235 R9 to R11): invalidNumberOfRows
// (400) for a number not above 0; 204.
func (u Routes) setNumberOfRows(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request numberOfRowsRequest
	if !web.Read(w, r, &request) {
		return
	}
	keep := func(c changes.Change) error { return SetNumberOfRows(c, request.NumberOfRows, caller.Paging.Most) }
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, keep)) {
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

// members lists everyone active in the project, by name.
func (u Routes) members(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	rows, err := u.database.Queries().Members(r.Context(), web.ID(r, "projectId"))
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	var members []memberView
	for _, row := range rows {
		members = append(members, memberView{ID: row.ID, DisplayName: row.DisplayName})
	}
	web.JSON(w, r, http.StatusOK, members)
}

// list is everyone in the project, the inactive last, by name, each with what they hold here.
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

// answerInProject answers userID with what they hold in projectID.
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
		problem.Unexpected(w, r, err)
		return
	}
	web.JSON(w, r, status, viewOf(user, rows, seen))
}

// mapRequests routes the requests: the person's own, and the managers' list and decisions. A finished project takes them as it takes its users
// and their permissions: who reads it may still change (findings row 289, the owner, 1 Dec 2026).
func (u Routes) mapRequests(router *web.Router, gate *access.Gate) {
	const requests = "/projects/{projectId:guid}/permission-requests"
	// Reads the caller's latest permission request in the project, waiting or decided, as a list of one; empty when they never asked.
	router.Handle("GET", requests+"/mine", gate.Needs(access.ReadProject, u.myRequest))
	// Asks for permissions in the project, replacing the caller's waiting request, and tells whoever approves permission requests.
	router.Handle("POST", requests, gate.Needs(access.ReadProject, u.ask))
	// Withdraws the caller's waiting permission request.
	router.Handle("DELETE", requests+"/mine", gate.Needs(access.ReadProject, u.withdraw))
	// Lists the permission requests waiting in the project, oldest first, each with who asked.
	router.Handle("GET", requests, gate.Needs(access.SeePermissionRequests, u.waitingRequests))
	// Approves a waiting permission request, giving what it asks; the project keeps at least one manager of its people.
	router.Handle("POST", requests+"/{requestId:guid}/approve", gate.Needs(access.ApprovePermissionRequests, u.approve))
	// Rejects a waiting permission request with a reason, changing no permission; the person who asked is told.
	router.Handle("POST", requests+"/{requestId:guid}/reject", gate.Needs(access.RejectPermissionRequests, u.reject))
}

// myRequest is the person's latest request in the project, waiting or decided, as a list of one; empty when they never asked (#112 R1).
func (u Routes) myRequest(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := MyRequestOf(r.Context(), u.database.Queries(), web.ID(r, "projectId"), caller.UserID)
	web.Reply(w, r, views, err)
}

// askRequest is what a person sends: the permissions to give and to take, by name, and why.
type askRequest struct {
	Gives  []string `json:"gives,omitzero"`
	Takes  []string `json:"takes,omitzero"`
	Reason string   `json:"reason"`
}

// ask keeps the person's request, replacing the one waiting (D3), and tells whoever approves permission requests (R6). It asks only for what
// changes something (R10): nothingAsked for nothing, invalidPermission for a name no project permission has or for ReadProject, being in the
// project; alreadyHeld for a permission to give they hold, notHeld for one to take they lack; reasonRequired without a reason (R8).
func (u Routes) ask(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var asked askRequest
	if !web.Read(w, r, &asked) {
		return
	}
	var view RequestView
	if u.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		view, err = Ask(c, asked.Gives, asked.Takes, asked.Reason)
		return err
	}) {
		web.JSON(w, r, http.StatusCreated, view)
	}
}

// withdraw takes back the person's waiting request: 404 for none.
func (u Routes) withdraw(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return Withdraw(c) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// waitingRequests is a page of the requests waiting in the project, oldest first, each with who asked (R3, redix-api #235).
func (u Routes) waitingRequests(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := WaitingRequestsOf(r.Context(), u.database.Queries(), web.ID(r, "projectId"))
	paging.Answer(w, r, caller.Paging, views, err)
}

// approve applies a waiting request through the path ticking takes, so the last manager keeps managing (R4, BR-29: lastManager, 409); what no
// longer changes anything is left (R11). The person is told (R6). 404 for no request waiting in the project.
func (u Routes) approve(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return Approve(c, web.ID(r, "requestId")) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// rejectRequest is a rejection's reason.
type rejectRequest struct {
	Reason string `json:"reason"`
}

// reject refuses a waiting request with its reason (R8), changing no permission; the person is told (R6).
func (u Routes) reject(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var rejection rejectRequest
	if !web.Read(w, r, &rejection) {
		return
	}
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return Reject(c, web.ID(r, "requestId"), rejection.Reason) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// mapJoins routes the join requests: the person's own, open to any session since they hold nothing in the project yet, and the managers' list
// and decisions. A finished project takes them, its records staying readable (G1).
func (u Routes) mapJoins(router *web.Router, gate *access.Gate) {
	// Asks to join the project whose UUID is sent, replacing the caller's request waiting there, and tells whoever approves join requests.
	router.Handle("POST", "/join-requests", gate.SignedIn(u.askToJoin))
	// Lists the caller's join requests waiting or rejected, newest first, each naming no project, a page at a time after the one before names, take of them.
	router.Handle("GET", "/join-requests/mine", gate.SignedIn(u.myJoinRequests))
	// Withdraws the caller's waiting join request, or dismisses their rejected one.
	router.Handle("DELETE", "/join-requests/{requestId:guid}", gate.SignedIn(u.removeJoinRequest))
	const joins = "/projects/{projectId:guid}/join-requests"
	// Lists the join requests waiting in the project, oldest first, each with who asks, a page at a time after the one before names, take of them.
	router.Handle("GET", joins, gate.Needs(access.SeeJoinRequests, u.waitingJoins))
	// Lets in the person whose join request waits, holding ReadProject and the permissions, tables and role name ticked; the person is told.
	router.Handle("POST", joins+"/{requestId:guid}/approve", gate.Needs(access.ApproveJoinRequests, u.approveJoin))
	// Rejects a waiting join request with a reason; the person is told, naming no project.
	router.Handle("POST", joins+"/{requestId:guid}/reject", gate.Needs(access.RejectJoinRequests, u.rejectJoin))
}

// askToJoin keeps the person's request to join the project they named (R1) and answers it with 201.
func (u Routes) askToJoin(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var asked askToJoinRequest
	if !web.Read(w, r, &asked) {
		return
	}
	var view JoinRequestView
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) (err error) {
		view, err = AskToJoin(c, asked.ProjectID)
		return err
	})) {
		web.JSON(w, r, http.StatusCreated, view)
	}
}

// myJoinRequests is a page of the person's join requests waiting or rejected, newest first (D4, redix-api #235).
func (u Routes) myJoinRequests(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := JoinRequestsOf(r.Context(), u.database.Queries(), caller.UserID)
	paging.Answer(w, r, caller.Paging, views, err)
}

// removeJoinRequest withdraws the person's waiting join request or dismisses their rejected one: 404 for none of theirs.
func (u Routes) removeJoinRequest(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	requestID := web.ID(r, "requestId")
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) error { return RemoveJoinRequest(c, requestID) })) {
		w.WriteHeader(http.StatusOK)
	}
}

// waitingJoins is a page of the join requests waiting in the project, oldest first, each with who asks (R13, redix-api #235).
func (u Routes) waitingJoins(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := WaitingJoinsOf(r.Context(), u.database.Queries(), web.ID(r, "projectId"))
	paging.Answer(w, r, caller.Paging, views, err)
}

// approveJoin lets in the person whose request waits, holding what was ticked (D2).
func (u Routes) approveJoin(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var ticks Ticks
	if !web.Read(w, r, &ticks) {
		return
	}
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return ApproveJoin(c, web.ID(r, "requestId"), ticks) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// rejectJoin refuses a waiting join request with its reason; the person is told, naming no project (G6).
func (u Routes) rejectJoin(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var rejection rejectRequest
	if !web.Read(w, r, &rejection) {
		return
	}
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return RejectJoin(c, web.ID(r, "requestId"), rejection.Reason) }) {
		w.WriteHeader(http.StatusOK)
	}
}
