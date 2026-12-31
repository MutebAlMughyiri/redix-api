// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
)

// The كشف الضريبة, which the VAT refund page lists and hands out (the owner, 28 Dec 2026, redix-app #113): its expenses as the page shows them, and
// as the accountant's workbook, laid out as his own (the owner, 30 Dec 2026, redix-app #113): a sheet per quarter, its purchases with each row's
// amount before VAT and its VAT as formulas on its total at the configured rate (redix-api #96, D5, D19), an empty sales block, and the VAT due; in
// Excel's own look, not the statement's (#76 row 267).

var quarterOrdinals = [4]string{"الأول", "الثاني", "الثالث", "الرابع"}

// The titles of the columns the VAT's formulas read.
const (
	vatTotalTitle         = "إجمالي قيمة\nالفاتورة"
	vatTitle              = "الضريبة"
	vatAfterDiscountTitle = "أصل المبلغ\nقبل الضريبة بعد الخصم"
)

// The colors of the accountant's workbook, as the Office theme he keeps it in draws them (the owner, 30 Dec 2026, redix-app #113): the red of
// its title's words and of the VAT due, the yellow of its headers' words and of the sales' total, the white of its cells, and the fills of its
// title, its headers, the sales' title and the sales' figures.
const (
	vatRed            = "FF0000"
	vatYellow         = "FFFF00"
	vatWhite          = "FFFFFF"
	vatTitleFill      = "F8CBAD"
	vatHeaderFill     = "1F4E78"
	vatSalesFill      = "3A3838"
	vatSalesTotalFill = "9BC2E6"
)

// vatAccountingFormat is how the accountant's workbook writes the discount, the amount after it, the VAT and the total: two decimals, and a
// zero as a dash.
const vatAccountingFormat = `_-* #,##0.00_-;\-* #,##0.00_-;_-* "-"??_-;_-@_-`

// Where the accountant's workbook places a total's label, across the columns before the amounts, and the VAT due's lines: each label from D to
// F, its figure from G to the last column.
const (
	vatLabelColumns = 4
	vatDueLabel     = 4
	vatDueFigure    = 7
)

// vatLine is one expense's row on a quarter's sheet as its columns write it: the expense, its row, the VAT rate, and each column's place by its
// title.
type vatLine struct {
	entries.VatRow
	row     int
	rate    string
	columns map[string]int
}

// at is the address of the line's cell in the column titled title.
func (l vatLine) at(title string) string { return statement.Address(l.row, l.columns[title]) }

// vatColumn is a column of a quarter's sheet: its title, its width in characters, how its cells show their figure, how a line writes its cell,
// and whether the totals' row adds it up.
type vatColumn struct {
	title  string
	width  float64
	format string
	write  func(cell *statement.Cell, line vatLine)
	summed bool
}

// notKept writes nothing: a column REDIX does not keep, which stays for the accountant to fill (the owner, 30 Dec 2026, redix-app #113).
func notKept(*statement.Cell, vatLine) {}

// vatColumns are a quarter's sheet's columns, the accountant's ten in his order (the owner, 30 Dec 2026, redix-app #113): the amount before the
// discount, the discount and the bill's number stay empty, since REDIX keeps none of them; the amount after the discount and the VAT are formulas
// on the total at the configured rate (D19), every amount with two decimals.
var vatColumns = []vatColumn{
	{title: "التاريخ", width: 11.29, format: statement.VatDateFormat, write: func(cell *statement.Cell, line vatLine) { cell.Set(line.Date.Time) }},
	{title: "اسم الشركة", width: 35.14, write: func(cell *statement.Cell, line vatLine) { cell.Set(line.Party) }},
	{title: "البيان", width: 56.29, write: func(cell *statement.Cell, line vatLine) { cell.Set(line.Description) }},
	{title: "الرقم الضريبي", width: 18.86, write: func(cell *statement.Cell, line vatLine) { cell.Set(line.VatNumber) }},
	{title: "أصل المبلغ\nقبل الضريبة قبل الخصم", width: 23, format: statement.NumberFormat, summed: true, write: notKept},
	{title: "خصم", width: 10.14, format: vatAccountingFormat, summed: true, write: notKept},
	{title: vatAfterDiscountTitle, width: 19.57, format: vatAccountingFormat, summed: true, write: func(cell *statement.Cell, line vatLine) {
		cell.Formula = fmt.Sprintf("%s/(1+%s%%)", line.at(vatTotalTitle), line.rate)
	}},
	{title: vatTitle, width: 10.14, format: vatAccountingFormat, summed: true, write: func(cell *statement.Cell, line vatLine) {
		cell.Formula = fmt.Sprintf("%s*%s%%", line.at(vatAfterDiscountTitle), line.rate)
	}},
	{title: vatTotalTitle, width: 14.86, format: vatAccountingFormat, summed: true, write: func(cell *statement.Cell, line vatLine) { cell.Set(line.Total.Float()) }},
	{title: "رقم الفاتورة", width: 14.29, write: notKept},
}

