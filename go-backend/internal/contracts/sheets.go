// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// A sheet with its tables, any of which may be a contract's: the one form Add item, an item's Tables and Contracts ask a table with (UC-012, UC-020,
// redix-api #193 R21 to R24, D23).

// NewTable is a table of an item as its form asks it: its name, "" for the item's own (R30), and the project's columns it ticks (redix-api #196
// R3); ticked a contract, its contractor and its value too, open when it has none.
type NewTable struct {
	Name        string             `json:"name,omitzero"`
	Columns     []structure.Ticked `json:"columns"`
	IsContract  bool               `json:"isContract,omitzero"`
	SupplierID  uuid.UUID          `json:"supplierId,omitzero"`
	Value       fixed.Number       `json:"value,omitzero" refuse:"invalidValue"`
	IsOpenValue bool               `json:"isOpenValue,omitzero"`
}

// NewSheet is a new item as the app sends it, with its tables in order, none for one that will hold only what is added later (G13).
type NewSheet struct {
	structure.NewItem
	Tables []NewTable `json:"tables,omitzero"`
}

// CreateSheet adds the item typed with its tables, all of them or nothing (R21): refused as structure.AddItem and CreateTable say. The rule both doors
// call, the app's route and the web's Add item (redix-api #174).
func CreateSheet(c changes.Change, typed NewSheet) (structure.Item, error) {
	item, err := structure.AddItem(c, typed.NewItem, false)
	if err != nil {
		return item, err
	}
	for _, table := range typed.Tables {
		if _, err := CreateTable(c, item.ID, table); err != nil {
			return item, err
		}
	}
	return structure.ItemIn(c, item.ID)
}

// CreateTable adds the table typed last among itemID's (R22, R24): NotFound for an item the project does not hold, then refused as structure.AddTable
// says or, ticked a contract, as mayContract and Add say. The rule both doors call, the app's route and the web's Add table.
func CreateTable(c changes.Change, itemID uuid.UUID, typed NewTable) (uuid.UUID, error) {
	item, err := structure.ItemIn(c, itemID)
	if err != nil {
		return uuid.Nil, err
	}
	if !typed.IsContract {
		table, err := structure.AddTable(c, item, typed.Name, typed.Columns)
		return table.ID, err
	}
	if err := mayContract(c); err != nil {
		return uuid.Nil, err
	}
	return Add(c, typed.SupplierID, itemID, typed.Columns, Terms{Value: typed.Value, IsOpenValue: typed.IsOpenValue})
}

// mayContract is 403 for whoever may not keep the settings: a contract is theirs, however its table is reached (D29).
func mayContract(c changes.Change) error {
	if !c.Access.Holds(c.ProjectID, access.ManageSettings) {
		return changes.Refusal{Status: http.StatusForbidden}
	}
	return nil
}

// EditTable makes tableID of itemID as typed: its name and columns, and, ticked a contract, its contractor and value; the tick turns a table holding no
// entry into a contract, and back (D30). NotFound for either not the project's; then refused as structure.EditTable, mayContract and Amend say. The
// rule both doors call, the app's route and the web's Tables.
func EditTable(c changes.Change, itemID, tableID uuid.UUID, typed NewTable) error {
	item, table, err := structure.TableIn(c, itemID, tableID)
	if err != nil {
		return err
	}
	isContract := table.Kind == structure.ContractTable
	if isContract || typed.IsContract {
		if err := mayContract(c); err != nil {
			return err
		}
	}
	switch {
	case isContract && typed.IsContract:
		return amendTable(c, itemID, tableID, typed)
	case isContract:
		if err := endIn(c, tableID); err != nil {
			return err
		}
	case typed.IsContract:
		return turn(c, item, table, typed)
	}
	return structure.EditTable(c, item, table, structure.NamedTable, typed.Name, typed.Columns)
}

// amendTable amends the contract tableID of itemID as its table's form asks it, its unit price, quantity and notes as they are, and gives its table
// the columns ticked.
func amendTable(c changes.Change, itemID, tableID uuid.UUID, typed NewTable) error {
	contract, err := contractIn(c, tableID)
	if err != nil {
		return err
	}
	err = Amend(c, tableID, typed.SupplierID, uuid.Nil, Terms{Value: typed.Value, IsOpenValue: typed.IsOpenValue,
		UnitPrice: contract.Contract.UnitPrice, Quantity: contract.Contract.Quantity, Notes: contract.Contract.Notes})
	if err != nil {
		return err
	}
	return structure.TickColumns(c, itemID, tableID, typed.Columns)
}

// turn makes table of item the contract typed, refused as structure.EditTable, refusalOfParties and begin say.
func turn(c changes.Change, item structure.Item, table structure.Table, typed NewTable) error {
	if err := structure.EditTable(c, item, table, structure.ContractTable, "", typed.Columns); err != nil {
		return err
	}
	if err := refusalOfParties(c, typed.SupplierID, item.ID); err != nil {
		return err
	}
	_, turned, err := structure.TableIn(c, item.ID, table.ID)
	if err != nil {
		return err
	}
	return begin(c, typed.SupplierID, turned.ItemTable, Terms{Value: typed.Value, IsOpenValue: typed.IsOpenValue})
}

// endIn ends the contract tableID is.
func endIn(c changes.Change, tableID uuid.UUID) error {
	contract, err := contractIn(c, tableID)
	if err != nil {
		return err
	}
	return end(c, contract)
}

// DeleteTable removes tableID of itemID while no entry is in it (G16), a contract with what makes it one: NotFound for either not the project's, then
// refused as mayContract and structure.RemoveTable say. The rule both doors call, the app's route and the web's Tables.
func DeleteTable(c changes.Change, itemID, tableID uuid.UUID) error {
	_, table, err := structure.TableIn(c, itemID, tableID)
	if err != nil {
		return err
	}
	if table.Kind == structure.ContractTable {
		if err := mayContract(c); err != nil {
			return err
		}
		if err := endIn(c, tableID); err != nil {
			return err
		}
	}
	return structure.RemoveTable(c, table)
}
