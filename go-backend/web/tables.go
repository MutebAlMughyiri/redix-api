// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
)

// A table's popup (UC-012, UC-020, redix-api #196 R3, R5, R7, R8, G1, G11): New table on an item, and the same popup to edit one, asking its name,
// whether it is a contract with its contractor and value, and the project's columns in their one order, each ticked in the table or not and
// «إلزامي» or not; the five fixed ones always in it, the four besides the description always required.

// tableAsked is what a table's popup is about: the item, its tables, the table the path names, an empty one for a new one, and the project's columns.
type tableAsked struct {
	item    structure.ItemView
	tables  []entries.ItemTableView
	table   entries.ItemTableView
	columns []structure.Column
	last    []structure.Ticked
}

// path is where the popup is drawn again and kept.
func (a tableAsked) path() string {
	if a.table.ID == uuid.Nil {
		return "/table/" + a.item.ID.String() + "/new"
	}
	return "/table/" + a.item.ID.String() + "/" + a.table.ID.String()
}

// asksContract says whether the popup asks if the table is a contract: of an expense item's alone, for whoever keeps the settings (R24, D29).
func (a tableAsked) asksContract(p page) bool {
	return a.item.Type == structure.Expenses && p.mayKeepContracts()
}

// tableTyped is a table as its popup typed it, the contractors its search found, and the warnings of the values unticking takes (G1).
type tableTyped struct {
	name, contractorText, value string
	contractor                  uuid.UUID
	isContract, isOpenValue     bool
	ticked                      []structure.Ticked
	contractors                 []suppliers.View
	warnings                    []string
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
func typedTableOf(form url.Values, asked tableAsked) tableTyped {
	if form.Get("typed") != "on" {
		table := asked.table
		typed := tableTyped{isContract: table.Kind == structure.ContractTable, isOpenValue: table.Contract.IsOpenValue, value: typedFigure(table.Contract.Value),
			ticked: table.Columns}
		if table.Kind == structure.NamedTable && table.Name != asked.item.Name {
			typed.name = table.Name
		}
		if table.ID == uuid.Nil {
			typed.ticked = asked.last
		}
		return typed
	}
	typed := tableTyped{name: form.Get("name"), contractorText: form.Get("contractorText"), value: form.Get("value"),
		isContract: form.Get("contract") == "on", isOpenValue: form.Get("openValue") == "on"}
	typed.contractor, _ = uuid.Parse(form.Get("contractor"))
	for _, id := range form["column"] {
		if columnID, err := uuid.Parse(id); err == nil {
			typed.ticked = append(typed.ticked, structure.Ticked{ColumnID: columnID, IsRequired: slices.Contains(form["required"], id)})
		}
	}
	return typed
}

// newTable is the typed table as the rules take it: invalidValue (400) for a contract's value that is no number, as the app refuses it before sending.
func (t tableTyped) newTable() (contracts.NewTable, error) {
	value, isNumber := typedIn(t.value)
	if t.isContract && !t.isOpenValue && !isNumber {
		return contracts.NewTable{}, changes.Refuse(http.StatusBadRequest, "invalidValue")
	}
	return contracts.NewTable{Name: t.name, Columns: t.ticked, IsContract: t.isContract, SupplierID: t.contractor, Value: value.Number, IsOpenValue: t.isOpenValue}, nil
}

// tableOf is what the popup of itemID's table tableID is about, an empty table for uuid.Nil; found false for an item or a table the project does
// not hold. The error is the database's.
func (s site) tableOf(ctx context.Context, p page, itemID, tableID uuid.UUID) (tableAsked, bool, error) {
	read := s.Database.Queries()
	item, _, found, err := structure.ViewOf(ctx, read, p.project.ID, itemID)
	if err != nil || !found {
		return tableAsked{}, false, err
	}
	tables, err := s.itemTables(ctx, p, itemID)
	columns, columnsErr := structure.ProjectColumnsOf(ctx, read, p.project.ID)
	items, itemsErr := structure.ItemsOf(ctx, read, p.project.ID)
	asked := tableAsked{item: item, tables: tables, columns: columns}
	at := slices.IndexFunc(tables, func(table entries.ItemTableView) bool { return table.ID == tableID })
	if at >= 0 {
		asked.table = tables[at]
	}
	asked.last = structure.LastTicked(items, item.Type, false)
	return asked, at >= 0 || tableID == uuid.Nil, errors.Join(err, columnsErr, itemsErr)
}

// tableAskedOf is what the popup the path names is about; ok false once answered 404 for an item or a table there is none of.
func (s site) tableAskedOf(w http.ResponseWriter, r *http.Request, p page) (tableAsked, bool) {
	itemID, _ := uuid.Parse(r.PathValue("item"))
	tableID, _ := uuid.Parse(r.PathValue("id"))
	asked, found, err := s.tableOf(r.Context(), p, itemID, tableID)
	return asked, answeredFound(w, r, found && (tableID != uuid.Nil || r.PathValue("id") == "new"), err)
}

// withContractors is typed with the contractors its search finds, for a contract. The error is the database's.
func (s site) withContractors(ctx context.Context, p page, typed tableTyped) (tableTyped, error) {
	if !typed.isContract {
		return typed, nil
	}
	found, err := suppliers.Search(ctx, s.Database.Queries(), p.project.ID, p.caller, typed.contractorText)
	typed.contractors = found
	return typed, err
}

// tablePopup is a table's popup (GET /popup/table/{item}/{id}): New table (id new) or its Edit, drawn again as typed once its contract tick or its
// contractor's search changes; or, asking=delete, its deletion asked first. 404 as shaper and tableAskedOf say.
func (s site) tablePopup(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	asked, ok := s.tableAskedOf(w, r, p)
	if !ok {
		return
	}
	if r.Form.Get("asking") == "delete" && asked.table.ID != uuid.Nil {
		draw(w, r, http.StatusOK, tableDeletion(p, asked, said{}))
		return
	}
	typed, err := s.withContractors(r.Context(), p, typedTableOf(r.Form, asked))
	if answeredFound(w, r, true, err) {
		draw(w, r, http.StatusOK, tableForm(p, asked, typed, said{}))
	}
}

// untickWarnings are the values the typed table's columns take from its entries once kept (G1): one line for each value column it no longer ticks
// that some of its entries hold a value of. A fact of the entry stays on it (D2), so unticking one warns of nothing. The error is the database's.
func untickWarnings(c changes.Change, p page, asked tableAsked, typed tableTyped) ([]string, error) {
	var warnings []string
	for _, column := range asked.columns {
		was := slices.ContainsFunc(asked.table.Columns, func(tick structure.Ticked) bool { return tick.ColumnID == column.ID })
		if is, _ := typed.ticks(column); !was || is || !column.Holds.IsValue() {
			continue
		}
		use, err := entries.UseOf(c, column.ID, asked.table.ID)
		if err != nil {
			return nil, err
		}
		if use.Entries > 0 {
			warnings = append(warnings, p.words.Of("tables.untickWarning", column.Name, strconv.Itoa(use.Entries)))
		}
	}
	return warnings, nil
}

// keepTable keeps New table (POST /table/{item}/new/add), its Edit (…/{id}/edit) or its deletion (…/{id}/delete) through the rule the app's route runs,
// in one change, and closes the popup, the setup page and the item's panel beside it. An Edit unticking columns whose values some entries hold is
// asked first, once, with what it takes (G1). Refused, the popup says why, as typed. 404 for an action there is none of.
func (s site) keepTable(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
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
	answer, err := s.shape(r, p, "categories", func(c changes.Change) error {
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
	typed, searchErr := s.withContractors(r.Context(), p, typed)
	switch {
	case errors.Join(err, searchErr) != nil:
		failed(w)
	case answer.refusal != "" && action == "delete":
		draw(w, r, http.StatusOK, tableDeletion(p, asked, answer))
	case answer.refusal != "" || len(typed.warnings) > 0:
		draw(w, r, http.StatusOK, tableForm(p, asked, typed, answer))
	default:
		s.drawKept(w, r, p, asked.item.ID, true)
	}
}

// errAskedFirst rolls back an Edit that waits for its question to be answered (G1); it is never an answer.
var errAskedFirst = errors.New("asked first")

// reorderTables keeps the order a drag or Alt+Up and Alt+Down left an item's tables in, in its panel (POST /table/{item}/reorder), through
// structure.ReorderTables (redix-api #174 D1), and draws the setup page again, its chips in the new order; refused, it says why above the rows.
func (s site) reorderTables(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	itemID, err := uuid.Parse(r.PathValue("item"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	answer, err := s.shape(r, p, "categories", func(c changes.Change) error { return structure.ReorderTables(c, itemID, postedIDs(r)) })
	shown, readErr := s.structureOf(r.Context(), p, "")
	if errors.Join(err, readErr) != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, setupList(p, shown, answer.refusal))
}

// tableLine is what a table's row says under its name, as the app's row does: that it is a contract and what remains of it (R32), and how many approved
// entries it holds.
func tableLine(p page, table entries.ItemTableView) string {
	agreed := ""
	switch {
	case table.Contract.IsOpenValue:
		agreed = p.words.Of("contracts.openValue")
	case table.Kind == structure.ContractTable:
		agreed = parts(p.words.Of("tables.isContract"), p.words.Of("contracts.remaining")+" "+contractRemaining(table.Contract))
	}
	return parts(agreed, p.words.Of("reports.entriesCount", strconv.FormatInt(table.Count, 10)))
}

// redrawsPart is what makes a field draw the part of its form with id again from path, as the form is typed: a contractor's search.
func redrawsPart(path, id string) templ.Attributes {
	part := "[id='" + id + "']"
	return templ.Attributes{"hx-get": path, "hx-include": "closest form", "hx-target": part, "hx-select": part, "hx-swap": "outerHTML"}
}
