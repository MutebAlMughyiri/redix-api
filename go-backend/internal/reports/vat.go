// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
)

// The كشف الضريبة, which the VAT refund page lists and hands out (the owner, 28 Dec 2026, redix-app #113): its expenses as the page shows them, and
// as the accountant's workbook (redix-api #96, D5, D19), a sheet per quarter, its expenses, each row's VAT and amount before VAT as formulas on its
// total at the configured rate, and the expenses' VAT at the foot; in Excel's own look, not the statement's (#76 row 267).

var quarterOrdinals = [4]string{"الأول", "الثاني", "الثالث", "الرابع"}

// The titles of the columns the VAT's formulas read.
const (
	vatTotalTitle = "إجمالي قيمة الفاتورة"
	vatTitle      = "الضريبة"
)

// vatLine is one expense's row on a quarter's sheet as its columns write it: the expense, its row, the VAT rate, its file's link, and each
// column's place by its title.
type vatLine struct {
	entries.VatRow
	row     int
	rate    string
	link    string
	columns map[string]int
}

// at is the address of the line's cell in the column titled title.
func (l vatLine) at(title string) string { return statement.Address(l.row, l.columns[title]) }

// vatColumn is a column of a quarter's sheet: its title, how a line writes its cell, and whether the totals' row adds it up.
type vatColumn struct {
	title  string
	write  func(cell *statement.Cell, line vatLine)
	summed bool
}

// vatColumns are a quarter's sheet's columns, in their order: the one list a new column joins, as the accountant's will (the owner, 28 Dec
// 2026, redix-app #113). The entry's number comes first and its file last; the VAT and the amount before it are formulas on the total at the
// configured rate, every amount with two decimals (D19).
var vatColumns = []vatColumn{
	{title: "رقم القيد", write: func(cell *statement.Cell, line vatLine) { cell.Centered(line.Number) }},
	{title: "التاريخ", write: func(cell *statement.Cell, line vatLine) { cell.Set(line.Date.Time).Format(statement.VatDateFormat) }},
	{title: "اسم الشركة", write: func(cell *statement.Cell, line vatLine) { cell.Set(line.Party) }},
	{title: "البيان", write: func(cell *statement.Cell, line vatLine) { cell.Set(line.Description) }},
	{title: "الرقم الضريبي", write: func(cell *statement.Cell, line vatLine) { cell.Set(line.VatNumber) }},
	{title: vatTotalTitle, summed: true, write: func(cell *statement.Cell, line vatLine) { cell.Set(line.Total.Float()).Format(statement.MoneyFormat) }},
	{title: vatTitle, summed: true, write: func(cell *statement.Cell, line vatLine) {
		cell.Format(statement.MoneyFormat).Formula = fmt.Sprintf("%s*%s/(100+%s)", line.at(vatTotalTitle), line.rate, line.rate)
	}},
	{title: "أصل المبلغ قبل الضريبة", summed: true, write: func(cell *statement.Cell, line vatLine) {
		cell.Format(statement.MoneyFormat).Formula = line.at(vatTotalTitle) + "-" + line.at(vatTitle)
	}},
	{title: "المرفق", write: func(cell *statement.Cell, line vatLine) {
		if len(line.Files) > 0 {
			cell.Set(line.Files[0].FileName).Opens(line.link)
		}
	}},
}

// vatWorkbookOf is the workbook of quarters at ratePercent, as the config value writes it: 15 for 15%, each sheet's title naming it (#198 R8),
// each expense's «المرفق» opening its oldest file by the link linkOf makes.
func vatWorkbookOf(quarters []entries.VatQuarter, ratePercent string, linkOf func(attachmentID uuid.UUID) string) ([]byte, error) {
	columns := map[string]int{}
	for index, column := range vatColumns {
		columns[column.title] = index + 1
	}
	book := statement.NewWorkbook()
	for _, quarter := range quarters {
		ordinal := quarterOrdinals[(quarter.Start.Month()-1)/3]
		sheet := book.AddSheet(fmt.Sprintf("ضريبة الربع %s %d", ordinal, quarter.Start.Year()))
		sheet.Cell(1, 1).Set(fmt.Sprintf("ضريبة المشتريات عن الربع %s سنة %d بنسبة %s%%", ordinal, quarter.Start.Year(), ratePercent))
		sheet.Range(1, 1, 1, len(vatColumns)).Merge().Bold().Center()
		for index, column := range vatColumns {
			sheet.Cell(2, index+1).Set(column.title)
		}
		sheet.Range(2, 1, 2, len(vatColumns)).Bold()
		row := 3
		for _, expense := range quarter.Expenses {
			line := vatLine{VatRow: expense, row: row, rate: ratePercent, columns: columns}
			if len(expense.Files) > 0 {
				line.link = linkOf(expense.Files[0].AttachmentID)
			}
			for index, column := range vatColumns {
				column.write(sheet.Cell(row, index+1), line)
			}
			row++
		}
		sheet.Cell(row, 1).Set("الإجمالي")
		for index, column := range vatColumns {
			if column.summed {
				sheet.Cell(row, index+1).Format(statement.MoneyFormat).Formula = sumOf(statement.ColumnLetter(index+1), 3, row-1)
			}
		}
		sheet.Range(row, 1, row, len(vatColumns)).Bold()
		foot := row + 2
		sheet.Cell(foot, 1).Set("إجمالي ضريبة المشتريات")
		sheet.Cell(foot, columns[vatTitle]).Format(statement.MoneyFormat).Formula = statement.Address(row, columns[vatTitle])
		sheet.Range(foot, 1, foot, len(vatColumns)).Bold()
		sheet.Fit()
	}
	return book.Bytes()
}

