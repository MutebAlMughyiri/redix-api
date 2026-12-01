// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package partners

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// A project's capital: each partner's share and their movements (UC-040, redix-api #109, #148).

// CapitalLine is one partner's capital and share of the whole (CapitalLineView).
type CapitalLine struct {
	ID           uuid.UUID     `json:"id"`
	Name         string        `json:"name"`
	Balance      fixed.Total   `json:"balance"`
	SharePercent fixed.Written `json:"sharePercent"`
}

// Capital is the capital of the partners shows keeps and each one's balance and share (BR-05, BR-28), the largest balance first
// (CapitalEndpoints.ViewOfAsync): the one owner of the capital screen and the periodic report's partners. A partner a person does not see leaves
// their total, as any table leaves their sums, and each line keeps its share of the whole capital (the owner, 24 Nov 2026, #184 D5).
func Capital(ctx context.Context, q *store.Queries, projectID uuid.UUID, shows func(uuid.UUID) bool) (fixed.Total, []CapitalLine, error) {
	partners, err := q.PartnersOf(ctx, projectID)
	movements, movementsErr := q.CapitalMovements(ctx, projectID)
	if err := errors.Join(err, movementsErr); err != nil {
		return fixed.Total{}, nil, err
	}
	held := balances(movements)
	whole := fixed.Total{}
	for _, balance := range held {
		whole = whole.Plus(balance)
	}
	total := fixed.Total{}
	var lines []CapitalLine
	for _, partner := range partners {
		if !partner.IsDeleted && shows(partner.ID) {
			total = total.Plus(held[partner.ID])
			lines = append(lines, CapitalLine{ID: partner.ID, Name: partner.Name, Balance: held[partner.ID], SharePercent: fixed.Percent(held[partner.ID].Number(), whole.Number(), 10, true)})
		}
	}
	slices.SortStableFunc(lines, func(a, b CapitalLine) int {
		if a.Balance.Number() != b.Balance.Number() {
			return int(b.Balance.Number() - a.Balance.Number())
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})
	return total, lines, nil
}

// Movement is one of a partner's approved movements, as GET /projects/{projectId}/partners/{partnerId}/movements answers them (UC-040) and the
// web's panel lists them.
type Movement struct {
	ID           uuid.UUID   `json:"id"`
	MovementName string      `json:"movementName"`
	Date         moment.Date `json:"date"`
	Amount       fixed.Total `json:"amount"`
	Description  string      `json:"description"`
	AccountName  string      `json:"accountName"`
	AttachmentID string      `json:"attachmentId"`
	ContentType  string      `json:"contentType"`
	FileName     string      `json:"fileName"`
}

// MovementsOf is the partner partnerID's approved movements in projectID, newest first, as movements answers them (UC-040): the rule both doors
// call, the app's route and the web's details panel (redix-api #169). changes.NotFound for a partner caller may not see, or none; otherwise the
// error is the database's.
func MovementsOf(ctx context.Context, read *store.Queries, projectID, partnerID uuid.UUID, caller access.Caller) ([]Movement, error) {
	partners, err := read.PartnersOf(ctx, projectID)
	if err == nil && (!caller.Access.Sees(projectID, partnerID) || !slices.ContainsFunc(partners, func(partner store.Partner) bool { return partner.ID == partnerID })) {
		err = changes.NotFound
	}
	if err != nil {
		return nil, err
	}
	movements, err := read.CapitalMovements(ctx, projectID)
	moved := make([]uuid.UUID, 0, len(movements))
	for _, row := range movements {
		moved = append(moved, row.ID)
	}
	accounts, accountsErr := read.AccountsOf(ctx, projectID)
	files, filesErr := read.EntryFilesOf(ctx, db.IDList(moved))
	items, itemsErr := read.ItemsOf(ctx, projectID)
	columns, columnsErr := read.ColumnsOf(ctx, projectID)
	if err := errors.Join(err, accountsErr, filesErr, itemsErr, columnsErr); err != nil {
		return nil, err
	}
	accountName := map[uuid.UUID]string{}
	for _, account := range accounts {
		accountName[account.ID] = account.Name
	}
	var capitalColumns []store.ItemColumn
	for _, item := range items {
		for _, column := range columns {
			if item.Type == int64(structure.Capital) && column.ItemID == item.ID && !column.IsHidden {
				capitalColumns = append(capitalColumns, column)
			}
		}
	}
	var views []Movement
	for _, row := range movements {
		if row.PartnerID != partnerID || row.Status != ledger.Approved {
			continue
		}
		movementName, err := structure.ChoiceNameIn(capitalColumns, row.ColumnValues)
		if err != nil {
			return nil, err
		}
		one := Movement{ID: row.ID, MovementName: movementName, Date: row.EntryDate, Amount: ledger.Signed(row.Kind, fixed.Counted(row.Amount)),
			Description: row.Description, AccountName: accountName[row.AccountID]}
		for _, file := range files {
			if file.EntryID == row.ID {
				one.AttachmentID, one.ContentType, one.FileName = file.AttachmentID.String(), file.ContentType, file.FileName
				break
			}
		}
		views = append(views, one)
	}
	return views, nil
}
