// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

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

// tableAsked is what a table's popup is about: the item, its tables, the table the path names, an empty one for a new one, the project's columns,
// the enabled items of the item's side it may move to, and the tables of «رأس المال», one of which a new partner's table in «توزيعات الأرباح» is
// for (redix-api #226 G4).
type tableAsked struct {
	item     structure.ItemView
	tables   []entries.ItemTableView
	table    entries.ItemTableView
	columns  []structure.Column
	last     []structure.Ticked
	offered  []structure.LineView
	capitals []structure.Table
}

// asksCapital says whether the popup asks which table of «رأس المال» the table is for: one in «توزيعات الأرباح», new (redix-api #226 D2) or on its
// Edit, its own chosen (the owner, 26 Dec 2026).
func (a tableAsked) asksCapital() bool {
	return a.item.BuiltIn == structure.Distributions
}

// path is where the popup is drawn again and kept.
func (a tableAsked) path() string {
	if a.table.ID == uuid.Nil {
		return "/table/" + a.item.ID.String() + "/new"
	}
	return "/table/" + a.item.ID.String() + "/" + a.table.ID.String()
}

// saveNeeds is the permission the popup's Save asks: AddTables for a new table, EditTables for one kept (redix-api #208 R3).
func (a tableAsked) saveNeeds() access.Permission {
	if a.table.ID == uuid.Nil {
		return access.AddTables
	}
	return access.EditTables
}

// asksContract says whether the popup asks if the table is a contract: of an expense item's alone (R24).
func (a tableAsked) asksContract() bool {
	return a.item.Side == structure.Expenses
}

// contractRefusal is why p's caller may not tick the table a contract or untick it, "" while they may: turning a table into one asks
// AddContracts, changing a contract's EditContracts, as contracts.EditTable does (D29, redix-api #208 R1, R3).
func (a tableAsked) contractRefusal(p shell.Page) string {
	if a.table.Kind == structure.ContractTable {
		return p.Refusal(access.EditContracts)
	}
	return p.Refusal(access.AddContracts)
}

// tableTyped is a table as its popup typed it, the item it moves to, uuid.Nil keeping its own, and the warnings of the values unticking takes (G1).
type tableTyped struct {
	name, value  string
	isContract   bool
	ticked       []structure.Ticked
	item         uuid.UUID
	capitalTable uuid.UUID
	warnings     []string
}

// ticks says whether the typed table ticks column, and whether it asks it.
func (t tableTyped) ticks(column structure.Column) (inTable, required bool) {
	at := slices.IndexFunc(t.ticked, func(tick structure.Ticked) bool { return tick.ColumnID == column.ID })
	if column.Holds.IsFixed() {
		return true, column.Holds.IsAlwaysRequired() || (at >= 0 && t.ticked[at].IsRequired)
	}
	return at >= 0, at >= 0 && t.ticked[at].IsRequired
}

// typedTableOf is the table form typed, the table's own before it was typed: a new one offered what the last table of its kind ticked (G10, G11).
// The item comes from the form either way, as a chip dropped on another item's row sends it alone (redix-api #200 R5).
func typedTableOf(form url.Values, asked tableAsked) tableTyped {
	item, _ := uuid.Parse(form.Get("item"))
	if form.Get("typed") != "on" {
		table := asked.table
		typed := tableTyped{isContract: table.Kind == structure.ContractTable, value: shell.TypedFigure(table.Contract.Value), ticked: table.Columns, item: item,
			capitalTable: table.CapitalTableID}
		if table.Name != asked.item.Name {
			typed.name = table.Name
		}
		if table.ID == uuid.Nil {
			typed.ticked = asked.last
		}
		return typed
	}
	capitalTable, _ := uuid.Parse(form.Get("capitalTable"))
	typed := tableTyped{name: form.Get("name"), value: form.Get("value"), isContract: form.Get("contract") == "on", item: item, capitalTable: capitalTable}
	for _, id := range form["column"] {
		if columnID, err := uuid.Parse(id); err == nil {
			typed.ticked = append(typed.ticked, structure.Ticked{ColumnID: columnID, IsRequired: slices.Contains(form["required"], id)})
		}
	}
	return typed
}

// newTable is the typed table as the rules take it: invalidValue (400) for a contract's value typed that is no number, as the app refuses it before
// sending; an empty one is none set yet (redix-api #197).
func (t tableTyped) newTable() (contracts.NewTable, error) {
	value, isNumber := shell.TypedIn(t.value)
	if t.isContract && !isNumber && strings.TrimSpace(t.value) != "" {
		return contracts.NewTable{}, changes.Refuse(http.StatusBadRequest, "invalidValue")
	}
	return contracts.NewTable{Name: t.name, Columns: t.ticked, IsContract: t.isContract, Value: value, ItemID: t.item, CapitalTableID: t.capitalTable}, nil
}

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

// tableNeeds is the permission each of a table's actions asks (redix-api #208 R3); a contract's also asks its own, as contracts' rules check.
var tableNeeds = map[string]access.Permission{"add": access.AddTables, "edit": access.EditTables, "delete": access.DeleteTables}

// keepTable keeps New table (POST /table/{item}/new/add), its Edit (…/{id}/edit), a move to another item of its side, typed or dropped
// (redix-api #200 R4, R5), or its deletion (…/{id}/delete). Each goes through the rule the app's route runs, in one change. It closes its popup, Items drawn
// again beside it (the owner, 7 Dec 2026). An Edit unticking columns whose values some entries hold is asked first, once, with what it takes (G1).
// Refused, the popup says why, as typed, Items drawn again beside it, so a chip dropped on another item's row goes back to its own (redix-api #200
// R5). 404 for an action there is none of.
func (s site) keepTable(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !s.Shapes(w, r, p, tableNeeds[r.PathValue("action")]) {
		return
	}
	asked, ok := s.tableAskedOf(w, r, p)
	if !ok {
		return
	}
	action, typed := r.PathValue("action"), typedTableOf(r.PostForm, asked)
	if (asked.table.ID == uuid.Nil) != (action == "add") || !slices.Contains([]string{"add", "edit", "delete"}, action) {
		http.NotFound(w, r)
		return
	}
	answer, err := s.Shape(r, p, "categories", func(c changes.Change) error {
		if action == "delete" {
			return contracts.DeleteTable(c, asked.item.ID, asked.table.ID)
		}
		table, err := typed.newTable()
		if err != nil {
			return err
		}
		if action == "add" {
			_, err = contracts.CreateTable(c, asked.item.ID, table)
			return err
		}
		if r.PostFormValue("confirmed") != "on" {
			warnings, err := untickWarnings(c, p, asked, typed)
			if err != nil {
				return err
			}
			if typed.warnings = warnings; len(warnings) > 0 {
				return errAskedFirst
			}
		}
		return entries.EditTable(c, asked.item.ID, asked.table.ID, table)
	})
	if errors.Is(err, errAskedFirst) {
		err = nil
	}
	switch {
	case err != nil:
		shell.Failed(w, r, err)
	case answer.Refusal != "" && action == "delete":
		shell.Draw(w, r, http.StatusOK, tableDeletion(p, asked, answer))
	case answer.Refusal != "" || len(typed.warnings) > 0:
		s.drawAsked(w, r, p, tableForm(p, asked, typed, answer))
	default:
		s.drawItems(w, r, p, "", true)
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
