// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package db

import (
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/google/uuid"
)

// IDList is ids as the JSON list a query reads row by row, naming the rows it reads, each once, so no row is read twice (#87). A list of
// ids always encodes.
func IDList(ids []uuid.UUID) string {
	listed := make([]uuid.UUID, 0, len(ids))
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			listed = append(listed, id)
		}
	}
	named, _ := encode.JSON(listed)
	return string(named)
}

// AllFound is whether every one of ids is among found, the rows a query through IDList read: one query asks whether many ids are a project's
// (redix-api #160 B8).
func AllFound(ids, found []uuid.UUID) bool {
	return !slices.ContainsFunc(ids, func(id uuid.UUID) bool { return !slices.Contains(found, id) })
}
