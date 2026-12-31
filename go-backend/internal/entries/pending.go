// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"net/url"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
)

// PendingOf is what waits for a decision in projectID that caller sees, oldest first, as pending answers it (AC-18.1): the rule both doors
// call, the app's route and the web's Approvals (redix-api #167). The error is the database's.
func PendingOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller) ([]Pending, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Access: caller.Access, Language: caller.Language}
	waiting, err := c.Q.PendingEntriesOf(c.Ctx, store.PendingEntriesOfParams{ProjectID: c.ProjectID, PendingApproval: ledger.PendingApproval})
	if err != nil {
		return nil, err
	}
	known, err := sharedFactsOf(c)
	if err != nil {
		return nil, err
	}
	if err := known.ReadEntries(c, waiting); err != nil {
		return nil, err
	}
	var views []Pending
	for _, entry := range known.pendingSeen(caller.Access, c.ProjectID, waiting) {
		views = append(views, known.pending(entry))
	}
	return views, nil
}

// PendingCountOf is how many entries wait for a decision in projectID that caller sees, as PendingCounted counts them (redix-api #235 D7,
// AC-18.1): the app's count, read with only each entry's kind and table, not the names and balances PendingOf shows beside each (redix-api
// #232, step 10a). The error is the database's.
func PendingCountOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller) (map[string]int, error) {
	waiting, err := read.PendingEntriesOf(ctx, store.PendingEntriesOfParams{ProjectID: projectID, PendingApproval: ledger.PendingApproval})
	if err != nil {
		return nil, err
	}
	places, err := read.EntryTablesOf(ctx, EntriesNamed(waiting))
	known := Facts{Places: map[uuid.UUID]store.EntryTable{}}
	for _, place := range places {
		known.Places[place.EntryID] = place
	}
	var kinds []Pending
	for _, entry := range known.pendingSeen(caller.Access, projectID, waiting) {
		kinds = append(kinds, Pending{Kind: entry.Kind})
	}
	return PendingCounted(kinds), err
}

// pendingSeen is those of waiting, what waits for a decision in projectID, whose table held sees, in their order (AC-18.1, BR-31): the one
// choice PendingOf shows and PendingCountOf counts.
func (f Facts) pendingSeen(held access.Access, projectID uuid.UUID, waiting []store.Entry) []store.Entry {
	return slices.DeleteFunc(slices.Clone(waiting), func(entry store.Entry) bool { return !f.TableSeen(held, projectID, entry.ID) })
}

// PendingKept is what Approvals' filter and search keep of views, in their order (redix-api #235 D7): the query's filter; its entry, the one
// entry a notification opens; and its text, an entry's number, table, supplier, author, account, description or amount holding it as spelling
// reads it (FR-43). The rule both doors call, the app's route and the web's Approvals.
func PendingKept(views []Pending, query url.Values) []Pending {
	filter := ApprovalsFilterIn(query)
	focus, text := query.Get("entry"), query.Get("text")
	return slices.DeleteFunc(slices.Clone(views), func(view Pending) bool {
		return !filter.keeps(view.Kind) || focus != "" && view.ID.String() != focus || !spelling.Holds(text, view.Amount,
			strconv.FormatInt(view.Number, 10), view.TableName, view.SupplierName, view.AuthorName, view.AccountName, view.Description)
	})
}

// PendingCounted is how many of views, what waits for a decision, each of Approvals' filters keeps, by its name: all of them, the purchases and
// the contractor payments (redix-api #235 D7). The rule both doors call, the app's count and the web's filter.
func PendingCounted(views []Pending) map[string]int {
	counted := map[string]int{}
	for _, filter := range ApprovalsFilters {
		counted[filter.Name()] = len(slices.DeleteFunc(slices.Clone(views), func(view Pending) bool { return !filter.keeps(view.Kind) }))
	}
	return counted
}
