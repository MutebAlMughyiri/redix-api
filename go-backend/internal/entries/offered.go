// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"errors"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// The tables an entry may be recorded on, an item's tables, and the tables a person's sight ticks (redix-api #106, #148).

// offered is every table of the project whoever holds the permissions in held may enter into, in the order of the report (EntryTable.OfferedAsync):
// each active line's items, each with its tables in the order its sheet prints them. An expense item's named tables and active contracts are offered
// to whoever records entries; a revenue item's tables to whoever moves money (BR-30, redix-api #109). A table unticked for
// the person is never offered: Add entry's picker and recording both read here (#106 R10).
func offered(c changes.Change, held access.Access) ([]table, error) {
	columns, err := structure.ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return nil, err
	}
	records, moves := held.Holds(c.ProjectID, access.RecordEntries), held.Holds(c.ProjectID, access.MoveMoney)
	return tablesOf(c.Ctx, c.Q, c.ProjectID, columns, func(t table) bool {
		allowed := records
		if t.isRevenue() {
			allowed = moves
		}
		return allowed && t.line.IsActive && t.item.IsActive && t.IsActive && held.Sees(c.ProjectID, t.ID)
	})
}

// tablesOf is the tables of projectID's items keep keeps, in the order of the report, each with the columns of columns its entry is asked. The error is
// the database's.
func tablesOf(ctx context.Context, q *store.Queries, projectID uuid.UUID, columns structure.Columns, keep func(table) bool) ([]table, error) {
	lines, err := structure.Lines(ctx, q, projectID)
	var tables []table
	for _, line := range lines {
		for _, item := range line.Items {
			for _, one := range item.Tables {
				if t := (table{one, line, item, askedIn(columns, one)}); keep(t) {
					tables = append(tables, t)
				}
			}
		}
	}
	return tables, err
}

// OfferedTable is part of what GET /projects/{projectId}/entry-tables (UC-012) answers: the keys of the columns its entry is asked, and of those it
// must give, which the table says (redix-api #196 R8).
type OfferedTable struct {
	ID           uuid.UUID           `json:"id"`
	Kind         structure.TableKind `json:"kind"`
	Name         string              `json:"name"`
	ColumnKeys   []string            `json:"columnKeys"`
	RequiredKeys []string            `json:"requiredKeys"`
}

// OfferedItem is part of what GET /projects/{projectId}/entry-tables (UC-012) answers.
type OfferedItem struct {
	ID        uuid.UUID      `json:"id"`
	Name      string         `json:"name"`
	Tables    []OfferedTable `json:"tables"`
	IsRevenue bool           `json:"isRevenue"`
}

// OfferedLine is part of what GET /projects/{projectId}/entry-tables (UC-012) answers: a main category, or an item standing alone, whose line has its
// own id and name and holds it alone.
type OfferedLine struct {
	ID          uuid.UUID     `json:"id"`
	Name        string        `json:"name"`
	StandsAlone bool          `json:"standsAlone"`
	Items       []OfferedItem `json:"items"`
}

// Offered is every table of c's project whoever holds the permissions in held may enter into, as entryTables answers them: the rule both doors call,
// the app's route and the web's Add entry (redix-api #166). The error is the database's.
func Offered(c changes.Change, held access.Access) ([]OfferedLine, error) {
	tables, err := offered(c, held)
	return linesOf(tables), err
}

// linesOf is tables by their line and item, as a picker shows them.
func linesOf(tables []table) []OfferedLine {
	var views []OfferedLine
	for _, t := range tables {
		if len(views) == 0 || views[len(views)-1].ID != t.line.ID {
			views = append(views, OfferedLine{ID: t.line.ID, Name: t.line.Name, StandsAlone: t.line.StandsAlone})
		}
		line := &views[len(views)-1]
		if len(line.Items) == 0 || line.Items[len(line.Items)-1].ID != t.item.ID {
			line.Items = append(line.Items, OfferedItem{ID: t.item.ID, Name: t.item.Name, IsRevenue: t.isRevenue()})
		}
		item := &line.Items[len(line.Items)-1]
		offered := OfferedTable{ID: t.ID, Kind: t.Kind, Name: t.Title, ColumnKeys: []string{}, RequiredKeys: []string{}}
		for _, column := range t.columns {
			offered.ColumnKeys = append(offered.ColumnKeys, column.Key)
			if column.IsRequired {
				offered.RequiredKeys = append(offered.RequiredKeys, column.Key)
			}
		}
		item.Tables = append(item.Tables, offered)
	}
	return views
}

// ItemTableView is one of an item's tables as the app's Tables lists it, and the web's: its kind, name and the columns it ticks, how many approved entries it
// holds, and the contract it is, an empty one for any other.
type ItemTableView struct {
	structure.TableView
	Count    int64          `json:"count"`
	Contract contracts.View `json:"contract,omitzero"`
}

// ItemTablesOf is itemID's tables in the change's project for whoever holds the permissions in held, in the order its sheet prints them, as
// itemTables answers them: the rule both doors call, the app's route and the web's Tables (redix-api #174). changes.NotFound for an item the project
// does not hold; any other error is the database's.
func ItemTablesOf(c changes.Change, itemID uuid.UUID, held access.Access) ([]ItemTableView, error) {
	item, err := structure.ItemIn(c, itemID)
	counted, countedErr := c.Q.ApprovedEntriesByTable(c.Ctx, store.ApprovedEntriesByTableParams{ProjectID: c.ProjectID, Approved: ledger.Approved})
	agreed, agreedErr := contracts.List(c.Ctx, c.Q, c.ProjectID)
	if err := errors.Join(err, countedErr, agreedErr); err != nil {
		return nil, err
	}
	counts := map[uuid.UUID]int64{}
	for _, row := range counted {
		counts[row.TableID] = row.Entries
	}
	contractOf := map[uuid.UUID]contracts.View{}
	for _, contract := range agreed {
		contractOf[contract.ID] = contract
	}
	var views []ItemTableView
	for _, view := range structure.ItemViewOf(item).Tables {
		if held.Sees(c.ProjectID, view.ID) {
			views = append(views, ItemTableView{view, counts[view.ID], contractOf[view.ID]})
		}
	}
	return views, nil
}

// SightTablesOf is projectID's tables as «الجداول» ticks them for whoever holds the permissions in held, as sightTables answers them: the rule both
// doors call, the app's route and the web's New user and Permissions (redix-api #173). The error is the database's.
func SightTablesOf(ctx context.Context, q *store.Queries, projectID uuid.UUID, held access.Access) ([]OfferedLine, error) {
	tables, err := tablesOf(ctx, q, projectID, structure.Columns{}, func(t table) bool {
		return held.Sees(projectID, t.ID) || held.Holds(projectID, access.ManageUsers)
	})
	return linesOf(tables), err
}
