// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"slices"

	"github.com/xuri/excelize/v2"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations/wordkey"
)

// How a workbook writes a date, the report's time, and a text Excel must keep as typed - a VAT number or a mobile with its leading zero (G3):
// the date as requestOf and the report read it.
const (
	dayFormat  = "yyyy-mm-dd"
	timeFormat = "hh:mm"
	textFormat = "@"
)

// yes is how a workbook writes on: «نعم», as a toggle that is on; off is empty.
func (says arabic) yes(on bool) string {
	if on {
		return says[wordkey.ToggleOn]
	}
	return ""
}

// writeWorkbook is exported written as a project workbook (R6, R7): each list sheet, «البنود» with a row for each column a table ticks - every
// table ticks the fixed columns (structure.TableColumns) - and a sheet per table headed by «#» and its columns, where a list's cells choose from
// its choices and a date's show yyyy-mm-dd, then an empty «التقرير».
func writeWorkbook(exported file, says arabic) ([]byte, error) {
	book := statement.NewWorkbook()
	items := sheetOf(book, says, itemsSheet)
	columnNamed := writeColumns(sheetOf(book, says, columnsSheet), exported.Columns, says)
	writeRegisters(book, exported, says)
	report := sheetOf(book, says, reportSheet)
	report.FormatColumn(2, dayFormat)
	report.FormatColumn(3, timeFormat)
	writeItems(book, items, exported.Categories, columnNamed, says)
	book.Lists.AddTo(book)
	return book.Bytes()
}

// writeColumns writes a row into the sheet of columns for each column, or each of its choices, and answers the columns by their names.
func writeColumns(sheet *statement.Worksheet, fileColumns []fileColumn, says arabic) map[string]fileColumn {
	columnNamed := map[string]fileColumn{}
	for _, column := range fileColumns {
		columnNamed[column.Name] = column
		line := []string{column.Name, says[column.Holds.Word()], says.yes(column.ShowInReports)}
		if len(column.Choices) == 0 {
			sheet.Append(line...)
		}
		for _, choice := range column.Choices {
			sheet.Append(slices.Concat(line, []string{choice.Name, says.yes(choice.IsDisabled)})...)
		}
	}
	return columnNamed
}

// writeRegisters writes the sheets of the bank accounts, the payment methods, a row for each account one pays from, and the suppliers.
func writeRegisters(book *statement.Book, exported file, says arabic) {
	accountRows := sheetOf(book, says, accountsSheet)
	for _, account := range exported.Accounts {
		accountRows.Append(account.Name, says[account.Type.Word()], says.yes(account.IsDisabled), string(account.ActualBalance))
	}
	methods := sheetOf(book, says, methodsSheet)
	for _, method := range exported.PaymentMethods {
		methods.Append(method.Name, says.yes(method.IsDisabled))
		for _, account := range method.PaysFrom {
			methods.Append(method.Name, says.yes(method.IsDisabled), account)
		}
	}
	suppliers := sheetOf(book, says, suppliersSheet)
	suppliers.FormatColumn(2, textFormat)
	suppliers.FormatColumn(3, textFormat)
	for _, supplier := range exported.Suppliers {
		suppliers.Append(supplier.Name, supplier.VatNumber, supplier.Mobile, says.yes(supplier.IsDisabled))
	}
}

// writeItems writes into items a row for each category, item, table and column the table ticks, adding each table's own sheet.
func writeItems(book *statement.Book, items *statement.Worksheet, categories []fileCategory, columnNamed map[string]fileColumn, says arabic) {
	for _, category := range categories {
		line := []string{category.Name, says.yes(category.IsRevenue), says.yes(category.IsDisabled)}
		if len(category.Items) == 0 {
			items.Append(line...)
		}
		for _, item := range category.Items {
			itemLine := slices.Concat(line, []string{item.Name, says[item.Side.Word()], says.yes(item.IsDisabled)})
			if len(item.Tables) == 0 {
				items.Append(itemLine...)
			}
			for _, table := range item.Tables {
				tableLine := slices.Concat(itemLine, []string{table.Name, says[table.Kind.Word()], string(table.ContractAmount), table.CapitalTable})
				sheet := tableSheet(book, table, columnNamed)
				for _, tick := range table.Columns {
					items.Append(slices.Concat(tableLine, []string{tick.Name, says.yes(tick.IsRequired), sheet})...)
				}
			}
		}
	}
}

// sheetOf adds the sheet laid out as at, its headers on its first row.
func sheetOf(book *statement.Book, says arabic, at layout) *statement.Worksheet {
	sheet := book.AddSheet(says.sheet(at))
	for _, key := range at.headers {
		sheet.Head(says.header(key))
	}
	return sheet
}

// tableSheet adds the sheet of table, headed by «#» and the columns it ticks, and answers its name: a list's cells choose from the choices it
// offers, a date's show yyyy-mm-dd.
func tableSheet(book *statement.Book, table fileTable, columnNamed map[string]fileColumn) string {
	sheet := book.AddSheet(table.Name)
	sheet.Head(numberHeader)
	for at, tick := range table.Columns {
		column, place := columnNamed[tick.Name], at+2
		sheet.Head(tick.Name)
		var offered []string
		for _, choice := range column.Choices {
			if !choice.IsDisabled {
				offered = append(offered, choice.Name)
			}
		}
		switch {
		case column.Holds == structure.Date || column.Holds == structure.EntryDate:
			sheet.FormatColumn(place, dayFormat)
		case len(offered) > 0:
			sheet.Validate(2, excelize.TotalRows, place, book.Lists.RangeOf(tick.Name, offered), !tick.IsRequired)
		}
	}
	return sheet.Name
}
