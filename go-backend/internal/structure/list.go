// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"errors"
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

// ItemView is an item as the app shows it (ItemView): its subgroups in order, the general one first, whose name is empty, and the column sets it
// points at.
type ItemView struct {
	ID                    uuid.UUID      `json:"id"`
	Name                  string         `json:"name"`
	Type                  ItemType       `json:"type"`
	IsActive              bool           `json:"isActive"`
	Subgroups             []SubgroupView `json:"subgroups"`
	ShowsTablePercentages bool           `json:"showsTablePercentages"`
	SetID                 uuid.UUID      `json:"setId,omitzero"`
	ContractsSetID        uuid.UUID      `json:"contractsSetId,omitzero"`
}

// SubgroupView is one of an item's subgroups, as the app shows it.
type SubgroupView struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ItemIn is itemID as the app shows it, with its main category's name, "" for one standing alone; found false for an item projectID does not hold
// (BR-33). The error is the database's.
func ItemIn(ctx context.Context, read *store.Queries, projectID, itemID uuid.UUID) (view ItemView, category string, found bool, err error) {
	lines, err := Lines(ctx, read, projectID)
	subgroups, subgroupsErr := read.SubgroupsOfItem(ctx, itemID)
	_, item, found := LineOfItem(lines, itemID)
	return itemViewOf(item, subgroups), CategoryName(lines, itemID), found, errors.Join(err, subgroupsErr)
}

func itemViewOf(item Item, subgroups []store.Subgroup) ItemView {
	var views []SubgroupView
	for _, subgroup := range subgroups {
		if subgroup.ItemID == item.ID {
			views = append(views, SubgroupView{ID: subgroup.ID, Name: subgroup.Name})
		}
	}
	return ItemView{ID: item.ID, Name: item.Name, Type: ItemType(item.Type), IsActive: item.IsActive, Subgroups: views, ShowsTablePercentages: item.ShowsTablePercentages,
		SetID: item.SetID, ContractsSetID: item.ContractsSetID}
}

// ListOf is projectID's lines with every item, in the order of the periodic report, as list answers them: the rule both doors call, the app's
// route and the web's Categories and items (redix-api #174). The error is the database's.
func ListOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]LineView, error) {
	lines, err := Lines(ctx, read, projectID)
	subgroups, subgroupsErr := read.SubgroupsOf(ctx, projectID)
	var views []LineView
	for _, line := range lines {
		view := LineView{ID: line.ID, Name: line.Name, IsRevenue: line.IsRevenue, IsActive: line.IsActive, StandsAlone: line.StandsAlone}
		for _, item := range line.Items {
			view.Items = append(view.Items, itemViewOf(item, subgroups))
		}
		views = append(views, view)
	}
	return views, errors.Join(err, subgroupsErr)
}

// OfferedOf is what an entry of kind may choose from in projectID, as offered answers it: the rule both doors call, the app's route and the web's
// item choices (redix-api #170). The error is the database's.
func OfferedOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, kind ItemType) ([]LineView, error) {
	views, err := ListOf(ctx, read, projectID)
	var offering []LineView
	for _, view := range views {
		view.Items = slices.DeleteFunc(view.Items, func(item ItemView) bool { return !item.IsActive || !item.Type.OfferedFor(kind) })
		if view.IsActive && len(view.Items) > 0 {
			offering = append(offering, view)
		}
	}
	return offering, err
}

// Offers says whether entering kind in projectID offers the item itemID (ProjectStructure.OfferedItemAsync, AC-05.3, AC-38.1): an item of the
// project, active in an active line, of a type kind is offered. The error is the database's.
func Offers(ctx context.Context, read *store.Queries, projectID, itemID uuid.UUID, kind ItemType) (bool, error) {
	offering, err := OfferedOf(ctx, read, projectID, kind)
	return slices.ContainsFunc(offering, func(view LineView) bool {
		return slices.ContainsFunc(view.Items, func(item ItemView) bool { return item.ID == itemID })
	}), err
}
