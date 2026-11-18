// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// The project's file as REDIX writes it (redix-api #130, #115): the whole project, or its settings alone, in the shape the load reads, so either
// loads back (R10).

// parts is what a written file holds: the whole project, or its settings alone.
var parts = web.Enum{"project", "settings"}

const settingsPart = 1

// export answers the project's file as the caller may see it (BR-31): part=project the whole project, part=settings its settings (D3, D7);
// invalidPart (400) for any other.
func (s Routes) export(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	part, err := parts.Parse(r.URL.Query().Get("part"))
	if err != nil {
		problem.Refuse(w, r, http.StatusBadRequest, "invalidPart")
		return
	}
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access}
	written, err := Write(c, caller, part == settingsPart)
	var content bytes.Buffer
	encoder := json.NewEncoder(&content)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err != nil || encoder.Encode(written) != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.SendFile(w, "application/json", written.Project+"."+parts[part]+".json", content.Bytes())
}

// Write is the file of the project c is in, as caller may see it (BR-31): each item's books, the report the workbook is drawn from with every
// table and column (D3), in the file's shape. The whole project carries no report, the project now (R2, D4), and each account with what its
// latest check counted; its settings alone hold no row, account, contract or partner, and the default columns (D7).
func Write(c changes.Change, caller access.Caller, settingsOnly bool) (file, error) {
	project, err := changes.Found(c.Q.ProjectWithID(c.Ctx, c.ProjectID))
	categories, categoriesErr := c.Q.CategoriesOf(c.Ctx, c.ProjectID)
	if err != nil || categoriesErr != nil {
		return file{}, errors.Join(err, categoriesErr)
	}
	sees := func(partnerID uuid.UUID) bool { return caller.Access.SeesCapitalOf(c.ProjectID, partnerID) }
	written := file{Format: formatName, Version: latestVersion, Project: project.Name, Accounts: []fileAccount{}, Categories: []fileCategory{}}
	lists := &listsOf{}
	for _, category := range categories {
		items, err := c.Q.ItemsOfCategory(c.Ctx, category.ID)
		if err != nil {
			return file{}, err
		}
		kept := fileCategory{Name: category.Name, Items: []fileItem{}}
		for _, item := range items {
			books, err := entries.BooksOf(c, item, sees)
			if err != nil {
				return file{}, err
			}
			kept.Items = append(kept.Items, lists.item(item, books, settingsOnly))
		}
		written.Categories = append(written.Categories, kept)
	}
	if settingsOnly {
		if err := lists.registers(c); err != nil {
			return file{}, err
		}
		if written.DefaultColumns, err = lists.defaultColumns(c); err != nil {
			return file{}, err
		}
	} else if written.Accounts, err = latestCounts(c); err != nil {
		return file{}, err
	}
	written.Lists = lists.all
	return written, nil
}

// listsOf gathers the file's lists as its tables name them: one per list column's key, an option per label, each with its sign.
type listsOf struct {
	all []fileList
}

// optionOf is the id of the option labelled label in the list key, called name, added with sign when the list lacks it; "" for an empty label.
func (l *listsOf) optionOf(key, name, label string, sign structure.Sign) string {
	if label == "" {
		return ""
	}
	at := -1
	for i, list := range l.all {
		if list.Key == key {
			at = i
		}
	}
	if at < 0 {
		l.all = append(l.all, fileList{Key: key, Name: name, Options: []fileOption{}})
		at = len(l.all) - 1
	}
	for _, option := range l.all[at].Options {
		if option.Label == label {
			return option.ID
		}
	}
	id := key + "-" + strconv.Itoa(len(l.all[at].Options)+1)
	l.all[at].Options = append(l.all[at].Options, fileOption{ID: id, Label: label, Sign: optionSigns[sign]})
	return id
}

// item is the item as the file holds it: its subgroups' tables, and with the whole project its contracts' payments and its partners' capital.
func (l *listsOf) item(item store.Item, books entries.ItemReport, settingsOnly bool) fileItem {
	itemType := structure.ItemType(item.Type)
	kept := fileItem{Name: item.Name, Type: itemType, Tables: []fileTable{}}
	groupKind := itemType
	if itemType == structure.Both {
		groupKind = structure.Purchases
	}
	for _, table := range books.Subgroups {
		name, kind := table.Name, groupKind
		if itemType == structure.Capital {
			kind = structure.Capital
		}
		if name == "" {
			name = item.Name
		}
		if settingsOnly && kind == structure.Capital {
			continue
		}
		kept.Tables = append(kept.Tables, l.table(name, kind, table.Columns, table.Rows, settingsOnly))
	}
	if settingsOnly {
		return kept
	}
	for _, contract := range books.Contracts {
		table := l.table(contractTitlePrefix+contract.ContractorName, structure.ContractorPayments, contract.Columns, contract.Payments, false)
		table.ContractAmount = json.RawMessage(`""`)
		if !contract.IsOpenValue {
			table.ContractAmount = json.RawMessage(contract.Value.String())
		}
		kept.Tables = append(kept.Tables, table)
	}
	return kept
}

