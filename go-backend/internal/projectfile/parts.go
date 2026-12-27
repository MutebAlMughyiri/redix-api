// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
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
	for _, add := range []func() error{i.addColumns, addItems, i.addAccounts, i.addMethods, i.addSuppliers} {
		if err := add(); err != nil {
			return nil, err
		}
	}
	return i.addTables(items)
}

// addColumns adds the columns of the file the project lacks, at its end, a list column with its choices, and to a list column it has the choices it
// lacks (G6): a column of the project of that name that holds something else is listed, columnHoldsOther (G7), and a fact of the entry a column of
// the project holds already under its own name - each fixed one - is that column.
//
//apidoc:gathers
func (i *importing) addColumns() error {
	for _, wanted := range i.file.Columns {
		where := Refusal{Owner: OwnerColumn, Column: wanted.Name}
		name, ok := i.named(wanted.Name, where)
		if !ok {
			continue
		}
		columns, err := structure.ProjectColumnsOf(i.c.Ctx, i.c.Q, i.c.ProjectID)
		if err != nil {
			return err
		}
		if own, held := structure.Held(columns, wanted.Holds); held && !wanted.Holds.IsValue() {
			i.ownNames[name] = own.Name
			continue
		}
		column, named := columnNamed(columns, name)
		if !named {
			typed := structure.ColumnRequest{Name: name, Holds: wanted.Holds, ShowInReports: wanted.ShowInReports}
			added, err := structure.AddColumn(i.c, typed)
			if _, err := i.took("columns", where, err); err != nil {
				return err
			}
			column = structure.Column{ID: added, Name: name, Holds: wanted.Holds}
		}
		if column.Holds != wanted.Holds {
			where.Owner, where.Code, where.Value = OwnerFile, "columnHoldsOther", wanted.Name
			i.refused = append(i.refused, where)
			continue
		}
		if err := i.addChoices(column, wanted.Choices, where); err != nil {
			return err
		}
	}
	return nil
}

// addChoices adds to column, when it holds a list, the choices of wanted it lacks, a stopped one stopped.
//
//apidoc:gathers
func (i *importing) addChoices(column structure.Column, wanted []fileChoice, where Refusal) error {
	for _, choice := range wanted {
		held := func(one structure.Choice) bool { return one.Name == strings.TrimSpace(choice.Name) }
		if column.Holds != structure.List || slices.ContainsFunc(column.Choices, held) {
			continue
		}
		where.Value = choice.Name
		if _, err := i.took("choices", where, structure.CreateChoice(i.c, column.ID, structure.ChoiceRequest{Name: choice.Name})); err != nil {
			return err
		}
		if !choice.IsDisabled {
			continue
		}
		added, _, err := structure.ColumnIn(i.c, column.ID)
		if err != nil {
			return err
		}
		if at := slices.IndexFunc(added.Choices, held); at >= 0 {
			if err := structure.EditChoice(i.c, column.ID, added.Choices[at].ID, structure.ChoiceRequest{Name: choice.Name}); err != nil {
				return err
			}
		}
	}
	return nil
}

// column is the column of columns the file's name stands for: the project's own column of a fact of the entry the file names otherwise (findings
// row 467), or the one of that name; and whether one is.
func (i *importing) column(columns []structure.Column, name string) (structure.Column, bool) {
	if own, renamed := i.ownNames[strings.TrimSpace(name)]; renamed {
		name = own
	}
	return columnNamed(columns, name)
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
	lines, err := structure.ListOf(i.c.Ctx, i.c.Q, i.c.ProjectID, "")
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
			item, held := heldItem(lines, line, name, one.Side)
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
		return structure.LineView{}, true, nil
	}
	where := Refusal{Category: wanted.Name, Owner: OwnerStructure}
	name, ok := i.named(wanted.Name, where)
	if !ok {
		return structure.LineView{}, false, nil
	}
	at := slices.IndexFunc(lines, func(line structure.LineView) bool {
		return !line.StandsAlone && line.Name == name && line.Side == wanted.side()
	})
	if at >= 0 {
		return lines[at], true, nil
	}
	category, err := structure.AddCategory(i.c, name, wanted.side())
	if err == nil && wanted.IsDisabled {
		err = structure.ActivateCategory(i.c, category.ID, false)
	}
	found, err = i.took("categories", where, err)
	return structure.LineView{ID: category.ID, Name: name}, found, err
}

// heldItem is the item of the project the file's item named name on side is: in line or, for a line with no id, among those standing alone on side,
// where the built-in items are, so an import adds into them and never a third (redix-api #226 G8).
func heldItem(lines []structure.LineView, line structure.LineView, name string, side structure.Side) (structure.ItemView, bool) {
	for _, held := range lines {
		for _, item := range held.Items {
			isInLine := held.ID == line.ID || held.StandsAlone && line.ID == uuid.Nil && held.Side == side
			if isInLine && item.Name == name {
				return item, true
			}
		}
	}
	return structure.ItemView{}, false
}

