// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// tablesShown is an item's Tables as the app's screen shows them (UC-012, redix-api #193 R22): the item, its tables in the order its sheet prints them,
// the project's column sets, and the search typed.
type tablesShown struct {
	item structure.ItemView
	all  []entries.ItemTableView
	sets []structure.Set
	text string
}

// shown is the tables whose name holds the search, as the app's ListSearch keeps them.
func (s tablesShown) shown() []entries.ItemTableView {
	return slices.DeleteFunc(slices.Clone(s.all), func(table entries.ItemTableView) bool { return !searchHolds(s.text, table.Name) })
}

// tableOf is the table with tableID.
func (s tablesShown) tableOf(tableID uuid.UUID) (entries.ItemTableView, bool) {
	at := slices.IndexFunc(s.all, func(table entries.ItemTableView) bool { return table.ID == tableID })
	if at < 0 {
		return entries.ItemTableView{}, false
	}
	return s.all[at], true
}

// setName is the name of table's column set.
func (s tablesShown) setName(table entries.ItemTableView) string {
	for _, set := range s.sets {
		if set.ID == table.SetID {
			return set.Name
		}
	}
	return ""
}

// path is the page that keeps table, a new one for an empty table.
func (s tablesShown) path(table entries.ItemTableView) string {
	if table.ID == uuid.Nil {
		return "/tables/" + s.item.ID.String() + "/new"
	}
	return "/tables/" + s.item.ID.String() + "/" + table.ID.String()
}

// mayMove says whether Tables' rows move: for whoever may shape the structure, while the whole list shows, since an order names every table.
func (s tablesShown) mayMove(p page) bool { return p.mayShape() && s.text == "" }

// mayKeep says whether table is changed and removed by p's caller: a contract by whoever keeps the settings alone (D29).
func mayKeep(p page, table entries.ItemTableView) bool {
	return table.Kind != structure.ContractTable || p.mayKeepContracts()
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

// tablesOf is itemID's Tables with the search text, read through entries.ItemTablesOf, the rule the app's route answers; found false for an item
// the project does not hold. The error is the database's.
func (s site) tablesOf(ctx context.Context, p page, itemID uuid.UUID, text string) (tablesShown, bool, error) {
	read := s.Database.Queries()
	item, _, found, err := structure.ViewOf(ctx, read, p.project.ID, itemID)
	if err != nil || !found {
		return tablesShown{}, false, err
	}
	tables, err := entries.ItemTablesOf(changes.Change{Ctx: ctx, Q: read, ProjectID: p.project.ID}, itemID, p.caller.Access)
	sets, setsErr := structure.SetsOf(ctx, read, p.project.ID)
	return tablesShown{item: item, all: tables, sets: sets, text: strings.TrimSpace(text)}, true, errors.Join(err, setsErr)
}

// itemTablesTab is an item's Tables in its tab (UC-012, redix-api #174), opened from the item's panel; an item the project does not hold leaves
// the tab empty.
func (s site) itemTablesTab(r *http.Request, p page) (templ.Component, error) {
	itemID, _ := uuid.Parse(r.URL.Query().Get("item"))
	shown, found, err := s.tablesOf(r.Context(), p, itemID, r.URL.Query().Get("text"))
	if !found {
		return tablesGone(p), err
	}
	return tablesList(p, shown, ""), err
}

// tableAsked is the item a table's page is about and the table its path names, an empty one for a new one; ok false once answered 404 for an item or a
// table there is none of.
func (s site) tableAsked(w http.ResponseWriter, r *http.Request, p page) (shown tablesShown, table entries.ItemTableView, ok bool) {
	itemID, _ := uuid.Parse(r.PathValue("item"))
	tableID, _ := uuid.Parse(r.PathValue("id"))
	shown, found, err := s.tablesOf(r.Context(), p, itemID, "")
	table, tableFound := shown.tableOf(tableID)
	return shown, table, answeredFound(w, r, found && (tableFound || r.PathValue("id") == "new"), err)
}

// tableDetails is a table in the details panel, or a form of it as the app's dialogs ask it: Add table (id new), Edit (asking=edit), and Delete asked
// first (asking=delete). 404 as shaper and tableAsked say.
func (s site) tableDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	shown, table, ok := s.tableAsked(w, r, p)
	if !ok {
		return
	}
	if asking := r.URL.Query().Get("asking"); table.ID != uuid.Nil && asking != "edit" {
		draw(w, r, http.StatusOK, tablePanel(p, shown, table, said{asking: asking}))
		return
	}
	s.drawTableForm(w, r, p, shown, table, said{})
}

