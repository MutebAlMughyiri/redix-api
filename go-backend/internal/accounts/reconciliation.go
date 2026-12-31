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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/google/uuid"
)

// Updating the actual balances: each account's counted balance against what it should hold (UC-040, redix-api #148).

// Reconciliation is the accounts against the books. ActualTotal and Difference are what the latest check counted and found when it was saved,
// which no entry approved after it moves (the owner, 27 Dec 2026, redix-api #227).
type Reconciliation struct {
	At          moment.Moment    `json:"at"`
	Surplus     fixed.Number     `json:"surplus"`
	ActualTotal fixed.Number     `json:"actualTotal"`
	Difference  fixed.Number     `json:"difference"`
	Balances    []AccountBalance `json:"balances"`
	// Figures is what the surplus was worked out from, which the periodic report shows beside it (redix-api #160 B2).
	Figures Figures `json:"-"`
	// UnlistedBooks is the books balance of the accounts Balances leaves out, disabled and never counted, which every count holds at it.
	UnlistedBooks fixed.Number `json:"unlistedBooks"`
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

// CountedTotal is what the accounts held by a count, counted holding each account it counted: an account it left out at its books balance, so it
// adds nothing to the difference, the surplus staying what the total is set against (the owner, 27 Dec 2026, findings row 588). The web's count
// as typed and the app's preview work it out the same way.
func (r Reconciliation) CountedTotal(counted map[uuid.UUID]fixed.Number) fixed.Number {
	total := r.UnlistedBooks
	for _, balance := range r.Balances {
		held, isCounted := counted[balance.AccountID]
		if !isCounted {
			held = balance.BooksBalance
		}
		total += held
	}
	return total
}

// DifferenceOf is what a count holding counted differs from the surplus (BR-08): its counted total less the surplus. The one owner of the difference,
// of a kept count's and of the web's count as typed; the app's screen previews it the same way (findings row 605).
func (r Reconciliation) DifferenceOf(counted map[uuid.UUID]fixed.Number) fixed.Number {
	return r.CountedTotal(counted) - r.Surplus
}

// BooksTotal is what the approved entries and transfers say every account holds now (BR-10), counted or not: the accounts' total a periodic report
// carries (the owner, 27 Dec 2026, redix-api #227 D1).
func (r Reconciliation) BooksTotal() fixed.Number {
	return r.CountedTotal(nil)
}

// LatestOf is the surplus now, the latest check's balances, and the total it counted and the difference it found when it was saved (redix-api
// #227); with no check yet the balances are empty and the difference is what the surplus says is missing (UC-041, BR-08).
func LatestOf(ctx context.Context, q *store.Queries, projectID uuid.UUID) (Reconciliation, error) {
	view, actual, err := latestCheckOf(ctx, q, projectID)
	if err != nil {
		return Reconciliation{}, err
	}
	accounts, err := q.AccountsOf(ctx, projectID)
	moved, movedErr := Balances(ctx, q, projectID, access.Everything)
	for _, account := range accounts {
		held, checked := actual[account.ID]
		if account.IsActive || checked {
			view.Balances = append(view.Balances, AccountBalance{AccountID: account.ID, AccountName: account.Name, Type: AccountType(account.Type),
				BooksBalance: moved[account.ID], ActualBalance: held, WasChecked: checked})
		} else {
			view.UnlistedBooks += moved[account.ID]
		}
	}
	return view, errors.Join(err, movedErr)
}

// latestCheckOf is when the latest check was made, the surplus now, and the total that check counted and the difference it found when it was
// saved, each account it counted at what it held; with no count yet the difference is what the surplus says is missing (UC-041, BR-08). What
// LatestOf adds the balances to and Reconciled answers alone, so the summary works out no balance it does not show (redix-api #232, step 10a).
func latestCheckOf(ctx context.Context, q *store.Queries, projectID uuid.UUID) (Reconciliation, map[uuid.UUID]fixed.Number, error) {
	check, actual, err := latestActual(ctx, q, projectID)
	if err != nil {
		return Reconciliation{}, actual, err
	}
	figures, err := FiguresOf(ctx, q, projectID, access.Everything)
	view := Reconciliation{At: check.At, Figures: figures, Surplus: figures.Surplus()}
	view.Difference = -view.Surplus
	if len(actual) > 0 {
		view.ActualTotal, view.Difference = check.ActualTotal, check.Difference
	}
	return view, actual, err
}

// Actual is what an account really held.
type Actual struct {
	AccountID     uuid.UUID    `json:"accountId"`
	ActualBalance fixed.Number `json:"actualBalance"`
}

// Enter keeps what each account really holds as one check of the change's project (FR-24): unknownAccount
// for an account not in the project, invalidAmount for more than two decimals, nothingCounted when no account is (400). It may leave accounts
// out, each shown unchecked (the owner, 24 Nov 2026, redix-api #107 D1). It keeps the total counted and the difference found as the count's screen
// shows them, which no entry approved after it moves (redix-api #227). The one way a check is kept, by hand or by a project file's load.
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
	latest, err := LatestOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return err
	}
	counted := map[uuid.UUID]fixed.Number{}
	for _, row := range balances {
		counted[row.AccountID] = row.ActualBalance
	}
	check := store.AddReconciliationParams{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, At: c.Now, UserID: c.Actor,
		ActualTotal: latest.CountedTotal(counted), Difference: latest.DifferenceOf(counted)}
	if err := c.Q.AddReconciliation(c.Ctx, check); err != nil {
		return err
	}
	for _, row := range balances {
		if err := c.Q.AddReconciliationBalance(c.Ctx, store.AddReconciliationBalanceParams{ReconciliationID: check.ID, AccountID: row.AccountID,
			ActualBalance: row.ActualBalance}); err != nil {
			return err
		}
	}
	return c.Record(historyaction.Create, "Reconciliations", check.ID, nil, map[string]any{"ProjectId": check.ProjectID, "At": check.At, "UserId": check.UserID})
}

// Reconciled is when the project's latest check was made, the zero moment for none yet, and what it differs from the surplus (UC-041, BR-08): what
// the summary and the periodic report show of it, as LatestOf works it out. A check keeps the difference it found when it was saved, so the
// project's figures are read only while there is none (redix-api #232).
func Reconciled(ctx context.Context, q *store.Queries, projectID uuid.UUID) (moment.Moment, fixed.Number, error) {
	check, actual, err := latestActual(ctx, q, projectID)
	if err != nil || len(actual) > 0 {
		return check.At, check.Difference, err
	}
	view, _, err := latestCheckOf(ctx, q, projectID)
	return view.At, view.Difference, err
}

// latestActual is the project's latest check, the zero one for none yet, and each account it counted at what it held.
func latestActual(ctx context.Context, q *store.Queries, projectID uuid.UUID) (store.Reconciliation, map[uuid.UUID]fixed.Number, error) {
	latest, err := q.LatestReconciliation(ctx, projectID)
	if err != nil {
		return store.Reconciliation{}, nil, err
	}
	check, actual := store.Reconciliation{}, map[uuid.UUID]fixed.Number{}
	for _, check = range latest {
		balances, err := q.BalancesOf(ctx, check.ID)
		if err != nil {
			return check, actual, err
		}
		for _, row := range balances {
			actual[row.AccountID] = row.ActualBalance
		}
	}
	return check, actual, nil
}
