// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// What an entry is asked and what its table prints, from the columns its item points at (R15), and what removing a column takes off the entries
// (redix-api #193 R7, D2).

// shownIn is the columns, of every set's, a table of item's entries of kind shows: its contracts' set for a contractor payment, its tables' for any
// other, which is in no contract.
func shownIn(columns structure.Columns, item structure.Item, kind int64) []structure.Column {
	if kind == ledger.ContractorPayment {
		return columns[item.ContractsSetID]
	}
	return without(columns[item.SetID], structure.Agreement)
}

// askedIn is the columns of shownIn an entry is asked: all but a contractor payment's supplier, which is its contract's contractor (G9).
func askedIn(columns structure.Columns, item structure.Item, kind int64) []structure.Column {
	shown := shownIn(columns, item, kind)
	if kind == ledger.ContractorPayment {
		return without(shown, structure.Supplier)
	}
	return shown
}

func without(columns []structure.Column, what structure.Holds) []structure.Column {
	return slices.DeleteFunc(slices.Clone(columns), func(column structure.Column) bool { return column.Holds == what })
}

// DeleteColumn deletes columnID of setID with its values on the entries of every item using the set, as deleteColumn does: the rule both doors call,
// the app's route and the web's Delete column (redix-api #174). What an entry keeps in its own place - its account, its supplier, its file - stays
// on it (D2). NotFound for a column not the project's; fixedColumn (409) for the date or the amount.
func DeleteColumn(c changes.Change, setID, columnID uuid.UUID) error {
	column, err := structure.RemoveColumn(c, setID, columnID)
	if err != nil || !column.Holds.IsValue() {
		return err
	}
	held, err := c.Q.EntriesOfSet(c.Ctx, setID)
	if err != nil {
		return err
	}
	for _, before := range held {
		after, has, err := withoutValue(before, column.Key)
		if err == nil && has {
			err = saveEntry(c, before, after)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// withoutValue is entry without the value it keeps under key, and whether it keeps one.
func withoutValue(entry store.Entry, key string) (store.Entry, bool, error) {
	var values web.Ordered
	if err := values.UnmarshalJSON([]byte(entry.ColumnValues)); err != nil {
		return entry, false, err
	}
	_, has := values.Values[key]
	values.Keys = slices.DeleteFunc(values.Keys, func(one string) bool { return one == key })
	entry.ColumnValues = values.KeptText()
	return entry, has, nil
}

// saveEntry saves entry as after with its line of History.
func saveEntry(c changes.Change, before, after store.Entry) error {
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return err
	}
	was, is := history.Changed(fields(before), fields(after))
	return c.Record(history.Update, "Entries", after.ID, was, is)
}

// ColumnUse is how many items use a column's set and how many of their entries hold a value of the column, which the question before removing it
// names (R7).
type ColumnUse struct {
	Items   int `json:"items"`
	Entries int `json:"entries"`
}

// UseOf is the use of columnID of setID, as columnUse answers it: the rule both doors call. changes.NotFound for a column not the project's.
func UseOf(c changes.Change, setID, columnID uuid.UUID) (ColumnUse, error) {
	column, err := structure.ColumnOf(c, setID, columnID)
	if err != nil {
		return ColumnUse{}, err
	}
	items, err := structure.ItemsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return ColumnUse{}, err
	}
	var use ColumnUse
	for _, item := range items {
		if item.SetID == setID || item.ContractsSetID == setID {
			use.Items++
		}
	}
	held, err := c.Q.EntriesOfSet(c.Ctx, setID)
	if err != nil {
		return ColumnUse{}, err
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

// columnUse answers GET .../column-sets/{setId}/columns/{columnId}/use with how many items use the column's set and how many entries hold it.
func (s Routes) columnUse(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}
	use, err := UseOf(c, web.ID(r, "setId"), web.ID(r, "columnId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, use)
	}
}

// deleteColumn deletes a column of a set and its values on the entries of every item using it (R7). fixedColumn (409) for the date or the amount,
// which every set keeps (BR-20).
func (s Routes) deleteColumn(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.writer.Done(w, r, caller, func(c changes.Change) error { return DeleteColumn(c, web.ID(r, "setId"), web.ID(r, "columnId")) })
}