// drawTableForm answers the details panel with Add table's form, or table's Edit, as typed; why it could not be kept is answer's.
func (s site) drawTableForm(w http.ResponseWriter, r *http.Request, p page, shown tablesShown, table entries.ItemTableView, answer said) {
	asked := tableForm{id: "table", redraw: "/details" + shown.path(table), itemName: shown.item.Name, contractor: table.Contract.SupplierName,
		itemType: shown.item.Type}
	if table.ID != uuid.Nil {
		asked.redraw += "?asking=edit"
		asked.tables = []tableTyped{{setID: table.SetID, isContract: table.Kind == structure.ContractTable, isOpenValue: table.Contract.IsOpenValue,
			value: typedFigure(table.Contract.Value)}}
		if table.Kind == structure.NamedTable {
			asked.tables[0].name = table.Name
		}
	}
	asked, err := s.tableFormOf(r.Context(), p, asked, r.Form)
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, tableFormPanel(p, shown, table, asked, answer))
}

// tableActs are what a table's forms and actions keep, each through the rule the app's route runs.
var tableActs = map[string]func(c changes.Change, itemID, tableID uuid.UUID, typed contracts.NewTable) error{
	"edit": contracts.EditTable,
	"delete": func(c changes.Change, itemID, tableID uuid.UUID, _ contracts.NewTable) error {
		return contracts.DeleteTable(c, itemID, tableID)
	},
	"own": func(c changes.Change, itemID, tableID uuid.UUID, _ contracts.NewTable) error {
		return structure.GiveOwnColumns(c, itemID, tableID)
	},
}

// keepTable keeps Add table (POST /tables/{item}/new/add), Edit (…/{id}/edit), Delete (…/{id}/delete) or its own columns (…/{id}/own) through the rule the
// app's route runs, and answers the table's panel, Tables beside it, or Tables alone once deleted; refused, the form or the panel says why in the app's
// words. 404 for an action there is none of.
func (s site) keepTable(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	shown, table, ok := s.tableAsked(w, r, p)
	if !ok {
		return
	}
	action, tableID := r.PathValue("action"), table.ID
	act, known := tableActs[action]
	if (table.ID == uuid.Nil) != (action == "add") || (!known && action != "add") {
		http.NotFound(w, r)
		return
	}
	answer, err := s.shape(r, p, "categories", func(c changes.Change) error {
		typed, err := tablesTyped(r.PostForm)
		if err != nil {
			return err
		}
		one := append(typed, contracts.NewTable{})[0]
		if known {
			return act(c, shown.item.ID, table.ID, one)
		}
		tableID, err = contracts.CreateTable(c, shown.item.ID, one)
		return err
	})
	if err == nil && answer.refusal == "" {
		shown, _, err = s.tablesOf(r.Context(), p, shown.item.ID, "")
		table, _ = shown.tableOf(tableID)
	}
	switch {
	case err != nil:
		failed(w)
	case answer.refusal != "" && (action == "add" || action == "edit"):
		s.drawTableForm(w, r, p, shown, table, answer)
	case answer.refusal != "":
		draw(w, r, http.StatusOK, tablePanel(p, shown, table, answer))
	case action == "delete":
		draw(w, r, http.StatusOK, tablesBeside(p, shown))
	default:
		draw(w, r, http.StatusOK, tablePanel(p, shown, table, said{}), tablesBeside(p, shown))
	}
}

// reorderTables keeps the order a drag or Alt+Up and Alt+Down left an item's tables in, through structure.ReorderTables (redix-api #174 D1), and
// draws Tables again; refused, it says why above the list. 404 for an item there is none of.
func (s site) reorderTables(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	itemID, _ := uuid.Parse(r.PathValue("item"))
	if _, found, err := s.tablesOf(r.Context(), p, itemID, ""); !answeredFound(w, r, found, err) {
		return
	}
	answer, err := s.shape(r, p, "categories", func(c changes.Change) error { return structure.ReorderTables(c, itemID, postedIDs(r)) })
	shown, _, readErr := s.tablesOf(r.Context(), p, itemID, "")
	if errors.Join(err, readErr) != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, tablesList(p, shown, answer.refusal))
}
