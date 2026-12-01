// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/limits"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
)

// Routes keeps the projects themselves.
type Routes struct {
	database db.DB
	book     *access.Book
	clock    clock.Clock
	// shortest is the shortest password the config file allows, which a registering manager's keeps (REDIX_Passwords__MinimumLength, #97 D1).
	shortest int
}

// Map routes the projects: listing and starting them for a working session; registering one with no session, perAddress times an hour; their
// name, description, units and closing for whoever manages the project; the default project; and for the admin, the projects waiting and the
// decision on each.
func Map(router *web.Router, gate *access.Gate, database db.DB, book *access.Book, clock clock.Clock, perAddress *limits.Window, shortest int) {
	p := Routes{database: database, book: book, clock: clock, shortest: shortest}
	router.Handle("GET", "/projects", gate.Working(p.list))
	router.Handle("POST", "/projects", gate.Working(p.create))
	router.Handle("POST", "/projects/register", perAddress.PerAddress(p.register))
	router.Handle("GET", "/projects/registered", gate.Needs(access.ApproveProjects, p.waiting))
	router.Handle("POST", "/projects/{projectId:guid}/approve", gate.Needs(access.ApproveProjects, p.approve))
	router.Handle("POST", "/projects/{projectId:guid}/reject", gate.Needs(access.ApproveProjects, p.reject))
	manage := func(handler access.Handler) http.HandlerFunc { return gate.Needs(access.ManageProject, handler) }
	router.Handle("PUT", "/projects/{projectId:guid}", manage(p.rename))
	router.Handle("PUT", "/projects/{projectId:guid}/description", manage(p.describe))
	router.Handle("PUT", "/projects/{projectId:guid}/time-zone", manage(p.setTimeZone))
	router.Handle("GET", "/time-zones", gate.Working(p.timeZones))
	router.Handle("POST", "/projects/{projectId:guid}/units", manage(p.addUnit))
	router.Handle("PUT", "/projects/{projectId:guid}/units/{unitId:guid}", manage(p.renameUnit))
	router.Handle("DELETE", "/projects/{projectId:guid}/units/{unitId:guid}", manage(p.deleteUnit))
	router.Handle("POST", "/projects/{projectId:guid}/close", manage(p.close))
	router.Handle("POST", "/projects/{projectId:guid}/default", gate.Needs(access.ReadProject, p.setDefault))
	router.Handle("DELETE", "/projects/default", gate.Working(p.removeDefault))
}

