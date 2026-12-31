// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// The parts of a project's tables as an import adds them: each is found in the project by its name and left as it is, or added through its owner
// (redix-api #193 R13, R16).

// placed is an item of the file with the item of the project it is.
type placed struct {
	category string
	wanted   fileItem
	item     structure.ItemView
}

// place is a table of the file with the item and the table of the project it goes into.
type place struct {
	placed
	table   fileTable
	tableID uuid.UUID
}

func (p place) refusal(row int, by Owner, code string) Refusal {
	return Refusal{Category: p.category, Item: p.item.Name, Table: p.table.Name, Row: row, Owner: by, Code: code}
}

// parts adds every part of the file the project lacks, each after the parts it names, and is the file's tables with those of the project they go
// into.
func (i *importing) parts() ([]place, error) {
	var items []placed
	addItems := func() (err error) { items, err = i.addItems(); return err }
	for _, add := range []func() error{i.addColumns, addItems, i.addAccounts, i.addMethods, i.addSuppliers} {
		if err := add(); err != nil {
			return nil, err
		}
	}
	return i.addTables(items)
}
