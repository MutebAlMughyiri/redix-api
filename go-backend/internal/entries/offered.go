// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"errors"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// The tables an entry may be recorded on, an item's tables, and the tables a person's sight ticks (redix-api #106, #148).

// offered is every table of the project whoever holds the permissions in held may enter into, in the order of the report (EntryTable.OfferedAsync):
// each active category's items, each with its tables in the order its sheet prints them. An expense item's groups and active contracts are offered to
// whoever records entries; a revenue item's groups and a capital item's partners to whoever moves money (BR-30, redix-api #109).
func offered(c changes.Change, held access.Access) ([]table, error) {
	q, ctx, projectID := c.Q, c.Ctx, c.ProjectID
	categories, err := q.CategoriesOf(ctx, projectID)
	if err != nil {
		return nil, err
	}
	items, err := q.ItemsOf(ctx, projectID)
	if err != nil {
		return nil, err
	}
	subgroups, err := q.SubgroupsOf(ctx, projectID)
	if err != nil {
		return nil, err
	}
	columns, err := q.ColumnsOf(ctx, projectID)
	if err != nil {
		return nil, err
	}
	offeredContracts, err := q.OfferedContracts(ctx, projectID)
	if err != nil {
		return nil, err
	}
	partners, err := q.PartnersOf(ctx, projectID)
	if err != nil {
		return nil, err
	}
	records, moves := held.Holds(projectID, access.RecordEntries), held.Holds(projectID, access.MoveMoney)
	var tables []table
	for _, category := range categories {
		if !category.IsActive {
			continue
		}
		for _, item := range items {
			if item.CategoryID != category.ID || !item.IsActive {
				continue
			}
			tables = append(tables, tablesOf(category, item, subgroups, columns, offeredContracts, partners, records, moves)...)
		}
	}
	// A table unticked for the person is never offered: Add entry's picker and recording both read here (#106 R10).
	return slices.DeleteFunc(tables, func(t table) bool { return !held.Sees(c.ProjectID, t.id) }), nil
}

// isGeneral says whether subgroup is its item's general table, the one group without a name, which its table names after the item (AC-46.8):
// the one place that says so (findings row 360).
func isGeneral(subgroup store.Subgroup) bool { return subgroup.Name == "" }

// asked is those of columns, the item itemID's, that an entry of form f is asked: not hidden (BR-21) and its form's own - the one rule Record's
// tables and Submit's missing columns read (findings row 360).
func asked(columns []store.ItemColumn, itemID uuid.UUID, f form) []store.ItemColumn {
	var kept []store.ItemColumn
	for _, column := range columns {
		if column.ItemID == itemID && !column.IsHidden && f.asks(column.Key) {
			kept = append(kept, column)
		}
	}
	return kept
}

func tablesOf(category store.Category, item store.Item, subgroups []store.Subgroup, columns []store.ItemColumn, offeredContracts []store.OfferedContractsRow,
	partners []store.Partner, records, moves bool) []table {
	itemType := structure.ItemType(item.Type)
	var own []store.Subgroup
	general := uuid.Nil
	for _, subgroup := range subgroups {
		if subgroup.ItemID == item.ID {
			own = append(own, subgroup)
			if isGeneral(subgroup) {
				general = subgroup.ID
			}
		}
	}
	shaped := func(id uuid.UUID, name string, kind, place int64, f form) table {
		return table{category: category, item: item, id: id, name: name, kind: kind, place: place, form: f, columns: asked(columns, item.ID, f)}
	}
	group := func(subgroup store.Subgroup, f form) table {
		if isGeneral(subgroup) {
			return shaped(subgroup.ID, item.Name, generalTable, subgroup.SortOrder, f)
		}
		return shaped(subgroup.ID, subgroup.Name, subgroupTable, subgroup.SortOrder, f)
	}
	var tables []table
	if records && itemType.OfferedFor(structure.Purchases) {
		for _, subgroup := range own {
			tables = append(tables, group(subgroup, purchaseForm{subgroup: subgroup}))
		}
	}
	if records && itemType.OfferedFor(structure.ContractorPayments) {
		for _, row := range offeredContracts {
			if row.ItemID == item.ID {
				contract := store.Contract{ID: row.ID, ProjectID: row.ProjectID, ItemID: row.ItemID, SortOrder: row.SortOrder, SupplierID: row.SupplierID, Value: row.Value,
					IsOpenValue: row.IsOpenValue, UnitPrice: row.UnitPrice, Quantity: row.Quantity, Notes: row.Notes, IsActive: row.IsActive}
				tables = append(tables, shaped(row.ID, row.Contractor, contractTable, row.SortOrder, contractForm{contract: contract, general: general}))
			}
		}
	}
	if moves && itemType.OfferedFor(structure.OtherRevenue) {
		for _, subgroup := range own {
			tables = append(tables, group(subgroup, revenueForm{subgroup: subgroup}))
		}
	}
	if moves && itemType.OfferedFor(structure.Capital) {
		for _, partner := range partners {
			if !partner.IsDeleted {
				tables = append(tables, shaped(partner.ID, partner.Name, partnerTable, partner.SortOrder, partnerForm{partner: partner}))
			}
		}
	}
	slices.SortStableFunc(tables, func(a, b table) int { return int(a.place - b.place) })
	return tables
}

