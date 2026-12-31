// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
)

// The structure as a project's lists show it: its lines, their items and each item's tables (UC-012, redix-api #148).

// LineView is a line as the app shows it, and the web's item choices (redix-api #170): a main category, or an item standing alone, whose line has
// its own id and name and holds it alone (redix-api #193 R19).
type LineView struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Side        Side       `json:"side"`
	IsActive    bool       `json:"isActive"`
	StandsAlone bool       `json:"standsAlone"`
	Items       []ItemView `json:"items"`
}

// ItemView is an item as the app shows it (ItemView), with its tables in order, and which built-in item it is (redix-api #226 D0).
type ItemView struct {
	ID       uuid.UUID   `json:"id"`
	Name     string      `json:"name"`
	Side     Side        `json:"side"`
	IsActive bool        `json:"isActive"`
	Tables   []TableView `json:"tables"`
	BuiltIn  BuiltIn     `json:"builtIn"`
}

// TableView is one of an item's tables, under the name it shows, with the columns it ticks, in the project's order (redix-api #196 R3), and for a
// partner's table in «توزيعات الأرباح» the capital table it is for (redix-api #226 D2).
type TableView struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	Kind           TableKind `json:"kind"`
	Columns        []Ticked  `json:"columns"`
	CapitalTableID uuid.UUID `json:"capitalTableId,omitzero"`
}

// ViewOf is itemID as the app shows it, a built-in one named in language as Lines names it, with its main category's name, "" for one standing
// alone; found false for an item projectID does not hold (BR-33). The error is the database's.
func ViewOf(ctx context.Context, read *store.Queries, projectID, itemID uuid.UUID, language string) (view ItemView, category string, found bool, err error) {
	lines, err := Lines(ctx, read, projectID, language)
	_, item, found := LineOfItem(lines, itemID)
	return ItemViewOf(item), CategoryName(lines, itemID), found, err
}

// ItemViewOf is item as the app shows it.
func ItemViewOf(item Item) ItemView {
	view := ItemView{ID: item.ID, Name: item.Name, Side: Side(item.Side), IsActive: item.IsActive, BuiltIn: BuiltIn(item.BuiltIn)}
	for _, table := range item.Tables {
		view.Tables = append(view.Tables, TableView{table.ID, table.Title, table.Kind, table.Columns, table.CapitalTableID})
	}
	return view
}

// ListOf is projectID's lines with every item, in the order of the periodic report, a built-in item named in language as Lines names it (findings
// row 662), as list answers them: the rule both doors call, the app's route and the web's Categories and items (redix-api #174). The error is the
// database's.
func ListOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, language string) ([]LineView, error) {
	lines, err := Lines(ctx, read, projectID, language)
	var views []LineView
	for _, line := range lines {
		view := LineView{ID: line.ID, Name: line.Name, Side: line.Side, IsActive: line.IsActive, StandsAlone: line.StandsAlone}
		for _, item := range line.Items {
			view.Items = append(view.Items, ItemViewOf(item))
		}
		views = append(views, view)
	}
	return views, err
}

// OfferedOf is the active items of side in projectID's active lines, a line with none left out, as offered answers them: the rule both doors call,
// the app's route and the web's item choices (redix-api #170). A built-in item is never among them, its tables a partner's capital or distributions
// that stay theirs (redix-api #226 D2). The error is the database's.
func OfferedOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, side Side) ([]LineView, error) {
	views, err := ListOf(ctx, read, projectID, "")
	var offering []LineView
	for _, view := range views {
		view.Items = slices.DeleteFunc(view.Items, func(item ItemView) bool { return !item.IsActive || item.Side != side || item.BuiltIn != NotBuiltIn })
		if view.IsActive && len(view.Items) > 0 {
			offering = append(offering, view)
		}
	}
	return offering, err
}

// Offers says whether itemID is among projectID's items OfferedOf side (AC-05.3, AC-38.1). The error is the database's.
func Offers(ctx context.Context, read *store.Queries, projectID, itemID uuid.UUID, side Side) (bool, error) {
	offering, err := OfferedOf(ctx, read, projectID, side)
	return slices.ContainsFunc(offering, func(view LineView) bool {
		return slices.ContainsFunc(view.Items, func(item ItemView) bool { return item.ID == itemID })
	}), err
}
