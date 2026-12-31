// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Approving and rejecting entries (UC-031, UC-032, redix-api #148).

// ApprovalFailure is an entry that could not be approved, with its reason: part of what POST /projects/{projectId}/entries/approve answers (UC-032),
// and what the web's approval says.
type ApprovalFailure struct {
	EntryID uuid.UUID `json:"entryId"`
	Code    string    `json:"code"`
}

// ApproveEach approves the entries ids name, each on its own, as approve answers them (FR-19, AC-19.2): the rule both doors call (redix-api
// #166). It is those approved, and those that could not be with their reason - unknownEntry, entryNotPending; the error is the database's.
func ApproveEach(c changes.Change, caller access.Caller, ids []uuid.UUID) ([]uuid.UUID, []ApprovalFailure, error) {
	var named, approved []uuid.UUID
	var failed []ApprovalFailure
	for _, id := range ids {
		if !slices.Contains(named, id) {
			named = append(named, id)
		}
	}
	for _, id := range named {
		entry, err := c.Q.EntryOf(c.Ctx, store.EntryOfParams{ID: id, ProjectID: c.ProjectID})
		if err == nil {
			err = seen(c.Ctx, c.Q, caller.Access, entry)
		}
		switch {
		case errors.Is(err, sql.ErrNoRows) || errors.Is(err, changes.NotFound):
			failed = append(failed, ApprovalFailure{id, "unknownEntry"})
		case err != nil:
			return nil, nil, err
		case entry.Status != ledger.PendingApproval:
			failed = append(failed, ApprovalFailure{id, "entryNotPending"})
		default:
			if err := Approve(c, entry, c.Now); err != nil {
				return nil, nil, err
			}
			approved = append(approved, id)
		}
	}
	return approved, failed, nil
}

// Approve approves entry, one waiting, as counting from approvedAt (BR-26, BR-43): its decision, its line, who
// entered it told unless they decided it themselves (notifications.Tell), and its supplier approved when it waits.
func Approve(c changes.Change, entry store.Entry, approvedAt moment.Moment) error {
	after := entry
	after.Status, after.ApprovedAt = ledger.Approved, approvedAt
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return err
	}
	if err := c.Q.AddDecision(c.Ctx, store.AddDecisionParams{EntryID: entry.ID, Action: ledger.ApprovedBy, UserID: c.Actor, At: c.Now}); err != nil {
		return err
	}
	was, is := history.Changed(fields(entry), fields(after))
	if err := c.Record(historyaction.Approve, "Entries", entry.ID, was, is); err != nil {
		return err
	}
	if err := decided(c, entry, notifications.EntryApproved); err != nil {
		return err
	}
	return approveItsSupplier(c, entry)
}

// decided reads entry's notices waiting for a decision for every decider it waited for (UC-036, the owner, 28 Dec 2026), and tells who entered
// it told.
func decided(c changes.Change, entry store.Entry, told notifications.Kind) error {
	if err := notifications.Settle(c, notifications.EntrySubmitted, entry.ID); err != nil {
		return err
	}
	return tell(c, entry, entry.CreatedByUserID, told)
}

// approveItsSupplier approves the supplier of the entry when it waits (AC-44.1); a contract's payment names none (redix-api #197).
func approveItsSupplier(c changes.Change, entry store.Entry) error {
	supplierID, err := supplierIDOf(c, entry)
	if err != nil || supplierID == uuid.Nil {
		return err
	}
	return suppliers.ApproveWaiting(c, supplierID)
}

// supplierIDOf is the supplier entry names, read from the entry's own rows rather than
// every pending entry's facts, so approving many grows with them alone (findings row 348); uuid.Nil for an entry that names none.
func supplierIDOf(c changes.Change, entry store.Entry) (uuid.UUID, error) {
	supplierIDs, err := c.Q.SuppliersOfEntry(c.Ctx, entry.ID)
	if err != nil || len(supplierIDs) == 0 {
		return uuid.Nil, err
	}
	return supplierIDs[0], nil
}

// QuickRejectionReasons are the reasons a rejection offers to pick rather than type, by their words: the app's reason sheet and the web's read them
// from here (findings row 646).
var QuickRejectionReasons = []string{translations.ApprovalsReasonUnclear, translations.ApprovalsReasonAmount, translations.ApprovalsReasonItem, translations.ApprovalsReasonDuplicate}

// Reject rejects the entry entryID of c's project as caller, saying why, as reject answers it (AC-19.1): the rule both doors call, the app's
// route and the web's details panel (redix-api #167). changes.NotFound for an entry caller does not see; reasonRequired (400) for no reason,
// invalidReason (400) for one too long, one word for each (redix-api #107 R4); entryNotPending (409) for one already decided.
func Reject(c changes.Change, caller access.Caller, entryID uuid.UUID, reason string) error {
	entry, err := seenEntry(c, caller, entryID)
	if err != nil {
		return err
	}
	reason, refusal := naming.Reason(reason)
	if refusal != "" {
		return changes.Refuse(http.StatusBadRequest, refusal)
	}
	if entry.Status != ledger.PendingApproval {
		return changes.Refuse(http.StatusConflict, "entryNotPending")
	}
	if err := setStatus(c, entry, ledger.Rejected, historyaction.Reject); err != nil {
		return err
	}
	if err := c.Q.AddDecision(c.Ctx, store.AddDecisionParams{EntryID: entry.ID, Action: ledger.RejectedBy, UserID: c.Actor, At: c.Now, Reason: reason}); err != nil {
		return err
	}
	return decided(c, entry, notifications.EntryRejected)
}
