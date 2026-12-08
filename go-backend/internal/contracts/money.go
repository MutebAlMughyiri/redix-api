// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

import (
	"context"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/google/uuid"
)

// A contract's money: what was paid and waits inside it, what remains, an overrun, and the word of how it stands (FR-31, BR-04,
// findings row 297, redix-api #148).

// Money is what the ledger holds inside a contract (ContractMoney, BR-04): what was paid, which counts only once approved (BR-10), and what waits
// for approval beside it.
type Money struct {
	Paid, Pending fixed.Total
}

// MoneyOf is what the ledger holds inside each contract of the project, leaving out the entry leftOut, the one being changed; a contract with
// nothing is not among them, and holds nothing.
func MoneyOf(ctx context.Context, q *store.Queries, projectID, leftOut uuid.UUID) (map[uuid.UUID]Money, error) {
	rows, err := q.ContractMoney(ctx, store.ContractMoneyParams{ProjectID: projectID, LeftOut: leftOut})
	money := map[uuid.UUID]Money{}
	for _, row := range rows {
		held := money[row.TableID]
		if row.Status == ledger.Approved {
			held.Paid = held.Paid.Plus(fixed.Counted(fixed.Number(row.Total)))
		} else {
			held.Pending = held.Pending.Plus(fixed.Counted(fixed.Number(row.Total)))
		}
		money[row.TableID] = held
	}
	return money, err
}

// HasNoValue says whether the contract has no value set yet, a value of 0 (redix-api #197): the one answer every reader asks, such a contract having no
// remaining and never overrun.
func HasNoValue(contract store.Contract) bool { return contract.Value == 0 }

// Remaining is the contract's value less what was paid, below zero once overrun; nothing for a contract with no value, which has no remaining
// (Contract.RemainingAfter, BR-04).
func Remaining(contract store.Contract, paid fixed.Total) fixed.Total {
	if HasNoValue(contract) {
		return fixed.Total{}
	}
	return fixed.Counted(contract.Value).Minus(paid)
}

// Overrun says whether paid goes beyond the contract's value, which shows an alert; never for a contract with no value (Contract.IsOverrunBy).
func Overrun(contract store.Contract, paid fixed.Total) bool {
	return !HasNoValue(contract) && paid.Number() > contract.Value
}

// standingWordKeyOf is the word of how contract stands with paid inside it, which its chip shows (findings row 297): disabled, then overrun,
// then with no value, then not started while nothing was paid, else running.
func standingWordKeyOf(contract store.Contract, paid fixed.Total) string {
	switch {
	case !contract.IsActive:
		return "contracts.disabled"
	case Overrun(contract, paid):
		return "contracts.overrun"
	case HasNoValue(contract):
		return "contracts.noValue"
	case paid.Number() == 0:
		return "contracts.notStarted"
	}
	return "contracts.running"
}

// Standing is what a contract stands at with a payment counted inside it on top of what the ledger holds of it: what was paid, what waits, what
// remains after the payment, and whether it goes beyond the value (ContractorPaymentView, BR-04).
type Standing struct {
	Paid, Pending, RemainingAfter fixed.Total
	IsOverrun                     bool
}

// StandingOf is how contract stands with payment counted inside it on top of held, nothing for a payment outside it: the one owner of a payment's
// answer and of the web's Add entry figures (redix-api #166).
func StandingOf(contract store.Contract, held Money, payment fixed.Total) Standing {
	counted := held.Paid.Plus(held.Pending).Plus(payment)
	return Standing{Paid: held.Paid, Pending: held.Pending, RemainingAfter: Remaining(contract, counted), IsOverrun: Overrun(contract, counted)}
}

// StandingIn is the contract contractID of projectID and how it stands with payment counted inside it, leaving out the entry leftOut, the one
// being changed. The error is the database's.
func StandingIn(ctx context.Context, q *store.Queries, projectID, contractID, leftOut uuid.UUID, payment fixed.Total) (store.Contract, Standing, error) {
	contract, err := q.ContractOf(ctx, store.ContractOfParams{ID: contractID, ProjectID: projectID})
	if err != nil {
		return store.Contract{}, Standing{}, err
	}
	money, err := MoneyOf(ctx, q, projectID, leftOut)
	if err != nil {
		return store.Contract{}, Standing{}, err
	}
	return contract.Contract, StandingOf(contract.Contract, money[contractID], payment), nil
}