// list is the projects the person may read, and those they started or were made inactive in, the active first, the latest start first
// (ProjectsEndpoints.List).
func (p Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := List(r.Context(), p.database.Queries(), p.book, p.clock.Now(), caller.UserID)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// create starts a project, which waits for the admin, with the one starting it as its manager (UC-004): invalidName, invalidDescription or
// unitNameTaken (400) for what was typed, unknownSource (400) for a structure source they may not read; 201 with it.
func (p Routes) create(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request Start
	if !web.Read(w, r, &request) {
		return
	}
	projectID, refusal, err := Create(r.Context(), p.database, p.clock.Now(), caller, request)
	if refusal != "" {
		problem.Refuse(w, r, http.StatusBadRequest, refusal)
		return
	}
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Location", "/projects/"+projectID.String())
	p.answer(w, r, http.StatusCreated, projectID, caller.UserID)
}

// register lets someone with no account register a project and become its manager (UC-066): the project's refusals as creating one answers them, then
// the new user's; 201 with the project as its manager sees it.
func (p Routes) register(w http.ResponseWriter, r *http.Request) {
	var request Registration
	if !web.Read(w, r, &request) {
		return
	}
	registered, status, refusal, err := Register(r.Context(), p.database, p.clock.Now(), request, p.shortest)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	if refusal != "" {
		problem.Refuse(w, r, status, refusal)
		return
	}
	w.Header().Set("Location", "/projects/"+registered.ProjectID.String())
	p.answer(w, r, http.StatusCreated, registered.ProjectID, registered.ManagerID)
}

// waiting is the projects waiting for the admin, the earliest start first, each with its manager (RegistrationEndpoints.Waiting).
func (p Routes) waiting(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := WaitingOf(r.Context(), p.database.Queries())
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// approve lets a registered project in, with its structure copied and its register started with the general cash supplier in the admin's name,
// and tells its managers; its permissions count from the next request (BR-34, FR-05, UC-017): 404 for no such project, notPending (409) for one
// decided already.
func (p Routes) approve(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	(changes.Writer{Database: p.database, Clock: p.clock}).Done(w, r, caller, func(c changes.Change) error { return ApproveProject(c) })
}

// rejectProjectRequest is the body POST /projects/{projectId}/reject (UC-066) reads.
type rejectProjectRequest struct {
	Reason string `json:"reason"`
}

// reject refuses a registered project, saying why, which its manager sees (AC-52.2): 404 for no such project, notPending (409) for one decided
// already, reasonRequired (400) for no reason, invalidReason (400) for one over 500 characters (redix-api #107 R4).
func (p Routes) reject(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request rejectProjectRequest
	if web.Read(w, r, &request) {
		(changes.Writer{Database: p.database, Clock: p.clock}).Done(w, r, caller, func(c changes.Change) error { return RejectProject(c, request.Reason) })
	}
}

// timeZoneRequest is the body PUT /projects/{projectId}/time-zone (UC-006) reads.
type timeZoneRequest struct {
	TimeZone string `json:"timeZone"`
}

// setTimeZone puts the project in a zone of the list, the one its entries' today is counted in (redix-app #107, D1): unknownTimeZone (400) for one
// not on it, projectFinished (409) in a finished project. A change is its own History line.
func (p Routes) setTimeZone(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request timeZoneRequest
	if web.Read(w, r, &request) {
		p.change(w, r, caller, func(c changes.Change) error { return SetTimeZone(c, request.TimeZone) })
	}
}

// zoneView is a zone a project may be in, as its picker shows it: the word of its city and how far it is ahead of UTC now.
type zoneView struct {
	Name      string `json:"name"`
	WordKey   string `json:"wordKey"`
	UTCOffset int    `json:"utcOffsetMinutes"`
}

// timeZones is the zones a project may be in (D3), Saudi Arabia first.
func (p Routes) timeZones(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	now := p.clock.Now()
	var views []zoneView
	for _, zone := range zones.All {
		views = append(views, zoneView{Name: zone.Name, WordKey: zone.WordKey, UTCOffset: zones.OffsetMinutes(zone.Name, now)})
	}
	web.JSON(w, r, http.StatusOK, views)
}

// renameProjectRequest is the body PUT /projects/{projectId} (UC-006) reads.
type renameProjectRequest struct {
	Name string `json:"name"`
}

// rename renames the project.
func (p Routes) rename(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request renameProjectRequest
	if web.Read(w, r, &request) {
		p.change(w, r, caller, func(c changes.Change) error { return RenameProject(c, request.Name) })
	}
}

// describeProjectRequest is the body PUT /projects/{projectId}/description (UC-006) reads.
type describeProjectRequest struct {
	Description string `json:"description"`
}

// describe gives the project its description, up to 2,000 characters.
func (p Routes) describe(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request describeProjectRequest
	if web.Read(w, r, &request) {
		p.change(w, r, caller, func(c changes.Change) error { return DescribeProject(c, request.Description) })
	}
}

// addUnitRequest is the body POST /projects/{projectId}/units (UC-006) reads.
type addUnitRequest struct {
	Name string `json:"name"`
}

// addUnit adds a unit after the last: invalidName (400) or unitNameTaken (409).
func (p Routes) addUnit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request addUnitRequest
	if web.Read(w, r, &request) {
		p.change(w, r, caller, func(c changes.Change) error { return AddUnit(c, request.Name) })
	}
}

// renameUnitRequest is the body PUT /projects/{projectId}/units/{unitId} (UC-006) reads.
type renameUnitRequest struct {
	Name string `json:"name"`
}

// renameUnit renames one of the project's units: 404 for one it does not have, invalidName (400) or unitNameTaken (409).
func (p Routes) renameUnit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request renameUnitRequest
	if web.Read(w, r, &request) {
		p.change(w, r, caller, func(c changes.Change) error { return RenameUnit(c, web.ID(r, "unitId"), request.Name) })
	}
}

// deleteUnit removes one of the project's units: 404 for one it does not have.
func (p Routes) deleteUnit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	p.change(w, r, caller, func(c changes.Change) error { return DeleteUnit(c, web.ID(r, "unitId")) })
}

// close finishes the project, which then only reads (AC-04.1): pendingEntries (409) while an entry waits for approval.
func (p Routes) close(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	p.change(w, r, caller, func(c changes.Change) error { return CloseProject(c) })
}

// change runs act as one change to the route's project and answers the project as the caller sees it, or the refusal act gave.
func (p Routes) change(w http.ResponseWriter, r *http.Request, caller access.Caller, act func(c changes.Change) error) {
	if (changes.Writer{Database: p.database, Clock: p.clock}).Write(w, r, caller, act) {
		p.answer(w, r, http.StatusOK, web.ID(r, "projectId"), caller.UserID)
	}
}

// setDefault makes the project the one sign-in opens straight into (AC-37.1).
func (p Routes) setDefault(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	projectID := web.ID(r, "projectId")
	err := SetDefault(r.Context(), p.database, caller.UserID, projectID)
	if errors.Is(err, changes.NotFound) {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, defaultProjectView{projectID.String()})
}

// removeDefault lets sign-in open the project list again.
func (p Routes) removeDefault(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	if err := RemoveDefault(r.Context(), p.database, caller.UserID); err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, defaultProjectView{})
}

// answer is the project as userID sees it (ProjectsEndpoints.ViewOfAsync).
func (p Routes) answer(w http.ResponseWriter, r *http.Request, status int, projectID, userID uuid.UUID) {
	read := p.database.Queries()
	project, err := read.ProjectWithID(r.Context(), projectID)
	units, unitsErr := read.UnitsOf(r.Context(), projectID)
	seen, seenErr := sightOf(r.Context(), p.database.Queries(), p.book, p.clock.Now(), userID)
	if err != nil || unitsErr != nil || seenErr != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, status, seen.view(project, units))
}
