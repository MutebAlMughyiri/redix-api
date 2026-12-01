// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// The structure's fixed words: an item's type, a column's data type and a list choice's sign, written and read by name (R11 of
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

// DataType is what a column holds (ColumnDataType, FR-41); a person chooses among the first five, and a file is the attachment's alone.
type DataType int64

// The data types, in the order dataTypes names them.
const (
	Text DataType = iota
	Number
	Amount
	Date
	List
	File
)

var dataTypes = web.Enum{"text", "number", "amount", "date", "list", "file"}

// OfferedDataTypes are the data types a person chooses for a new column, in the order the app's choice lists them (ColumnDataType.offered): a
// file is the attachment's alone.
var OfferedDataTypes = []DataType{Text, Number, Amount, Date, List}

// Name is the data type's name, as the API writes it and the app's words key it.
func (d DataType) Name() string { return dataTypes[d] }

// DataTypeNamed is the data type name names, and whether one does.
func DataTypeNamed(name string) (DataType, bool) {
	value, err := dataTypes.Parse(name)
	return DataType(value), err == nil
}

// MarshalJSON writes the data type by its name.
func (d DataType) MarshalJSON() ([]byte, error) { return dataTypes.Write(int64(d)) }

// UnmarshalJSON reads the data type by its name or its number.
func (d *DataType) UnmarshalJSON(data []byte) error {
	value, err := dataTypes.Read(data)
	*d = DataType(value)
	return err
}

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
