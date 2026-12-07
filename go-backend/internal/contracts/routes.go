// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

import (
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// The contracts' routes: who may call each, and what comes back (redix-api #148).

// Routes keeps a project's contracts.
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the contracts: reading them for whoever reads the project, changing them for whoever holds ManageSettings, in a project not finished
// (AC-04.1); and adding an item with its tables and changing a table, for whoever holds ManageStructure - a contract's ManageSettings too (redix-api
// #193 R24, D29).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	const contracts = "/projects/{projectId:guid}/contracts"
	keeps := func(handler access.Handler) http.HandlerFunc { return gate.Changes(access.ManageSettings, handler) }
	// Lists the project's contracts in the order they were added, disabled ones included, each with what it paid and what remains.
	router.Handle("GET", contracts, gate.Needs(access.ReadProject, s.list))
	// Adds a contract as the last table of its item.
	router.Handle("POST", contracts, keeps(s.add))
	// Amends a contract: its name and terms, its documents, and its item, its payments moving with it.
	router.Handle("PUT", contracts+"/{contractId:guid}", keeps(s.amend))
	// Disables a contract: no new payment may name it, and it stays in the reports.
	router.Handle("POST", contracts+"/{contractId:guid}/disable", keeps(s.activate(false)))
	// Enables a disabled contract again.
	router.Handle("POST", contracts+"/{contractId:guid}/enable", keeps(s.activate(true)))
	const items = "/projects/{projectId:guid}/items"
	shapes := func(handler access.Handler) http.HandlerFunc { return gate.Changes(access.ManageStructure, handler) }
	// Adds an item, in a category of its side or standing alone, with its tables.
	router.Handle("POST", items, shapes(s.addSheet))
	// Answers the columns a new table of the item starts with ticked.
	router.Handle("GET", items+"/{itemId:guid}/tables/new", gate.Needs(access.ReadProject, s.newTable))
	// Adds a table, or a contract, as the item's last.
	router.Handle("POST", items+"/{itemId:guid}/tables", shapes(s.addTable))
	// Deletes a table that holds no entry.
	router.Handle("DELETE", items+"/{itemId:guid}/tables/{tableId:guid}", shapes(s.deleteTable))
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
	ItemID uuid.UUID `json:"itemId"`
	Terms
}

// add adds a contract last among its item's tables, named as its terms say and ticking the last contract's columns (redix-api #196 G10, #197),
// refused as Add says.
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request addContractRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		_, err := AddAsLast(c, request.ItemID, request.Terms)
		return err
	})
}

// amendContractRequest is the body PUT /projects/{projectId}/contracts/{contractId} reads (UC-020).
type amendContractRequest struct {
	Terms
	ItemID uuid.UUID `json:"itemId,omitzero"`
}

// amend amends a contract's Terms, its name among them, adds to its documents, and changes its item, its payments going with it (redix-api #200
// D1); its refusals are those of adding.
func (s Routes) amend(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request amendContractRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		return Amend(c, web.ID(r, "contractId"), request.ItemID, request.Terms)
	})
}

// activate disables a contract, so no new payment names it while it stays in the reports, or brings it back.
func (s Routes) activate(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return Activate(c, web.ID(r, "contractId"), active) })
	}
}

// addSheet adds an item of its side, in a category of it or standing alone, with its tables, a contract's among them (FR-05, FR-38, redix-api #193
// R21): invalidName (400), 404 for a category or a set the project does not hold, itemOfOtherSide (409) for a category of the other side,
// tableNameTaken (409) for two tables of one name, and a contract's own refusals; 201 with it.
func (s Routes) addSheet(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request NewSheet
	if !web.Read(w, r, &request) {
		return
	}
	var item structure.Item
	added := s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		item, err = CreateSheet(c, request)
		return err
	})
	if added {
		w.Header().Set("Location", "/projects/"+web.ID(r, "projectId").String()+"/items/"+item.ID.String())
		web.JSON(w, r, http.StatusCreated, structure.ItemViewOf(item))
	}
}

// NewTableColumns is what GET .../items/{itemId}/tables/new answers: the columns a new table of the item ticks first.
type NewTableColumns struct {
	Columns []structure.Ticked `json:"columns"`
}

// newTable answers the columns a new table of an item is offered first, as the web's popup offers them: what the last table of an item of its side
// ticks, nothing before the first, the fixed ones being every table's (UC-012, redix-api #196 G10, G11); 404 for an item the project does not hold.
func (s Routes) newTable(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	read, projectID := s.database.Queries(), web.ID(r, "projectId")
	item, _, found, err := structure.ViewOf(r.Context(), read, projectID, web.ID(r, "itemId"))
	items, itemsErr := structure.ItemsOf(r.Context(), read, projectID)
	switch {
	case errors.Join(err, itemsErr) != nil:
		problem.Status(w, r, http.StatusInternalServerError)
	case !found:
		problem.Status(w, r, http.StatusNotFound)
	default:
		web.JSON(w, r, http.StatusOK, NewTableColumns{Columns: append([]structure.Ticked{}, structure.LastTicked(items, item.Type, false)...)})
	}
}

// addTable adds a table, or a contract, last among an item's (UC-012, redix-api #193 R22): 404 for an item or a set the project does not hold,
// invalidName (400), tableNameTaken (409); a contract's own refusals, 403 without ManageSettings among them; 201 with its id.
func (s Routes) addTable(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request NewTable
	if !web.Read(w, r, &request) {
		return
	}
	var id uuid.UUID
	added := s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		id, err = CreateTable(c, web.ID(r, "itemId"), request)
		return err
	})
	if added {
		web.JSON(w, r, http.StatusCreated, map[string]uuid.UUID{"id": id})
	}
}

// deleteTable removes a table no entry is in: 404 for one the project does not hold, tableHasEntries (409) for one holding entries, 403 for a
// contract's without ManageSettings.
func (s Routes) deleteTable(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.writer.Done(w, r, caller, func(c changes.Change) error { return DeleteTable(c, web.ID(r, "itemId"), web.ID(r, "tableId")) })
}
