// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package suppliers

import (
	"errors"
	"net/http"
	"slices"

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

// Routes keeps a project's register.
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the register, each action for whoever holds its own permission (redix-api #208 R3), a change in a project not finished (AC-04.1);
// searching it for whoever reads the project, as Add entry's picker does.
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	const suppliers = "/projects/{projectId:guid}/suppliers"
	// Lists the project's suppliers by name, disabled ones included, a page at a time after the supplier before names, take of them; text keeps those
	// whose name, VAT number or mobile holds it.
	router.Handle("GET", suppliers, gate.Needs(access.SeeSuppliers, s.list))
	// Finds the suppliers the caller's entry may pick whose name or VAT number holds text, at most twenty, those on most of the caller's purchases
	// first. Fewer than three letters narrow nothing.
	router.Handle("GET", suppliers+"/search", gate.Needs(access.ReadProject, s.search))
	// Adds a supplier to the project.
	router.Handle("POST", suppliers, gate.Changes(access.AddSupplier, s.add))
	// Changes a supplier's name, VAT number and mobile.
	router.Handle("PUT", suppliers+"/{supplierId:guid}", gate.Changes(access.EditSuppliers, s.edit))
	// Disables a supplier: it leaves entry and stays in the reports; the general cash supplier cannot be disabled.
	router.Handle("POST", suppliers+"/{supplierId:guid}/disable", gate.Changes(access.DisableSuppliers, s.activate(false)))
	// Enables a disabled supplier again.
	router.Handle("POST", suppliers+"/{supplierId:guid}/enable", gate.Changes(access.DisableSuppliers, s.activate(true)))
}

// list is a page of the project's suppliers, disabled ones included, by name, those the search keeps (redix-api #235).
func (s Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	paging.Answer(w, r, caller.Paging, Searched(views, r.URL.Query().Get("text")), err)
}

// search is what the caller's entry may pick (AC-43.1): the active suppliers that are approved, that they added, or any waiting one for whoever
// approves suppliers, whose name - read as spelling reads it - or VAT number holds text; those on most of the caller's purchases first, then by
// name, at most twenty. Fewer than three letters narrow nothing down. The supplier the query's supplier names comes first whatever text holds, so
// an entry being changed keeps the supplier it holds, as the web's Add entry keeps it (findings row 637).
func (s Routes) search(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	chosen, _ := uuid.Parse(r.URL.Query().Get("supplier"))
	views, err := Search(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query().Get("text"), chosen)
	web.Reply(w, r, views, err)
}

// add adds a supplier as Add does; 201 with it.
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request Request
	if !web.Read(w, r, &request) {
		return
	}
	var supplier store.Supplier
	if !s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		supplier, err = Add(c, request)
		return err
	}) {
		return
	}
	projectID := web.ID(r, "projectId")
	rows, err := s.database.Queries().SuppliersOf(r.Context(), store.SuppliersOfParams{ProjectID: projectID})
	at := slices.IndexFunc(rows, func(row store.SuppliersOfRow) bool { return row.ID == supplier.ID })
	if err == nil && at < 0 {
		err = errors.New("the supplier just added is not in its project's list")
	}
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	w.Header().Set("Location", "/projects/"+projectID.String()+"/suppliers/"+supplier.ID.String())
	web.JSON(w, r, http.StatusCreated, viewOf(rows[at], false))
}

// edit changes a supplier's name, VAT number and mobile: 404 for one the project does not hold, refused as add is, a supplier
// keeping its own number.
func (s Routes) edit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request Request
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Edit(c, web.ID(r, "supplierId"), request) })
}

// activate disables a supplier, so it leaves entry and stays in the reports (BR-15), or brings it back: generalCashSupplier (409) for disabling
// the general cash supplier, which an expense with no supplier picks.
func (s Routes) activate(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return Activate(c, web.ID(r, "supplierId"), active) })
	}
}
