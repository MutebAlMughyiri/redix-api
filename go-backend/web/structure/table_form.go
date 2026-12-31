// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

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

// newTable is the typed table as the rules take it: invalidValue (400) for a contract's value typed that is no number, as the app refuses it before
// sending; an empty one is none set yet (redix-api #197).
func (t tableTyped) newTable() (contracts.NewTable, error) {
	value, isNumber := shell.TypedIn(t.value)
	if t.isContract && !isNumber && strings.TrimSpace(t.value) != "" {
		return contracts.NewTable{}, changes.Refuse(http.StatusBadRequest, "invalidValue")
	}
	return contracts.NewTable{Name: t.name, Columns: t.ticked, IsContract: t.isContract, Value: value, ItemID: t.item, CapitalTableID: t.capitalTable}, nil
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