// OfferedTable is part of what GET /projects/{projectId}/entry-tables (UC-012) answers.
type OfferedTable struct {
	ID         uuid.UUID `json:"id"`
	Kind       named     `json:"kind"`
	Name       string    `json:"name"`
	ColumnKeys []string  `json:"columnKeys"`
}

// OfferedItem is part of what GET /projects/{projectId}/entry-tables (UC-012) answers.
type OfferedItem struct {
	ID        uuid.UUID      `json:"id"`
	Name      string         `json:"name"`
	Tables    []OfferedTable `json:"tables"`
	IsRevenue bool           `json:"isRevenue"`
}

// OfferedCategory is part of what GET /projects/{projectId}/entry-tables (UC-012) answers.
type OfferedCategory struct {
	ID    uuid.UUID     `json:"id"`
	Name  string        `json:"name"`
	Items []OfferedItem `json:"items"`
}

// Offered is every table of c's project whoever holds the permissions in held may enter into, as entryTables answers them: the rule both doors call,
// the app's route and the web's Add entry (redix-api #166). The error is the database's.
func Offered(c changes.Change, held access.Access) ([]OfferedCategory, error) {
	tables, err := offered(c, held)
	if err != nil {
		return nil, err
	}
	var views []OfferedCategory
	for _, t := range tables {
		if len(views) == 0 || views[len(views)-1].ID != t.category.ID {
			views = append(views, OfferedCategory{ID: t.category.ID, Name: t.category.Name})
		}
		category := &views[len(views)-1]
		if len(category.Items) == 0 || category.Items[len(category.Items)-1].ID != t.item.ID {
			category.Items = append(category.Items, OfferedItem{ID: t.item.ID, Name: t.item.Name, IsRevenue: t.isRevenue()})
		}
		item := &category.Items[len(category.Items)-1]
		var keys []string
		for _, column := range t.columns {
			keys = append(keys, column.Key)
		}
		item.Tables = append(item.Tables, OfferedTable{ID: t.id, Kind: named{t.kind, tableKinds}, Name: t.name, ColumnKeys: keys})
	}
	return views, nil
}

// ItemTableView is one of an item's tables as the app's Tables lists it, and the web's: its kind, name and how many approved entries it holds.
type ItemTableView struct {
	ID    uuid.UUID `json:"id"`
	Kind  named     `json:"kind"`
	Name  string    `json:"name"`
	Count int       `json:"count"`
	place int64
}

