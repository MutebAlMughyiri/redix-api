// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/google/uuid"
)

// Approving and rejecting entries (UC-031, UC-032, redix-api #148).

// ApprovalReasonMaxLength is the longest reason for a rejection (ApprovalsEndpoints.ReasonMaxLength): the API's check, and the number the web's
// field holds the browser to and the app reads (redix-api #107 R8).
const ApprovalReasonMaxLength = 500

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

// Approve approves entry, one waiting, as counting from approvedAt (ApprovalsEndpoints.ApproveAsync, BR-26, BR-43): its decision, its line, who
// entered it told unless they decided it themselves, and its supplier approved when it waits.
func Approve(c changes.Change, entry store.Entry, approvedAt moment.Moment) error {
	after := entry
	after.Status, after.ApprovedAt = ledger.Approved, approvedAt
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return err
	}
	if err := c.Q.AddDecision(c.Ctx, store.AddDecisionParams{EntryID: entry.ID, Action: approvedBy, UserID: c.Actor, At: c.Now}); err != nil {
		return err
	}
	was, is := history.Changed(fields(entry), fields(after))
	if err := c.Record(history.Approve, "Entries", entry.ID, was, is); err != nil {
		return err
	}
	if entry.CreatedByUserID != c.Actor {
		if err := tell(c, entry, entry.CreatedByUserID, notifications.EntryApproved); err != nil {
			return err
		}
	}
	return approveItsSupplier(c, entry)
}

// approveItsSupplier approves the supplier of the entry - its purchase's, or its contract's contractor - when it waits (AC-44.1).
func approveItsSupplier(c changes.Change, entry store.Entry) error {
	supplierID, err := supplierIDOf(c, entry)
	if err != nil || supplierID == uuid.Nil {
		return err
	}
	after, err := c.Q.SupplierOf(c.Ctx, store.SupplierOfParams{ID: supplierID, ProjectID: c.ProjectID})
	if err != nil || after.Status != 1 {
		return err
	}
	before := after
	after.Status = 0
	if err := c.Q.SaveSupplier(c.Ctx, store.SaveSupplierParams(after)); err != nil {
		return err
	}
	return c.Record(history.Update, "Suppliers", after.ID, map[string]any{"Status": before.Status}, map[string]any{"Status": after.Status})
}

// supplierIDOf is the supplier entry names - a purchase's, or a contractor payment's contractor - read from the entry's own rows rather than
// every pending entry's facts, so approving many grows with them alone (findings row 348); uuid.Nil for an entry that names none.
func supplierIDOf(c changes.Change, entry store.Entry) (uuid.UUID, error) {
	named := entriesNamed([]store.Entry{entry})
	purchases, err := c.Q.PurchaseDetailsOf(c.Ctx, named)
	if err != nil {
		return uuid.Nil, err
	}
	if len(purchases) > 0 {
		return purchases[0].SupplierID, nil
	}
	payments, err := c.Q.PaymentDetailsOf(c.Ctx, named)
	if err != nil || len(payments) == 0 {
		return uuid.Nil, err
	}
	contract, err := c.Q.ContractOf(c.Ctx, store.ContractOfParams{ID: payments[0].ContractID, ProjectID: c.ProjectID})
	if err != nil {
		return uuid.Nil, err
	}
	return contract.SupplierID, nil
}

// Reject rejects the entry entryID of c's project as caller, saying why, as reject answers it (AC-19.1): the rule both doors call, the app's
// route and the web's details panel (redix-api #167). changes.NotFound for an entry caller does not see; reasonRequired (400) for no reason,
// invalidReason (400) for one too long, one word for each (redix-api #107 R4); entryNotPending (409) for one already decided.
func Reject(c changes.Change, caller access.Caller, entryID uuid.UUID, reason string) error {
	entry, err := seenEntry(c, caller, entryID)
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return changes.Refuse(http.StatusBadRequest, "reasonRequired")
	}
	if tooLong(reason, ApprovalReasonMaxLength) {
		return changes.Refuse(http.StatusBadRequest, "invalidReason")
	}
	if entry.Status != ledger.PendingApproval {
		return changes.Refuse(http.StatusConflict, "entryNotPending")
	}
	if err := setStatus(c, entry, ledger.Rejected, history.Reject); err != nil {
		return err
	}
	if err := c.Q.AddDecision(c.Ctx, store.AddDecisionParams{EntryID: entry.ID, Action: rejectedBy, UserID: c.Actor, At: c.Now, Reason: reason}); err != nil {
		return err
	}
	if entry.CreatedByUserID == c.Actor {
		return nil
	}
	return tell(c, entry, entry.CreatedByUserID, notifications.EntryRejected)
}
