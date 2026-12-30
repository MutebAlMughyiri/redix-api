// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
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
	paging   config.Paging
}

// Map routes the projects: listing and starting them for a signed-in person; their name, description, location, units and closing, each for
// whoever holds its own permission (redix-api #208 R3); the default project; and for the admin, the projects waiting and the decision on each.
func Map(router *web.Router, gate *access.Gate, database db.DB, book *access.Book, clock clock.Clock, paging config.Paging) {
	p := Routes{database: database, book: book, clock: clock, paging: paging}
	// Lists the projects the caller may read, and those they started or were made inactive in, active ones first, the latest started first.
	router.Handle("GET", "/projects", gate.SignedIn(p.list))
	// Registers a new project, which waits for the admin, with the caller as its manager.
	router.Handle("POST", "/projects", gate.SignedIn(p.create))
	// Lists the projects waiting for the admin, the earliest first, each with its manager, a page at a time after the project before names, take
	// of them.
	router.Handle("GET", "/projects/registered", gate.Needs(access.ApproveProjects, p.waiting))
	// Approves a registered project, giving it the fixed columns and the general cash supplier, no item, and tells its managers.
	router.Handle("POST", "/projects/{projectId:guid}/approve", gate.Needs(access.ApproveProjects, p.approve))
	// Rejects a registered project with a reason, which its manager sees.
	router.Handle("POST", "/projects/{projectId:guid}/reject", gate.Needs(access.ApproveProjects, p.reject))
	// Renames the project.
	router.Handle("PUT", "/projects/{projectId:guid}", gate.Needs(access.EditProject, p.rename))
	// Sets the project's description, up to 2,000 characters.
	router.Handle("PUT", "/projects/{projectId:guid}/description", gate.Needs(access.EditProject, p.describe))
	// Sets where the project's real estate is, a map link, up to 2,000 characters; empty clears it.
	router.Handle("PUT", "/projects/{projectId:guid}/location", gate.Needs(access.EditProject, p.locate))
	// Shows or hides «البيع والربح» on the summary, «تفعيل البيع»; it changes no figure (redix-api #229 D4).
	router.Handle("PUT", "/projects/{projectId:guid}/sales", gate.Needs(access.EditProject, p.sell))
	// Puts the project in a time zone from the list, the one its entries' dates are counted in.
	router.Handle("PUT", "/projects/{projectId:guid}/time-zone", gate.Needs(access.EditProject, p.setTimeZone))
	// Lists the time zones a project may be in, Saudi Arabia's first.
	router.Handle("GET", "/time-zones", gate.SignedIn(p.timeZones))
	// Adds a unit to the project, after the last.
	router.Handle("POST", "/projects/{projectId:guid}/units", gate.Needs(access.AddUnits, p.addUnit))
	// Renames one of the project's units.
	router.Handle("PUT", "/projects/{projectId:guid}/units/{unitId:guid}", gate.Needs(access.EditUnits, p.renameUnit))
	// Deletes one of the project's units.
	router.Handle("DELETE", "/projects/{projectId:guid}/units/{unitId:guid}", gate.Needs(access.DeleteUnits, p.deleteUnit))
	// Finishes the project, which can then only be read; refused while an entry waits for approval.
	router.Handle("POST", "/projects/{projectId:guid}/close", gate.Needs(access.CloseProject, p.close))
	// Makes the project the one the caller's sign-in opens straight into.
	router.Handle("POST", "/projects/{projectId:guid}/default", gate.Needs(access.ReadProject, p.setDefault))
	// Clears the caller's default project, so sign-in opens the list of projects again.
	router.Handle("DELETE", "/projects/default", gate.SignedIn(p.removeDefault))
}

// list is the projects the person may read, and those they started or were made inactive in, the active first, the latest start first.
func (p Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := List(r.Context(), p.database.Queries(), p.book, p.clock.Now(), caller.UserID)
	web.Reply(w, r, views, err)
}

// create starts a project, which waits for the admin, with the one starting it as its manager (UC-004): invalidName, invalidDescription or
// unitNameTaken (400) for what was typed; 201 with it.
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
		problem.Unexpected(w, r, err)
		return
	}
	w.Header().Set("Location", "/projects/"+projectID.String())
	p.answer(w, r, http.StatusCreated, projectID, caller.UserID)
}

// waiting is a page of the projects waiting for the admin, the earliest start first, each with its manager (redix-api #235).
func (p Routes) waiting(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := WaitingOf(r.Context(), p.database.Queries())
	config.AnswerPage(w, r, p.paging, views, err)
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

// locateProjectRequest is the body PUT /projects/{projectId}/location (UC-006, redix-api #194) reads.
type locateProjectRequest struct {
	Location string `json:"location"`
}

// locate keeps where the project's real estate is, a map link: invalidLocation (400) for anything but an HTTPS link with no space of at most 2,000
// characters.
func (p Routes) locate(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request locateProjectRequest
	if web.Read(w, r, &request) {
		p.change(w, r, caller, func(c changes.Change) error { return LocateProject(c, request.Location) })
	}
}

// sellProjectRequest is the body PUT /projects/{projectId}/sales (UC-006, redix-api #229) reads.
type sellProjectRequest struct {
	Sells bool `json:"sells"`
}

// sell keeps whether the project shows «البيع والربح» on its summary («تفعيل البيع», redix-api #229 D4); it changes no figure.
func (p Routes) sell(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request sellProjectRequest
	if web.Read(w, r, &request) {
		p.change(w, r, caller, func(c changes.Change) error { return SellProject(c, request.Sells) })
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
	web.Reply(w, r, defaultProjectView{projectID.String()}, SetDefault(r.Context(), p.database, caller.UserID, projectID))
}

// removeDefault lets sign-in open the project list again.
func (p Routes) removeDefault(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	if err := RemoveDefault(r.Context(), p.database, caller.UserID); err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	web.JSON(w, r, http.StatusOK, defaultProjectView{})
}

// answer is the project as userID sees it.
func (p Routes) answer(w http.ResponseWriter, r *http.Request, status int, projectID, userID uuid.UUID) {
	read := p.database.Queries()
	project, err := read.ProjectWithID(r.Context(), projectID)
	units, unitsErr := read.UnitsOf(r.Context(), projectID)
	seen, seenErr := sightOf(r.Context(), p.database.Queries(), p.book, p.clock.Now(), userID)
	if failure := errors.Join(err, unitsErr, seenErr); failure != nil {
		problem.Unexpected(w, r, failure)
		return
	}
	web.JSON(w, r, status, seen.view(project, units))
}
