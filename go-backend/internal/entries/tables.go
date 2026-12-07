// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// table is a table an entry goes into (EntryTable, redix-api #110, #193), with its line and item and the columns its entry is asked.
type table struct {
	structure.Table
	line    structure.Line
	item    structure.Item
	columns []structure.Column
}

// entryKind is the kind of an entry of the table: a contract's is a payment, and a named table's is its item's side's.
func (t table) entryKind() int64 {
	switch {
	case t.Kind == structure.ContractTable:
		return ledger.ContractorPayment
	case t.isRevenue():
		return ledger.Revenue
	default:
		return ledger.Purchase
	}
}

// keep keeps that entry is in the table, a contract's inside it or outside (FR-13).
func (t table) keep(c changes.Change, r Request, entry store.Entry) error {
	row := store.EntryTable{EntryID: entry.ID, TableID: t.ID, IsOutsideContract: t.Kind == structure.ContractTable && r.IsOutsideContract}
	return addDetail(c, "EntryTables", entry.ID, placeFields(row), func() error { return c.Q.AddEntryTable(c.Ctx, store.AddEntryTableParams(row)) })
}

func placeFields(row store.EntryTable) map[string]any {
	return map[string]any{"TableId": row.TableID, "IsOutsideContract": row.IsOutsideContract}
}

// addDetail writes a row of the entry entryID by write, with its History line of creation, whose record is the entry, the row's key.
func addDetail(c changes.Change, table string, entryID uuid.UUID, values map[string]any, write func() error) error {
	if err := write(); err != nil {
		return err
	}
	return c.Record(history.Create, table, entryID, nil, values)
}

// recordedView is a recorded entry, as the API kept it (RecordedEntryView): what recording it answers, and sending it again (redix-api #76 row 486).
type recordedView struct {
	ID     uuid.UUID   `json:"id"`
	Number int64       `json:"number"`
	Status named       `json:"status"`
	Amount fixed.Total `json:"amount"`
}

// recordedViewOf is entry as recordedView answers it, with amount as its total.
func recordedViewOf(entry store.Entry, amount fixed.Total) recordedView {
	return recordedView{ID: entry.ID, Number: entry.Number, Status: statusOf(entry.Status), Amount: amount}
}

// paymentView is a recorded contractor payment and what its contract stands at with it (ContractorPaymentView, BR-04).
type paymentView struct {
	recordedView
	Paid           fixed.Total `json:"paid"`
	Pending        fixed.Total `json:"pending"`
	RemainingAfter fixed.Total `json:"remainingAfter"`
	IsOverrun      bool        `json:"isOverrun"`
}

// answer is what recording entry answers: the entry as kept, with its contract's figures for a contract's payment.
func (t table) answer(c changes.Change, r Request, entry store.Entry, amount fixed.Total) (any, error) {
	if t.Kind != structure.ContractTable {
		return recordedViewOf(entry, amount), nil
	}
	payment := amount
	if r.IsOutsideContract {
		payment = fixed.Total{}
	}
	_, standing, err := contracts.StandingIn(c.Ctx, c.Q, c.ProjectID, t.ID, entry.ID, payment)
	return paymentView{recordedView: recordedViewOf(entry, amount), Paid: standing.Paid, Pending: standing.Pending, RemainingAfter: standing.RemainingAfter,
		IsOverrun: standing.IsOverrun}, err
}

// isRevenue says whether the table is on the revenue side (EntryTable.IsRevenue): entered by whoever moves money into any active account, with no
// deduction.
func (t table) isRevenue() bool { return structure.ItemType(t.item.Type).IsRevenue() }
