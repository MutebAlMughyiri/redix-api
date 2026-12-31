// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// mapTables routes the tables an entry is recorded in: those offered, an item's, the project's, and changing a table and its columns.
func (s Routes) mapTables(router *web.Router, gate *access.Gate) {
	// Lists every table the caller may record an entry in, by category and item, each with the columns its entry is asked.
	router.Handle("GET", projectPath+"/entry-tables", gate.Needs(access.ReadProject, s.entryTables))
	// Lists the item's tables the caller sees, in its sheet's order, each with its columns and how many approved entries it holds.
	router.Handle("GET", projectPath+"/items/{itemId:guid}/tables", gate.Needs(access.ReadProject, s.itemTables))
	// Counts the tables that tick a column and the entries that hold a value in it; of one table alone when tableId names it.
	router.Handle("GET", projectPath+"/columns/{columnId:guid}/use", gate.Needs(access.DeleteColumns, s.columnUse))
	// Deletes a column from every table that ticks it, and its values from their entries.
	router.Handle("DELETE", projectPath+"/columns/{columnId:guid}", gate.Changes(access.DeleteColumns, s.deleteColumn))
	// Changes a table: its name, its item, whether it is a contract, and the columns it ticks; a column unticked takes its values off the table's
	// entries.
	router.Handle("PUT", projectPath+"/items/{itemId:guid}/tables/{tableId:guid}", gate.Changes(access.EditTables, s.editTable))
	// Lists the project's tables by category and item, in the report's order, finished ones included; one the caller does not see is listed only to
	// whoever ticks tables (redix-api #208 R3).
	router.Handle("GET", projectPath+"/tables", gate.Needs(access.ReadProject, s.sightTables))
}

// entryTables is every table the caller may enter into (redix-app #84, redix-api #110), grouped by line and item in the order of the report,
// each with the keys of the columns it ticks, which its entry is asked (redix-api #196 R3).
func (s Routes) entryTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := Offered(changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access, Language: caller.Language})
	web.Reply(w, r, views, err)
}

// itemTables is an item's tables in the order its sheet prints them (AC-46.8), those the caller sees (BR-31), each with the
// columns it ticks and how many approved entries it holds. 404 for an item the project does not hold.
func (s Routes) itemTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access}
	views, err := ItemTablesOf(c, web.ID(r, "itemId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// sightTables is the project's tables as «الجداول» ticks them (#106 R4, D8, D9), by category and item, in the order of the report, each item's in the
// order its sheet prints them, finished ones included; one the caller does not see is listed only to someone who holds TickTables, who can then
// tick it back (G2, redix-api #208 R3).
func (s Routes) sightTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := SightTablesOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller.Access, caller.Language)
	web.Reply(w, r, views, err)
}

// columnUse answers GET .../columns/{columnId}/use with how many tables tick the column and how many entries hold it, of the table ?tableId names
// alone when it is given.
func (s Routes) columnUse(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}
	tableID, _ := uuid.Parse(r.URL.Query().Get("tableId"))
	use, err := UseOf(c, web.ID(r, "columnId"), tableID)
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, use)
	}
}

// deleteColumn removes a column from every table ticking it and its values from their entries (R7, redix-api #196 G3). fixedColumn (409) for a
// fixed one, which every table ticks (BR-20); minusCounted (409) while entries count it (findings row 517 R10).
func (s Routes) deleteColumn(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.writer.Done(w, r, caller, func(c changes.Change) error { return DeleteColumn(c, web.ID(r, "columnId")) })
}

// editTable makes a table as its popup asks it, the values of a column unticked taken off its entries (redix-api #196 G1); refused as
// contracts.EditTable says.
func (s Routes) editTable(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request contracts.NewTable
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error {
			return EditTable(c, web.ID(r, "itemId"), web.ID(r, "tableId"), request)
		})
	}
}
