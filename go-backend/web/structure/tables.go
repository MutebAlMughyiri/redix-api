// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// A table's popup (UC-012, UC-020, redix-api #196 R3, R5, R7, R8, G1, G11): New table on an item, and the same popup to edit one, asking its item
// (redix-api #200 R4), its name, whether it is a contract with its value, empty while none is set (redix-api #197), and the project's columns in
// their one order, each ticked in the table or not and «إلزامي» or not; the four fixed ones always in it, the three besides the description always
// required, and a toggle never (redix-api #211 R16).

// tableOf is what the popup of itemID's table tableID is about, an empty table for uuid.Nil; found false for an item or a table the project does
// not hold. The error is the database's.
func (s site) tableOf(ctx context.Context, p shell.Page, itemID, tableID uuid.UUID) (tableAsked, bool, error) {
	read := s.Database.Queries()
	item, _, found, err := structure.ViewOf(ctx, read, p.Project.ID, itemID, p.Caller.Language)
	if err != nil || !found {
		return tableAsked{}, false, err
	}
	tables, err := entries.ItemTablesOf(changes.Change{Ctx: ctx, Q: read, ProjectID: p.Project.ID, Access: p.Caller.Access}, itemID)
	columns, columnsErr := structure.ProjectColumnsOf(ctx, read, p.Project.ID)
	items, itemsErr := structure.ItemsOf(ctx, read, p.Project.ID, p.Caller.Language)
	offered, offeredErr := structure.OfferedOf(ctx, read, p.Project.ID, item.Side)
	asked := tableAsked{item: item, tables: tables, columns: columns, offered: offered, capitals: structure.BuiltInItem(items, structure.Capital).Tables}
	at := slices.IndexFunc(tables, func(table entries.ItemTableView) bool { return table.ID == tableID })
	if at >= 0 {
		asked.table = tables[at]
	}
	asked.last = structure.LastTicked(items, item.Side, false)
	return asked, at >= 0 || tableID == uuid.Nil, errors.Join(err, columnsErr, itemsErr, offeredErr)
}

// tableAskedOf is what the popup the path names is about; ok false once answered 404 for an item or a table there is none of.
func (s site) tableAskedOf(w http.ResponseWriter, r *http.Request, p shell.Page) (tableAsked, bool) {
	itemID, _ := uuid.Parse(r.PathValue("item"))
	tableID, _ := uuid.Parse(r.PathValue("id"))
	asked, found, err := s.tableOf(r.Context(), p, itemID, tableID)
	return asked, shell.AnsweredFound(w, r, found && (tableID != uuid.Nil || r.PathValue("id") == "new"), err)
}

// tablePopup is a table's popup (GET /popup/table/{item}/{id}): New table (id new) or its Edit, drawn again as typed once its contract tick changes;
// or, asking=delete, its deletion asked first. 404 as shaper and tableAskedOf say.
func (s site) tablePopup(w http.ResponseWriter, r *http.Request, p shell.Page) {
	asked, ok := s.tableAskedOf(w, r, p)
	if !ok {
		return
	}
	if r.Form.Get("asking") == "delete" && asked.table.ID != uuid.Nil {
		shell.Draw(w, r, http.StatusOK, tableDeletion(p, asked, shell.Said{}))
		return
	}
	shell.Draw(w, r, http.StatusOK, tableForm(p, asked, typedTableOf(r.Form, asked), shell.Said{}))
}

// untickWarnings are what the typed table's columns take from its entries once kept (G1): one line for each value column it no longer ticks that
// some of its entries hold a value of, and for a minus column it swaps for another, how many entries the new one takes over (findings row 517);
// with none in its place the save refuses it. A fact of the entry stays on it (D2), so unticking one warns of nothing. The error is the database's.
func untickWarnings(c changes.Change, p shell.Page, asked tableAsked, typed tableTyped) ([]string, error) {
	taker := slices.IndexFunc(asked.columns, func(column structure.Column) bool { is, _ := typed.ticks(column); return is && column.Holds.IsMinus() })
	var warnings []string
	for _, column := range asked.columns {
		was := slices.ContainsFunc(asked.table.Columns, func(tick structure.Ticked) bool { return tick.ColumnID == column.ID })
		if is, _ := typed.ticks(column); !was || is || (!column.Holds.IsValue() && !column.Holds.IsMinus()) {
			continue
		}
		use, err := entries.UseOf(c, column.ID, asked.table.ID)
		if err != nil {
			return nil, err
		}
		switch {
		case column.Holds.IsMinus() && use.Counting > 0:
			if taker >= 0 {
				warnings = append(warnings, p.Words.Of(translations.TablesHandOverWarning, column.Name, strconv.Itoa(use.Counting), asked.columns[taker].Name))
			}
		case column.Holds.IsValue() && use.Entries > 0:
			warnings = append(warnings, p.Words.Of(translations.TablesUntickWarning, column.Name, strconv.Itoa(use.Entries)))
		}
	}
	return warnings, nil
}

