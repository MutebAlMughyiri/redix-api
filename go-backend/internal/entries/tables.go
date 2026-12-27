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

// entryKind is the kind an entry of the table is: a payment in a contract, and in a named table the kind its item's side gives (redix-api #226 D0).
func (t table) entryKind() ledger.Kind {
	if t.Kind == structure.ContractTable {
		return ledger.ContractorPayment
	}
	return [...]ledger.Kind{structure.Expenses: ledger.Purchase, structure.Revenue: ledger.Revenue, structure.PartnersEquity: ledger.PartnersEquity}[t.item.Side]
}

// counted is the amount typed counts in t, what the entry keeps: as its minus column says (findings row 517), but a payout of «توزيعات الأرباح»
// is taken out of its account unless it came back, «مرتجع» ticked, where no «نوع الحركة» says which way it went (the owner, 27 Dec 2026, findings
// row 677).
func (t table) counted(typed Request) fixed.Number {
	if structure.BuiltIn(t.item.BuiltIn) == structure.Distributions && typed.Movement == structure.NotChosen {
		return -typed.Counted(t.columns)
	}
	return typed.Counted(t.columns)
}

// placeOf is the row saying that the entry entryID is in the table, a contract's inside it or outside as r says (FR-13).
func (t table) placeOf(r Request, entryID uuid.UUID) store.EntryTable {
	return store.EntryTable{EntryID: entryID, TableID: t.ID, IsOutsideContract: t.Kind == structure.ContractTable && r.IsOutsideContract}
}

// keep keeps that entry is in the table, a contract's inside it or outside (FR-13).
func (t table) keep(c changes.Change, r Request, entry store.Entry) error {
	row := t.placeOf(r, entry.ID)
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

// recordedView is a recorded entry, as the API kept it: what recording it answers, and sending it again (redix-api #76 row 486).
type recordedView struct {
	ID     uuid.UUID     `json:"id"`
	Number int64         `json:"number"`
	Status ledger.Status `json:"status"`
	Amount fixed.Number  `json:"amount"`
}

// recordedViewOf is entry as recordedView answers it.
func recordedViewOf(entry store.Entry) recordedView {
	return recordedView{ID: entry.ID, Number: entry.Number, Status: entry.Status, Amount: entry.Amount}
}

// paymentView is a recorded contractor payment and what its contract stands at with it (BR-04).
type paymentView struct {
	recordedView
	Paid           fixed.Number `json:"paid"`
	Pending        fixed.Number `json:"pending"`
	RemainingAfter fixed.Number `json:"remainingAfter"`
	IsOverrun      bool         `json:"isOverrun"`
}

// answer is what recording entry answers: the entry as kept, with its contract's figures for a contract's payment.
func (t table) answer(c changes.Change, r Request, entry store.Entry) (any, error) {
	if t.Kind != structure.ContractTable {
		return recordedViewOf(entry), nil
	}
	_, standing, err := contracts.StandingIn(c.Ctx, c.Q, c.ProjectID, t.ID, entry.ID, r.ContractPayment(t.columns))
	if err != nil {
		return nil, err
	}
	return paymentView{recordedView: recordedViewOf(entry), Paid: standing.Paid, Pending: standing.Pending, RemainingAfter: standing.RemainingAfter,
		IsOverrun: standing.IsOverrun}, nil
}

// isExpense says whether the table's entries are expenses, into the accounts an expense is offered; revenue and the partners' money go into any
// active account (redix-api #208 R3, #226 G6), their movement type «سحب مبلغ» taking money out (redix-api #211 D7).
func (t table) isExpense() bool { return t.entryKind().IsExpense() }