// ItemTablesOf is itemID's tables in the change's project for whoever holds the permissions in held, in the order its sheet prints them, as
// itemTables answers them: the rule both doors call, the app's route and the web's Tables (redix-api #174). changes.NotFound for an item the project
// does not hold; any other error is the database's.
func ItemTablesOf(c changes.Change, itemID uuid.UUID, held access.Access) ([]ItemTableView, error) {
	item, err := changes.Found(c.Q.ItemOf(c.Ctx, store.ItemOfParams{ID: itemID, ProjectID: c.ProjectID}))
	if err != nil {
		return nil, err
	}
	counted, err := c.Q.ApprovedEntriesByTable(c.Ctx, store.ApprovedEntriesByTableParams{ProjectID: c.ProjectID, Approved: ledger.Approved})
	subgroups, subgroupsErr := c.Q.SubgroupsOfItem(c.Ctx, item.ID)
	contractRows, contractsErr := c.Q.ContractsOf(c.Ctx, c.ProjectID)
	partners, partnersErr := c.Q.PartnersInItem(c.Ctx, item.ID)
	if err := errors.Join(err, subgroupsErr, contractsErr, partnersErr); err != nil {
		return nil, err
	}
	counts := map[uuid.UUID]int{}
	for _, row := range counted {
		counts[row.TableID] += int(row.Entries)
	}
	var views []ItemTableView
	if item.Type != int64(structure.Capital) {
		for _, subgroup := range subgroups {
			kind, name := subgroupTable, subgroup.Name
			if isGeneral(subgroup) {
				kind, name = generalTable, item.Name
			}
			views = append(views, ItemTableView{ID: subgroup.ID, Kind: named{kind, tableKinds}, Name: name, place: subgroup.SortOrder})
		}
	}
	for _, contract := range contractRows {
		if contract.ItemID == item.ID {
			views = append(views, ItemTableView{ID: contract.ID, Kind: named{contractTable, tableKinds}, Name: contract.SupplierName, place: contract.SortOrder})
		}
	}
	for _, partner := range partners {
		if !partner.IsDeleted {
			views = append(views, ItemTableView{ID: partner.ID, Kind: named{partnerTable, tableKinds}, Name: partner.Name, place: partner.SortOrder})
		}
	}
	views = slices.DeleteFunc(views, func(view ItemTableView) bool { return !held.Sees(c.ProjectID, view.ID) })
	slices.SortStableFunc(views, func(a, b ItemTableView) int { return int(a.place - b.place) })
	for i := range views {
		views[i].Count = counts[views[i].ID]
	}
	return views, nil
}

// SightTablesOf is projectID's tables as «الجداول» ticks them for whoever holds the permissions in held, as sightTables answers them: the rule both
// doors call, the app's route and the web's New user and Permissions (redix-api #173). The error is the database's.
func SightTablesOf(ctx context.Context, q *store.Queries, projectID uuid.UUID, held access.Access) ([]OfferedCategory, error) {
	categories, err := q.CategoriesOf(ctx, projectID)
	items, itemsErr := q.ItemsOf(ctx, projectID)
	subgroups, subgroupsErr := q.SubgroupsOf(ctx, projectID)
	projectContracts, contractsErr := q.ContractsOf(ctx, projectID)
	projectPartners, partnersErr := q.PartnersOf(ctx, projectID)
	if err := errors.Join(err, itemsErr, subgroupsErr, contractsErr, partnersErr); err != nil {
		return nil, err
	}
	listed := func(id uuid.UUID) bool {
		return held.Sees(projectID, id) || held.Holds(projectID, access.ManageUsers)
	}
	var views []OfferedCategory
	for _, category := range categories {
		view := OfferedCategory{ID: category.ID, Name: category.Name}
		for _, item := range items {
			if item.CategoryID != category.ID {
				continue
			}
			var placed []ItemTableView
			for _, partner := range projectPartners {
				if item.Type == int64(structure.Capital) && !partner.IsDeleted {
					placed = append(placed, ItemTableView{ID: partner.ID, Kind: named{partnerTable, tableKinds}, Name: partner.Name, place: partner.SortOrder})
				}
			}
			for _, subgroup := range subgroups {
				if subgroup.ItemID == item.ID {
					kind, name := subgroupTable, subgroup.Name
					if isGeneral(subgroup) {
						kind, name = generalTable, item.Name
					}
					placed = append(placed, ItemTableView{ID: subgroup.ID, Kind: named{kind, tableKinds}, Name: name, place: subgroup.SortOrder})
				}
			}
			for _, contract := range projectContracts {
				if contract.ItemID == item.ID {
					placed = append(placed, ItemTableView{ID: contract.ID, Kind: named{contractTable, tableKinds}, Name: contract.SupplierName, place: contract.SortOrder})
				}
			}
			slices.SortStableFunc(placed, func(a, b ItemTableView) int { return int(a.place - b.place) })
			shown := OfferedItem{ID: item.ID, Name: item.Name, IsRevenue: structure.ItemType(item.Type).IsRevenue()}
			for _, table := range placed {
				if listed(table.ID) {
					shown.Tables = append(shown.Tables, OfferedTable{ID: table.ID, Kind: table.Kind, Name: table.Name})
				}
			}
			if len(shown.Tables) > 0 {
				view.Items = append(view.Items, shown)
			}
		}
		if len(view.Items) > 0 {
			views = append(views, view)
		}
	}
	return views, nil
}
