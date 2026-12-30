// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// The contracts' routes: who may call each, and what comes back (redix-api #148).

// Routes keeps a project's contracts.
type Routes struct {
	database db.DB
	writer   changes.Writer
	paging   config.Paging
}

// Map routes the contracts, and adding an item with its tables and adding or deleting a table, each action for whoever holds its own permission
// (redix-api #208 R3), a change in a project not finished (AC-04.1); a table that is a contract also asks AddContracts (redix-api #193 R24, D29).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock, paging config.Paging) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}, paging: paging}
	const contracts = "/projects/{projectId:guid}/contracts"
	// Lists the project's contracts in the order they were added, disabled ones included, each with what it paid and what remains, a page at a time
	// after the contract before names, take of them; filter keeps those overrun or with noValue, and text those whose name, item, notes or value
	// holds it.
	router.Handle("GET", contracts, gate.Needs(access.SeeContracts, s.list))
	// Counts the project's contracts, all of them and those each of Contracts' filters keeps: the filter says it beside its name.
	router.Handle("GET", contracts+"/count", gate.Needs(access.SeeContracts, s.count))
	// Lists the contracts the caller sees, each with what it paid and what remains, without its documents: Add entry's figures, for whoever reads
	// the project, as the web's Add entry shows them (findings row 637).
	router.Handle("GET", contracts+"/standing", gate.Needs(access.ReadProject, s.standing))
	// Adds a contract as the last table of its item.
	router.Handle("POST", contracts, gate.Changes(access.AddContracts, s.add))
	// Amends a contract: its name and terms, its documents, and its item, its payments moving with it.
	router.Handle("PUT", contracts+"/{contractId:guid}", gate.Changes(access.EditContracts, s.amend))
	// Disables a contract: no new payment may name it, and it stays in the reports.
	router.Handle("POST", contracts+"/{contractId:guid}/disable", gate.Changes(access.DisableContracts, s.activate(false)))
	// Enables a disabled contract again.
	router.Handle("POST", contracts+"/{contractId:guid}/enable", gate.Changes(access.DisableContracts, s.activate(true)))
	const items = "/projects/{projectId:guid}/items"
	// Adds an item, in a category of its side or standing alone, with its tables.
	router.Handle("POST", items, gate.Changes(access.AddItems, s.addSheet))
	// Answers the columns a new table of the item starts with ticked.
	router.Handle("GET", items+"/{itemId:guid}/tables/new", gate.Needs(access.ReadProject, s.newTable))
	// Adds a table, or a contract, as the item's last.
	router.Handle("POST", items+"/{itemId:guid}/tables", gate.Changes(access.AddTables, s.addTable))
	// Deletes a table that holds no entry.
	router.Handle("DELETE", items+"/{itemId:guid}/tables/{tableId:guid}", gate.Changes(access.DeleteTables, s.deleteTable))
}

// list is the project's contracts caller sees in the order added, disabled ones included, each with what it paid and what remains (UC-020,
// findings row 650).
func (s Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := Seen(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller.Access)
	config.AnswerPage(w, r, s.paging, Kept(views, r.URL.Query()), err)
}

// count is how many of the project's contracts caller sees each of Contracts' filters keeps (redix-api #235 D7).
func (s Routes) count(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := Seen(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller.Access)
	web.Reply(w, r, Counted(views), err)
}

// standing is the project's contracts caller sees, with what each paid and what remains, and none of their documents, which See contracts opens
// (findings row 637).
func (s Routes) standing(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := Seen(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller.Access)
	for i := range views {
		views[i].Documents = []documentView{}
	}
	web.Reply(w, r, views, err)
}

// addContractRequest is the body POST /projects/{projectId}/contracts (UC-020) reads; an item not chosen is left out, and Add says it is missing
// (findings row 701).
type addContractRequest struct {
	ItemID uuid.UUID `json:"itemId,omitzero"`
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
// ticks (structure.LastTicked), nothing before the first, the fixed ones being every table's (UC-012, redix-api #196 G10, G11); 404 for an item the project does not hold.
func (s Routes) newTable(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	read, projectID := s.database.Queries(), web.ID(r, "projectId")
	item, _, found, err := structure.ViewOf(r.Context(), read, projectID, web.ID(r, "itemId"), "")
	items, itemsErr := structure.ItemsOf(r.Context(), read, projectID, "")
	switch failure := errors.Join(err, itemsErr); {
	case failure != nil:
		problem.Unexpected(w, r, failure)
	case !found:
		problem.Status(w, r, http.StatusNotFound)
	default:
		web.JSON(w, r, http.StatusOK, NewTableColumns{Columns: append([]structure.Ticked{}, structure.LastTicked(items, item.Side, false)...)})
	}
}

// addTable adds a table, or a contract, last among an item's (UC-012, redix-api #193 R22): 404 for an item or a set the project does not hold,
// invalidName (400), tableNameTaken (409); in «توزيعات الأرباح» the capital table it is for, invalidCapitalTable (400) and capitalTableTaken (409)
// (redix-api #226 D2, D6); a contract's own refusals, 403 without AddContracts among them; 201 with its id.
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

// deleteTable removes a table no entry is in: 404 for one the project does not hold, tableHasEntries (409) for one holding entries,
// capitalTableNamed (409) for a capital table a partner's table in «توزيعات الأرباح» is for (redix-api #226 G3), 403 for a contract's without
// EditContracts.
func (s Routes) deleteTable(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.writer.Done(w, r, caller, func(c changes.Change) error { return DeleteTable(c, web.ID(r, "itemId"), web.ID(r, "tableId")) })
}
