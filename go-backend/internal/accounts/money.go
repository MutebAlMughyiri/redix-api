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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/google/uuid"
)

// Balances is what each account of the project that anything moved holds (redix-app #89): what its approved entries moved as
// ledger.Kind.Signed moves them (BR-10, redix-api #225 row 607), plus what transfers brought in, less what they took out. An account nothing moved
// is not among them, and holds nothing. The entries of the tables in unseen, a JSON list, are left out: what someone narrowed sees (#106 D6);
// access.Everything leaves nothing out.
func Balances(ctx context.Context, q *store.Queries, projectID uuid.UUID, unseen string) (map[uuid.UUID]fixed.Number, error) {
	entries, err := q.AccountEntryTotals(ctx, store.AccountEntryTotalsParams{ProjectID: projectID, Status: ledger.Approved, Unseen: unseen})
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

// WaitingOut is what waits to leave each account of the project: every entry waiting for approval that ledger.Kind.Signed takes out of it (the
// owner, 10 Nov 2026), but the entries of the tables in unseen, a JSON list, as Balances leaves them out (#106 D6). The error is the database's.
func WaitingOut(ctx context.Context, q *store.Queries, projectID uuid.UUID, unseen string) (map[uuid.UUID]fixed.Number, error) {
	entries, err := q.AccountEntryTotals(ctx, store.AccountEntryTotalsParams{ProjectID: projectID, Status: ledger.PendingApproval, Unseen: unseen})
	waiting := map[uuid.UUID]fixed.Number{}
	for _, row := range entries {
		if moved := row.Kind.Signed(fixed.Number(row.Total)); moved < 0 {
			waiting[row.AccountID] -= moved
		}
	}
	return waiting, err
}

// Figures is a project's money as the BRS reckons it, only ever from what is approved (BR-10): the one owner of revenue, sales, expenses and the
// partners' equity - capital paid in less the distributions taken out (redix-api #226) - and of what is worked out from them (BR-07, #229 D3), so
// the summary, the reconciliation and the report cannot disagree.
type Figures struct {
	Revenue, Sales, Expenses, PartnersEquity fixed.Number
}

// NetCost is what the project cost: its expenses less its revenue, sales never in it (BR-07, redix-api #229 R5).
func (f Figures) NetCost() fixed.Number { return f.Expenses - f.Revenue }

// NetProfit is the sales less the net cost: the figure revenue less expenses gave while sales were revenue, the partners' money never in it
// (BR-07, redix-api #226 R4, #229 R10).
func (f Figures) NetProfit() fixed.Number { return f.Sales - f.NetCost() }

// ProfitPercent is the net profit as a part of the net cost, 0 while the project cost nothing (BR-07, redix-api #229 R11): a share, written
// with ten decimals as a partner's share and the profit rate are (the owner, 28 Dec 2026).
func (f Figures) ProfitPercent() fixed.Share { return fixed.ShareOf(f.NetProfit(), f.NetCost()) }

// Surplus is the capital less the net cost, plus the sales, less the distributions (BR-07, redix-api #226 R10, #229 R5): what the accounts
// should hold.
func (f Figures) Surplus() fixed.Number { return f.NetProfit() + f.PartnersEquity }

// CompletionPercent is how far the project's money has been spent, expenses ÷ (expenses + surplus), what came in whatever it was: the figure
// revenue gave while the capital was revenue (redix-api #226 D8).
func (f Figures) CompletionPercent() fixed.Number {
	return fixed.Percent(f.Expenses, f.Expenses+f.Surplus())
}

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
		case row.Kind == ledger.Sale:
			figures.Sales += fixed.Number(row.Total)
		default:
			figures.PartnersEquity += row.Kind.Signed(fixed.Number(row.Total))
		}
	}
	return figures, err
}