// addItem adds wanted, named name, to line.
func (i *importing) addItem(line structure.LineView, name string, wanted fileItem, where Refusal) (structure.ItemView, bool, error) {
	item, err := structure.AddItem(i.c, structure.NewItem{Name: name, Side: wanted.Side, CategoryID: line.ID})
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
		from := paymentmethods.EveryAccount
		if len(ids) > 0 {
			from = paymentmethods.PaysFromAccounts(ids)
		}
		id, err := paymentmethods.CreatePaymentMethod(i.c, name, from)
		if err == nil && wanted.IsDisabled {
			err = paymentmethods.ActivatePaymentMethod(i.c, id, false)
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

// addSuppliers adds the suppliers of the file the project lacks.
//
//apidoc:gathers
func (i *importing) addSuppliers() error {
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
		if err := i.addSupplier(suppliers.Request{Name: wanted.Name, VatNumber: wanted.VatNumber, Mobile: wanted.Mobile}, wanted.IsDisabled); err != nil {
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

// unknownColumn is the refusal of a table ticking a column neither the file nor the project holds.
const unknownColumn = "unknownColumn"

// tableOwners is who takes a table of each kind.
var tableOwners = map[structure.TableKind]Owner{structure.NamedTable: OwnerStructure, structure.ContractTable: OwnerContract}

// addTables adds the tables of items the project lacks, each through its owner - a named table, or a contract (D6) -, and is every table of the file
// with the project's. One its owner refuses is listed, and its rows with it.
//
//apidoc:gathers
func (i *importing) addTables(items []placed) ([]place, error) {
	var places []place
	for _, one := range items {
		for _, table := range one.wanted.Tables {
			at := place{placed: one, table: table}
			added, err := i.tableOf(&at)
			var refusal changes.Refusal
			switch {
			case errors.As(err, &refusal):
				refused := at.refusal(0, tableOwners[table.Kind], refusal.Code)
				if column, named := refusal.Detail.(string); named {
					refused.Owner, refused.Column = OwnerFile, column
				}
				i.refused = append(i.refused, refused)
				continue
			case err != nil:
				return nil, err
			case added:
				i.adds["tables"]++
			}
			places = append(places, at)
		}
	}
	return places, nil
}

// tableOf finds the table of the project at is, or adds it through its owner, ticking the columns the file names - unknownColumn for one neither
// the file nor the project holds -, and says whether it was added. A contract is added under its table's name for the value agreed, none set when the
// file holds no number (D6, redix-api #197).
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
	ticked, err := i.ticksOf(at.table)
	if err != nil {
		return false, err
	}
	if at.table.Kind == structure.ContractTable {
		terms := contracts.Terms{Name: name}
		if json.Unmarshal(at.table.ContractAmount, &terms.Value) != nil {
			terms.Value = 0
		}
		at.tableID, err = contracts.Add(i.c, at.item.ID, ticked, terms)
		return true, err
	}
	item, err := structure.ItemIn(i.c, at.item.ID)
	capitalTable, capitalErr := i.capitalTableNamed(at.table.CapitalTable)
	if err := errors.Join(err, capitalErr); err != nil {
		return false, err
	}
	table, err := structure.AddTable(i.c, item, name, ticked, capitalTable)
	if err != nil {
		return false, err
	}
	at.tableID = table.ID
	return true, nil
}

// capitalTableNamed is the table of «رأس المال» named name, the one a partner's table is for (redix-api #226 G8), none for no name or one the
// project lacks, which AddTable refuses for a partner's table as invalidCapitalTable.
func (i *importing) capitalTableNamed(name string) (uuid.UUID, error) {
	items, err := structure.ItemsOf(i.c.Ctx, i.c.Q, i.c.ProjectID, "")
	for _, table := range structure.BuiltInItem(items, structure.Capital).Tables {
		if name != "" && table.Title == name {
			return table.ID, err
		}
	}
	return uuid.Nil, err
}

// ticksOf is the project's columns table ticks, by their names: unknownColumn (400) for a name the project holds no column of.
func (i *importing) ticksOf(table fileTable) ([]structure.Ticked, error) {
	columns, err := structure.ProjectColumnsOf(i.c.Ctx, i.c.Q, i.c.ProjectID)
	if err != nil {
		return nil, err
	}
	var ticked []structure.Ticked
	for _, tick := range table.Columns {
		column, named := i.column(columns, tick.Name)
		if !named {
			return nil, changes.RefuseOver(http.StatusBadRequest, unknownColumn, "column", tick.Name)
		}
		ticked = append(ticked, structure.Ticked{ColumnID: column.ID, IsRequired: tick.IsRequired})
	}
	return ticked, nil
}

// balances is what each account of the file that says so really held, by the project's account of its name (D8); an account the project lacks is
// listed as accountNotInProject (D6), and a balance that is no amount of at most two decimals as invalidAmount, naming its account.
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
		var held fixed.Number
		if json.Unmarshal(account.ActualBalance, &held) != nil || !held.IsAcceptableMoney() {
			i.refused = append(i.refused, Refusal{Owner: OwnerReconciliation, Code: "invalidAmount", Value: account.Name})
			continue
		}
		balances = append(balances, accounts.Actual{AccountID: accountID, ActualBalance: held})
	}
	return balances
}
