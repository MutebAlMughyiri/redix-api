// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package partners

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// The partners' routes: who may call each, and what comes back (redix-api #148).

// Routes keeps a project's partners.
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the partners and their capital: reading them for whoever reads the project, changing them for whoever holds ManageSettings, in a
// project not finished (AC-04.1).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	const project = "/projects/{projectId:guid}"
	keeps := func(handler access.Handler) http.HandlerFunc { return gate.Changes(access.ManageSettings, handler) }
	router.Handle("GET", project+"/partners", gate.Needs(access.ReadProject, s.list))
	router.Handle("POST", project+"/partners", keeps(s.add))
	router.Handle("PUT", project+"/partners/{partnerId:guid}", keeps(s.edit))
	router.Handle("DELETE", project+"/partners/{partnerId:guid}", keeps(s.delete))
	router.Handle("GET", project+"/capital", gate.Needs(access.ReadProject, s.capital))
	router.Handle("GET", project+"/partners/{partnerId:guid}/movements", gate.Needs(access.ReadProject, s.movements))
}

// list is the project's partners the caller sees, in their tables' order, each with the name of their own login, whether it may be deleted now,
// whose drafts hold it - for whoever keeps the settings - and the caller's own drafts naming it; a deleted partner is not among them.
func (s Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

type partnerRequest struct {
	Name   string    `json:"name"`
	UserID uuid.UUID `json:"userId,omitzero"`
}

// add adds a partner, with their own login if they have one, as the last table of the project's capital item (redix-api #109): invalidName,
// itemNotOffered for a capital item disabled or gone, unknownUser, userTaken (400).
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed partnerRequest
	if !web.Read(w, r, &typed) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		_, err := Create(c, typed.Name, typed.UserID)
		return err
	})
}

// edit renames a partner and sets their own login, answering as add does; each change in History as .NET's AddHistoryOfChanges wrote it.
func (s Routes) edit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed partnerRequest
	if !web.Read(w, r, &typed) {
		return
	}
	partnerID := web.ID(r, "partnerId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Edit(c, partnerID, typed.Name, typed.UserID) })
}

// delete deletes a partner softly (redix-api #100): they leave every place a new movement starts, their movements staying in the books and their
// login theirs no more; only as deletable says, otherwise partnerNotDeletable (409). The caller's own drafts naming them go with them.
func (s Routes) delete(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	partnerID := web.ID(r, "partnerId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Delete(c, caller, partnerID) })
}

// capitalView is what GET /projects/{projectId}/capital answers (UC-040).
type capitalView struct {
	Total    fixed.Total   `json:"total"`
	Partners []CapitalLine `json:"partners"`
}

// capital is the capital screen: everyone who reads the project sees the total, each line whoever sees that partner (BR-31).
func (s Routes) capital(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	projectID := web.ID(r, "projectId")
	total, lines, err := Capital(r.Context(), s.database.Queries(), projectID, func(partnerID uuid.UUID) bool { return caller.Access.Sees(projectID, partnerID) })
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, capitalView{total, lines})
}

// movements is one partner's approved movements, newest first, for whoever may see their capital (BR-31): 404 for anyone else, so a partner's
// existence does not show.
func (s Routes) movements(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := MovementsOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), web.ID(r, "partnerId"), caller)
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}