// vatWorkbookOf is the workbook of quarters at ratePercent, as the config value writes it: 15 for 15%. Each quarter's sheet is the accountant's
// (the owner, 30 Dec 2026, redix-app #113): its title, its purchases and their total, the sales' block with no row filled and its total, then
// the sales' VAT, the purchases' VAT and the VAT due, sales less purchases, in red.
func vatWorkbookOf(quarters []entries.VatQuarter, ratePercent string) ([]byte, error) {
	columns, widths := map[string]int{}, []float64{}
	for index, column := range vatColumns {
		columns[column.title], widths = index+1, append(widths, column.width)
	}
	last := len(vatColumns)
	book := statement.NewWorkbook()
	for _, quarter := range quarters {
		ordinal, year := quarterOrdinals[(quarter.Start.Month()-1)/3], quarter.Start.Year()
		sheet := book.AddSheet(fmt.Sprintf("ضريبة الربع %s %d", ordinal, year), widths...)
		sheet.Zoom(90)
		vatTitleRow(sheet, 1, fmt.Sprintf("ضريبة المشتريات عن الربع %s سنة %d", ordinal, year)).Size(14).Color(vatRed).Fill(vatTitleFill)
		sheet.Height(1, 18.75)
		vatHeader(sheet, 2)
		row := 3
		for _, expense := range quarter.Expenses {
			line := vatLine{VatRow: expense, row: row, rate: ratePercent, columns: columns}
			for index, column := range vatColumns {
				column.write(sheet.Cell(row, index+1).Format(column.format), line)
			}
			row++
		}
		vatLines(sheet, 3, row-1)
		purchases := row
		vatTotal(sheet, purchases, 3, purchases-1).Bold().Color(vatYellow).Fill(vatHeaderFill)
		sheet.Range(purchases+1, 1, purchases+1, last).Fill(vatWhite)
		vatTitleRow(sheet, purchases+2, fmt.Sprintf("ضريبة المبيعات عن الربع %s سنة %d", ordinal, year)).Color(vatYellow).Fill(vatSalesFill)
		vatHeader(sheet, purchases+3)
		vatLines(sheet, purchases+4, purchases+4)
		sales := purchases + 5
		vatTotal(sheet, sales, sales-1, sales-1)
		sheet.Range(sales, 1, sales, vatLabelColumns).Merge().Center().Bold().Fill(vatYellow)
		sheet.Range(sales, vatLabelColumns+1, sales, last-1).Color(vatRed).Fill(vatSalesTotalFill)
		sheet.Range(sales, columns[vatTitle], sales, columns[vatTitle]).Bold().Fill(vatTitleFill)
		sheet.Range(sales, last, sales, last).Fill(vatWhite)
		due := sales + 3
		sheet.Range(sales+1, 1, due+2, last).Fill(vatWhite)
		for index, line := range [3]struct{ label, formula string }{
			{"إجمالي ضريبة المبيعات", statement.Address(sales, columns[vatTitle])},
			{"إجمالي ضريبة المشتريات", statement.Address(purchases, columns[vatTitle])},
			{"فرق الضريبة المستحقة", statement.Address(due, vatDueFigure) + "-" + statement.Address(due+1, vatDueFigure)},
		} {
			sheet.Cell(due+index, vatDueLabel).Set(line.label)
			sheet.Cell(due+index, vatDueFigure).Format(statement.NumberFormat).Formula = line.formula
			sheet.Range(due+index, vatDueLabel, due+index, vatDueFigure-1).Framed()
			sheet.Range(due+index, vatDueFigure, due+index, last).Framed()
			sheet.Range(due+index, vatDueLabel, due+index, last).Center().Middle().Bold()
		}
		sheet.Range(due+2, vatDueFigure, due+2, last).Size(14).Fill(vatRed)
		sheet.Height(due+2, 18.75)
	}
	return book.Bytes()
}

