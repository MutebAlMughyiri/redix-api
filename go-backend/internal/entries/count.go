// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"net/url"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
)

// Count is how many entries a search keeps of those a person sees, and how many they see: «عدد القيود: 12 من 48» (findings row 337).
type Count struct {
	Shown int `json:"shown"`
	Seen  int `json:"seen"`
}

// Counted is how many of projectID's entries caller sees query's search keeps - kinds, statuses, text, mine, from, to, number, as Listed reads
// them - and how many they see, in one read of what the search and the caller's sight ask of each entry (findings row 337, BR-31, BR-42). The
// error is the database's.
func Counted(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values) (Count, error) {
	search, err := searchOf(query)
	if err != nil {
		return Count{}, err
	}
	known, err := NamesOf(changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Access: caller.Access, Language: caller.Language})
	if err != nil {
		return Count{}, err
	}
	entries, err := read.EntriesToCount(ctx, store.EntriesToCountParams{ProjectID: projectID, Removed: ledger.Removed})
	if err != nil {
		return Count{}, err
	}
	var counted Count
	lists, keeps := listsOf(caller, projectID), search.keeps
	for _, entry := range entries {
		if !lists(entry.CreatedByUserID) || !caller.SeesEntry(projectID, entry.TableID, entry.CreatedByUserID, entry.Status == ledger.Draft) {
			continue
		}
		counted.Seen++
		if keeps(known.searched(entry, caller.UserID)) {
			counted.Shown++
		}
	}
	return counted, nil
}
