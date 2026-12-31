// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import "github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"

// The structure's fixed words: a line's side, which item is built in, a table's kind and what a column holds, written and read by name (R11 of
// redix-api #111, redix-api #148).

// Side is the side of the summary a main category or an item is on (FR-38, redix-api #193 R21, R33): expenses, revenue, or partners' equity, which
// holds the two items built into every project and nothing else (redix-api #226 D0, findings row 610). What can be recorded in an item is its
// tables' to say.
type Side int64

// The sides, as the database keeps them.
const (
	Expenses Side = iota
	Revenue
	PartnersEquity
)

var sides = web.Enum{"expenses", "revenue", "partnersEquity"}

// OwnSides are the sides a main category or an item the owner adds is on: partners' equity holds the built-in items alone.
var OwnSides = []Side{Expenses, Revenue}

// MarshalJSON writes the side by its name.
func (s Side) MarshalJSON() ([]byte, error) { return sides.Write(int64(s)) }

// UnmarshalJSON reads the side by its name or its number.
func (s *Side) UnmarshalJSON(data []byte) error {
	value, err := sides.Read(data)
	*s = Side(value)
	return err
}

// Name is the side by its name, as the API writes it: "revenue".
func (s Side) Name() string { return sides[s] }

// Word is the key of the side's word: categories.sideExpenses.
func (s Side) Word() string { return sides.Word("categories.side", int64(s)) }

// SideNamed is the side name names, and whether one does.
func SideNamed(name string) (Side, bool) {
	value, err := sides.Parse(name)
	return Side(value), err == nil
}

// BuiltIn is which of the items built into every project an item is: «رأس المال», whose tables are the partners' capital, or «توزيعات الأرباح»,
// each of whose tables is what one partner took (redix-api #226 D0); «المبيعات», whose entries are sales, never revenue (#229 D1); NotBuiltIn for
// every item the owner adds.
type BuiltIn int64

// The built-in items, as the database keeps them.
const (
	NotBuiltIn BuiltIn = iota
	Capital
	Distributions
	Sales
)

var builtIns = web.Enum{"none", "capital", "distributions", "sales"}

// BuiltIns are the items built into every project, in their order: capital first.
var BuiltIns = []BuiltIn{Capital, Distributions, Sales}

// Side is the side the built-in item stands on: «المبيعات» the revenue's, the other two the partners' equity (#229 D1).
func (b BuiltIn) Side() Side {
	if b == Sales {
		return Revenue
	}
	return PartnersEquity
}

// MarshalJSON writes which built-in item it is by its name.
func (b BuiltIn) MarshalJSON() ([]byte, error) { return builtIns.Write(int64(b)) }

// UnmarshalJSON reads which built-in item it is by its name or its number.
func (b *BuiltIn) UnmarshalJSON(data []byte) error {
	value, err := builtIns.Read(data)
	*b = BuiltIn(value)
	return err
}

// Name is the built-in item's name, as JSON and the web's tabs write it: capital.
func (b BuiltIn) Name() string { return builtIns[b] }

// Word is the key of the word a built-in item is named by: items.capital.
func (b BuiltIn) Word() string { return "items." + b.Name() }

// TableKind is what a table of an item is (redix-api #193 R22, R24): one a person named or a contract's payments.
type TableKind int64

// The kinds of table.
const (
	NamedTable TableKind = iota
	ContractTable
)

var tableKinds = web.Enum{"table", "contract"}

// Word is the key of the kind's word: tables.kindContract.
func (k TableKind) Word() string { return tableKinds.Word("tables.kind", int64(k)) }

// MarshalJSON writes the kind by its name.
func (k TableKind) MarshalJSON() ([]byte, error) { return tableKinds.Write(int64(k)) }

// UnmarshalJSON reads the kind by its name or its number.
func (k *TableKind) UnmarshalJSON(data []byte) error {
	value, err := tableKinds.Read(data)
	*k = TableKind(value)
	return err
}

