// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/settings"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/google/uuid"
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
	addSuppliers := func() error { return i.addSuppliers(items) }
	for _, add := range []func() error{i.addLists, i.addSets, addItems, i.addAccounts, i.addMethods, addSuppliers} {
		if err := add(); err != nil {
			return nil, err
		}
	}
	return i.addTables(items)
}

// addLists adds the lists of the file the project lacks, and to each the choices it lacks (G6).
//
//apidoc:gathers
func (i *importing) addLists() error {
	i.lists = map[string]uuid.UUID{}
	lists, err := structure.ListsOf(i.c.Ctx, i.c.Q, i.c.ProjectID)
	if err != nil {
		return err
	}
	for _, list := range lists {
		i.lists[list.Name] = list.ID
	}
	for _, wanted := range i.file.Lists {
		where := Refusal{Owner: OwnerList, Table: wanted.Name}
		name, ok := i.named(wanted.Name, where)
		if !ok {
			continue
		}
		at := slices.IndexFunc(lists, func(list structure.ProjectList) bool { return list.Name == name })
		if at < 0 {
			id, err := structure.AddList(i.c, name)
			if took, err := i.took("lists", where, err); err != nil || !took {
				if err != nil {
					return err
				}
				continue
			}
			i.lists[name], at, lists = id, len(lists), append(lists, structure.ProjectList{ID: id, Name: name})
		}
		for _, choice := range wanted.Choices {
			held := func(one structure.Choice) bool { return one.Name == strings.TrimSpace(choice.Name) }
			if slices.ContainsFunc(lists[at].Choices, held) {
				continue
			}
			where.Value = choice.Name
			typed := structure.ChoiceRequest{Name: choice.Name, Sign: choice.Sign, IsOffered: !choice.IsDisabled}
			if _, err := i.took("choices", where, structure.AddChoice(i.c, lists[at].ID, typed)); err != nil {
				return err
			}
		}
	}
	return nil
}

// addSets adds the column sets of the file the project lacks, and to each the columns it lacks, at its end (G6).
//
//apidoc:gathers
func (i *importing) addSets() error {
	i.sets = map[string]uuid.UUID{}
	sets, err := i.c.Q.ColumnSetsOf(i.c.Ctx, i.c.ProjectID)
	if err != nil {
		return err
	}
	for _, set := range sets {
		i.sets[set.Name] = set.ID
	}
	for _, wanted := range i.file.ColumnSets {
		where := Refusal{Owner: OwnerColumn, Table: wanted.Name}
		name, ok := i.named(wanted.Name, where)
		if !ok {
			continue
		}
		if _, held := i.sets[name]; !held {
			id, err := structure.AddSet(i.c, sets, name, nil)
			if took, err := i.took("columnSets", where, err); err != nil || !took {
				if err != nil {
					return err
				}
				continue
			}
			i.sets[name], sets = id, append(sets, store.ColumnSet{ID: id, Name: name, SortOrder: int64(len(sets))})
		}
		for _, column := range slices.Concat(wanted.Columns, fixedColumns()) {
			where.Column = column.Name
			if err := i.addColumn(i.sets[name], column, where); err != nil {
				return err
			}
		}
	}
	return nil
}

// fixedColumns is the two columns every set has, as a file writes them: a set the file gives none gains them.
func fixedColumns() []fileColumn {
	var columns []fileColumn
	for _, column := range structure.FixedColumns() {
		columns = append(columns, fileColumn{Name: column.Name, Holds: column.Holds})
	}
	return columns
}

