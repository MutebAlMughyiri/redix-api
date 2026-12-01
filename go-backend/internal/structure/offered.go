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

// What a project offers an entry or a contract: its active items and their tables, as Add entry's lists show them (redix-api #148).

// OfferedOf is what an entry of kind may choose from in projectID, as offered answers it: the rule both doors call, the app's route and the web's
// item choices (redix-api #170). The error is the database's.
func OfferedOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, kind ItemType) ([]CategoryView, error) {
	views, err := categories(ctx, read, projectID, func(category store.Category, item store.Item) bool {
		return category.IsActive && item.IsActive && ItemType(item.Type).OfferedFor(kind)
	})
	var offering []CategoryView
	for _, view := range views {
		if len(view.Items) > 0 {
			offering = append(offering, view)
		}
	}
	return offering, err
}

// Offers says whether entering kind in projectID offers the item itemID (ProjectStructure.OfferedItemAsync, AC-05.3, AC-38.1): an item of the
// project, active in an active category, of a type kind is offered.
func Offers(ctx context.Context, q *store.Queries, projectID, itemID uuid.UUID, kind ItemType) (bool, error) {
	item, err := q.ItemOf(ctx, store.ItemOfParams{ID: itemID, ProjectID: projectID})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	category, err := q.CategoryOf(ctx, store.CategoryOfParams{ID: item.CategoryID, ProjectID: projectID})
	return err == nil && category.IsActive && item.IsActive && ItemType(item.Type).OfferedFor(kind), err
}
