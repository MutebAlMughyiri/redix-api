// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// kept is an entry the import recorded, with its table.
type kept struct {
	entry   store.Entry
	tableID uuid.UUID
}

// asked is a row of the file as Add entry is asked to record it, with its place in the file and in its table, and the columns it was asked.
type asked struct {
	inFile, number int
	at             place
	columns        []structure.Column
	request        entries.Request
}

// words are what a row's words mean: inside or outside its contract, its movement type, and a toggle that is on, «نعم» (redix-api #211 D9).
type words struct {
	isOutside map[string]bool
	movements map[string]structure.MovementType
	on        string
}

// record records every row of every table through Add entry's own checks, telling no decider (D7): a table not offered to the caller is listed
// once, and each row refused is listed with its table, its place counted from 1 as the sheet's «#» counts it, and its code, in the file's order.
// The rows are recorded by their date, then in the file's order, so each «رقم القيد» follows the calendar (redix-api #128 D6).
//
//apidoc:gathers
func (i *importing) record(places []place) ([]kept, error) {
	recorder, err := entries.RecorderOf(i.c)
	if err != nil {
		return nil, err
	}
	rows, refusals, err := i.askedRows(recorder, places)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(a, b asked) int { return a.request.Date.Compare(b.request.Date.Time) })
	var recorded []kept
	for _, row := range rows {
		entry, err := recorder.Record(row.request, false)
		var refused changes.Refusal
		switch {
		case errors.As(err, &refused):
			refusals = append(refusals, fileRefusal{row.inFile, row.refusalOf(refused)})
		case err != nil:
			return nil, err
		default:
			recorded = append(recorded, kept{entry: entry, tableID: row.at.tableID})
		}
	}
	slices.SortStableFunc(refusals, func(a, b fileRefusal) int { return a.inFile - b.inFile })
	for _, one := range refusals {
		i.refused = append(i.refused, one.refusal)
	}
	return recorded, nil
}

// fileRefusal is a refusal and the place in the file of the row or table it refuses, by which the refusals are listed in the file's order.
type fileRefusal struct {
	inFile  int
	refusal Refusal
}

// askedRows is what each row of the tables at places asks Add entry to record, counted in the file's order, and the refusals of a table not
// offered to the caller, listed once, and of each row whose values its columns refuse.
func (i *importing) askedRows(recorder entries.Recorder, places []place) ([]asked, []fileRefusal, error) {
	says := words{isOutside: map[string]bool{i.says[translations.ContractorPaymentsInside]: false, i.says[translations.ContractorPaymentsOutside]: true},
		movements: map[string]structure.MovementType{i.says[structure.Plus.Word()]: structure.Plus, i.says[structure.Minus.Word()]: structure.Minus}, on: i.says[translations.ToggleOn]}
	var rows []asked
	var refusals []fileRefusal
	inFile := 0
	for _, at := range places {
		if len(at.table.Rows) == 0 {
			continue
		}
		columns, err := recorder.AskedColumns(at.item.ID, at.tableID)
		if code, err := codeOf(err); err != nil {
			return nil, nil, err
		} else if code != "" {
			refusals = append(refusals, fileRefusal{inFile, at.refusal(0, OwnerEntry, code)})
			inFile++
			continue
		}
		for index, row := range at.table.Rows {
			request, refused := i.requestOf(row, at, columns, says)
			if refused.Code != "" {
				refused.Category, refused.Item, refused.Table, refused.Row = at.category, at.item.Name, at.table.Name, index+1
				refusals = append(refusals, fileRefusal{inFile, refused})
			} else {
				rows = append(rows, asked{inFile: inFile, number: index + 1, at: at, columns: columns, request: request})
			}
			inFile++
		}
	}
	return rows, refusals, nil
}

// refusalOf is Add entry's refusal of the row as the file lists it: its table, its place, its code, and the column whose key the refusal
// names, by its name.
func (row asked) refusalOf(refused changes.Refusal) Refusal {
	at := row.at.refusal(row.number, OwnerEntry, refused.Code)
	if key, named := refused.Detail.(string); named {
		column := slices.IndexFunc(row.columns, func(column structure.Column) bool { return column.Key == key })
		if column >= 0 {
			at.Column = row.columns[column].Name
		}
	}
	return at
}

// requestOf is what row asks Add entry to record, sent for approval, in the table at, whose entries are asked columns: each value under its
// column's name, read as what the column holds. A name no column has answers unknownColumn; a value that names none of what its column offers
// unknownChoice, naming the value and the column (G4); an account the project lacks accountNotInProject (D6); a file named attachmentNotInFile,
// since a file carries none (G3). Everything else is Add entry's to check.
func (i *importing) requestOf(row fileRow, at place, columns []structure.Column, says words) (entries.Request, Refusal) {
	request := entries.Request{ID: uuid.Must(uuid.NewV7()), ItemID: at.item.ID, TableID: at.tableID, Submit: true, ColumnValues: web.Ordered{Values: map[string]string{}}}
	for _, name := range slices.Sorted(maps.Keys(row)) {
		column, found := i.column(columns, name)
		if !found {
			return request, Refusal{Owner: OwnerEntry, Code: "unknownColumn", Column: name}
		}
		value := textOf(row[name])
		if value == "" {
			continue
		}
		if code := i.readInto(&request, column, value, says); code != "" {
			return request, Refusal{Owner: OwnerFile, Code: code, Value: value, Column: name}
		}
	}
	return request, Refusal{}
}

// readInto writes value into what request asks, read as what column holds, answering the code of a value it cannot be: unknownChoice for one
// that names none of what the column offers, accountNotInProject, attachmentNotInFile; "" once it is written.
func (i *importing) readInto(request *entries.Request, column structure.Column, value string, says words) string {
	known, refusal := true, "unknownChoice"
	switch column.Holds {
	case structure.EntryDate:
		if day, err := time.Parse(time.DateOnly, value); err == nil {
			request.Date = moment.Date{Time: day}
		}
	case structure.EntryAmount:
		if json.Unmarshal([]byte(strings.ReplaceAll(value, ",", "")), &request.Amount) != nil {
			request.Amount = 0
		}
	case structure.Description:
		request.Description = value
	case structure.Supplier:
		request.SupplierID, known = i.suppliers[value]
	case structure.Account:
		refusal = "accountNotInProject"
		request.AccountID, known = i.accounts[value]
	case structure.PaymentMethod:
		request.PaymentMethodID, known = i.methods[value]
	case structure.Agreement:
		request.IsOutsideContract, known = says.isOutside[value]
	case structure.Movement:
		request.Movement, known = says.movements[value]
	case structure.File:
		refusal, known = "attachmentNotInFile", false
	case structure.Toggle:
		if known = value == says.on; known {
			request.ColumnValues.Set(column.Key, structure.On)
		}
	case structure.List:
		choice := slices.IndexFunc(column.Choices, func(choice structure.Choice) bool { return choice.Name == value })
		if known = choice >= 0; known {
			request.ColumnValues.Set(column.Key, column.Choices[choice].ID.String())
		}
	default:
		request.ColumnValues.Set(column.Key, value)
	}
	if known {
		return ""
	}
	return refusal
}
