// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// The structure's fixed words: an item's type, what a column holds and a list choice's sign, written and read by name (R11 of
// redix-api #111, redix-api #148).

// ItemType is what an item is for (ItemType, FR-38), which also says its side: an expense or revenue.
type ItemType int64

// The types of item, as the database keeps them.
const (
	Purchases ItemType = iota
	ContractorPayments
	Both
	Sale
	VatRefund
	OtherRevenue
	Capital
)

var itemTypes = web.Enum{"purchases", "contractorPayments", "both", "sale", "vatRefund", "otherRevenue", "capital"}

// MarshalJSON writes the type by its name.
func (t ItemType) MarshalJSON() ([]byte, error) { return itemTypes.Write(int64(t)) }

// UnmarshalJSON reads the type by its name or its number.
func (t *ItemType) UnmarshalJSON(data []byte) error {
	value, err := itemTypes.Read(data)
	*t = ItemType(value)
	return err
}

// ItemTypes are the types of item in the order the app's choice lists them.
var ItemTypes = []ItemType{Purchases, ContractorPayments, Both, Sale, VatRefund, OtherRevenue, Capital}

// Name is the type's name, as the API writes it and the app's words key it.
func (t ItemType) Name() string { return itemTypes[t] }

// ItemTypeNamed is the type name names, and whether one does.
func ItemTypeNamed(name string) (ItemType, bool) {
	value, err := itemTypes.Parse(name)
	return ItemType(value), err == nil
}

// IsRevenue says whether an item of this type is on the revenue side: its entries are money coming in (ItemTypes.IsRevenue).
func (t ItemType) IsRevenue() bool { return t >= Sale }

// OfferedFor says whether entering kind offers an item of this type, when the item is active (Item.IsOfferedFor, AC-05.3, AC-38.1): an expense,
// an item of its type or of both; revenue of any kind, every revenue item but a capital one; capital, every capital item (redix-api #109).
func (t ItemType) OfferedFor(kind ItemType) bool {
	if kind.IsRevenue() {
		return t.IsRevenue() && (t == Capital) == (kind == Capital)
	}
	return t == Both || t == kind
}

// hasSubgroupTables says whether an item of this type prints its subgroups as tables: every item but a capital one, whose tables are its partners
// alone (Item.HasSubgroupTables).
func (t ItemType) hasSubgroupTables() bool { return t != Capital }

// takesPurchases says whether an item of this type holds purchases, so a sub-table (the owner, 7 Nov 2026).
func (t ItemType) takesPurchases() bool { return t == Purchases || t == Both }

// takesContracts says whether an item of this type holds contracts and their payments.
func (t ItemType) takesContracts() bool { return t == ContractorPayments || t == Both }

// Holds is what a column holds (redix-api #193): values of its own, the entry's date or amount, or another fact of the entry. Everything about an
// entry asks which column holds it, never what the column is called.
type Holds int64

// What a column may hold, as the database keeps it: the first five are kept under the column's key, any number of them in a set; each of the rest
// is one fact of the entry, kept in its own place, and one column of a set holds it (D3).
const (
	Text Holds = iota
	Number
	Money
	Date
	List
	EntryDate
	EntryAmount
	Description
	Supplier
	Account
	PaymentMethod
	Agreement
	File
)

var holds = web.Enum{"text", "number", "money", "date", "list", "entryDate", "entryAmount", "description", "supplier", "account", "paymentMethod", "agreement", "file"}

// OfferedHolds are what a person chooses a new column to hold, in the order the choice lists them: all but the date and the amount, which every
// set has (R7).
var OfferedHolds = []Holds{Text, Number, Money, Date, List, Description, Supplier, Account, PaymentMethod, Agreement, File}

// Name is what it holds by its name, as the API writes it and the app's words key it.
func (h Holds) Name() string { return holds[h] }

// HoldsNamed is what name names, and whether it names one.
func HoldsNamed(name string) (Holds, bool) {
	value, err := holds.Parse(name)
	return Holds(value), err == nil
}

// MarshalJSON writes what a column holds by its name.
func (h Holds) MarshalJSON() ([]byte, error) { return holds.Write(int64(h)) }

// UnmarshalJSON reads what a column holds by its name or its number.
func (h *Holds) UnmarshalJSON(data []byte) error {
	value, err := holds.Read(data)
	*h = Holds(value)
	return err
}

// IsValue says whether an entry keeps the column's value under its key, so removing the column takes the value off the entry (D2).
func (h Holds) IsValue() bool { return h <= List }

// IsFixed says whether every set has a column holding it, renamed and moved and never removed: the entry's date and amount (R7, BR-20).
func (h Holds) IsFixed() bool { return h == EntryDate || h == EntryAmount }

// Sign is the sign a list's choice gives the amount of the entry that chooses it (ChoiceSign, redix-api #129).
type Sign int64

// The signs a choice gives its entry: none, plus and minus.
const (
	Unsigned Sign = iota
	Plus
	Minus
)

var signs = web.Enum{"none", "plus", "minus"}

// Name is the sign's name, as the API writes it and the app's words key it.
func (s Sign) Name() string { return signs[s] }

// MarshalJSON writes the sign by its name.
func (s Sign) MarshalJSON() ([]byte, error) { return signs.Write(int64(s)) }

// UnmarshalJSON reads the sign by its name or its number.
func (s *Sign) UnmarshalJSON(data []byte) error {
	value, err := signs.Read(data)
	*s = Sign(value)
	return err
}