// addColumn adds wanted to setID at its end, unless it has a column of that name - one that holds something else is listed, columnHoldsOther (G7) -
// or, for the date or the amount, the one it has under its own name.
//
//apidoc:gathers
func (i *importing) addColumn(setID uuid.UUID, wanted fileColumn, where Refusal) error {
	columns, err := structure.ColumnsIn(i.c.Ctx, i.c.Q, i.c.ProjectID, setID)
	if err != nil {
		return err
	}
	if _, held := structure.Held(columns, wanted.Holds); held && wanted.Holds.IsFixed() {
		return nil
	}
	if column, named := columnNamed(columns, wanted.Name); named {
		if column.Holds != wanted.Holds || column.ListID != i.lists[wanted.List] {
			where.Owner, where.Code, where.Value = OwnerFile, "columnHoldsOther", wanted.Name
			i.refused = append(i.refused, where)
		}
		return nil
	}
	_, err = i.took("columns", where, structure.CreateColumn(i.c, setID, structure.ColumnRequest{Name: wanted.Name, Holds: wanted.Holds,
		ListID: i.lists[wanted.List], IsRequired: wanted.IsRequired, ShowInReports: wanted.ShowInReports}))
	return err
}

// columnNamed is the column of columns named name, and whether one is.
func columnNamed(columns []structure.Column, name string) (structure.Column, bool) {
	at := slices.IndexFunc(columns, func(column structure.Column) bool { return column.Name == strings.TrimSpace(name) })
	if at < 0 {
		return structure.Column{}, false
	}
	return columns[at], true
}

// addItems adds the main categories of the file the project lacks, and to each the items it lacks, at its end (D5, D13): every item of the file
// with the project's. A part its owner refuses is listed, and what is in it passed over.
//
//apidoc:gathers
func (i *importing) addItems() ([]placed, error) {
	lines, err := structure.ListOf(i.c.Ctx, i.c.Q, i.c.ProjectID)
	if err != nil {
		return nil, err
	}
	var items []placed
	for _, wanted := range i.file.Categories {
		line, found, err := i.lineOf(lines, wanted)
		if err != nil {
			return nil, err
		}
		for _, one := range wanted.Items {
			where := Refusal{Category: wanted.Name, Item: one.Name, Owner: OwnerStructure}
			name, ok := i.named(one.Name, where)
			if !found || !ok {
				continue
			}
			item, held := heldItem(lines, line, name)
			if !held {
				if item, held, err = i.addItem(line, name, one, where); err != nil {
					return nil, err
				}
			}
			if held {
				items = append(items, placed{category: line.Name, wanted: one, item: item})
			}
		}
	}
	return items, nil
}

// lineOf is the line of lines the category wanted is, added when the project lacks it; an empty one for items standing alone. found is false for a
// category refused.
//
//apidoc:gathers
func (i *importing) lineOf(lines []structure.LineView, wanted fileCategory) (line structure.LineView, found bool, err error) {
	if wanted.Name == "" {
		return structure.LineView{IsRevenue: wanted.IsRevenue}, true, nil
	}
	where := Refusal{Category: wanted.Name, Owner: OwnerStructure}
	name, ok := i.named(wanted.Name, where)
	if !ok {
		return structure.LineView{}, false, nil
	}
	at := slices.IndexFunc(lines, func(line structure.LineView) bool {
		return !line.StandsAlone && line.Name == name && line.IsRevenue == wanted.IsRevenue
	})
	if at >= 0 {
		return lines[at], true, nil
	}
	category, err := structure.AddCategory(i.c, name, wanted.IsRevenue)
	if err == nil && wanted.IsDisabled {
		err = structure.ActivateCategory(i.c, category.ID, false)
	}
	found, err = i.took("categories", where, err)
	return structure.LineView{ID: category.ID, Name: name}, found, err
}

// heldItem is the item of the project the file's item named name is: in line or, for a line with no id, among those standing alone.
func heldItem(lines []structure.LineView, line structure.LineView, name string) (structure.ItemView, bool) {
	for _, held := range lines {
		for _, item := range held.Items {
			isInLine := held.ID == line.ID || held.StandsAlone && line.ID == uuid.Nil && held.IsRevenue == line.IsRevenue
			if isInLine && item.Name == name {
				return item, true
			}
		}
	}
	return structure.ItemView{}, false
}

// addItem adds wanted, named name, to line.
func (i *importing) addItem(line structure.LineView, name string, wanted fileItem, where Refusal) (structure.ItemView, bool, error) {
	item, err := structure.AddItem(i.c, structure.NewItem{Name: name, Type: wanted.Side, CategoryID: line.ID}, wanted.ShowsTablePercentages)
	if err == nil && wanted.IsDisabled {
		err = structure.ActivateItem(i.c, item.ID, false)
	}
	took, err := i.took("items", where, err)
	return structure.ItemViewOf(item), took, err
}

