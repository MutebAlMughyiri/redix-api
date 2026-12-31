// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// A sheet with its tables, any of which may be a contract's: the one form Add item, an item's Tables and Contracts ask a table with (UC-012, UC-020,
// redix-api #193 R21 to R24, D23).

// NewTable is a table of an item as its form asks it: its name, "" for the item's own (R30), and the project's columns it ticks (redix-api #196
// R3); ticked a contract, its value too, 0 while none is set (redix-api #197); on an Edit, the item it moves to, uuid.Nil keeping its own (redix-api
// #200 D2); in «توزيعات الأرباح», the partner's table in «رأس المال» it is for (redix-api #226 D2), on an Edit uuid.Nil keeping its own (the owner,
// 26 Dec 2026).
type NewTable struct {
	Name           string             `json:"name,omitzero"`
	Columns        []structure.Ticked `json:"columns"`
	IsContract     bool               `json:"isContract,omitzero"`
	Value          fixed.Number       `json:"value,omitzero" refuse:"invalidValue"`
	ItemID         uuid.UUID          `json:"itemId,omitzero"`
	CapitalTableID uuid.UUID          `json:"capitalTableId,omitzero"`
}

// NewSheet is a new item as the app sends it, with its tables in order, none for one that will hold only what is added later (G13).
type NewSheet struct {
	structure.NewItem
	Tables []NewTable `json:"tables,omitzero"`
}

// CreateSheet adds the item typed with its tables, all of them or nothing (R21): refused as structure.AddItem and CreateTable say. The rule both doors
// call, the app's route and the web's Add item (redix-api #174).
func CreateSheet(c changes.Change, typed NewSheet) (structure.Item, error) {
	item, err := structure.AddItem(c, typed.NewItem)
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
		table, err := structure.AddTable(c, item, typed.Name, typed.Columns, typed.CapitalTableID)
		if err != nil {
			return uuid.Nil, err
		}
		return table.ID, nil
	}
	if err := mayContract(c, access.AddContracts); err != nil {
		return uuid.Nil, err
	}
	return Add(c, itemID, typed.Columns, Terms{Name: typed.Name, Value: typed.Value})
}

// mayContract is 403 for whoever does not hold permission, the contract's own action, however its table is reached (D29, redix-api #208 R3).
func mayContract(c changes.Change, permission access.Permission) error {
	if !c.Access.Holds(c.ProjectID, permission) {
		return changes.Refusal{Status: http.StatusForbidden}
	}
	return nil
}

// EditTable makes tableID of itemID as typed: its item, its name and columns, and, ticked a contract, its value; the tick turns a table into a
// contract, and back, entries in it or not, which entries.EditTable makes its payments or purchases (the owner, 7 Dec 2026). Typed another item, it
// moves there with its entries, last among its tables, one with no name of its own keeping the title it showed (redix-api #200 D1, D4). NotFound for
// either not the project's; then refused as destination, structure.EditTable, mayContract and Amend say.
func EditTable(c changes.Change, itemID, tableID uuid.UUID, typed NewTable) error {
	item, table, err := structure.TableIn(c, itemID, tableID)
	if err != nil {
		return err
	}
	to, err := destination(c, item, typed.ItemID)
	if err != nil {
		return err
	}
	if to.ID != item.ID && strings.TrimSpace(typed.Name) == "" {
		typed.Name = table.Title
	}
	isContract := table.Kind == structure.ContractTable
	if isContract || typed.IsContract {
		permission := access.AddContracts
		if isContract {
			permission = access.EditContracts
		}
		if err := mayContract(c, permission); err != nil {
			return err
		}
	}
	switch {
	case isContract && typed.IsContract:
		return amendTable(c, to.ID, tableID, typed)
	case isContract:
		if err := endIn(c, tableID); err != nil {
			return err
		}
	case typed.IsContract:
		return turn(c, to, table, typed)
	}
	return structure.EditTable(c, to, table, structure.NamedTable, typed.Name, typed.Columns, typed.CapitalTableID)
}

// destination is the item a table of item is kept in once typed itemID: item itself for uuid.Nil or its own id; otherwise that item, refused
// tableItemNotOffered (400) unless it is an item offered on the same side, the side deciding each entry's kind (redix-api #200 D3): never a built-in
// one, so a built-in item's table stays in it (redix-api #226 D2).
func destination(c changes.Change, item structure.Item, itemID uuid.UUID) (structure.Item, error) {
	if itemID == uuid.Nil || itemID == item.ID {
		return item, nil
	}
	offered, err := structure.Offers(c.Ctx, c.Q, c.ProjectID, itemID, structure.Side(item.Side))
	if err != nil || !offered {
		return item, orRefused(err, "tableItemNotOffered")
	}
	return structure.ItemIn(c, itemID)
}

// amendTable amends the contract tableID as its table's form asks it, its name and value, its unit price, quantity and notes as they are, keeps it
// in itemID, and gives its table the columns ticked.
func amendTable(c changes.Change, itemID, tableID uuid.UUID, typed NewTable) error {
	contract, err := contractIn(c, tableID)
	if err != nil {
		return err
	}
	err = Amend(c, tableID, itemID, Terms{Name: typed.Name, Value: typed.Value,
		UnitPrice: contract.Contract.UnitPrice, Quantity: contract.Contract.Quantity, Notes: contract.Contract.Notes})
	if err != nil {
		return err
	}
	return structure.TickColumns(c, itemID, tableID, typed.Columns)
}

// turn makes table of item the contract typed, refused as refusalOfItem, structure.EditTable and begin say.
func turn(c changes.Change, item structure.Item, table structure.Table, typed NewTable) error {
	if err := refusalOfItem(c, item.ID); err != nil {
		return err
	}
	if err := structure.EditTable(c, item, table, structure.ContractTable, typed.Name, typed.Columns, uuid.Nil); err != nil {
		return err
	}
	_, turned, err := structure.TableIn(c, item.ID, table.ID)
	if err != nil {
		return err
	}
	return begin(c, turned.ItemTable, Terms{Value: typed.Value})
}

// endIn ends the contract tableID is.
func endIn(c changes.Change, tableID uuid.UUID) error {
	contract, err := contractIn(c, tableID)
	if err != nil {
		return err
	}
	return end(c, contract)
}

// DeleteTable removes tableID of itemID while no entry is in it (G16), a contract with what makes it one, which asks DeleteContracts (the owner,
// 27 Dec 2026, findings row 668): NotFound for either not the project's, then refused as mayContract and structure.RemoveTable say. The rule both
// doors call, the app's route and the web's Tables.
func DeleteTable(c changes.Change, itemID, tableID uuid.UUID) error {
	_, table, err := structure.TableIn(c, itemID, tableID)
	if err != nil {
		return err
	}
	if table.Kind == structure.ContractTable {
		if err := mayContract(c, access.DeleteContracts); err != nil {
			return err
		}
		if err := endIn(c, tableID); err != nil {
			return err
		}
	}
	return structure.RemoveTable(c, table)
}
