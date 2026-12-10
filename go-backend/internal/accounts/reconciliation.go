// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/google/uuid"
)

// Updating the actual balances: each account's counted balance against what it should hold (UC-040, redix-api #148).

// Reconciliation is the accounts against the books (ReconciliationView).
type Reconciliation struct {
	At          moment.Moment    `json:"at"`
	Surplus     fixed.Number     `json:"surplus"`
	ActualTotal fixed.Number     `json:"actualTotal"`
	Difference  fixed.Number     `json:"difference"`
	Balances    []AccountBalance `json:"balances"`
	// Figures is what the surplus was worked out from, which the periodic report shows beside it (redix-api #160 B2).
	Figures Figures `json:"-"`
}

// AccountBalance is one account in a reconciliation: what the books say it holds, and what it really held.
type AccountBalance struct {
	AccountID     uuid.UUID    `json:"accountId"`
	AccountName   string       `json:"accountName"`
	Type          AccountType  `json:"type"`
	BooksBalance  fixed.Number `json:"booksBalance"`
	ActualBalance fixed.Number `json:"actualBalance"`
	WasChecked    bool         `json:"wasChecked"`
}

// LatestOf is the surplus now, the latest check's balances and the difference; with no check yet the balances are empty and the difference is
// what the surplus says is missing (UC-041, BR-08).
func LatestOf(ctx context.Context, q *store.Queries, projectID uuid.UUID) (Reconciliation, error) {
	view, actual, err := latestActual(ctx, q, projectID)
	if err != nil {
		return view, err
	}
	figures, err := FiguresOf(ctx, q, projectID, access.Everything)
	if err != nil {
		return view, err
	}
	accounts, err := q.AccountsOf(ctx, projectID)
	moved, movedErr := Balances(ctx, q, projectID, access.Everything)
	for _, account := range accounts {
		held, checked := actual[account.ID]
		if account.IsActive || checked {
			view.Balances = append(view.Balances, AccountBalance{AccountID: account.ID, AccountName: account.Name, Type: AccountType(account.Type),
				BooksBalance: moved[account.ID], ActualBalance: held, WasChecked: checked})
		}
	}
	view.Figures, view.Surplus = figures, figures.Surplus()
	view.Difference = view.ActualTotal - view.Surplus
	return view, errors.Join(err, movedErr)
}

// Actual is what an account really held (ActualBalanceRequest).
type Actual struct {
	AccountID     uuid.UUID    `json:"accountId"`
	ActualBalance fixed.Number `json:"actualBalance"`
}

// Enter keeps what each account really holds as one check of the change's project (FR-24): unknownAccount
// for an account not in the project, invalidAmount for more than two decimals, nothingCounted when no account is (400). It may leave accounts
// out, each shown unchecked (the owner, 24 Nov 2026, redix-api #107 D1). The one way a check is kept, by hand or by a project file's load.
func Enter(c changes.Change, balances []Actual) error {
	accounts, err := c.Q.AccountsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	if len(balances) == 0 {
		return changes.Refuse(http.StatusBadRequest, "nothingCounted")
	}
	for _, row := range balances {
		if !slices.ContainsFunc(accounts, func(account store.AccountsOfRow) bool { return account.ID == row.AccountID }) {
			return changes.Refuse(http.StatusBadRequest, "unknownAccount")
		}
	}
	for _, row := range balances {
		if !row.ActualBalance.IsAcceptableMoney() {
			return changes.Refuse(http.StatusBadRequest, "invalidAmount")
		}
	}
	check := store.AddReconciliationParams{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, At: c.Now, UserID: c.Actor}
	if err := c.Q.AddReconciliation(c.Ctx, check); err != nil {
		return err
	}
	for _, row := range balances {
		if err := c.Q.AddReconciliationBalance(c.Ctx, store.AddReconciliationBalanceParams{ReconciliationID: check.ID, AccountID: row.AccountID,
			ActualBalance: row.ActualBalance}); err != nil {
			return err
		}
	}
	return c.Record(history.Create, "Reconciliations", check.ID, nil, map[string]any{"ProjectId": check.ProjectID, "At": check.At, "UserId": check.UserID})
}

// Reconciled is when the project's latest check was made, the zero moment for none yet, and what it differs from the surplus (UC-041, BR-08): what
// the summary and the periodic report show of it.
func Reconciled(ctx context.Context, q *store.Queries, projectID uuid.UUID) (moment.Moment, fixed.Number, error) {
	view, _, err := latestActual(ctx, q, projectID)
	if err != nil {
		return moment.Moment{}, 0, err
	}
	figures, err := FiguresOf(ctx, q, projectID, access.Everything)
	if err != nil {
		return moment.Moment{}, 0, err
	}
	return view.At, view.ActualTotal - figures.Surplus(), nil
}

// latestActual is the project's latest check, its moment and actual total in a Reconciliation, and each account's actual balance: what
// LatestOf and Reconciled share, Reconciled reading no account's books (findings row 354).
func latestActual(ctx context.Context, q *store.Queries, projectID uuid.UUID) (Reconciliation, map[uuid.UUID]fixed.Number, error) {
	latest, err := q.LatestReconciliation(ctx, projectID)
	if err != nil {
		return Reconciliation{}, nil, err
	}
	view, actual := Reconciliation{}, map[uuid.UUID]fixed.Number{}
	for _, check := range latest {
		view.At = check.At
		balances, err := q.BalancesOf(ctx, check.ID)
		if err != nil {
			return view, actual, err
		}
		for _, row := range balances {
			actual[row.AccountID] = row.ActualBalance
			view.ActualTotal = view.ActualTotal + actual[row.AccountID]
		}
	}
	return view, actual, nil
}
