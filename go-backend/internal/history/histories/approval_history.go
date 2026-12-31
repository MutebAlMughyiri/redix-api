// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"context"
	"net/url"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
)

// ApprovalLine is a decision in the approval history, as the app's and the web's list it (redix-api #167).
type ApprovalLine struct {
	ID     int64               `json:"id"`
	At     moment.Moment       `json:"at"`
	By     string              `json:"by"`
	Kind   ApprovalHistoryKind `json:"kind"`
	Table  string              `json:"table"`
	Party  string              `json:"party"`
	Amount fixed.Number        `json:"amount"`
	Reason string              `json:"reason"`
}

// IsApproved says whether the decision approved its entry, rather than rejecting it.
func (l ApprovalLine) IsApproved() bool { return l.Kind == ApprovalApproved }

func (l ApprovalLine) holds(text string) bool {
	return spelling.Holds(text, l.Amount, l.By, l.Table, l.Party, l.Reason)
}

// ApprovalHistoryOf is a page of projectID's approval history as caller sees it, as approvalHistory answers it, paged and narrowed by query's
// kind, by, before and text, caller's number of rows of lines: the rule both doors call, the app's route and the web's (redix-api #167, #212). The error is the
// database's.
func ApprovalHistoryOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values) ([]ApprovalLine, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Access: caller.Access, Language: caller.Language}
	chosen, chosenErr := ledger.Kinds.Parse(query.Get("kind"))
	known, err := entries.NamesOf(c)
	if err != nil {
		return nil, err
	}
	entryOf := map[uuid.UUID]store.Entry{}
	var decisions []store.EntryDecision
	decidedOf := func(about []store.Entry) error {
		for _, entry := range about {
			if (chosenErr != nil || entry.Kind.SentAs() == ledger.Kind(chosen).SentAs()) && known.TableSeen(caller.Access, c.ProjectID, entry.ID) {
				entryOf[entry.ID] = entry
			}
		}
		var err error
		decisions, err = c.Q.DecisionsOf(c.Ctx, store.DecisionsOfParams{Entries: entries.EntriesNamed(about), ProjectID: c.ProjectID})
		return err
	}
	keep := func(row store.History) bool {
		_, decided := entryOf[row.RecordID]
		return decided && row.TableName == "Entries" && (history.Action(row.Action) == history.Approve || history.Action(row.Action) == history.Reject)
	}
	return page(caller.Paging.Size, query, projectLines(c), eachAbout(c, known, decidedOf, keep, func(row store.History) ApprovalLine {
		entry := entryOf[row.RecordID]
		line := ApprovalLine{ID: row.ID, At: row.At, By: known.Authors[row.UserID], Kind: ApprovalApproved, Table: known.TableNameOf(entry),
			Party: known.SupplierOf(entry).Name, Amount: entry.Amount}
		if history.Action(row.Action) == history.Reject {
			line.Kind, line.Reason = ApprovalRejected, reasonOf(decisions, entry.ID, row.At)
		}
		return line
	}))
}
