// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// The structure's fixed words: an item's type, a table's kind and what a column holds, written and read by name (R11 of redix-api #111,
// redix-api #148).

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
func (h Holds) IsValue() bool { return h <= List || h == Toggle }

// IsFixed says whether every table ticks a column holding it, renamed and moved and never removed: the entry's date, its description, its account
// and its amount (R60, BR-20; redix-api #196 R7). The movement type is not, since a table ticks it or not (redix-api #211 D2, D7).
func (h Holds) IsFixed() bool { return h.IsAlwaysRequired() || h == Description }

// IsAlwaysRequired says whether every table asks it, whatever it ticks: the fixed columns but the description, which each table may ask or not
// (redix-api #196 R8, R13).
func (h Holds) IsAlwaysRequired() bool {
	return h == EntryDate || h == Account || h == EntryAmount
}

// MayAct says whether a column holding it may carry an action: a toggle and the movement type, the two an entry sets on or off (redix-api #211
// R17, D10).
func (h Holds) MayAct() bool { return h == Toggle || h == Movement }

// Action is what a column does to its entry's amount while the entry sets it on (redix-api #211 R2, R15, D6): nothing, or the amount × −1.
type Action int64

// The actions, as lk_column_action keeps them.
const (
	NoAction Action = iota
	Negate
)

var actions = web.Enum{"none", "negate"}

// Actions are the actions a column is offered, in their order.
var Actions = []Action{NoAction, Negate}

// ActionNamed is the action name names, NoAction when it names none.
func ActionNamed(name string) Action {
	value, _ := actions.Parse(name)
	return Action(value)
}

// Applied is amount turned by the action.
func (a Action) Applied(amount fixed.Number) fixed.Number {
	if a == Negate {
		return -amount
	}
	return amount
}

// Name is the action's name, as the API writes it.
func (a Action) Name() string { return actions[a] }

// Word is the key of the action's word: action.negate.
func (a Action) Word() string { return "action." + a.Name() }

// MarshalJSON writes the action by its name.
func (a Action) MarshalJSON() ([]byte, error) { return actions.Write(int64(a)) }

// UnmarshalJSON reads the action by its name or its number.
func (a *Action) UnmarshalJSON(data []byte) error {
	value, err := actions.Read(data)
	*a = Action(value)
	return err
}
