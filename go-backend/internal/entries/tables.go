// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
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

// The columns only a purchase's template holds, and those only a contractor payment's does (StructureSeed.IsAsked, FR-38).
var (
	onlyPurchases = []string{"supplier", "unitPrice", "quantity", "entryType", "total"}
	onlyPayments  = []string{"outsideContract", "contract", "amount"}
)

// table is a table an entry goes into (EntryTable, redix-api #110): its category and item, its id - a group's, a contract's or a partner's - its
// name in the picker, what it is in the item's sheet and its place there, the item's columns its entry is asked, and its form, what its kind adds.
type table struct {
	category store.Category
	item     store.Item
	id       uuid.UUID
	name     string
	kind     int64
	place    int64
	columns  []store.ItemColumn
	form     form
}

// form is what one kind of table adds to every entry (PurchaseTable, ContractTable, RevenueTable, PartnerTable).
type form interface {
	entryKind(sign structure.Sign) int64
	asks(key string) bool
	total(r Request) fixed.Total
	amount(r Request, sign structure.Sign) fixed.Total
	refusal(c changes.Change, r Request, held access.Access) (string, error)
	keep(c changes.Change, r Request, entry store.Entry, t table) error
	answer(c changes.Change, r Request, entry store.Entry, amount fixed.Total) (any, error)
}

// expense is what the forms of expenses share.
type expense struct{}

func (expense) total(r Request) fixed.Total { return r.Amount.Total() }

func (expense) amount(r Request, sign structure.Sign) fixed.Total {
	return amountOf(r.Amount.Total(), sign)
}

func (expense) refusal(changes.Change, Request, access.Access) (string, error) { return "", nil }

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

func (purchaseForm) asks(key string) bool { return !slices.Contains(onlyPayments, key) }

// total is the amount typed; left out, the unit price times the quantity, when the entry gives both (BR-01) and their product is within what is
// kept - none otherwise, as .NET's guard against a product past Money.Largest left none.
func (purchaseForm) total(r Request) fixed.Total {
	if r.Amount.Number != 0 {
		return r.Amount.Total()
	}
	values := r.kept()
	unitPrice, priceOK := fixed.TypedIn(values.Values["unitPrice"])
	quantity, quantityOK := fixed.TypedIn(values.Values["quantity"])
	if !priceOK || !quantityOK || unitPrice.Number <= 0 || quantity.Number <= 0 || unitPrice.IsBeyond() || quantity.IsBeyond() {
		return fixed.Total{}
	}
	if product := fixed.Product(unitPrice, quantity); !product.Number().IsBeyond() {
		return product
	}
	return fixed.Total{}
}

func (f purchaseForm) amount(r Request, sign structure.Sign) fixed.Total {
	return amountOf(f.total(r), sign)
}

// refusal is unknownSupplier for a supplier named that the caller may not use, as the suppliers' own rule says (suppliers.MayName, BR-19,
// findings row 356); naming none is no refusal (redix-api #129).
func (purchaseForm) refusal(c changes.Change, r Request, held access.Access) (string, error) {
	if r.SupplierID == uuid.Nil {
		return "", nil
	}
	mayName, err := suppliers.MayName(c.Ctx, c.Q, c.ProjectID, r.SupplierID, c.Actor, held)
	if err != nil || mayName {
		return "", err
	}
	return "unknownSupplier", nil
}

func (f purchaseForm) keep(c changes.Change, r Request, entry store.Entry, t table) error {
	if err := keepExpense(c, r, entry, t.item.ID, f.subgroup.ID); err != nil {
		return err
	}
	if r.SupplierID == uuid.Nil {
		return nil
	}
	return addDetail(c, "PurchaseDetails", entry.ID, map[string]any{"SupplierId": r.SupplierID},
		func() error {
			return c.Q.AddPurchaseDetails(c.Ctx, store.AddPurchaseDetailsParams{EntryID: entry.ID, SupplierID: r.SupplierID})
		})
}

// keepExpense keeps what every expense holds, in its item's group subgroupID: how it was paid.
func keepExpense(c changes.Change, r Request, entry store.Entry, itemID, subgroupID uuid.UUID) error {
	return addDetail(c, "ExpenseDetails", entry.ID, map[string]any{"ItemId": itemID, "SubgroupId": subgroupID, "PaymentMethodId": r.PaymentMethodID},
		func() error {
			return c.Q.AddExpenseDetails(c.Ctx, store.AddExpenseDetailsParams{EntryID: entry.ID, ItemID: itemID, SubgroupID: subgroupID, PaymentMethodID: r.PaymentMethodID})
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

func (contractForm) asks(key string) bool {
	return key != "supplier" && !slices.Contains(onlyPurchases, key)
}

func (f contractForm) keep(c changes.Change, r Request, entry store.Entry, t table) error {
	if err := keepExpense(c, r, entry, t.item.ID, f.general); err != nil {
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

func (revenueForm) asks(string) bool { return true }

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

func (partnerForm) asks(string) bool { return true }

// amount is the total as typed: what a movement does to the capital is its kind's to say.
func (partnerForm) amount(r Request, _ structure.Sign) fixed.Total { return r.Amount.Total() }

func (f partnerForm) keep(c changes.Change, _ Request, entry store.Entry, _ table) error {
	return addDetail(c, "CapitalMovementDetails", entry.ID, map[string]any{"PartnerId": f.partner.ID},
		func() error {
			return c.Q.AddCapitalDetails(c.Ctx, store.AddCapitalDetailsParams{EntryID: entry.ID, PartnerID: f.partner.ID})
		})
}

// isRevenue says whether the table is on the revenue side (EntryTable.IsRevenue): entered by whoever moves money into any active account, with
// no payment method and no deduction.
func (t table) isRevenue() bool { return structure.ItemType(t.item.Type).IsRevenue() }

// sign is the sign of what r chose in the table's list whose choices carry one (redix-api #129); none when it has no such list or chose nothing.
func (t table) sign(r Request) structure.Sign {
	values := r.kept()
	for _, column := range t.columns {
		if sign, isSigned := structure.SignOfChoice(column, values.Values[column.Key]); isSigned {
			return sign
		}
	}
	return structure.Unsigned
}
