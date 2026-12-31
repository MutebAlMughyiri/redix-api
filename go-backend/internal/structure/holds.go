// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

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

// On is what an entry keeps under a toggle's key while it is on; off, it keeps nothing (redix-api #211 D9).
const On = "true"
