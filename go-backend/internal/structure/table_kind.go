// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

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