// VatPeriodOf is the period query names by its from and to, both days included: 400 for a day not written as 2026-01-31, invalidPeriod for a
// period ending before it starts (D18).
func VatPeriodOf(query url.Values) (time.Time, time.Time, error) {
	from, fromErr := time.Parse(time.DateOnly, query.Get("from"))
	to, toErr := time.Parse(time.DateOnly, query.Get("to"))
	switch {
	case fromErr != nil || toErr != nil:
		return from, to, changes.Refusal{Status: http.StatusBadRequest}
	case to.Before(from):
		return from, to, changes.Refuse(http.StatusBadRequest, "invalidPeriod")
	}
	return from, to, nil
}

// VatWorkbookOf is c's project's VAT statement for the period r's query names, as the accountant's workbook at the VAT rate in force, older
// periods too (#198 R3), each «المرفق» linked on the address r came to: the rule both doors call, the app's route and the web's. Its name is
// vat-<from>-<to>.xlsx, its period's first and last day (AC-32.2).
func VatWorkbookOf(r *http.Request, c changes.Change, links attachments.Links) ([]byte, string, error) {
	from, to, err := VatPeriodOf(r.URL.Query())
	if err != nil {
		return nil, "", err
	}
	vat, err := entries.VatStatementOf(c, from, to)
	if err != nil {
		return nil, "", err
	}
	rate, err := config.VatRateOf(c.Ctx, c.Q)
	if err != nil {
		return nil, "", err
	}
	if _, err := strconv.ParseFloat(rate, 64); err != nil {
		return nil, "", err
	}
	file, err := vatWorkbookOf(vat.Quarters(), rate, func(attachmentID uuid.UUID) string { return links.Of(attachmentID, r) })
	return file, vatFileName(from, to, ".xlsx"), err
}

// vatFileName is the name the VAT statement's files take for the period from to: vat-2026-01-01-2026-03-31 and extension.
func vatFileName(from, to time.Time, extension string) string {
	return fmt.Sprintf("vat-%s-%s%s", from.Format(time.DateOnly), to.Format(time.DateOnly), extension)
}

// vatWorkbook downloads the VAT statement's workbook (D18, D19).
func (s Routes) vatWorkbook(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}
	file, name, err := VatWorkbookOf(r, c, s.links)
	if !changes.Answered(w, r, err) {
		web.SendFile(w, r, statement.WorkbookType, name, file)
	}
}

// vatExpense is an expense of the VAT statement as the VAT refund page lists it, with how many files it has.
type vatExpense struct {
	Number      int64        `json:"number"`
	Date        moment.Date  `json:"date"`
	Party       string       `json:"party"`
	VatNumber   string       `json:"vatNumber"`
	Description string       `json:"description"`
	Total       fixed.Number `json:"total"`
	Files       int          `json:"files"`
}

// vatStatementView is the VAT statement as the VAT refund page shows it: its expenses, then how many they are, their total, and how many have
// no file (the owner, 28 Dec 2026, redix-app #113), and the entry whose file is missing, which grays its ZIP (EntryMissingAFile).
type vatStatementView struct {
	Expenses          []vatExpense `json:"expenses"`
	Count             int          `json:"count"`
	Total             fixed.Number `json:"total"`
	WithoutFiles      int          `json:"withoutFiles"`
	EntryMissingAFile int64        `json:"entryMissingAFile"`
}

// vatStatement reads the VAT statement of the period the query names.
func (s Routes) vatStatement(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	from, to, err := VatPeriodOf(r.URL.Query())
	var vat entries.VatStatement
	if err == nil {
		vat, err = entries.VatStatementOf(changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}, from, to)
	}
	view := vatStatementView{Expenses: []vatExpense{}, Count: len(vat.Expenses), Total: vat.Total(), WithoutFiles: vat.WithoutFiles()}
	if err == nil {
		view.EntryMissingAFile, err = EntryMissingAFile(vat, s.folder)
	}
	if changes.Answered(w, r, err) {
		return
	}
	for _, expense := range vat.Expenses {
		view.Expenses = append(view.Expenses, vatExpense{Number: expense.Number, Date: expense.Date, Party: expense.Party, VatNumber: expense.VatNumber,
			Description: expense.Description, Total: expense.Total, Files: len(expense.Files)})
	}
	web.JSON(w, r, http.StatusOK, view)
}
