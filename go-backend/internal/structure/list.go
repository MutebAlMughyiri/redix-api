// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"database/sql"
	"errors"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/google/uuid"
)

// The structure as a project's lists show it: its categories, their items and each item's tables (UC-012, redix-api #148).

// CategoryView is a category as the app shows it (CategoryView), and the web's item choices (redix-api #170).
type CategoryView struct {
	ID       uuid.UUID  `json:"id"`
	Name     string     `json:"name"`
	IsActive bool       `json:"isActive"`
	Items    []ItemView `json:"items"`
}

// ItemView is an item as the app shows it (ItemView): its subgroups in order, the general one first, whose name is empty.
type ItemView struct {
	ID                    uuid.UUID      `json:"id"`
	Name                  string         `json:"name"`
	Type                  ItemType       `json:"type"`
	IsActive              bool           `json:"isActive"`
	Subgroups             []SubgroupView `json:"subgroups"`
	ShowsTablePercentages bool           `json:"showsTablePercentages"`
}

// SubgroupView is one of an item's subgroups, as the app shows it.
type SubgroupView struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// ItemIn is itemID as the app shows it, with its category's name, read alone rather than with the whole structure (findings row 382); found false
// for an item projectID does not hold (BR-33). The error is the database's.
func ItemIn(ctx context.Context, read *store.Queries, projectID, itemID uuid.UUID) (view ItemView, category string, found bool, err error) {
	item, err := read.ItemOf(ctx, store.ItemOfParams{ID: itemID, ProjectID: projectID})
	if errors.Is(err, sql.ErrNoRows) {
		return ItemView{}, "", false, nil
	}
	if err != nil {
		return ItemView{}, "", false, err
	}
	of, err := read.CategoryOf(ctx, store.CategoryOfParams{ID: item.CategoryID, ProjectID: projectID})
	subgroups, subgroupsErr := read.SubgroupsOfItem(ctx, item.ID)
	if err := errors.Join(err, subgroupsErr); err != nil {
		return ItemView{}, "", false, err
	}
	return itemViewOf(item, subgroups), of.Name, true, nil
}

func itemViewOf(item store.Item, subgroups []store.Subgroup) ItemView {
	var views []SubgroupView
	for _, subgroup := range subgroups {
		if subgroup.ItemID == item.ID {
			views = append(views, SubgroupView{ID: subgroup.ID, Name: subgroup.Name})
		}
	}
	return ItemView{ID: item.ID, Name: item.Name, Type: ItemType(item.Type), IsActive: item.IsActive, Subgroups: views, ShowsTablePercentages: item.ShowsTablePercentages}
}

// categories lists projectID's categories, each with those of its items offers keeps, in the order of the periodic report (AC-39.1).
func categories(ctx context.Context, read *store.Queries, projectID uuid.UUID, offers func(category store.Category, item store.Item) bool) ([]CategoryView, error) {
	categories, err := read.CategoriesOf(ctx, projectID)
	items, itemsErr := read.ItemsOf(ctx, projectID)
	subgroups, subgroupsErr := read.SubgroupsOf(ctx, projectID)
	var views []CategoryView
	for _, category := range categories {
		view := CategoryView{ID: category.ID, Name: category.Name, IsActive: category.IsActive}
		for _, item := range items {
			if item.CategoryID == category.ID && offers(category, item) {
				view.Items = append(view.Items, itemViewOf(item, subgroups))
			}
		}
		views = append(views, view)
	}
	return views, errors.Join(err, itemsErr, subgroupsErr)
}

// ListOf is projectID's categories with every item, in the order of the periodic report, as list answers them: the rule both doors call, the
// app's route and the web's Categories and items (redix-api #174). The error is the database's.
func ListOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]CategoryView, error) {
	return categories(ctx, read, projectID, func(store.Category, store.Item) bool { return true })
}
