// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts

import (
	"cmp"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
)

// Moving money from one account to another (UC-040, redix-app #89 R3, redix-api #148).

// NotesMaxLength is the longest notes a transfer keeps: the API's check, and the number the web's field holds the
// browser to and the app reads (redix-api #107 R8).
const NotesMaxLength = 1000

// TransferRequest is the body POST /projects/{projectId}/transfers reads (FR-23), and what the web's Transfer sends (redix-api #168). ID is the
// transfer's, made where it is typed, so a repeat lands once (findings row 685); none, the server makes one.
type TransferRequest struct {
	ID            uuid.UUID    `json:"id,omitzero"`
	FromAccountID uuid.UUID    `json:"fromAccountId"`
	ToAccountID   uuid.UUID    `json:"toAccountId"`
	Amount        fixed.Number `json:"amount" refuse:"invalidAmount"`
	Date          moment.Date  `json:"date"`
	Notes         string       `json:"notes"`
}

// Transfer moves request's amount between two accounts of c's project, as transfer answers it (FR-23): the rule both doors call, the app's
// route and the web's Transfer (redix-api #168). Its refusals are transfer's. The same person's transfer of the same id is done already, a press
// repeated after a lost answer, and moves nothing again; an id anyone else's transfer holds is transferExists (409), as an entry's is (findings
// row 685).
func Transfer(c changes.Change, request TransferRequest) error {
	repeated, err := c.Q.TransferLanded(c.Ctx, store.TransferLandedParams{ProjectID: c.ProjectID, CreatedByUserID: c.Actor, ID: request.ID})
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil || repeated:
		return err
	default:
		return changes.Refuse(http.StatusConflict, "transferExists")
	}
	from, err := c.Q.AccountOf(c.Ctx, store.AccountOfParams{ID: request.FromAccountID, ProjectID: c.ProjectID})
	to, toErr := c.Q.AccountOf(c.Ctx, store.AccountOfParams{ID: request.ToAccountID, ProjectID: c.ProjectID})
	if err := changes.Unknown(errors.Join(err, toErr), "unknownAccount"); err != nil {
		return err
	}
	balances, err := Balances(c.Ctx, c.Q, c.ProjectID, access.Everything)
	dated, datedErr := zones.MayDate(c.Ctx, c.Q, c.ProjectID, request.Date.Time, c.Now.Time)
	if err := errors.Join(err, datedErr); err != nil {
		return err
	}
	notes := strings.TrimSpace(request.Notes)
	switch {
	case from.ID == to.ID:
		return changes.Refuse(http.StatusBadRequest, "sameAccount")
	case !from.IsActive || !to.IsActive:
		return changes.Refuse(http.StatusBadRequest, "accountDisabled")
	case request.Amount <= 0 || !request.Amount.IsAcceptableMoney():
		return changes.Refuse(http.StatusBadRequest, "invalidAmount")
	case !dated:
		return changes.Refuse(http.StatusBadRequest, "invalidDate")
	case utf8.RuneCountInString(notes) > NotesMaxLength:
		return changes.Refuse(http.StatusBadRequest, "invalidNotes")
	case request.Amount > balances[from.ID]:
		return changes.Refuse(http.StatusBadRequest, "insufficientBalance")
	}
	transfer := store.AddTransferParams{ID: cmp.Or(request.ID, uuid.Must(uuid.NewV7())), ProjectID: c.ProjectID, FromAccountID: from.ID, ToAccountID: to.ID, Amount: request.Amount,
		Date: request.Date, Notes: notes, CreatedByUserID: c.Actor, CreatedAt: c.Now}
	if err := c.Q.AddTransfer(c.Ctx, transfer); err != nil {
		return err
	}
	return c.Record(historyaction.Create, "Transfers", transfer.ID, nil, map[string]any{"ProjectId": transfer.ProjectID, "FromAccountId": transfer.FromAccountID,
		"ToAccountId": transfer.ToAccountID, "Amount": transfer.Amount, "Date": transfer.Date, "Notes": transfer.Notes,
		"CreatedByUserId": transfer.CreatedByUserID, "CreatedAt": transfer.CreatedAt})
}