// leftOut is what each kind of table leaves out of an entry: of what the entry shows, inside or outside the contract, which only a contract's
// table says (G19); of what it is asked, also the supplier a contract's payment never carries (redix-api #197 D1).
var leftOut = [...]struct{ shown, asked []Holds }{
	NamedTable:    {shown: []Holds{Agreement}, asked: []Holds{Agreement}},
	ContractTable: {asked: []Holds{Supplier}},
}

// NotShown is what an entry in a table of the kind never shows, whatever the table ticks.
func (k TableKind) NotShown() []Holds { return leftOut[k].shown }

// NotAsked is what an entry in a table of the kind is never asked, whatever the table ticks.
func (k TableKind) NotAsked() []Holds { return leftOut[k].asked }

// Holds is what a column holds (redix-api #193): values of its own, the entry's date or amount, or another fact of the entry. Everything about an
// entry asks which column holds it, never what the column is called.
type Holds int64

// What a column may hold, as the database keeps it: the first five and a toggle are kept under the column's key, any number of them in a project;
// each of the rest is one fact of the entry, kept in its own place, and one column of the project holds it (D3).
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
	Movement
	Toggle
)

var holds = web.Enum{"text", "number", "money", "date", "list", "entryDate", "entryAmount", "description", "supplier", "account", "paymentMethod", "agreement", "file",
	"movement", "toggle"}

// On is what an entry keeps under a toggle's key while it is on; off, it keeps nothing (redix-api #211 D9).
const On = "true"

// Name is what it holds by its name, as the API writes it and the app's words key it.
func (h Holds) Name() string { return holds[h] }

// Word is the key of the word of what it holds: columns.typeText.
func (h Holds) Word() string { return holds.Word("columns.type", int64(h)) }

// EveryHolds is everything a column may hold, in its order.
func EveryHolds() []Holds {
	every := make([]Holds, len(holds))
	for value := range every {
		every[value] = Holds(value)
	}
	return every
}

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

// holdsFacts is what each member of Holds is, read through its methods (findings row 765): kept under the column's key, asked by every table,
// fixed, printed by every report, counting its entry's amount × −1, and never asked.
var holdsFacts = [...]struct{ value, required, fixed, printed, minus, neverAsked bool }{
	Text: {value: true}, Number: {value: true}, Money: {value: true}, Date: {value: true}, List: {value: true},
	Toggle:    {value: true, minus: true, neverAsked: true},
	EntryDate: {required: true, fixed: true, printed: true}, EntryAmount: {required: true, fixed: true, printed: true},
	Account: {required: true, fixed: true}, Description: {fixed: true, printed: true}, Movement: {minus: true},
	Supplier: {}, PaymentMethod: {}, Agreement: {}, File: {},
}

// IsValue says whether an entry keeps the column's value under its key, so removing the column takes the value off the entry (D2).
func (h Holds) IsValue() bool { return holdsFacts[h].value }

// IsFixed says whether every table ticks a column holding it, renamed and moved and never removed: the entry's date, its description, its account
// and its amount (R60, BR-20; redix-api #196 R7). The movement type is not, since a table ticks it or not (redix-api #211 D2, D7).
func (h Holds) IsFixed() bool { return holdsFacts[h].fixed }

// IsAlwaysPrinted says whether every report prints it: a fixed column but the account, which a manager may leave out of the reports (BR-20;
// findings row 519, the owner, 12 Dec 2026).
func (h Holds) IsAlwaysPrinted() bool { return holdsFacts[h].printed }

// IsAlwaysRequired says whether every table asks it, whatever it ticks: the fixed columns but the description, which each table may ask or not
// (redix-api #196 R8, R13).
func (h Holds) IsAlwaysRequired() bool { return holdsFacts[h].required }

// MayBeAsked says whether a table may ask an entry to give a column holding it: all but a toggle, which is on or off and never required (redix-api
// #211 R16).
func (h Holds) MayBeAsked() bool { return !holdsFacts[h].neverAsked }

// IsMinus says whether a column holding it counts its entry's amount × −1 while the entry sets it on: the movement type at «سحب مبلغ»
// and a toggle ticked, by what they are (findings row 517); a table ticks one at most.
func (h Holds) IsMinus() bool { return holdsFacts[h].minus }
