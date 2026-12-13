// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/xuri/excelize/v2"
)

// A project workbook is the project file written as sheets (redix-api #199): it is read into the same file and brought in by the same Import, so
// it holds no rule of its own. Every sheet is one list of the file, a header row of the translations' Arabic words, then one row per member; a list
// inside a part is one row per member, its part's names repeated. A yes is «نعم», empty is no. Sheets the layout does not name are ignored.

// workbookLimits bound what a workbook may unzip to before any sheet is read (R8): an .xlsx is a zip, and a small upload can unzip to gigabytes.
var workbookLimits = excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 16 << 20}

// isWorkbook says whether content is a zip, as every .xlsx is (G1): no file name or extension is trusted.
func isWorkbook(content []byte) bool { return bytes.HasPrefix(content, []byte("PK\x03\x04")) }

// arabic is every word in Arabic by its key: a workbook's sheets, headers and values are written in it, whatever the app's language (R9, D6).
type arabic map[string]string

// sheet is the name of the sheet laid out as at.
func (says arabic) sheet(at layout) string { return says["projectWorkbook.sheet."+at.name] }

// header is the header of the column key names.
func (says arabic) header(key string) string { return says["projectWorkbook."+key] }

// yes is how a workbook writes on: «نعم», as a toggle that is on; off is empty.
func (says arabic) yes(on bool) string {
	if on {
		return says["toggle.on"]
	}
	return ""
}

// layout is a sheet of a project workbook: the key of its name, and of each of its headers in order.
type layout struct {
	name    string
	headers []string
}

// The sheets of a project workbook (R3): «البنود», the only one required, names every line, item and table, a row for each column a table ticks;
// every other is one list of the file.
var (
	itemsSheet = layout{"items", []string{"category", "isRevenue", "categoryDisabled", "item", "side", "showsTablePercentages", "itemDisabled", "table",
		"kind", "contractAmount", "column", "isRequired", "sheet"}}
	columnsSheet   = layout{"columns", []string{"column", "holds", "showInReports", "choice", "choiceDisabled"}}
	accountsSheet  = layout{"accounts", []string{"account", "accountType", "disabled", "actualBalance"}}
	methodsSheet   = layout{"paymentMethods", []string{"paymentMethod", "methodDisabled", "paysFrom"}}
	suppliersSheet = layout{"suppliers", []string{"supplier", "vatNumber", "mobile", "disabled"}}
	reportSheet    = layout{"report", []string{"reportNumber", "date", "time"}}
)

// How a workbook writes a table's «#», a date, the report's time, and a text Excel must keep as typed - a VAT number or a mobile with its leading
// zero (G3): the date as requestOf and the report read it.
const (
	numberHeader = "#"
	dayFormat    = "yyyy-mm-dd"
	timeFormat   = "hh:mm"
	textFormat   = "@"
)