// addAccounts adds the bank accounts of the file the project lacks; a cash custody is never added, for the person holding it is not in the file
// (D12).
//
//apidoc:gathers
func (i *importing) addAccounts() error {
	i.accounts = map[string]uuid.UUID{}
	rows, err := i.c.Q.AccountsOf(i.c.Ctx, i.c.ProjectID)
	if err != nil {
		return err
	}
	for _, account := range rows {
		if _, seen := i.accounts[account.Name]; !seen {
			i.accounts[account.Name] = account.ID
		}
	}
	for _, wanted := range i.file.Accounts {
		name := strings.TrimSpace(wanted.Name)
		if _, held := i.accounts[name]; held || wanted.Type == accounts.CashCustody {
			continue
		}
		id, err := accounts.Add(i.c, name, wanted.Type, uuid.Nil)
		if err == nil && wanted.IsDisabled {
			err = accounts.Activate(i.c, id, false)
		}
		took, err := i.took("accounts", Refusal{Owner: OwnerAccount, Value: name}, err)
		if err != nil {
			return err
		}
		if took {
			i.accounts[name] = id
		}
	}
	return nil
}

// addMethods adds the payment methods of the file the project lacks, each paying from the accounts it names that the project has (D13), or from
// every account when it has none of them.
//
//apidoc:gathers
func (i *importing) addMethods() error {
	i.methods = map[string]uuid.UUID{}
	rows, err := i.c.Q.PaymentMethodsOf(i.c.Ctx, i.c.ProjectID)
	if err != nil {
		return err
	}
	for _, method := range rows {
		if _, seen := i.methods[method.Name]; !seen {
			i.methods[method.Name] = method.ID
		}
	}
	for _, wanted := range i.file.PaymentMethods {
		name := strings.TrimSpace(wanted.Name)
		if _, held := i.methods[name]; held {
			continue
		}
		var ids []uuid.UUID
		for _, account := range wanted.PaysFrom {
			if id, held := i.accounts[strings.TrimSpace(account)]; held {
				ids = append(ids, id)
			}
		}
		from := settings.EveryAccount
		if len(ids) > 0 {
			from = settings.PaysFromAccounts(ids)
		}
		id, err := settings.CreatePaymentMethod(i.c, name, from)
		if err == nil && wanted.IsDisabled {
			err = settings.ActivatePaymentMethod(i.c, id, false)
		}
		took, err := i.took("paymentMethods", Refusal{Owner: OwnerPaymentMethod, Value: name}, err)
		if err != nil {
			return err
		}
		if took {
			i.methods[name] = id
		}
	}
	return nil
}

// addSuppliers adds the suppliers of the file the project lacks, each with the item of items it is usually paid for.
//
//apidoc:gathers
func (i *importing) addSuppliers(items []placed) error {
	i.suppliers = map[string]uuid.UUID{}
	rows, err := i.c.Q.SuppliersOf(i.c.Ctx, store.SuppliersOfParams{ProjectID: i.c.ProjectID})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if _, seen := i.suppliers[row.Name]; !seen {
			i.suppliers[row.Name] = row.ID
		}
	}
	for _, wanted := range i.file.Suppliers {
		typed := suppliers.Request{Name: wanted.Name, VatNumber: wanted.VatNumber, Mobile: wanted.Mobile}
		for _, one := range items {
			if one.category == wanted.DefaultItem.Category && one.item.Name == wanted.DefaultItem.Name {
				typed.DefaultItemID = one.item.ID
			}
		}
		if err := i.addSupplier(typed, wanted.IsDisabled); err != nil {
			return err
		}
	}
	return nil
}

