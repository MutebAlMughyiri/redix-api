// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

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

// The contracts' routes: who may call each, and what comes back (redix-api #148).

// Routes keeps a project's contracts.
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the contracts: reading them for whoever reads the project, changing them for whoever holds ManageSettings, in a project not finished
// (AC-04.1).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	const contracts = "/projects/{projectId:guid}/contracts"
	keeps := func(handler access.Handler) http.HandlerFunc { return gate.Changes(access.ManageSettings, handler) }
	router.Handle("GET", contracts, gate.Needs(access.ReadProject, s.list))
	router.Handle("POST", contracts, keeps(s.add))
	router.Handle("PUT", contracts+"/{contractId:guid}", keeps(s.amend))
	router.Handle("POST", contracts+"/{contractId:guid}/disable", keeps(s.activate(false)))
	router.Handle("POST", contracts+"/{contractId:guid}/enable", keeps(s.activate(true)))
}

// list is the project's contracts in the order added, disabled ones included, each with what it paid and what remains (UC-020).
func (s Routes) list(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := List(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// addContractRequest is the body POST /projects/{projectId}/contracts (UC-020) reads.
type addContractRequest struct {
	SupplierID uuid.UUID `json:"supplierId"`
	ItemID     uuid.UUID `json:"itemId"`
	Terms
}

// add adds a contract last among its item's tables, refused as refusalOfParties, Terms.refusal and refusalOfDocuments say (400).
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request addContractRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		_, err := Add(c, request.SupplierID, request.ItemID, request.Terms)
		return err
	})
}

// amendContractRequest is the body PUT /projects/{projectId}/contracts/{contractId} reads (UC-020).
type amendContractRequest struct {
	Terms
	SupplierID uuid.UUID `json:"supplierId,omitzero"`
	ItemID     uuid.UUID `json:"itemId,omitzero"`
}

// amend amends a contract's Terms and adds to its documents, and changes its contractor or item while no payment names it, or answers
// contractHasPayments (409); its other refusals are those of adding.
func (s Routes) amend(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request amendContractRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		return Amend(c, web.ID(r, "contractId"), request.SupplierID, request.ItemID, request.Terms)
	})
}

// activate disables a contract, so no new payment names it while it stays in the reports, or brings it back.
func (s Routes) activate(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return Activate(c, web.ID(r, "contractId"), active) })
	}
}
