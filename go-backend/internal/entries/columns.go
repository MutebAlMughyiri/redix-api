// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// What an entry is asked and what its table prints, from the columns its table ticks (R23, redix-api #196 R3), and what unticking a column or removing
// it takes off the entries (redix-api #193 R7, D2, redix-api #196 G1, G3).

// minusCounted refuses a minus column unticked with nothing in its place, or removed, while entries count it (findings row 517 R10).
const minusCounted = "minusCounted"

// shownIn is the columns t ticks but what its kind never shows: only a contract's table says inside or outside the contract (G19).
func shownIn(columns structure.Columns, t structure.Table) []structure.Column {
	return without(columns[t.ID], t.Kind.NotShown()...)
}

// askedIn is the columns t ticks but what its kind never asks: a contract payment's supplier as well (redix-api #197 D1).
func askedIn(columns structure.Columns, t structure.Table) []structure.Column {
	return without(columns[t.ID], t.Kind.NotAsked()...)
}

func without(columns []structure.Column, left ...structure.Holds) []structure.Column {
	return slices.DeleteFunc(slices.Clone(columns), func(column structure.Column) bool { return slices.Contains(left, column.Holds) })
}

// EditTable makes tableID of itemID as typed, as contracts.EditTable does, and takes off its entries the value of every column unticked, each with
// its History line, as the warning before it said (redix-api #196 G1): the rule both doors call, the app's route and the web's table popup. A table
// turned into a contract makes its entries its payments, and turned back makes them purchases again, each with its History line (the owner, 7 Dec
// 2026). What an entry keeps in its own place - its account, its supplier, its file - stays on it (D2). A minus column swapped for another hands
// its entries over (findings row 517); one unticked with nothing in its place, while entries count it, is refused minusCounted (findings row 517 R10).
func EditTable(c changes.Change, itemID, tableID uuid.UUID, typed contracts.NewTable) error {
	_, before, err := structure.TableIn(c, itemID, tableID)
	if err != nil {
		return err
	}
	if err := contracts.EditTable(c, itemID, tableID, typed); err != nil {
		return err
	}
	item, edited, err := structure.TableIn(c, cmp.Or(typed.ItemID, itemID), tableID)
	if err != nil {
		return err
	}
	if err := handOver(c, before, edited, paysOut(item)); err != nil {
		return err
	}
	if err := refuseUnticking(c, before, edited); err != nil {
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

// handOver gives the minus column a table takes in place of the one it drops every entry the dropped one turned, removed ones too, each with its
// History line, so no total moves (findings row 517): «سحب مبلغ» goes as «مرتجع» is ticked, or the other way, and in a table that pays out
// «إضافة مبلغ», the payout that came back (findings row 678). A table takes one minus column at most (structure.TableColumns), so a swap is the
// only way a minus changes hands.
func handOver(c changes.Change, before, after structure.Table, paysOut bool) error {
	columns, err := structure.ProjectColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return err
	}
	dropped, had := minusOf(columns, before.Columns)
	taker, takes := minusOf(columns, after.Columns)
	if !had || !takes || dropped.ID == taker.ID {
		return nil
	}
	held, err := c.Q.EntriesOfTable(c.Ctx, after.ID)
	if err != nil {
		return err
	}
	for _, entry := range held {
		given := Request{Movement: structure.MovementType(entry.Movement)}
		if err := given.ColumnValues.UnmarshalJSON([]byte(entry.ColumnValues)); err != nil {
			return err
		}
		if !given.setsOn(dropped, paysOut) {
			continue
		}
		moved := given.minusMoved(dropped, taker, paysOut)
		handed := entry
		handed.Movement, handed.ColumnValues = int64(moved.Movement), moved.ColumnValues.KeptText()
		if err := saveEntry(c, entry, handed); err != nil {
			return err
		}
	}
	return nil
}

// minusOf is the minus column of columns ticks takes, and whether it takes one.
func minusOf(columns []structure.Column, ticks []structure.Ticked) (structure.Column, bool) {
	for _, column := range columns {
		if column.Holds.IsMinus() && slices.ContainsFunc(ticks, func(tick structure.Ticked) bool { return tick.ColumnID == column.ID }) {
			return column, true
		}
	}
	return structure.Column{}, false
}

// refuseUnticking refuses minusCounted (409) for a minus column the table ticked before and no longer does while its entries count it (redix-api
// findings row 517 R10): handOver has moved them when another took its place.
func refuseUnticking(c changes.Change, before, after structure.Table) error {
	for _, tick := range before.Columns {
		if slices.ContainsFunc(after.Columns, func(kept structure.Ticked) bool { return kept.ColumnID == tick.ColumnID }) {
			continue
		}
		if err := refuseCounted(c, tick.ColumnID, after.ID); err != nil {
			return err
		}
	}
	return nil
}

// refuseCounted refuses minusCounted (409), with how many, while entries not removed set the minus column columnID on, of tableID alone when it is
// given (findings row 517 R10), as the column leaves a table or the project: nothing would show why their amounts are below zero.
func refuseCounted(c changes.Change, columnID, tableID uuid.UUID) error {
	column, _, err := structure.ColumnIn(c, columnID)
	if err != nil || !column.Holds.IsMinus() {
		return err
	}
	use, err := UseOf(c, columnID, tableID)
	if err != nil {
		return err
	}
	if use.Counting > 0 {
		return changes.RefuseOver(http.StatusConflict, minusCounted, "counting", strconv.Itoa(use.Counting))
	}
	return nil
}

// DeleteColumn takes columnID off every table ticking it and removes it, as structure.RemoveColumn does, with its values on the entries, each with
// its History line (R7, D2, redix-api #196 G3): the rule both doors call, the app's route and the web's Columns.
// NotFound for a column not the project's; fixedColumn (409) for a fixed one; minusCounted (409) while entries count it (findings row 517 R10).
func DeleteColumn(c changes.Change, columnID uuid.UUID) error {
	if err := refuseCounted(c, columnID, uuid.Nil); err != nil {
		return err
	}
	held, err := c.Q.EntriesTicking(c.Ctx, columnID)
	if err != nil {
		return err
	}
	if _, err := structure.RemoveColumn(c, columnID); err != nil {
		return err
	}
	return keepAskedValues(c, held)
}

// keepAskedValues takes off each of held the values no column of its table asks anymore, one line of History for each entry changed.
func keepAskedValues(c changes.Change, held []store.Entry) error {
	columns, err := structure.ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return err
	}
	places, err := c.Q.EntryTablesOf(c.Ctx, entriesNamed(held))
	if err != nil {
		return err
	}
	tableOf := map[uuid.UUID]uuid.UUID{}
	for _, place := range places {
		tableOf[place.EntryID] = place.TableID
	}
	for _, before := range held {
		asked := map[string]bool{}
		for _, column := range columns[tableOf[before.ID]] {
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

// saveEntry saves entry as after with its line of History, when something changed.
func saveEntry(c changes.Change, before, after store.Entry) error {
	return c.SaveAs(history.Update, "Entries", after.ID, fields(before), fields(after), func() error {
		return c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after))
	})
}

// ColumnUse is how many tables tick a column and how many of their entries hold a value of it, which the question before unticking or removing it
// names (R7, redix-api #196 G1, G3), and how many of those not removed set it on, whose amounts are below zero by it (findings row 517 R10).
type ColumnUse struct {
	Tables   int `json:"tables"`
	Entries  int `json:"entries"`
	Counting int `json:"counting"`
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
		if entry.Status != ledger.Removed && given.setsOn(column, paysOut(known.itemOf(entry))) {
			use.Counting++
		}
	}
	return use, nil
}

// tablesTicking is how many tables of the change's project tick columnID.
func tablesTicking(c changes.Change, columnID uuid.UUID) (int, error) {
	items, err := structure.ItemsOf(c.Ctx, c.Q, c.ProjectID, "")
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
