// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package accounts keeps where a project's money sits - its bank accounts and cash custodies (UC-015, FR-22) - what each holds, the money moved
// between them (FR-23), the checks of what they really hold (UC-041, FR-24), and the project's figures every summary reads
// (redix-api #140).
package accounts

import (
	"context"
	"errors"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/google/uuid"
)

// Balances is what each account of the project that anything moved holds (redix-app #89): what its approved entries moved as
// ledger.Kind.Signed moves them (BR-10, redix-api #225 row 607), plus what transfers brought in, less what they took out. An account nothing moved
// is not among them, and holds nothing. The entries of the tables in unseen, a JSON list, are left out: what someone narrowed sees (#106 D6);
// access.Everything leaves nothing out.
func Balances(ctx context.Context, q *store.Queries, projectID uuid.UUID, unseen string) (map[uuid.UUID]fixed.Number, error) {
	entries, err := q.AccountEntryTotals(ctx, store.AccountEntryTotalsParams{ProjectID: projectID, Approved: ledger.Approved, Unseen: unseen})
	transfers, transfersErr := q.TransferTotals(ctx, projectID)
	balances := map[uuid.UUID]fixed.Number{}
	for _, row := range entries {
		balances[row.AccountID] += row.Kind.Signed(fixed.Number(row.Total))
	}
	for _, row := range transfers {
		balances[row.AccountID] += fixed.Number(row.Total)
	}
	return balances, errors.Join(err, transfersErr)
}

// Figures is a project's money as the BRS reckons it, only ever from what is approved (BR-10): the one owner of revenue, expenses, the partners'
// equity - capital paid in less the distributions taken out (redix-api #226) - net profit and surplus, so the summary, the reconciliation and the
// report cannot disagree.
type Figures struct {
	Revenue, Expenses, PartnersEquity fixed.Number
}

// NetProfit is revenue less expenses, the partners' money never in it (redix-api #226 R4).
func (f Figures) NetProfit() fixed.Number { return f.Revenue - f.Expenses }

// Surplus is everything that came in less everything that went out, the net profit and the partners' equity (BR-07, redix-api #226 R10): what the
// accounts should hold.
func (f Figures) Surplus() fixed.Number { return f.NetProfit() + f.PartnersEquity }

// FiguresOf is the project's figures now, but the entries of the tables in unseen (#106 R6); access.Everything leaves nothing out.
func FiguresOf(ctx context.Context, q *store.Queries, projectID uuid.UUID, unseen string) (Figures, error) {
	kinds, err := q.ApprovedTotalsByKind(ctx, store.ApprovedTotalsByKindParams{ProjectID: projectID, Approved: ledger.Approved, Unseen: unseen})
	var figures Figures
	for _, row := range kinds {
		switch {
		case row.Kind.IsExpense():
			figures.Expenses += fixed.Number(row.Total)
		case row.Kind == ledger.Revenue:
			figures.Revenue += fixed.Number(row.Total)
		default:
			figures.PartnersEquity += row.Kind.Signed(fixed.Number(row.Total))
		}
	}
	return figures, err
}
