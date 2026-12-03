// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// The structure's fixed words: an item's type, a table's kind, what a column holds and a list choice's sign, written and read by name (R11 of
// redix-api #111, redix-api #148).

// ItemType is the side of the summary an item is on, expenses or revenue (ItemType, FR-38, redix-api #193 R21, R33). What can be recorded in an item
// is its tables' to say.
type ItemType int64

// The sides, as the database keeps them.
const (
	Expenses ItemType = iota
	Revenue
)

var itemTypes = web.Enum{"expenses", "revenue"}

// MarshalJSON writes the type by its name.
func (t ItemType) MarshalJSON() ([]byte, error) { return itemTypes.Write(int64(t)) }

// UnmarshalJSON reads the type by its name or its number.
func (t *ItemType) UnmarshalJSON(data []byte) error {
	value, err := itemTypes.Read(data)
	*t = ItemType(value)
	return err
}

// ItemTypes are the sides in their order.
var ItemTypes = []ItemType{Expenses, Revenue}

// Name is the type's name, as the API writes it and the app's words key it.
func (t ItemType) Name() string { return itemTypes[t] }

// ItemTypeNamed is the type name names, and whether one does.
func ItemTypeNamed(name string) (ItemType, bool) {
	value, err := itemTypes.Parse(name)
	return ItemType(value), err == nil
}

// IsRevenue says whether an item of this type is on the revenue side: its entries are money coming in (ItemTypes.IsRevenue).
func (t ItemType) IsRevenue() bool { return t == Revenue }

// TableKind is what a table of an item is (redix-api #193 R22, R24): one a person named or a contract's payments.
type TableKind int64

// The kinds of table.
const (
	NamedTable TableKind = iota
	ContractTable
)

var tableKinds = web.Enum{"table", "contract"}

// Name is the kind's name, as the API writes it and the app's words key it.
func (k TableKind) Name() string { return tableKinds[k] }

// MarshalJSON writes the kind by its name.
func (k TableKind) MarshalJSON() ([]byte, error) { return tableKinds.Write(int64(k)) }

// UnmarshalJSON reads the kind by its name or its number.
func (k *TableKind) UnmarshalJSON(data []byte) error {
	value, err := tableKinds.Read(data)
	*k = TableKind(value)
	return err
}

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
