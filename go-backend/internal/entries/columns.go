// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// What an entry is asked and what its table prints, from the columns its table ticks (R23, redix-api #196 R3), and what unticking a column or removing
// it takes off the entries (redix-api #193 R7, D2, redix-api #196 G1, G3).

// shownIn is the columns t ticks, of which only a contract's table says inside or outside the contract (G19).
func shownIn(columns structure.Columns, t structure.Table) []structure.Column {
	if t.Kind == structure.ContractTable {
		return columns[t.ID]
	}
	return without(columns[t.ID], structure.Agreement)
}

// askedIn is the columns of shownIn an entry is asked: all but a contract payment's supplier, which it never carries (redix-api #197 D1).
func askedIn(columns structure.Columns, t structure.Table) []structure.Column {
	if t.Kind == structure.ContractTable {
		return without(shownIn(columns, t), structure.Supplier)
	}
	return shownIn(columns, t)
}

func without(columns []structure.Column, what structure.Holds) []structure.Column {
	return slices.DeleteFunc(slices.Clone(columns), func(column structure.Column) bool { return column.Holds == what })
}

// EditTable makes tableID of itemID as typed, as contracts.EditTable does, and takes off its entries the value of every column unticked, each with
// its History line, as the warning before it said (redix-api #196 G1): the rule both doors call, the app's route and the web's table popup. A table
// turned into a contract makes its entries its payments, and turned back makes them purchases again, each with its History line (the owner, 7 Dec
// 2026). What an entry keeps in its own place - its account, its supplier, its file - stays on it (D2).
func EditTable(c changes.Change, itemID, tableID uuid.UUID, typed contracts.NewTable) error {
	if err := contracts.EditTable(c, itemID, tableID, typed); err != nil {
		return err
	}
	item, edited, err := structure.TableIn(c, cmp.Or(typed.ItemID, itemID), tableID)
	if err != nil {
		return err
	}
	held, err := c.Q.EntriesOfTable(c.Ctx, tableID)
	if err != nil {
		return err
	}
	kind := table{Table: edited, item: item}.entryKind()
	for at, before := range held {
		if before.Kind != kind {
			held[at].Kind = kind
			if err := saveEntry(c, before, held[at]); err != nil {
				return err
			}
		}
	}
	return keepAskedValues(c, held)
}

// DeleteColumn takes columnID off every table ticking it and removes it, as structure.RemoveColumn does, with its values on the entries, each with
// its History line (R7, D2, redix-api #196 G3): the rule both doors call, the app's route and the web's Columns.
// NotFound for a column not the project's; fixedColumn (409) for a fixed one.
func DeleteColumn(c changes.Change, columnID uuid.UUID) error {
	held, err := c.Q.EntriesTicking(c.Ctx, columnID)
	if err != nil {
		return err
	}
	if _, err := structure.RemoveColumn(c, columnID); err != nil {
		return err
	}
	return keepAskedValues(c, held)
}

// keepAskedValues takes off each of held the values no column of its table asks any more, one line of History for each entry changed.
func keepAskedValues(c changes.Change, held []store.Entry) error {
	columns, err := structure.ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return err
	}
	for _, before := range held {
		tableID, err := c.Q.TableOfEntry(c.Ctx, before.ID)
		if err != nil {
			return err
		}
		asked := map[string]bool{}
		for _, column := range columns[tableID] {
			asked[column.Key] = true
		}
		var values web.Ordered
		if err := values.UnmarshalJSON([]byte(before.ColumnValues)); err != nil {
			return err
		}
		kept := slices.DeleteFunc(slices.Clone(values.Keys), func(key string) bool { return !asked[key] })
		if len(kept) == len(values.Keys) {
			continue
		}
		after := before
		values.Keys = kept
		after.ColumnValues = values.KeptText()
		if err := saveEntry(c, before, after); err != nil {
			return err
		}
	}
	return nil
}

// saveEntry saves entry as after with its line of History.
func saveEntry(c changes.Change, before, after store.Entry) error {
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return err
	}
	was, is := history.Changed(fields(before), fields(after))
	return c.Record(history.Update, "Entries", after.ID, was, is)
}

// ColumnUse is how many tables tick a column and how many of their entries hold a value of it, which the question before unticking or removing it
// names (R7, redix-api #196 G1, G3).
type ColumnUse struct {
	Tables  int `json:"tables"`
	Entries int `json:"entries"`
}

// UseOf is the use of columnID, in tableID alone when it is given, as columnUse answers it: the rule both doors call. changes.NotFound for a column
// not the project's.
func UseOf(c changes.Change, columnID, tableID uuid.UUID) (ColumnUse, error) {
	column, _, err := structure.ColumnIn(c, columnID)
	if err != nil {
		return ColumnUse{}, err
	}
	held, err := c.Q.EntriesTicking(c.Ctx, columnID)
	if err != nil {
		return ColumnUse{}, err
	}
	if tableID != uuid.Nil {
		if held, err = c.Q.EntriesOfTable(c.Ctx, tableID); err != nil {
			return ColumnUse{}, err
		}
	}
	use := ColumnUse{Tables: 1}
	if tableID == uuid.Nil {
		use.Tables, err = tablesTicking(c, columnID)
		if err != nil {
			return ColumnUse{}, err
		}
	}
	known, err := factsOf(c, held)
	if err != nil {
		return ColumnUse{}, err
	}
	for _, entry := range held {
		given, err := known.given(entry)
		if err != nil {
			return ColumnUse{}, err
		}
		if given.gives(column) {
			use.Entries++
		}
	}
	return use, nil
}

// tablesTicking is how many tables of the change's project tick columnID.
func tablesTicking(c changes.Change, columnID uuid.UUID) (int, error) {
	items, err := structure.ItemsOf(c.Ctx, c.Q, c.ProjectID)
	count := 0
	for _, item := range items {
		for _, table := range item.Tables {
			if slices.ContainsFunc(table.Columns, func(tick structure.Ticked) bool { return tick.ColumnID == columnID }) {
				count++
			}
		}
	}
	return count, err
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
// fixed one, which every table ticks (BR-20).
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
