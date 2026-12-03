// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"net/http"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/google/uuid"
)

// Putting a list of the structure in the order a request names: lines, items, an item's tables, columns and choices (redix-api #148).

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

// inOrder is the place of each of rows in ids, when ids name every one of them exactly once (ProjectStructure.PutInOrder).
func inOrder(rows []uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int64, bool) {
	sorted := func(list []uuid.UUID) []uuid.UUID {
		kept := slices.Clone(list)
		slices.SortFunc(kept, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		return kept
	}
	if !slices.Equal(sorted(rows), sorted(ids)) {
		return nil, false
	}
	places := map[uuid.UUID]int64{}
	for place, id := range ids {
		places[id] = int64(place)
	}
	return places, true
}

// nextPlace is the place after every one of rows.
func nextPlace[T any](rows []T, place func(T) int64) int64 {
	next := int64(0)
	for _, row := range rows {
		next = max(next, place(row)+1)
	}
	return next
}
