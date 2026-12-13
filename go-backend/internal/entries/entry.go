// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package entries keeps the ledger: every movement of a project's money, of any kind - a purchase, a contractor payment or
// revenue - recorded once per id, sent for approval, decided, and read back (Entries, EntryRecording, EntryChanges, ApprovalsEndpoints;
// redix-api #140).
package entries

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// What a file is to its entry (EntryAttachmentRole).
var roles = web.Enum{"invoice", "receipt", "other"}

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
	default:
		return 2
	}
}

// DescriptionMaxLength is the longest description an entry keeps (Entry.DescriptionMaxLength): the API's check, and the number the web's field
// holds the browser to (redix-api #107 R8).
const DescriptionMaxLength = 2000

// notApproved is the approved moment of an entry not approved yet (Entry.NotApproved).
var notApproved = moment.Never

// Request is an entry as Add entry sends it, whatever its table (EntryRequest, redix-api #110).
type Request struct {
	ID      uuid.UUID    `json:"id"`
	ItemID  uuid.UUID    `json:"itemId,omitzero"`
	TableID uuid.UUID    `json:"tableId,omitzero"`
	Date    moment.Date  `json:"date,omitzero"`
	Amount  fixed.Number `json:"amount,omitzero" refuse:"invalidAmount"`
	// Movement is «نوع الحركة» as chosen, none when the table does not ask it; at «سحب مبلغ» it turns Amount × −1 while it is the table's minus column (redix-api #211 D8, findings row 517 R3).
	Movement          structure.MovementType `json:"movement,omitzero"`
	AccountID         uuid.UUID              `json:"accountId,omitzero"`
	PaymentMethodID   uuid.UUID              `json:"paymentMethodId,omitzero"`
	Description       string                 `json:"description,omitzero"`
	ColumnValues      web.Ordered            `json:"columnValues,omitzero"`
	AttachmentID      uuid.UUID              `json:"attachmentId,omitzero"`
	Submit            bool                   `json:"submit,omitzero"`
	SupplierID        uuid.UUID              `json:"supplierId,omitzero"`
	IsOutsideContract bool                   `json:"isOutsideContract,omitzero"`
	// EnteredAt is when an entry the phone kept with no connection was typed, by the server's clock as the phone knew it; zero for one sent as
	// it was typed, entered when it arrives (findings row 417).
	EnteredAt moment.Moment `json:"enteredAt,omitzero"`
}

// ContractPayment is how much r counts toward its contract in a table asking columns: the amount it counts, nothing for a payment outside the
// contract (BR-04, redix-api #211 G8): what a contract's payment answers once recorded, and what Add entry's form shows while it is typed.
func (r Request) ContractPayment(columns []structure.Column) fixed.Number {
	if r.IsOutsideContract {
		return 0
	}
	return r.Counted(columns)
}

// Counted is the amount r counts in a table asking columns: as typed, below zero when r sets on the table's one minus column, «سحب مبلغ» or a
// toggle ticked (findings row 517): what the entry keeps, and what every total reads.
func (r Request) Counted(columns []structure.Column) fixed.Number {
	if slices.ContainsFunc(columns, r.setsOn) {
		return -r.Amount
	}
	return r.Amount
}

// setsOn says whether r sets column on: «سحب مبلغ» for the movement type, ticked for a toggle; no other column is ever on (redix-api findings row 517 R3).
func (r Request) setsOn(column structure.Column) bool {
	switch column.Holds {
	case structure.Movement:
		return r.Movement == structure.Minus
	case structure.Toggle:
		return r.ColumnValues.Values[column.Key] == structure.On
	default:
		return false
	}
}

// minusMoved is r with its minus moved from the minus column dropped to taker (findings row 517): taker set on, dropped off, on a copy of
// the column values, so the caller's request keeps its own.
func (r Request) minusMoved(dropped, taker structure.Column) Request {
	r.ColumnValues = r.kept()
	r.turn(dropped, false)
	r.turn(taker, true)
	r.ColumnValues = r.kept()
	return r
}

// turn sets the minus column on or off: «سحب مبلغ» or none for the movement type, ticked or not for a toggle.
func (r *Request) turn(column structure.Column, on bool) {
	switch column.Holds {
	case structure.Movement:
		r.Movement = structure.NotChosen
		if on {
			r.Movement = structure.Minus
		}
	case structure.Toggle:
		r.ColumnValues.Set(column.Key, "")
		if on {
			r.ColumnValues.Set(column.Key, structure.On)
		}
	}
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

// gives says whether the entry gives column something: the fact it holds, or a value under its key. The date, the amount and inside or outside
// the contract are always given; the movement type once chosen (redix-api #211 D2).
func (r Request) gives(column structure.Column) bool {
	switch column.Holds {
	case structure.EntryDate, structure.EntryAmount, structure.Agreement:
		return true
	case structure.Movement:
		return r.Movement != structure.NotChosen
	case structure.Description:
		return r.description() != ""
	case structure.Supplier:
		return r.SupplierID != uuid.Nil
	case structure.Account:
		return r.AccountID != uuid.Nil
	case structure.PaymentMethod:
		return r.PaymentMethodID != uuid.Nil
	case structure.File:
		return r.AttachmentID != uuid.Nil
	default:
		return strings.TrimSpace(r.ColumnValues.Values[column.Key]) != ""
	}
}

// givesMoreThan says whether the entry gives a fact none of columns, those it is asked, holds.
func (r Request) givesMoreThan(columns []structure.Column) bool {
	facts := map[structure.Holds]bool{structure.Movement: r.Movement != structure.NotChosen, structure.Description: r.description() != "", structure.Supplier: r.SupplierID != uuid.Nil,
		structure.Account: r.AccountID != uuid.Nil, structure.PaymentMethod: r.PaymentMethodID != uuid.Nil, structure.File: r.AttachmentID != uuid.Nil,
		structure.Agreement: r.IsOutsideContract}
	for what, given := range facts {
		if _, asked := structure.Held(columns, what); given && !asked {
			return true
		}
	}
	return false
}

// fields is an entry as History keeps it, under the C# property names.
func fields(entry store.Entry) map[string]any {
	return map[string]any{"ProjectId": entry.ProjectID, "Number": entry.Number, "Kind": entry.Kind, "Status": entry.Status, "EntryDate": entry.EntryDate,
		"Amount": entry.Amount, "Movement": entry.Movement, "Description": entry.Description, "ColumnValues": entry.ColumnValues,
		"CreatedByUserId": entry.CreatedByUserID, "CreatedAt": entry.CreatedAt, "ApprovedAt": entry.ApprovedAt}
}

func tooLong(text string, limit int) bool { return utf8.RuneCountInString(text) > limit }

// enteredAt is when typed was entered, «وقت الإدخال»: the moment the phone kept it with no connection, or now, when it arrived - now too for a
// kept moment later than now, from a phone whose clock ran ahead, so no entry is entered at a time still to come (findings row 417). The
// history's line says when it arrived either way.
func (r Request) enteredAt(now moment.Moment) moment.Moment {
	if r.EnteredAt.IsZero() || r.EnteredAt.After(now.Time) {
		return now
	}
	return r.EnteredAt
}