// addSupplier adds the supplier typed, stopped when isDisabled, unless the project has one of its name.
//
//apidoc:gathers
func (i *importing) addSupplier(typed suppliers.Request, isDisabled bool) error {
	if _, held := i.suppliers[strings.TrimSpace(typed.Name)]; held {
		return nil
	}
	added, err := suppliers.Add(i.c, typed)
	if err == nil && isDisabled {
		err = suppliers.Activate(i.c, added.ID, false)
	}
	took, err := i.took("suppliers", Refusal{Owner: OwnerSupplier, Value: typed.Name}, err)
	if took {
		i.suppliers[added.Name] = added.ID
	}
	return err
}

// unknownSet is the refusal of a table asked with a column set neither the file nor the project holds.
const unknownSet = "unknownSet"

// tableOwners is who takes a table of each kind.
var tableOwners = map[structure.TableKind]Owner{structure.NamedTable: OwnerStructure, structure.ContractTable: OwnerContract}

// addTables adds the tables of items the project lacks, each through its owner - a named table, or a contract with the contractor it is named for (D6)
// -, and is every table of the file with the project's. One its owner refuses is listed, and its rows with it.
//
//apidoc:gathers
func (i *importing) addTables(items []placed) ([]place, error) {
	var places []place
	for _, one := range items {
		for _, table := range one.wanted.Tables {
			at := place{placed: one, table: table}
			added, err := i.tableOf(&at)
			code, err := codeOf(err)
			switch {
			case err != nil:
				return nil, err
			case code != "":
				refused := at.refusal(0, tableOwners[table.Kind], code)
				if code == unknownSet {
					refused.Owner, refused.Value = OwnerFile, table.ColumnSet
				}
				i.refused = append(i.refused, refused)
				continue
			case added:
				i.adds["tables"]++
			}
			places = append(places, at)
		}
	}
	return places, nil
}

// tableOf finds the table of the project at is, or adds it through its owner, asking the column set the file names - unknownSet for one neither the
// file nor the project holds -, and says whether it was added. A contract's contractor is added as a supplier when the project lacks one of that name,
// the contract for the value agreed, an open value when the file holds none (D6).
//
//apidoc:gathers
func (i *importing) tableOf(at *place) (added bool, err error) {
	name, ok := naming.Named(at.table.Name)
	if !ok {
		return false, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	held := slices.IndexFunc(at.item.Tables, func(table structure.TableView) bool { return table.Kind == at.table.Kind && table.Name == name })
	if held >= 0 {
		at.tableID = at.item.Tables[held].ID
		return false, nil
	}
	setID, known := i.sets[at.table.ColumnSet]
	if !known {
		return false, changes.Refuse(http.StatusBadRequest, unknownSet)
	}
	if at.table.Kind == structure.ContractTable {
		if err := i.addSupplier(suppliers.Request{Name: name}, false); err != nil {
			return false, err
		}
		var terms contracts.Terms
		if json.Unmarshal(at.table.ContractAmount, &terms.Value) != nil {
			terms.IsOpenValue, terms.Value = true, 0
		}
		at.tableID, err = contracts.Add(i.c, i.suppliers[name], at.item.ID, setID, terms)
		return true, err
	}
	item, err := structure.ItemIn(i.c, at.item.ID)
	if err != nil {
		return false, err
	}
	table, err := structure.AddTable(i.c, item, name, setID)
	at.tableID = table.ID
	return true, err
}

// balances is what each account of the file that says so really held, by the project's account of its name (D8); an account the project lacks is
// listed as accountNotInProject (D6).
//
//apidoc:gathers
func (i *importing) balances() []accounts.Actual {
	var balances []accounts.Actual
	for _, account := range i.file.Accounts {
		if len(account.ActualBalance) == 0 {
			continue
		}
		accountID, found := i.accounts[strings.TrimSpace(account.Name)]
		if !found {
			i.refused = append(i.refused, Refusal{Owner: OwnerFile, Code: "accountNotInProject", Value: account.Name})
			continue
		}
		var held fixed.Typed
		if json.Unmarshal(account.ActualBalance, &held) != nil {
			i.refused = append(i.refused, Refusal{Owner: OwnerReconciliation, Code: "invalidAmount", Value: account.Name})
			continue
		}
		balances = append(balances, accounts.Actual{AccountID: accountID, ActualBalance: held})
	}
	return balances
}
