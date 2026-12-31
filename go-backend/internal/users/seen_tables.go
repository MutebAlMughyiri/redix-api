// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
)

// areTables says whether every one of tableIDs is a table of the change's project, asked in one query however many (#106, #184, redix-api
// #160 B8).
func areTables(c changes.Change, tableIDs []uuid.UUID) (bool, error) {
	found, err := c.Q.TablesInProject(c.Ctx, store.TablesInProjectParams{Tables: db.IDList(tableIDs), ProjectID: c.ProjectID})
	return db.AllFound(tableIDs, found), err
}

// unsee unticks tableID, a table of the change's project its callers checked, for userID: they no longer see its entries nor count them (#106,
// #184); one already unticked changes nothing.
func unsee(c changes.Change, userID, tableID uuid.UUID) error {
	row := store.UntickedTable{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, UserID: userID, TableID: tableID}
	held, err := c.Q.UntickedTableOf(c.Ctx, store.UntickedTableOfParams{ProjectID: c.ProjectID, UserID: userID, TableID: tableID})
	if err != nil || len(held) > 0 {
		return err
	}
	if err := c.Q.UntickTable(c.Ctx, store.UntickTableParams(row)); err != nil {
		return err
	}
	return record(c, historyaction.Take, history.Change{Table: "UntickedTables", RecordID: row.ID, ProjectID: c.ProjectID, After: untickedFields(row)})
}

// see ticks tableID for userID again in the change's project, as every table is until unticked (#106 D1).
func see(c changes.Change, userID, tableID uuid.UUID) error {
	held, err := c.Q.UntickedTableOf(c.Ctx, store.UntickedTableOfParams{ProjectID: c.ProjectID, UserID: userID, TableID: tableID})
	if err != nil || len(held) == 0 {
		return err
	}
	if err := c.Q.TickTable(c.Ctx, held[0].ID); err != nil {
		return err
	}
	return record(c, historyaction.Give, history.Change{Table: "UntickedTables", RecordID: held[0].ID, ProjectID: c.ProjectID, Before: untickedFields(held[0])})
}

func untickedFields(row store.UntickedTable) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID, "TableId": row.TableID}
}

// SeeTables ticks tableIDs for userID in the change's project when seen, or unticks them, as seeTables does: the rule both doors call, the app's
// route and the web's Users (redix-api #173). NotFound when they are not in it, or for a table the project does not hold (#184), and
// then nothing changes.
func SeeTables(c changes.Change, userID uuid.UUID, seen bool, tableIDs []uuid.UUID) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	known, err := areTables(c, tableIDs)
	if err != nil {
		return err
	}
	if !known {
		return changes.NotFound
	}
	apply := unsee
	if seen {
		apply = see
	}
	for _, tableID := range tableIDs {
		if err := apply(c, userID, tableID); err != nil {
			return err
		}
	}
	return nil
}