// tableAction is New table, a table's Edit or its deletion, on a route of its own: the permission it asks (redix-api #208 R3), a contract's
// also asking its own, as contracts' rules check; the rule the app's route runs; and whether it adds a table or deletes one (findings row 776).
type tableAction struct {
	path          string
	needs         access.Permission
	act           func(c changes.Change, r *http.Request, p shell.Page, asked tableAsked, typed *tableTyped) error
	adds, deletes bool
}

// newTable is what New table posts, on the path of a table still new.
var newTable = tableAction{path: "add", needs: access.AddTables, adds: true, act: func(c changes.Change, _ *http.Request, _ shell.Page, asked tableAsked, typed *tableTyped) error {
	table, err := typed.newTable()
	if err == nil {
		_, err = contracts.CreateTable(c, asked.item.ID, table)
	}
	return err
}}

// tableActions are what a table's popup does to the table the path names.
var tableActions = []tableAction{
	{path: "edit", needs: access.EditTables, act: editTable},
	{path: "delete", needs: access.DeleteTables, deletes: true, act: func(c changes.Change, _ *http.Request, _ shell.Page, asked tableAsked, _ *tableTyped) error {
		return contracts.DeleteTable(c, asked.item.ID, asked.table.ID)
	}},
}

// editTable keeps a table's Edit, a move to another item of its side among it; one unticking columns whose values some entries hold is asked
// first, once, with what it takes (G1).
func editTable(c changes.Change, r *http.Request, p shell.Page, asked tableAsked, typed *tableTyped) error {
	table, err := typed.newTable()
	if err != nil {
		return err
	}
	if r.PostFormValue("confirmed") != "on" {
		warnings, err := untickWarnings(c, p, asked, *typed)
		if err != nil {
			return err
		}
		if typed.warnings = warnings; len(warnings) > 0 {
			return errAskedFirst
		}
	}
	return entries.EditTable(c, asked.item.ID, asked.table.ID, table)
}

// keepTable keeps New table (POST /table/{item}/new/add), its Edit (…/{id}/edit), a move to another item of its side, typed or dropped
// (redix-api #200 R4, R5), or its deletion (…/{id}/delete). Each goes through the rule the app's route runs, in one change. It closes its popup, Items drawn
// again beside it (the owner, 7 Dec 2026). An Edit unticking columns whose values some entries hold is asked first, once, with what it takes (G1).
// Refused, the popup says why, as typed, Items drawn again beside it, so a chip dropped on another item's row goes back to its own (redix-api #200
// R5). 404 for New table on a table there is, or another action on one still new.
func (s site) keepTable(action tableAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !s.Shapes(w, r, p, action.needs) {
			return
		}
		asked, ok := s.tableAskedOf(w, r, p)
		if !ok {
			return
		}
		typed := typedTableOf(r.PostForm, asked)
		if (asked.table.ID == uuid.Nil) != action.adds {
			http.NotFound(w, r)
			return
		}
		answer, err := s.Shape(r, p, "categories", func(c changes.Change) error { return action.act(c, r, p, asked, &typed) })
		if errors.Is(err, errAskedFirst) {
			err = nil
		}
		switch {
		case err != nil:
			shell.Failed(w, r, err)
		case answer.Refusal != "" && action.deletes:
			shell.Draw(w, r, http.StatusOK, tableDeletion(p, asked, answer))
		case answer.Refusal != "" || len(typed.warnings) > 0:
			s.drawAsked(w, r, p, tableForm(p, asked, typed, answer))
		default:
			s.drawItems(w, r, p, "", true)
		}
	}
}

// drawAsked draws form in the popup, Items drawn again beside it as the project holds it.
func (s site) drawAsked(w http.ResponseWriter, r *http.Request, p shell.Page, form templ.Component) {
	shown, err := s.structureOf(r.Context(), p, "")
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, form, shell.ContentBeside(p, "items", itemsList(p, shown, "")))
}

// errAskedFirst rolls back an Edit that waits for its question to be answered (G1); it is never an answer.
var errAskedFirst = errors.New("asked first")

// reorderTables keeps the order a drag or Alt+Up and Alt+Down left an item's tables in, its chips on Items (POST /table/{item}/reorder), through
// structure.ReorderTables (redix-api #174 D1), and draws Items again; refused, it says why above the lines.
func (s site) reorderTables(w http.ResponseWriter, r *http.Request, p shell.Page) {
	itemID, err := uuid.Parse(r.PathValue("item"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	answer, err := s.Shape(r, p, "categories", func(c changes.Change) error { return structure.ReorderTables(c, itemID, shell.PostedIDs(r)) })
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	s.drawItems(w, r, p, answer.Refusal, false)
}

// tableLine is what a table's row says under its name, as the app's row does: that it is a contract and what remains of it (R32), and how many approved
// entries it holds.
func tableLine(p shell.Page, table entries.ItemTableView) string {
	agreed := ""
	switch {
	case table.Contract.HasNoValue:
		agreed = p.Words.Of(translations.ContractsNoValue)
	case table.Kind == structure.ContractTable:
		agreed = shell.PartsLine(p.Words.Of(translations.TablesIsContract), p.Words.Of(translations.ContractsRemaining)+" "+shell.ContractRemaining(table.Contract))
	}
	return shell.PartsLine(agreed, p.Words.Of(translations.ReportsEntriesCount, strconv.FormatInt(table.Count, 10)))
}
