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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// What a table of an item's sheet prints (ItemTableKind).
const (
	generalTable int64 = iota
	subgroupTable
	contractTable
	partnerTable
)

var tableKinds = web.Enum{"general", "subgroup", "contract", "partner"}

// table is a table an entry goes into (EntryTable, redix-api #110): its line and item, its id - a group's, a contract's or a partner's - its name
// in the picker, what it is in the item's sheet and its place there, the columns its entry is asked, and its form, what its kind adds.
type table struct {
	line    structure.Line
	item    structure.Item
	id      uuid.UUID
	name    string
	kind    int64
	place   int64
	columns []structure.Column
	form    form
}

// form is what one kind of table adds to every entry (PurchaseTable, ContractTable, RevenueTable, PartnerTable).
type form interface {
	entryKind(sign structure.Sign) int64
	amount(r Request, sign structure.Sign) fixed.Total
	keep(c changes.Change, r Request, entry store.Entry, t table) error
	answer(c changes.Change, r Request, entry store.Entry, amount fixed.Total) (any, error)
}

// expense is what the forms of expenses share.
type expense struct{}

func (expense) amount(r Request, sign structure.Sign) fixed.Total {
	return amountOf(r.Amount.Total(), sign)
}

func (expense) answer(_ changes.Change, _ Request, entry store.Entry, amount fixed.Total) (any, error) {
	return recordedView{ID: entry.ID, Status: statusOf(entry.Status), Amount: amount}, nil
}

// amountOf is total, taken away when the choice of the table's signed list is minus, as a credit note takes away what its bill counted
// (EntryTable.AmountOf, redix-api #119 D4, #129).
func amountOf(total fixed.Total, sign structure.Sign) fixed.Total {
	if sign == structure.Minus {
		return fixed.Total{}.Minus(total)
	}
	return total
}

// recordedView is a recorded entry, as the API kept it (RecordedEntryView).
type recordedView struct {
	ID     uuid.UUID   `json:"id"`
	Status named       `json:"status"`
	Amount fixed.Total `json:"amount"`
}

// purchaseForm is a purchase table (PurchaseTable, UC-022, FR-08): a group of an item that takes purchases.
type purchaseForm struct {
	expense
	subgroup store.Subgroup
}

func (purchaseForm) entryKind(structure.Sign) int64 { return ledger.Purchase }

func (f purchaseForm) keep(c changes.Change, _ Request, entry store.Entry, t table) error {
	return keepExpense(c, entry, t.item.ID, f.subgroup.ID)
}

// keepExpense keeps where every expense is, in its item's group subgroupID.
func keepExpense(c changes.Change, entry store.Entry, itemID, subgroupID uuid.UUID) error {
	return addDetail(c, "ExpenseDetails", entry.ID, map[string]any{"ItemId": itemID, "SubgroupId": subgroupID},
		func() error {
			return c.Q.AddExpenseDetails(c.Ctx, store.AddExpenseDetailsParams{EntryID: entry.ID, ItemID: itemID, SubgroupID: subgroupID})
		})
}

// addDetail writes a row of the entry entryID by write, with its History line of creation, whose record is the entry, the row's key.
func addDetail(c changes.Change, table string, entryID uuid.UUID, values map[string]any, write func() error) error {
	if err := write(); err != nil {
		return err
	}
	return c.Record(history.Create, table, entryID, nil, values)
}

// contractForm is a contract's payments (ContractTable, FR-12): its entry goes under the item's general group, inside or outside the contract
// (FR-13), and recording it answers the contract's figures with it.
type contractForm struct {
	expense
	contract store.Contract
	general  uuid.UUID
}

func (contractForm) entryKind(structure.Sign) int64 { return ledger.ContractorPayment }

func (f contractForm) keep(c changes.Change, r Request, entry store.Entry, t table) error {
	if err := keepExpense(c, entry, t.item.ID, f.general); err != nil {
		return err
	}
	return addDetail(c, "ContractorPaymentDetails", entry.ID, map[string]any{"ContractId": f.contract.ID, "IsOutsideContract": r.IsOutsideContract},
		func() error {
			return c.Q.AddPaymentDetails(c.Ctx, store.AddPaymentDetailsParams{EntryID: entry.ID, ContractID: f.contract.ID, IsOutsideContract: r.IsOutsideContract})
		})
}

// paymentView is a recorded contractor payment and what its contract stands at with it (ContractorPaymentView, BR-04).
type paymentView struct {
	ID             uuid.UUID   `json:"id"`
	Status         named       `json:"status"`
	Amount         fixed.Total `json:"amount"`
	Paid           fixed.Total `json:"paid"`
	Pending        fixed.Total `json:"pending"`
	RemainingAfter fixed.Total `json:"remainingAfter"`
	IsOverrun      bool        `json:"isOverrun"`
}

func (f contractForm) answer(c changes.Change, r Request, entry store.Entry, amount fixed.Total) (any, error) {
	money, err := contracts.MoneyOf(c.Ctx, c.Q, c.ProjectID, entry.ID)
	payment := amount
	if r.IsOutsideContract {
		payment = fixed.Total{}
	}
	standing := contracts.StandingOf(f.contract, money[f.contract.ID], payment)
	return paymentView{ID: entry.ID, Status: statusOf(entry.Status), Amount: amount, Paid: standing.Paid, Pending: standing.Pending,
		RemainingAfter: standing.RemainingAfter, IsOverrun: standing.IsOverrun}, err
}

// revenueForm is a revenue item's group (RevenueTable, FR-38, redix-api #101): money coming in.
type revenueForm struct {
	expense
	subgroup store.Subgroup
}

func (revenueForm) entryKind(structure.Sign) int64 { return ledger.Revenue }

func (f revenueForm) keep(c changes.Change, _ Request, entry store.Entry, t table) error {
	return addDetail(c, "RevenueDetails", entry.ID, map[string]any{"ItemId": t.item.ID, "SubgroupId": f.subgroup.ID},
		func() error {
			return c.Q.AddRevenueDetails(c.Ctx, store.AddRevenueDetailsParams{EntryID: entry.ID, ItemID: t.item.ID, SubgroupID: f.subgroup.ID})
		})
}

// partnerForm is a partner, a table of the project's capital (PartnerTable, redix-api #109): money they put in, or take out when the choice of its
// movement type says minus (BR-05, BR-06).
type partnerForm struct {
	expense
	partner store.Partner
}

func (partnerForm) entryKind(sign structure.Sign) int64 {
	if sign == structure.Minus {
		return ledger.CapitalOut
	}
	return ledger.CapitalIn
}

// amount is the total as typed: what a movement does to the capital is its kind's to say.
func (partnerForm) amount(r Request, _ structure.Sign) fixed.Total { return r.Amount.Total() }

func (f partnerForm) keep(c changes.Change, _ Request, entry store.Entry, _ table) error {
	return addDetail(c, "CapitalMovementDetails", entry.ID, map[string]any{"PartnerId": f.partner.ID},
		func() error {
			return c.Q.AddCapitalDetails(c.Ctx, store.AddCapitalDetailsParams{EntryID: entry.ID, PartnerID: f.partner.ID})
		})
}

// isRevenue says whether the table is on the revenue side (EntryTable.IsRevenue): entered by whoever moves money into any active account, with no
// deduction.
func (t table) isRevenue() bool { return structure.ItemType(t.item.Type).IsRevenue() }

// sign is the sign of what r chose in the table's list whose choices carry one (redix-api #129); none when it has no such list or chose nothing.
func (t table) sign(r Request) structure.Sign {
	return structure.ChosenIn(t.columns, r.kept().Values).Sign
}