// table is one table as the file holds it: its columns, a list column naming its list, and with rows each entry under its columns' keys; an
// amount or a number as a number, a list's choice as its option's id, and never a file (R13). Settings name no account (R5).
func (l *listsOf) table(name string, kind structure.ItemType, columns []entries.ReportColumn, rows []entries.ReportRow, settingsOnly bool) fileTable {
	kept := fileTable{Name: name, Kind: kind, Columns: []fileColumn{}, Rows: []fileRow{}}
	for _, column := range columns {
		written := fileColumn{Key: column.Key, Name: column.Name, Type: column.DataType}
		if column.DataType == structure.List {
			written.List = column.Key
			if settingsOnly && column.Key == "account" {
				kept.Columns = append(kept.Columns, written)
				continue
			}
			for _, choice := range column.Choices {
				l.optionOf(column.Key, column.Name, choice.Name, choice.Sign)
			}
		}
		kept.Columns = append(kept.Columns, written)
	}
	if settingsOnly {
		return kept
	}
	for _, row := range rows {
		written := fileRow{values: map[string]json.RawMessage{}}
		for i, column := range columns {
			value := row.Values[i]
			switch column.DataType {
			case structure.List:
				value = l.optionOf(column.Key, column.Name, value, structure.Unsigned)
			case structure.File:
				value = ""
			}
			written.keys = append(written.keys, column.Key)
			written.values[column.Key] = valueOf(value, column.DataType)
		}
		kept.Rows = append(kept.Rows, written)
	}
	return kept
}

// valueOf is value as the file writes it: an amount or a number that reads as one as a JSON number, anything else as text.
func valueOf(value string, dataType structure.DataType) json.RawMessage {
	if dataType == structure.Amount || dataType == structure.Number {
		if _, err := strconv.ParseFloat(value, 64); err == nil {
			return json.RawMessage(value)
		}
	}
	text, _ := json.Marshal(value)
	return text
}

// registers adds every supplier and payment method of the project to the file's lists, as a settings file carries them (R5).
func (l *listsOf) registers(c changes.Change) error {
	suppliers, err := c.Q.SuppliersOf(c.Ctx, store.SuppliersOfParams{ProjectID: c.ProjectID})
	methods, methodsErr := c.Q.PaymentMethodsOf(c.Ctx, c.ProjectID)
	if err != nil || methodsErr != nil {
		return errors.Join(err, methodsErr)
	}
	for _, supplier := range suppliers {
		l.optionOf("supplier", "supplier", supplier.Name, structure.Unsigned)
	}
	for _, method := range methods {
		l.optionOf("paymentMethod", "paymentMethod", method.Name, structure.Unsigned)
	}
	return nil
}

// defaultColumns is the project's default columns of every item type, a list's choices in the file's lists (R5).
func (l *listsOf) defaultColumns(c changes.Change) ([]fileDefaultColumn, error) {
	rows, err := c.Q.DefaultColumnsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return nil, err
	}
	kept := []fileDefaultColumn{}
	for _, row := range rows {
		column := fileColumn{Key: row.Key, Name: row.Name, Type: structure.DataType(row.DataType)}
		if column.Type == structure.List {
			column.List = row.Key
			for _, choice := range structure.ChoicesIn(store.ItemColumn{Choices: row.Choices}) {
				l.optionOf(row.Key, row.Name, choice.Name, choice.Sign)
			}
		}
		kept = append(kept, fileDefaultColumn{ItemType: structure.ItemType(row.ItemType), fileColumn: column})
	}
	return kept, nil
}

// latestCounts is what the project's latest check counted in each account (D4); none when it was never checked.
func latestCounts(c changes.Change) ([]fileAccount, error) {
	latest, err := c.Q.LatestReconciliation(c.Ctx, c.ProjectID)
	accounts, accountsErr := c.Q.AccountsOf(c.Ctx, c.ProjectID)
	if err != nil || accountsErr != nil || len(latest) == 0 {
		return []fileAccount{}, errors.Join(err, accountsErr)
	}
	balances, err := c.Q.BalancesOf(c.Ctx, latest[0].ID)
	if err != nil {
		return nil, err
	}
	names := map[uuid.UUID]string{}
	for _, account := range accounts {
		names[account.ID] = account.Name
	}
	counted := []fileAccount{}
	for _, balance := range balances {
		counted = append(counted, fileAccount{Name: names[balance.AccountID], ActualBalance: json.RawMessage(balance.ActualBalance.String())})
	}
	return counted, nil
}
