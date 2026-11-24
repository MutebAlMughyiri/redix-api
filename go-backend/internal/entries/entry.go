// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package entries keeps the ledger: every movement of a project's money, of any kind - a purchase, a contractor payment, a partner's capital in
// or out, revenue - recorded once per id, sent for approval, decided, and read back (Entries, EntryRecording, EntryChanges, ApprovalsEndpoints;
// redix-api #140).
package entries

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
)

// What a file is to its entry (EntryAttachmentRole).
var roles = web.Enum{"invoice", "receipt", "bankReceipt", "other"}

// What a step of approval was (EntryDecisionAction).
const (
	submitted int64 = iota
	approvedBy
	rejectedBy
)

// named writes an enum kept as a number by its name.
type named struct {
	value int64
	enum  web.Enum
}

// MarshalJSON writes the value by its name in its enum.
func (n named) MarshalJSON() ([]byte, error) { return n.enum.Write(n.value) }

// Name is the value's name in its enum, as the API writes it: "pendingApproval"; the web shows the word keyed by it (redix-api #165).
func (n named) Name() string {
	if n.value < 0 || n.value >= int64(len(n.enum)) {
		return ""
	}
	return n.enum[n.value]
}

func kindOf(value int64) named   { return named{value, ledger.Kinds} }
func statusOf(value int64) named { return named{value, ledger.Statuses} }

// fileRole is what an entry of kind's own file is (EntryKinds.FileRole).
func fileRole(kind int64) int64 {
	switch kind {
	case ledger.Purchase:
		return 0
	case ledger.ContractorPayment:
		return 1
	case ledger.CapitalIn, ledger.CapitalOut:
		return 2
	default:
		return 3
	}
}

// descriptionMaxLength is the longest description an entry keeps (Entry.DescriptionMaxLength).
const descriptionMaxLength = 2000

// notApproved is the approved moment of an entry not approved yet (Entry.NotApproved).
var notApproved = moment.Never

// Request is an entry as Add entry sends it, whatever its table (EntryRequest, redix-api #110).
type Request struct {
	ID                uuid.UUID   `json:"id"`
	ItemID            uuid.UUID   `json:"itemId,omitzero"`
	TableID           uuid.UUID   `json:"tableId,omitzero"`
	Date              moment.Date `json:"date,omitzero"`
	Amount            fixed.Typed `json:"amount,omitzero"`
	AccountID         uuid.UUID   `json:"accountId,omitzero"`
	PaymentMethodID   uuid.UUID   `json:"paymentMethodId,omitzero"`
	Description       string      `json:"description,omitzero"`
	ColumnValues      web.Ordered `json:"columnValues,omitzero"`
	AttachmentID      uuid.UUID   `json:"attachmentId,omitzero"`
	Submit            bool        `json:"submit,omitzero"`
	SupplierID        uuid.UUID   `json:"supplierId,omitzero"`
	IsOutsideContract bool        `json:"isOutsideContract,omitzero"`
	// EnteredAt is when an entry the phone kept with no connection was typed, by the server's clock as the phone knew it; zero for one sent as
	// it was typed, entered when it arrives (findings row 417).
	EnteredAt moment.Moment `json:"enteredAt,omitzero"`
}

// kept is the column values that hold something, trimmed, in the order typed (EntryRequest.ColumnValuesKept).
func (r Request) kept() web.Ordered {
	values := web.Ordered{Values: map[string]string{}}
	for _, key := range r.ColumnValues.Keys {
		if value := strings.TrimSpace(r.ColumnValues.Values[key]); value != "" {
			values.Keys = append(values.Keys, key)
			values.Values[key] = value
		}
	}
	return values
}

func (r Request) description() string { return strings.TrimSpace(r.Description) }

// fields is an entry as History keeps it, under the C# property names.
func fields(entry store.Entry) map[string]any {
	return map[string]any{"ProjectId": entry.ProjectID, "Number": entry.Number, "Kind": entry.Kind, "Status": entry.Status, "EntryDate": entry.EntryDate,
		"Amount": entry.Amount, "AccountId": entry.AccountID, "Description": entry.Description, "ColumnValues": entry.ColumnValues,
		"CreatedByUserId": entry.CreatedByUserID, "CreatedAt": entry.CreatedAt, "ApprovedAt": entry.ApprovedAt}
}

// isAcceptableDate says whether date is inside the project's period and not after its today in the project's zone (BR-12, redix-app #107).
func isAcceptableDate(date, projectStart moment.Date, zone string, now time.Time) bool {
	return !date.Before(projectStart.Time) && !date.After(zones.Today(zone, now))
}

func tooLong(text string, limit int) bool { return utf8.RuneCountInString(text) > limit }

// enteredAt is when typed was entered, «وقت الإدخال»: the moment the phone kept it with no connection, or now, when it arrived - now too for a
// kept moment later than now, from a phone whose clock ran ahead, so no entry is entered at a time still to come (findings row 417). The
// history's line says when it arrived either way.
func (typed Request) enteredAt(now moment.Moment) moment.Moment {
	if typed.EnteredAt.IsZero() || typed.EnteredAt.After(now.Time) {
		return now
	}
	return typed.EnteredAt
}
