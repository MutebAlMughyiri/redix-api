// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/google/uuid"
)

// Who sees which line of a project's history: everyone, whoever sees the entry, the table, the users' managers, or whoever sees the
// reports (UC-069, redix-api #184, #148).

// sight is what the caller may see in the project (R3): the entries that the Entries screens show them, and their permissions.
type sight struct {
	caller    access.Caller
	projectID uuid.UUID
	entries   map[uuid.UUID]bool
}

// sightOf is what caller sees of the entries rows are about, and the decisions on them, read for those entries alone (#87): each row's record,
// and for an entry's part the entry its own values, owns, name.
func sightOf(c changes.Change, caller access.Caller, known facts, rows []store.History, owns []values) (sight, []store.EntryDecision, error) {
	ids := make([]uuid.UUID, 0, 2*len(rows))
	for i, row := range rows {
		ids = append(ids, row.RecordID, owns[i].id("Id"))
	}
	about, err := entriesIn(c, known, ids)
	if err != nil {
		return sight{}, nil, err
	}
	decisions, err := c.Q.DecisionsOf(c.Ctx, store.DecisionsOfParams{Entries: db.IDList(ids), ProjectID: c.ProjectID})
	if err != nil {
		return sight{}, nil, err
	}
	sees := sight{caller: caller, projectID: c.ProjectID, entries: map[uuid.UUID]bool{}}
	for _, entry := range about {
		sees.entries[entry.ID] = false
	}
	for _, entry := range known.seenAmong(caller, c.ProjectID, about) {
		sees.entries[entry.ID] = true
	}
	return sees, decisions, nil
}

func (s sight) everyone(_ values) bool { return true }

// entry: an entry the entries screens show the caller (seenAmong), whose id an entry's line and its parts' name as their record; one deleted
// since, only to whoever recorded it, since a deleted entry is a draft or was never approved, and nothing else says whose capital it moved.
func (s sight) entry(record values) bool {
	if seen, kept := s.entries[record.id("Id")]; kept {
		return seen
	}
	return record.id("CreatedByUserId") == s.caller.UserID
}

// table: a table's lines for whoever sees it, and a partner's, kept of when it was no table yet, for whoever sees the table it became under its id
// (BR-31, #184, redix-api #193 R39, D33).
func (s sight) table(record values) bool {
	return s.caller.Access.Sees(s.projectID, record.id("Id"))
}

func (s sight) managingUsers(_ values) bool {
	return s.caller.Access.Holds(s.projectID, access.ManageUsers)
}

func (s sight) reports(_ values) bool { return s.caller.Access.Holds(s.projectID, access.SeeReports) }
