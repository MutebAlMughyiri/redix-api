// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/google/uuid"
)

// Putting a list of the structure in the order a request names: categories, items and an item's tables (redix-api #148).

// reorder saves each of rows at its place in ids, through save (AC-39.1): invalidOrder (400) for ids that are not exactly rows', by id.
func reorder[T any](rows []T, ids []uuid.UUID, id func(T) uuid.UUID, placed func(T, int64) T, save func(before, after T) error) error {
	places, ok := inOrder(idsOf(rows, id), ids)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, invalidOrder)
	}
	for _, before := range rows {
		if err := save(before, placed(before, places[id(before)])); err != nil {
			return err
		}
	}
	return nil
}

func idsOf[T any](rows []T, id func(T) uuid.UUID) []uuid.UUID {
	var ids []uuid.UUID
	for _, row := range rows {
		ids = append(ids, id(row))
	}
	return ids
}