// writeWorkbook is exported written as a project workbook (R6, R7): each list sheet, «البنود» with a row for each column a table ticks, and a sheet
// per table headed by «#» and its columns, where a list's cells choose from its choices and a date's show yyyy-mm-dd, then an empty «التقرير».
func writeWorkbook(exported file, says arabic) ([]byte, error) {
	book := statement.NewWorkbook()
	items := sheetOf(book, says, itemsSheet)
	columns := sheetOf(book, says, columnsSheet)
	columnNamed := map[string]fileColumn{}
	for _, column := range exported.Columns {
		columnNamed[column.Name] = column
		line := []string{column.Name, says[column.Holds.Word()], says.yes(column.ShowInReports)}
		if len(column.Choices) == 0 {
			columns.Append(line...)
		}
		for _, choice := range column.Choices {
			columns.Append(slices.Concat(line, []string{choice.Name, says.yes(choice.IsDisabled)})...)
		}
	}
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
	report := sheetOf(book, says, reportSheet)
	report.FormatColumn(2, dayFormat)
	report.FormatColumn(3, timeFormat)
	for _, category := range exported.Categories {
		line := []string{category.Name, says.yes(category.IsRevenue), says.yes(category.IsDisabled)}
		if len(category.Items) == 0 {
			items.Append(line...)
		}
		for _, item := range category.Items {
			itemLine := slices.Concat(line, []string{item.Name, says[item.Side.Word()], says.yes(item.ShowsTablePercentages), says.yes(item.IsDisabled)})
			if len(item.Tables) == 0 {
				items.Append(itemLine...)
			}
			for _, table := range item.Tables {
				tableLine := slices.Concat(itemLine, []string{table.Name, says[table.Kind.Word()], string(table.ContractAmount)})
				sheet := tableSheet(book, table, columnNamed)
				if len(table.Columns) == 0 {
					items.Append(slices.Concat(tableLine, []string{"", "", sheet})...)
				}
				for _, tick := range table.Columns {
					items.Append(slices.Concat(tableLine, []string{tick.Name, says.yes(tick.IsRequired), sheet})...)
				}
			}
		}
	}
	book.Lists.AddTo(book)
	return book.Bytes()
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

// readWorkbook reads content as a project workbook into the file a JSON project file would be (the rule): «البنود» names every line, item and
// table, the columns each ticks and its sheet; each other sheet is one of the file's lists. One not laid out so - with no «البنود», a sheet of the
// layout lacking one of its headers, or a word no value has - answers notAProjectFile (G2); a sheet «البنود» names that the workbook lacks, or that
// heads a column twice, is listed sheetMissing or columnTwice, as the rows the owners refuse are listed (D8).
func readWorkbook(content []byte, says arabic) (file, []Refusal, error) {
	book, err := excelize.OpenReader(bytes.NewReader(content), workbookLimits)
	if err != nil {
		return file{}, nil, changes.Refuse(http.StatusBadRequest, "notAProjectFile")
	}
	defer func() { _ = book.Close() }()
	r := &workbookReader{book: book, says: says, laidOut: true}
	read := file{Format: formatName, Version: version, Categories: r.categories(), Columns: r.columns(), Accounts: r.accounts(),
		PaymentMethods: r.methods(), Suppliers: r.suppliers(), Report: r.report()}
	if !r.laidOut {
		return file{}, nil, changes.Refuse(http.StatusBadRequest, "notAProjectFile")
	}
	return read, r.refused, nil
}

// workbookReader reads a workbook's sheets: laidOut turns false at anything not laid out as a project workbook (G2), and refused holds every
// table's sheet that could not be read (D8).
type workbookReader struct {
	book    *excelize.File
	says    arabic
	laidOut bool
	refused []Refusal
}

// sheetRows is the headers of the sheet named name, as written and trimmed, and its rows under them, each a value by its header, a row with no
// value left out; found is false for a workbook lacking the sheet.
func sheetRows(book *excelize.File, name string) (headers []string, rows []map[string]string, found bool) {
	if index, _ := book.GetSheetIndex(name); index < 0 {
		return nil, nil, false
	}
	cells, err := book.GetRows(name)
	if err != nil || len(cells) == 0 {
		return nil, nil, true
	}
	for _, header := range cells[0] {
		headers = append(headers, strings.TrimSpace(header))
	}
	for _, line := range cells[1:] {
		values := map[string]string{}
		for column, value := range line {
			if value = strings.TrimSpace(value); value != "" && column < len(headers) && headers[column] != "" {
				values[headers[column]] = value
			}
		}
		if len(values) > 0 {
			rows = append(rows, values)
		}
	}
	return headers, rows, true
}

// list is every row of the list sheet laid out as at, by its headers' keys: none for a workbook lacking it, unless it is required. A sheet lacking
// one of its headers is not laid out as one (G2).
func (r *workbookReader) list(at layout, required bool) []map[string]string {
	headers, rows, found := sheetRows(r.book, r.says.sheet(at))
	r.laidOut = r.laidOut && (found || !required)
	byKey := make([]map[string]string, len(rows))
	for _, key := range at.headers {
		header := r.says.header(key)
		r.laidOut = r.laidOut && (!found || slices.Contains(headers, header))
		for row, values := range rows {
			if byKey[row] == nil {
				byKey[row] = map[string]string{}
			}
			byKey[row][key] = values[header]
		}
	}
	return byKey
}

// yes says whether written is «نعم»; empty is no.
func (r *workbookReader) yes(written string) bool { return written == r.says["toggle.on"] }

// valueOf is the value of values whose word is written, the first for an empty cell; a word none of them has is not laid out as a project workbook,
// as a JSON file naming no such value is not a project file.
func valueOf[T interface{ Word() string }](r *workbookReader, written string, values ...T) T {
	for _, value := range values {
		if r.says[value.Word()] == written {
			return value
		}
	}
	r.laidOut = r.laidOut && written == ""
	return values[0]
}

// amount is written as a file writes a number, its thousands' commas dropped (G3); nothing for an empty cell.
func amount(written string) json.RawMessage {
	if written == "" {
		return nil
	}
	return json.RawMessage(strings.ReplaceAll(written, ",", ""))
}

// placeIn is the place in list of the member same finds, wanted added at its end when there is none.
func placeIn[T any](list *[]T, wanted T, same func(T) bool) int {
	if at := slices.IndexFunc(*list, same); at >= 0 {
		return at
	}
	*list = append(*list, wanted)
	return len(*list) - 1
}

// categories are the lines «البنود» names, in its order: a main category by its name and side, items standing alone under none; in each its items
// by name, in each its tables by name and kind, each ticking the columns its rows name and holding the rows of the sheet «الورقة» names.
func (r *workbookReader) categories() []fileCategory {
	var lines []fileCategory
	sheets := map[[3]int]string{}
	for _, values := range r.list(itemsSheet, true) {
		wanted := fileCategory{Name: values["category"], IsRevenue: r.yes(values["isRevenue"]), IsDisabled: r.yes(values["categoryDisabled"])}
		category := placeIn(&lines, wanted, func(line fileCategory) bool { return line.Name == wanted.Name && line.IsRevenue == wanted.IsRevenue })
		if values["item"] == "" {
			continue
		}
		items := &lines[category].Items
		item := placeIn(items, fileItem{Name: values["item"], Side: valueOf(r, values["side"], structure.Expenses, structure.Revenue),
			IsDisabled: r.yes(values["itemDisabled"]), ShowsTablePercentages: r.yes(values["showsTablePercentages"])},
			func(one fileItem) bool { return one.Name == values["item"] })
		if values["table"] == "" {
			continue
		}
		kind := valueOf(r, values["kind"], structure.NamedTable, structure.ContractTable)
		tables := &(*items)[item].Tables
		table := placeIn(tables, fileTable{Name: values["table"], Kind: kind, Columns: []fileTick{}, ContractAmount: amount(values["contractAmount"])},
			func(one fileTable) bool { return one.Name == values["table"] && one.Kind == kind })
		if values["column"] != "" {
			(*tables)[table].Columns = append((*tables)[table].Columns, fileTick{Name: values["column"], IsRequired: r.yes(values["isRequired"])})
		}
		if at := [3]int{category, item, table}; sheets[at] == "" {
			sheets[at] = values["sheet"]
		}
	}
	for c, line := range lines {
		for i, item := range line.Items {
			for t, table := range item.Tables {
				if sheet := sheets[[3]int{c, i, t}]; sheet != "" {
					where := Refusal{Category: line.Name, Item: item.Name, Table: table.Name, Owner: OwnerFile}
					lines[c].Items[i].Tables[t].Rows = r.tableRows(sheet, where)
				}
			}
		}
	}
	return lines
}

// tableRows are the rows of the table's sheet named sheet, each a value under its column's name, «#» left out; a sheet the workbook lacks is listed
// sheetMissing, one heading a column twice columnTwice, and neither gives a row (D8). A header the table does not tick is Import's to refuse,
// unknownColumn, as a JSON row's unknown name is (D7).
func (r *workbookReader) tableRows(sheet string, where Refusal) []fileRow {
	headers, rows, found := sheetRows(r.book, sheet)
	if !found {
		where.Code, where.Value = "sheetMissing", sheet
		r.refused = append(r.refused, where)
		return nil
	}
	for at, header := range headers {
		if header != "" && slices.Index(headers, header) < at {
			where.Code, where.Column = "columnTwice", header
			r.refused = append(r.refused, where)
			return nil
		}
	}
	var read []fileRow
	for _, values := range rows {
		delete(values, numberHeader)
		if len(values) == 0 {
			continue
		}
		row := fileRow{}
		for name, value := range values {
			row[name], _ = json.Marshal(value)
		}
		read = append(read, row)
	}
	return read
}

// columns are the columns «الأعمدة» names, in its order, each with the choices its rows give.
func (r *workbookReader) columns() []fileColumn {
	var columns []fileColumn
	for _, values := range r.list(columnsSheet, false) {
		wanted := fileColumn{Name: values["column"], Holds: valueOf(r, values["holds"], structure.EveryHolds()...), ShowInReports: r.yes(values["showInReports"])}
		column := placeIn(&columns, wanted, func(one fileColumn) bool { return one.Name == wanted.Name })
		if values["choice"] != "" {
			columns[column].Choices = append(columns[column].Choices, fileChoice{Name: values["choice"], IsDisabled: r.yes(values["choiceDisabled"])})
		}
	}
	return columns
}

// accounts are the accounts «الحسابات» names, each with what it really held, as written.
func (r *workbookReader) accounts() []fileAccount {
	var read []fileAccount
	for _, values := range r.list(accountsSheet, false) {
		read = append(read, fileAccount{Name: values["account"], Type: valueOf(r, values["accountType"], accounts.Bank, accounts.CashCustody),
			IsDisabled: r.yes(values["disabled"]), ActualBalance: amount(values["actualBalance"])})
	}
	return read
}

// methods are the payment methods «طرق الدفع» names, each paying from the accounts its rows give.
func (r *workbookReader) methods() []filePaymentMethod {
	var read []filePaymentMethod
	for _, values := range r.list(methodsSheet, false) {
		wanted := filePaymentMethod{Name: values["paymentMethod"], IsDisabled: r.yes(values["methodDisabled"]), PaysFrom: []string{}}
		method := placeIn(&read, wanted, func(one filePaymentMethod) bool { return one.Name == wanted.Name })
		if values["paysFrom"] != "" {
			read[method].PaysFrom = append(read[method].PaysFrom, values["paysFrom"])
		}
	}
	return read
}

// suppliers are the suppliers «الموردون» names.
func (r *workbookReader) suppliers() []fileSupplier {
	var read []fileSupplier
	for _, values := range r.list(suppliersSheet, false) {
		read = append(read, fileSupplier{Name: values["supplier"], VatNumber: values["vatNumber"], Mobile: values["mobile"], IsDisabled: r.yes(values["disabled"])})
	}
	return read
}

// report is the report «التقرير» gives on its first row, none for no row; a number that is not one is not laid out as a project workbook.
func (r *workbookReader) report() fileReport {
	rows := r.list(reportSheet, false)
	if len(rows) == 0 {
		return fileReport{}
	}
	number, err := strconv.ParseInt(rows[0]["reportNumber"], 10, 64)
	r.laidOut = r.laidOut && err == nil
	return fileReport{Number: number, Date: rows[0]["date"], Time: rows[0]["time"]}
}
