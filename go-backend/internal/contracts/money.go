// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

import (
	"context"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// A contract's money: what was paid and waits inside it, what remains, an overrun, and the word of how it stands (FR-31, BR-04,
// findings row 297, redix-api #148).

// Money is what the ledger holds inside a contract (BR-04): what was paid, which counts only once approved (BR-10), and what waits
// for approval beside it.
type Money struct {
	Paid, Pending fixed.Number
}

// MoneyOf is what the ledger holds inside each of contracts, leaving out the entry leftOut, the one being changed; a contract with nothing is
// not among them, and holds nothing.
func MoneyOf(ctx context.Context, q *store.Queries, contracts []uuid.UUID, leftOut uuid.UUID) (map[uuid.UUID]Money, error) {
	rows, err := q.ContractMoney(ctx, store.ContractMoneyParams{Contracts: db.IDList(contracts), ContractorPayment: ledger.ContractorPayment, LeftOut: leftOut,
		PendingApproval: ledger.PendingApproval, Approved: ledger.Approved})
	money := map[uuid.UUID]Money{}
	for _, row := range rows {
		held := money[row.TableID]
		if row.Status == ledger.Approved {
			held.Paid = held.Paid + fixed.Number(row.Total)
		} else {
			held.Pending = held.Pending + fixed.Number(row.Total)
		}
		money[row.TableID] = held
	}
	return money, err
}

// HasNoValue says whether the contract has no value set yet, a value of 0 (redix-api #197): the one answer every reader asks, such a contract having no
// remaining and never overrun.
func HasNoValue(contract store.Contract) bool { return contract.Value == 0 }

// Remaining is the contract's value less what was paid, below zero once overrun; nothing for a contract with no value, which has no remaining
// (BR-04).
func Remaining(contract store.Contract, paid fixed.Number) fixed.Number {
	if HasNoValue(contract) {
		return 0
	}
	return contract.Value - paid
}

// Overrun says whether paid goes beyond the contract's value, which shows an alert; never for a contract with no value.
func Overrun(contract store.Contract, paid fixed.Number) bool {
	return !HasNoValue(contract) && paid > contract.Value
}

// standingWordKeyOf is the word of how contract stands with paid inside it, which its chip shows (findings row 297): disabled, then overrun,
// then with no value, then not started while nothing was paid, else running.
func standingWordKeyOf(contract store.Contract, paid fixed.Number) string {
	switch {
	case !contract.IsActive:
		return translations.ContractsDisabled
	case Overrun(contract, paid):
		return translations.ContractsOverrun
	case HasNoValue(contract):
		return translations.ContractsNoValue
	case paid == 0:
		return translations.ContractsNotStarted
	}
	return translations.ContractsRunning
}

// Standing is what a contract stands at with a payment counted inside it on top of what the ledger holds of it: what was paid, what waits, what
// remains after the payment, and whether it goes beyond the value (BR-04).
type Standing struct {
	Paid, Pending, RemainingAfter fixed.Number
	IsOverrun                     bool
}

// StandingOf is how contract stands with payment counted inside it on top of held, nothing for a payment outside it: the one owner of a payment's
// answer and of the web's Add entry figures (redix-api #166).
func StandingOf(contract store.Contract, held Money, payment fixed.Number) Standing {
	counted := held.Paid + held.Pending + payment
	return Standing{Paid: held.Paid, Pending: held.Pending, RemainingAfter: Remaining(contract, counted), IsOverrun: Overrun(contract, counted)}
}

// StandingIn is the contract contractID of projectID and how it stands with payment counted inside it, leaving out the entry leftOut, the one
// being changed. The error is the database's.
func StandingIn(ctx context.Context, q *store.Queries, projectID, contractID, leftOut uuid.UUID, payment fixed.Number) (store.Contract, Standing, error) {
	contract, err := q.ContractOf(ctx, store.ContractOfParams{ID: contractID, ProjectID: projectID})
	if err != nil {
		return store.Contract{}, Standing{}, err
	}
	money, err := MoneyOf(ctx, q, []uuid.UUID{contractID}, leftOut)
	if err != nil {
		return store.Contract{}, Standing{}, err
	}
	return contract.Contract, StandingOf(contract.Contract, money[contractID], payment), nil
}