// vatTitleRow writes title on row across the sheet, one cell in a box, bold and centered.
func vatTitleRow(sheet *statement.Worksheet, row int, title string) statement.Range {
	sheet.Cell(row, 1).Set(title)
	return sheet.Range(row, 1, row, len(vatColumns)).Merge().Framed().Center().Middle().Bold()
}

// vatHeader writes the columns' titles on row, as the accountant's headers look: bold yellow words on dark blue, each in a box, two lines high.
func vatHeader(sheet *statement.Worksheet, row int) {
	for index, column := range vatColumns {
		sheet.Cell(row, index+1).Set(column.title)
	}
	sheet.Range(row, 1, row, len(vatColumns)).Gridded().Center().Middle().Wrap().Bold().Color(vatYellow).Fill(vatHeaderFill)
	sheet.Height(row, 30)
}

// vatLines gives the rows from first to last a block's lines' look: bold, centered, each cell in a box on white.
func vatLines(sheet *statement.Worksheet, first, last int) {
	sheet.Range(first, 1, last, len(vatColumns)).Gridded().Center().Middle().Bold().Fill(vatWhite)
}

// vatTotal writes row as a block's total: «الإجمالي» in a box across the columns before the amounts, then each summed column's rows from first to
// last added up, two decimals, each in a box; the row in Calibri 12.
func vatTotal(sheet *statement.Worksheet, row, first, last int) statement.Range {
	sheet.Cell(row, 1).Set("الإجمالي")
	for index, column := range vatColumns {
		if column.summed {
			sheet.Cell(row, index+1).Format(statement.NumberFormat).Formula = sumOf(statement.ColumnLetter(index+1), first, last)
		}
	}
	sheet.Range(row, 1, row, vatLabelColumns).Framed()
	sheet.Range(row, vatLabelColumns+1, row, len(vatColumns)).Gridded().Center()
	sheet.Height(row, 15.75)
	return sheet.Range(row, 1, row, len(vatColumns)).Middle().Size(12)
}

// VatPeriodOf is the period query names by its from and to, both days included: 400 for a day not written as 2026-01-31, invalidPeriod for a
// period ending before it starts (D18) or after LastVatDay (the owner, 31 Dec 2026, redix-api #225 row 689).
func VatPeriodOf(query url.Values) (time.Time, time.Time, error) {
	from, fromErr := time.Parse(time.DateOnly, query.Get("from"))
	to, toErr := time.Parse(time.DateOnly, query.Get("to"))
	switch {
	case fromErr != nil || toErr != nil:
		return from, to, changes.Refusal{Status: http.StatusBadRequest}
	case to.Before(from) || to.After(LastVatDay(from)):
		return from, to, changes.Refuse(http.StatusBadRequest, "invalidPeriod")
	}
	return from, to, nil
}

// LastVatDay is the last day a VAT statement whose period starts on from may cover: two years on, less a day, so the largest statement holds
// eight quarters (the owner, 31 Dec 2026, redix-api #225 row 689).
func LastVatDay(from time.Time) time.Time { return from.AddDate(2, 0, -1) }

// VatWorkbookOf is c's project's VAT statement for the period r's query names, as the accountant's workbook at the VAT rate in force, older
// periods too (#198 R3): the rule both doors call, the app's route and the web's, so both hand out the same file (the owner, 30 Dec 2026,
// redix-app #113). Its name is vat-<from>-<to>.xlsx, its period's first and last day (AC-32.2).
func VatWorkbookOf(r *http.Request, c changes.Change) ([]byte, string, error) {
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
	file, err := vatWorkbookOf(vat.Quarters(), rate)
	return file, vatFileName(from, to, ".xlsx"), err
}

// vatFileName is the name the VAT statement's files take for the period from to: vat-2026-01-01-2026-03-31 and extension.
func vatFileName(from, to time.Time, extension string) string {
	return fmt.Sprintf("vat-%s-%s%s", from.Format(time.DateOnly), to.Format(time.DateOnly), extension)
}

// vatWorkbook downloads the VAT statement's workbook (D18, D19).
func (s Routes) vatWorkbook(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}
	file, name, err := VatWorkbookOf(r, c)
	if !changes.Answered(w, r, err) {
		web.SendFile(w, statement.WorkbookType, name, file)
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
