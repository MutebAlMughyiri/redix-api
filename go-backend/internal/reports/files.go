// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"errors"
	"net/http"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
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

// columnOf is a column of an item as its table prints it: a date as a day, an amount as money, a number with two decimals (the owner, 28 Dec
// 2026), a text as it is, anything else centered; a list with the choices its cells take (redix-api #129).
func columnOf(column entries.ReportColumn) statement.Column {
	var kind statement.CellKind
	switch column.Holds {
	case structure.Date, structure.EntryDate:
		kind = statement.Day
	case structure.Money:
		kind = statement.Price
	case structure.Number:
		kind = statement.Measure
	case structure.Text, structure.Description:
		kind = statement.Text
	default:
		kind = statement.Centered
	}
	printed := statement.Column{Header: column.Name, Kind: kind, AllowsBlank: !column.IsRequired, IsFile: column.Holds == structure.File}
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

// itemFile is an item's report as a PDF, or as a workbook.
func (s Routes) itemFile(isPdf bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access}
		report, err := entries.ItemReportIn(c, web.ID(r, "itemId"))
		if changes.Answered(w, r, err) {
			return
		}
		s.sendReport(w, r, c, report, "item", isPdf)
	}
}

// contractFile is one contract's report as a PDF or a workbook, from the item report's own writers (the owner, 12 Nov 2026); 404 for a contract of
// another project.
func (s Routes) contractFile(isPdf bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access}
		report, err := entries.ContractReportOf(c, web.ID(r, "contractId"))
		if changes.Answered(w, r, err) {
			return
		}
		s.sendReport(w, r, c, report, "contract", isPdf)
	}
}

// sendReport sends report as name.pdf, or as name.xlsx whose «المرفق» cells open their files by links on the address r came to (the owner, 16 Nov
// 2026).
func (s Routes) sendReport(w http.ResponseWriter, r *http.Request, c changes.Change, report entries.ItemReport, name string, isPdf bool) {
	file, err := ReportFileOf(r, c, s.typst, s.links, report, isPdf)
	contentType, extension := FileType(isPdf)
	s.sendFile(w, r, file, contentType, name+extension, err)
}

// FileType is a report file's media type and its name's extension, a PDF's or a workbook's: the one place both are decided, for every report
// file either door hands (findings row 388).
func FileType(isPdf bool) (contentType, extension string) {
	if isPdf {
		return pdfType, ".pdf"
	}
	return statement.WorkbookType, ".xlsx"
}

// ReportFileOf is an item's or a contract's report as a PDF, or as a workbook of c's project whose «المرفق» cells open their receipts by links
// on the address r came to: the rule both doors call, the app's routes and the web's (redix-api #171, findings row 388). The error is the
// database's, typst's or the workbook's.
func ReportFileOf(r *http.Request, c changes.Change, typst statement.Typst, links attachments.Links, report entries.ItemReport, isPdf bool) ([]byte, error) {
	words, err := reportWordsOf(c.Ctx, c.Q)
	if err != nil {
		return nil, err
	}
	if isPdf {
		return typst.Pdf(statement.Document{Pages: []statement.Page{statement.PdfPage(sheetOf(report, nil, words))}})
	}
	project, err := c.Q.ProjectWithID(c.Ctx, c.ProjectID)
	fileLinks, linksErr := links.OfEntries(c.Ctx, c.Q, report.EntryIDs(), r)
	if err := errors.Join(err, linksErr); err != nil {
		return nil, err
	}
	return workbookOf(project.Name, report, fileLinks, words)
}

// sendFile sends file as an attachment named name through web.SendFile, the one way the API hands a file it makes (redix-api #76 row 274).
func (s Routes) sendFile(w http.ResponseWriter, r *http.Request, file []byte, contentType, name string, err error) {
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.SendFile(w, contentType, name, file)
}
