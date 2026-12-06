// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/google/uuid"
)

// The structure as a project's lists show it: its lines, their items and each item's tables (UC-012, redix-api #148).

// LineView is a line as the app shows it, and the web's item choices (redix-api #170): a main category, or an item standing alone, whose line has
// its own id and name and holds it alone (redix-api #193 R19).
type LineView struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	IsRevenue   bool       `json:"isRevenue"`
	IsActive    bool       `json:"isActive"`
	StandsAlone bool       `json:"standsAlone"`
	Items       []ItemView `json:"items"`
}

// ItemView is an item as the app shows it (ItemView), with its tables in order.
type ItemView struct {
	ID                    uuid.UUID   `json:"id"`
	Name                  string      `json:"name"`
	Type                  ItemType    `json:"type"`
	IsActive              bool        `json:"isActive"`
	Tables                []TableView `json:"tables"`
	ShowsTablePercentages bool        `json:"showsTablePercentages"`
}

// TableView is one of an item's tables, under the name it shows, with the columns it ticks, in the project's order (redix-api #196 R3).
type TableView struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Kind    TableKind `json:"kind"`
	Columns []Ticked  `json:"columns"`
}

// ViewOf is itemID as the app shows it, with its main category's name, "" for one standing alone; found false for an item projectID does not hold
// (BR-33). The error is the database's.
func ViewOf(ctx context.Context, read *store.Queries, projectID, itemID uuid.UUID) (view ItemView, category string, found bool, err error) {
	lines, err := Lines(ctx, read, projectID)
	_, item, found := LineOfItem(lines, itemID)
	return ItemViewOf(item), CategoryName(lines, itemID), found, err
}

// ItemViewOf is item as the app shows it.
func ItemViewOf(item Item) ItemView {
	view := ItemView{ID: item.ID, Name: item.Name, Type: ItemType(item.Type), IsActive: item.IsActive, ShowsTablePercentages: item.ShowsTablePercentages}
	for _, table := range item.Tables {
		view.Tables = append(view.Tables, TableView{table.ID, table.Title, table.Kind, table.Columns})
	}
	return view
}

// ListOf is projectID's lines with every item, in the order of the periodic report, as list answers them: the rule both doors call, the app's
// route and the web's Categories and items (redix-api #174). The error is the database's.
func ListOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]LineView, error) {
	lines, err := Lines(ctx, read, projectID)
	var views []LineView
	for _, line := range lines {
		view := LineView{ID: line.ID, Name: line.Name, IsRevenue: line.IsRevenue, IsActive: line.IsActive, StandsAlone: line.StandsAlone}
		for _, item := range line.Items {
			view.Items = append(view.Items, ItemViewOf(item))
		}
		views = append(views, view)
	}
	return views, err
}

// OfferedOf is the active items of itemType in projectID's active lines, a line with none left out, as offered answers them: the rule both doors call,
// the app's route and the web's item choices (redix-api #170). The error is the database's.
func OfferedOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, itemType ItemType) ([]LineView, error) {
	views, err := ListOf(ctx, read, projectID)
	var offering []LineView
	for _, view := range views {
		view.Items = slices.DeleteFunc(view.Items, func(item ItemView) bool { return !item.IsActive || item.Type != itemType })
		if view.IsActive && len(view.Items) > 0 {
			offering = append(offering, view)
		}
	}
	return offering, err
}

// Offers says whether itemID is among projectID's items OfferedOf itemType (ProjectStructure.OfferedItemAsync, AC-05.3, AC-38.1). The error is the
// database's.
func Offers(ctx context.Context, read *store.Queries, projectID, itemID uuid.UUID, itemType ItemType) (bool, error) {
	offering, err := OfferedOf(ctx, read, projectID, itemType)
	return slices.ContainsFunc(offering, func(view LineView) bool {
		return slices.ContainsFunc(view.Items, func(item ItemView) bool { return item.ID == itemID })
	}), err
}
