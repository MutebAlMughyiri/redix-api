// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// The tables an entry may be recorded on, an item's tables, and the tables a person's sight ticks (redix-api #106, #148).

// offered is every table of the project whoever holds the permissions c carries may enter into, in the order of the report:
// each active line's items, each with its tables in the order its sheet prints them. An expense item's named tables and active contracts are offered
// to whoever records expenses; a revenue item's tables to whoever records revenue (BR-30, redix-api #109, #208 R3), «المبيعات»'s among them (#229 G7);
// «رأس المال»'s and «توزيعات الأرباح»'s to whoever records the partners' equity (redix-api #226 D9), as recordedWith says. A table unticked for the person is never offered: Add entry's picker and
// recording both read here (#106 R10).
func offered(c changes.Change) ([]table, error) {
	columns, err := structure.ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return nil, err
	}
	return tablesOf(c.Ctx, c.Q, c.ProjectID, c.Language, columns, func(t table) bool {
		return c.Access.Holds(c.ProjectID, recordedWith(t.entryKind())) && t.line.IsActive && t.item.IsActive && t.IsActive && c.Access.Sees(c.ProjectID, t.ID)
	})
}

// tablesOf is the tables of projectID's items keep keeps, in the order of the report, each with the columns of columns its entry is asked, a built-in
// item named in language (findings row 662). The error is the database's.
func tablesOf(ctx context.Context, q *store.Queries, projectID uuid.UUID, language string, columns structure.Columns, keep func(table) bool) ([]table, error) {
	lines, err := structure.Lines(ctx, q, projectID, language)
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

// OfferedItem is part of what GET /projects/{projectId}/entry-tables (UC-012) answers, with its side, which says the accounts its entry is offered
// (redix-api #226 G6), its name in the caller's language, a built-in item's included (#226 G2, findings rows 659, 662 and 667), and which built-in
// item it is, which a side's «إضافة قيد» leaves to the item's own page (#229 G14).
type OfferedItem struct {
	ID      uuid.UUID         `json:"id"`
	Name    string            `json:"name"`
	Tables  []OfferedTable    `json:"tables"`
	Side    structure.Side    `json:"side"`
	BuiltIn structure.BuiltIn `json:"builtIn"`
}

// OfferedLine is part of what GET /projects/{projectId}/entry-tables (UC-012) answers: a main category, or an item standing alone, whose line has its
// own id and name and holds it alone.
type OfferedLine struct {
	ID          uuid.UUID     `json:"id"`
	Name        string        `json:"name"`
	StandsAlone bool          `json:"standsAlone"`
	Items       []OfferedItem `json:"items"`
}

// Offered is every table of c's project whoever holds the permissions c carries may enter into, as entryTables answers them: the rule both doors call,
// the app's route and the web's Add entry (redix-api #166). The error is the database's.
func Offered(c changes.Change) ([]OfferedLine, error) {
	tables, err := offered(c)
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
			line.Items = append(line.Items, OfferedItem{ID: t.item.ID, Name: t.item.Name, Side: structure.Side(t.item.Side), BuiltIn: structure.BuiltIn(t.item.BuiltIn)})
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

// ItemTablesOf is itemID's tables in the change's project for whoever holds the permissions it carries, in the order its sheet prints them, as
// itemTables answers them: the rule both doors call, the app's route and the web's Tables (redix-api #174). changes.NotFound for an item the project
// does not hold; any other error is the database's.
func ItemTablesOf(c changes.Change, itemID uuid.UUID) ([]ItemTableView, error) {
	item, err := structure.ItemIn(c, itemID)
	if err != nil {
		return nil, err
	}
	tables := make([]uuid.UUID, 0, len(item.Tables))
	for _, table := range item.Tables {
		tables = append(tables, table.ID)
	}
	counted, err := c.Q.ApprovedEntriesByTable(c.Ctx, store.ApprovedEntriesByTableParams{Tables: db.IDList(tables), Approved: ledger.Approved})
	agreed, agreedErr := contracts.List(c.Ctx, c.Q, c.ProjectID)
	if err := errors.Join(err, agreedErr); err != nil {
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
		if c.Access.Sees(c.ProjectID, view.ID) {
			views = append(views, ItemTableView{view, counts[view.ID], contractOf[view.ID]})
		}
	}
	return views, nil
}

// SightTablesOf is projectID's tables as «الجداول» ticks them for whoever holds the permissions in held, as sightTables answers them: the rule both
// doors call, the app's route and the web's New user and Permissions (redix-api #173). The error is the database's.
func SightTablesOf(ctx context.Context, q *store.Queries, projectID uuid.UUID, held access.Access, language string) ([]OfferedLine, error) {
	tables, err := tablesOf(ctx, q, projectID, language, structure.Columns{}, func(t table) bool {
		return held.Sees(projectID, t.ID) || held.Holds(projectID, access.TickTables)
	})
	return linesOf(tables), err
}
