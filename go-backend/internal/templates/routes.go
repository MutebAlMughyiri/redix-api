// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package templates

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Routes answers the templates' routes.
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the templates (redix-api #111): a working session lists its own and the default, makes, renames and deletes its own; whoever
// shapes a project's structure saves it as a template. A template's tables are shaped through the structure's own routes, by its id.
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	t := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	router.Handle("GET", "/templates", gate.SignedIn(t.list))
	router.Handle("POST", "/templates", gate.SignedIn(t.create))
	router.Handle("POST", "/projects/{projectId:guid}/save-as-template", gate.Needs(access.ManageStructure, t.saveAs))
	router.Handle("PUT", "/templates/{templateId:guid}", gate.SignedIn(t.rename))
	router.Handle("DELETE", "/templates/{templateId:guid}", gate.SignedIn(t.delete))
}

// nameRequest is the name a template is given.
type nameRequest struct {
	Name string `json:"name"`
}

// list answers the default template, then the caller's own by name (redix-api #111 R2, R3, R8).
func (t Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := ListOf(r.Context(), t.database.Queries(), caller)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// create makes a template of the caller's holding the default template's tables (redix-api #111 R5): 201 with it; invalidName (400) or
// templateNameTaken (409).
func (t Routes) create(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	t.make(w, r, caller, access.DefaultTemplate)
}

// saveAs makes a template of the caller's holding the route project's tables, unlinked from it (redix-api #111 Q2, R12): 201 with it;
// invalidName (400) or templateNameTaken (409).
func (t Routes) saveAs(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	t.make(w, r, caller, web.ID(r, "projectId"))
}

// make keeps a new template from source's tables and answers it as Templates lists it.
func (t Routes) make(w http.ResponseWriter, r *http.Request, caller access.Caller, source uuid.UUID) {
	var request nameRequest
	if !web.Read(w, r, &request) {
		return
	}
	template := uuid.Must(uuid.NewV7())
	err := t.writer.Run(r.Context(), template, caller, func(c changes.Change) error { return Make(c, source, request.Name) })
	if changes.Answered(w, r, err) {
		return
	}
	view, err := viewOf(r.Context(), t.database.Queries(), template)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	view.MayShape = true
	web.JSON(w, r, http.StatusCreated, view)
}

// rename names a template of the caller's (redix-api #111 R5): 200; 404 for a template not theirs; invalidName (400) or templateNameTaken (409).
func (t Routes) rename(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if !web.Read(w, r, &request) {
		return
	}
	err := t.writer.Run(r.Context(), web.ID(r, "templateId"), caller, func(c changes.Change) error { return Rename(c, request.Name) })
	if !changes.Answered(w, r, err) {
		w.WriteHeader(http.StatusOK)
	}
}

// delete takes a template of the caller's away (redix-api #111 R5): 200; 404 for a template not theirs.
func (t Routes) delete(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	err := t.writer.Run(r.Context(), web.ID(r, "templateId"), caller, func(c changes.Change) error { return Delete(c) })
	if !changes.Answered(w, r, err) {
		w.WriteHeader(http.StatusOK)
	}
}
