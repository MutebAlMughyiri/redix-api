// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// A deleted column takes its values off the entries of its item (redix-api #111 R6, Q3, Q4): the column goes from the structure at once, after
// the one warning that names how many entries hold a value of it, and each of those entries loses the value with its History line, which keeps
// the value as it was (R13, AC-21.1).

// DeleteItemColumn deletes columnID of itemID and its values on the item's entries, as deleteOfItem does: the rule both doors call, the app's
// route and the web's Delete column (redix-api #174). NotFound for a column not the project's; coreColumn (409) for a core one.
func DeleteItemColumn(c changes.Change, itemID, columnID uuid.UUID) error {
	removed, err := structure.RemoveItemColumn(c, itemID, columnID)
	if err != nil {
		return err
	}
	return dropValuesOf(c, removed)
}

// DeleteTemplateColumn deletes columnID of the template of itemType and, when applyToAll, the column of its key on every item of that type with
// its values (AC-41.3), as deleteOfTemplate does: the rule both doors call. NotFound for no such column; coreColumn (409) for a core one.
func DeleteTemplateColumn(c changes.Change, itemType structure.ItemType, columnID uuid.UUID, applyToAll bool) error {
	removed, err := structure.RemoveTemplateColumn(c, itemType, columnID, applyToAll)
	if err != nil {
		return err
	}
	for _, column := range removed {
		if err := dropValuesOf(c, column); err != nil {
			return err
		}
	}
	return nil
}

// dropValuesOf takes column's value off every entry of its item that holds one, each with its History line.
func dropValuesOf(c changes.Change, column store.ItemColumn) error {
	held, err := c.Q.EntriesHoldingColumn(c.Ctx, store.EntriesHoldingColumnParams{ItemID: column.ItemID, Key: column.Key})
	if err != nil {
		return err
	}
	for _, before := range held {
		var values web.Ordered
		if err := values.UnmarshalJSON([]byte(before.ColumnValues)); err != nil {
			return err
		}
		values.Keys = slices.DeleteFunc(values.Keys, func(key string) bool { return key == column.Key })
		after := before
		after.ColumnValues = values.KeptText()
		if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
			return err
		}
		was, is := history.Changed(fields(before), fields(after))
		if err := c.Record(history.Update, "Entries", after.ID, was, is); err != nil {
			return err
		}
	}
	return nil
}

// ValuesCount is how many entries of the change's item itemID hold a value of columnID, which the warning before deleting it names (redix-api
// #111 R6): the rule both doors call. changes.NotFound for a column not the project's.
func ValuesCount(c changes.Change, itemID, columnID uuid.UUID) (int, error) {
	column, err := structure.ItemColumnOf(c, itemID, columnID)
	if err != nil {
		return 0, err
	}
	held, err := c.Q.EntriesHoldingColumn(c.Ctx, store.EntriesHoldingColumnParams{ItemID: column.ItemID, Key: column.Key})
	return len(held), err
}

// valuesCount answers GET .../items/{itemId}/columns/{columnId}/values-count with how many entries hold a value of the column: {"entries": n}.
func (s Routes) valuesCount(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}
	count, err := ValuesCount(c, web.ID(r, "itemId"), web.ID(r, "columnId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, map[string]int{"entries": count})
	}
}

// deleteOfItem deletes a column of one item and its values on the item's entries (redix-api #111 R6). coreColumn (409) for a core column, which
// is never deleted (BR-20).
func (s Routes) deleteOfItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.writer.Done(w, r, caller, func(c changes.Change) error { return DeleteItemColumn(c, web.ID(r, "itemId"), web.ID(r, "columnId")) })
}

// deleteOfTemplate deletes a column of the default template, so new items no longer start with it. With applyToAllItems - sent in the query,
// since a DELETE carries no content (redix-api #98) - it deletes it on every existing item of this type too, with its values (AC-41.3).
// coreColumn (409) for a core column.
func (s Routes) deleteOfTemplate(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	itemType, ok := structure.ItemTypeOf(w, r)
	if !ok {
		return
	}
	applyToAllItems, given := boolean(r.URL.Query().Get("applyToAllItems"))
	if !given {
		problem.Status(w, r, http.StatusBadRequest)
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		return DeleteTemplateColumn(c, itemType, web.ID(r, "columnId"), applyToAllItems)
	})
}

// boolean is a query value as bool.TryParse read it: true or false in any case; false and false for anything else or nothing.
func boolean(value string) (bool, bool) {
	value = strings.TrimSpace(value)
	return strings.EqualFold(value, "true"), strings.EqualFold(value, "true") || strings.EqualFold(value, "false")
}
