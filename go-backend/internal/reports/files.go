// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"errors"
	"net/http"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// The report files besides the periodic report's (FR-33, UC-057, UC-058): an item's report and one contract's, each as a
// PDF or a workbook, for whoever holds GenerateReports; a file holds only the tables its reader sees (BR-31).

// contractTitlePrefix starts the title of a contract's table of payments.
const contractTitlePrefix = "دفعات "

// sheetOf is an item's sheet (FR-46): its tables in order (AC-46.8), a contract's titled as its payments, with its value and
// what remains under it (AC-46.2, R32). Every table prints its own columns (redix-api #129, R1), its amount column last; «رأس المال»'s each its
// share of the whole capital, as a report issued before it was built in prints its item's (redix-api #226 D12), «توزيعات الأرباح»'s each its
// partner's lines (UC-040). A row's «المرفق» opens its entry's file by its link in fileLinks; none in a PDF.
func sheetOf(item entries.ItemReport, fileLinks map[uuid.UUID]string, words reportWords) statement.Sheet {
	sheet := statement.Sheet{Name: item.ItemName, RemainingLabel: words.remaining}
	for _, table := range item.Tables {
		sheet.Tables = append(sheet.Tables, tableOf(table, fileLinks))
	}
	if len(sheet.Tables) == 0 {
		sheet.Tables = []statement.Table{tableOf(entries.TableReport{Name: item.ItemName}, fileLinks)}
	}
	if item.ShowsTablePercentages {
		sheet.PercentLabel = "النسبة"
	}
	sheet.PrintsPartners = item.BuiltIn == structure.Distributions
	return sheet
}

func tableOf(report entries.TableReport, fileLinks map[uuid.UUID]string) statement.Table {
	partner := report.Partner
	table := statement.Table{Title: report.Name, Amount: statement.Column{Header: report.AmountName}, NumberHeader: "رقم القيد", Share: report.Share,
		Partner: statement.Partner{Capital: partner.Capital, Share: partner.Share, Rate: partner.Rate, Profit: partner.Profit, Due: partner.Due}}
	if report.Kind == structure.ContractTable {
		table.Title = contractTitlePrefix + report.Name
	}
	if !report.HasNoValue {
		table.ContractValue = report.Value.Float()
	}
	for _, column := range report.Columns {
		table.Columns = append(table.Columns, columnOf(column))
	}
	for _, row := range report.Rows {
		line := statement.Row{Amount: row.Amount.Float(), IsNew: row.IsNew, IsInsideContract: !row.IsOutsideContract, FileLink: fileLinks[row.EntryID]}
		if row.Number > 0 {
			line.Number = row.Number
		}
		for index, column := range report.Columns {
			value := ""
			if index < len(row.Values) {
				value = row.Values[index]
			}
			line.Cells = append(line.Cells, cellOf(column, value))
		}
		table.Rows = append(table.Rows, line)
	}
	return table
}

// printedAs is how a report prints a column holding each member of structure.Holds (findings row 765), as columnOf says.
var printedAs = [...]statement.CellKind{structure.Date: statement.Day, structure.EntryDate: statement.Day, structure.Money: statement.Price,
	structure.Number: statement.Measure, structure.Text: statement.Text, structure.Description: statement.Text, structure.List: statement.Centered,
	structure.EntryAmount: statement.Centered, structure.Supplier: statement.Centered, structure.Account: statement.Centered,
	structure.PaymentMethod: statement.Centered, structure.Agreement: statement.Centered, structure.File: statement.Centered,
	structure.Movement: statement.Centered, structure.Toggle: statement.Centered}

// columnOf is a column of an item as its table prints it: a date as a day, an amount as money, a number with two decimals (the owner, 28 Dec
// 2026), a text as it is, anything else centered; a list with the choices its cells take (redix-api #129).
func columnOf(column entries.ReportColumn) statement.Column {
	printed := statement.Column{Header: column.Name, Kind: printedAs[column.Holds], AllowsBlank: !column.IsRequired, IsFile: column.Holds == structure.File}
	for _, choice := range column.Choices {
		printed.Choices = append(printed.Choices, choice.Name)
	}
	return printed
}

// cellOf is a value as its cell holds it: a day, a number, or the text kept; nil when none was given.
func cellOf(column entries.ReportColumn, value string) any {
	if value == "" {
		return nil
	}
	if day, err := time.Parse(time.DateOnly, value); err == nil && (column.Holds == structure.Date || column.Holds == structure.EntryDate) {
		return day
	}
	if typed, ok := fixed.TypedIn(value); ok && (column.Holds == structure.Number || column.Holds == structure.Money) {
		return typed.Float()
	}
	return value
}

// workbookOf is one item's report as a workbook of the project projectName, its sheet as the periodic report's, its lists on «القوائم» (redix-api
// #129), each «المرفق» opening its entry's file by its link in fileLinks.
func workbookOf(projectName string, item entries.ItemReport, fileLinks map[uuid.UUID]string, words reportWords) ([]byte, error) {
	book := statement.NewBook(projectName)
	book.Add(sheetOf(item, fileLinks, words))
	book.Lists.AddTo(book)
	return book.Bytes()
}

// Format is what a report's file is (UC-053, redix-api #171): a PDF, or a workbook Excel opens.
type Format int64

// The formats, in the app's order.
const (
	PDF Format = iota
	Workbook
)

// formats is each format's part of a file's address, its name in an element's id, its word, its media type and its file name's extension: the
// one place they are decided, for every report file either door hands (findings row 388).
var formats = [...]struct{ path, name, word, contentType, extension string }{
	PDF:      {"pdf", "pdf", translations.ReportsPdf, pdfType, ".pdf"},
	Workbook: {"xlsx", "excel", translations.ReportsExcel, statement.WorkbookType, ".xlsx"},
}

// Formats are a report's files, in the app's order: its PDF, then its Excel.
var Formats = []Format{PDF, Workbook}

// Path is the format's part of a file's address: "pdf".
func (f Format) Path() string { return formats[f].path }

// Name is the format's name in an element's id: "excel".
func (f Format) Name() string { return formats[f].name }

// Word is the key of the format's word.
func (f Format) Word() string { return formats[f].word }

// FileType is the format's media type and its file name's extension.
func (f Format) FileType() (contentType, extension string) {
	return formats[f].contentType, formats[f].extension
}

// ReportFileOf is an item's or a contract's report as a PDF, or as a workbook of c's project whose «المرفق» cells open their receipts by links
// on the address r came to: the rule both doors call, the app's routes and the web's (redix-api #171, findings row 388). The error is the
// database's, typst's or the workbook's. It says words' Arabic.
func ReportFileOf(r *http.Request, c changes.Change, words translations.Book, typst statement.Typst, links attachments.Links, report entries.ItemReport, format Format) ([]byte, error) {
	says := reportWordsOf(words)
	if format == PDF {
		return typst.Pdf(statement.Document{Pages: []statement.Page{statement.PdfPage(sheetOf(report, nil, says))}})
	}
	project, err := c.Q.ProjectWithID(c.Ctx, c.ProjectID)
	fileLinks, linksErr := links.OfEntries(c.Ctx, c.Q, report.EntryIDs(), r)
	if err := errors.Join(err, linksErr); err != nil {
		return nil, err
	}
	return workbookOf(project.Name, report, fileLinks, says)
}
