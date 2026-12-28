// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
)

// The periodic report as a workbook laid out as the project's own statement (UC-055, FR-46): الخلاصة with the revenue on
// one side and the expenses on the other, then a sheet per item (redix-api #109) in the
// order the summary reads them, and the hidden «القوائم» last (redix-api #129). Every line of the summary, a main category's or a sheet's
// standing alone, points at its own sheets, and no sheet serves two lines (AC-46.10); no line's name opens a sheet, nor does a sheet link back
// (the owner, 28 Dec 2026). Every total is a live formula, a partner's lines too, new rows are green (BR-26), and every sheet prints with the
// project and the report's number at its foot.

const (
	summaryName = "الخلاصة"
	// rightSide and leftSide are the columns each side of الخلاصة starts in, its labels' with its figures beside them; the sheet reads right to
	// left, so column A stands on the right.
	rightSide = 1
	leftSide  = 4
	// firstBox is the row each side's first box opens on, under the project's name and the report's line.
	firstBox = 4
)

// reportWords are the words the report files read from the translations: the labels of what waits, as the summary's lines name them, of what
// remains under a contract's table and a partner's, «المتبقي» as every door names it (findings row 649), and of the cost, as the home names it
// (the owner, 28 Dec 2026, redix-api #229 G18).
type reportWords struct {
	expenses, revenue, partners, remaining, cost string
}

// periodicWorkbookOf is report as a workbook, each «المرفق» opening its entry's file by its link in fileLinks.
func periodicWorkbookOf(report Snapshot, fileLinks map[uuid.UUID]string, words reportWords, zone string) ([]byte, error) {
	book := statement.NewBook(report.ProjectName + " · التقرير " + strconv.FormatInt(report.Number, 10))
	summary := book.AddSheet(summaryName, 21.5, 13.13, 5.25, 22, 15.5)
	named := map[string]int{}
	for _, item := range report.Items {
		named[item.ItemName]++
	}
	sheets := map[uuid.UUID]statement.Placed{}
	capitalTotals, wholeCapital, netProfit := map[uuid.UUID]string{}, "", netProfitCell(report)
	for _, item := range inReadingOrder(report) {
		sheet := sheetOf(item, fileLinks, words)
		if named[item.ItemName] > 1 && item.CategoryName != "" {
			sheet.Name = item.ItemName + " · " + item.CategoryName
		}
		for at, table := range item.Tables {
			if capital, found := capitalTotals[table.Partner.CapitalTableID]; found {
				sheet.Tables[at].Partner.Cells = statement.PartnerCells{Capital: capital, WholeCapital: wholeCapital, NetProfit: netProfit}
			}
		}
		placed := book.Add(sheet)
		sheets[item.ItemID] = placed
		if item.BuiltIn == structure.Capital {
			for at, table := range item.Tables {
				capitalTotals[table.ID] = placed.Totals[at]
			}
			wholeCapital = placed.Total
		}
	}
	book.Lists.AddTo(book)
	fillSummary(summary, report, sheets, words, zone)
	summary.Fit()
	summary.Print(book.Footer)
	return book.Bytes()
}

// inReadingOrder is the report's items in the order الخلاصة reads them (redix-api #129): the revenue side's categories, then «المبيعات» (#229 D5),
// then the partners' equity's (redix-api #226 D7), then the expense side's, each category's items in order. Every item of a report is one of its categories' (snapshotOf).
func inReadingOrder(report Snapshot) []entries.ItemReport {
	var listed []uuid.UUID
	for _, category := range slices.Concat(report.RevenueCategories, report.SalesCategories, report.PartnersCategories, report.Categories) {
		for _, item := range category.Items {
			listed = append(listed, item.ID)
		}
	}
	ordered := slices.Clone(report.Items)
	slices.SortStableFunc(ordered, func(a, b entries.ItemReport) int {
		return slices.Index(listed, a.ItemID) - slices.Index(listed, b.ItemID)
	})
	return ordered
}

// fillSummary fills الخلاصة as the owner laid it out (28 Dec 2026): the project's name, then the report's number, date and time on one line; on
// the right, top to bottom, the surplus, رأس المال, the revenue, the sales and profit, and what waits; on the left the accounts, then the
// expenses. Each box is a function of its own, every figure the live formula it was, and no line opens a sheet.
func fillSummary(sheet *statement.Worksheet, report Snapshot, sheets map[uuid.UUID]statement.Placed, words reportWords, zone string) {
	title := sheet.Range(1, rightSide, 1, leftSide+1).Merge()
	title.First().Set(report.ProjectName)
	title.Bold().Size(15).Center()
	reportLine(sheet, report, zone)
	rows := rowsOf(report)
	accountsTotal := accountsBox(sheet, report)
	expensesTotal := expensesBox(sheet, report, sheets, accountsTotal.Row+2)
	surplusBox(sheet, report, rows, accountsTotal.Address())
	capitalBox(sheet, report, sheets, rows.capital)
	revenueBox(sheet, report, sheets, rows)
	salesBox(sheet, report, sheets, rows, words, expensesTotal)
	pendingBox(sheet, report, words, rows.pending)
}

// reportLine is the report's number, the day and the time it was issued, on one line under the project's name.
func reportLine(sheet *statement.Worksheet, report Snapshot, zone string) {
	issuedAt := report.IssuedAt.In(zones.Location(zone))
	line := sheet.Range(2, rightSide, 2, leftSide+1).Merge()
	line.First().Set(fmt.Sprintf("رقم التقرير: %d · تاريخ التقرير: %s · وقت التقرير: %s", report.Number, issuedAt.Format("02.01.2006"),
		issuedAt.Format("03:04 PM")))
	line.Bold().Center()
}

// summaryRows are the rows الخلاصة's right side stands on, each box a row under the one above it: the surplus box's three lines, رأس المال
// alone, the revenue box from its heading to its total, the sales and profit box from «المبيعات» to «توزيعات الأرباح», and what waits.
type summaryRows struct {
	surplus, capital, revenue, revenueTotal, sales, profit, distributions, pending int
}

// rowsOf is where report's الخلاصة puts each box of its right side.
func rowsOf(report Snapshot) summaryRows {
	rows := summaryRows{surplus: firstBox, capital: firstBox + 4, revenue: firstBox + 6}
	rows.revenueTotal = rows.revenue + 1 + len(report.RevenueCategories)
	rows.sales = rows.revenueTotal + 2
	rows.profit, rows.distributions, rows.pending = rows.sales+2, rows.sales+4, rows.sales+6
	return rows
}

// netProfitCell is الخلاصة's «الربح» as another sheet's formula names it, where salesBox writes it: what a partner's profit rate reads (the
// owner, 28 Dec 2026).
func netProfitCell(report Snapshot) string {
	return statement.Reference(summaryName, fmt.Sprintf("B%d", rowsOf(report).profit))
}

// accountsBox is each account with what the approved entries say it holds, a cash custody's in green, and «إجمالي الحسابات» under them
// (redix-api #227 D1); it answers the total's cell.
func accountsBox(sheet *statement.Worksheet, report Snapshot) *statement.Cell {
	row := firstBox
	for _, account := range report.Accounts {
		line := amounted(sheet, row, leftSide, account.Name, account.Balance)
		if account.Type == accounts.CashCustody {
			line.AsNew()
		}
		row++
	}
	figured(sheet, row, leftSide, "إجمالي الحسابات", sumOf("E", firstBox, row-1)).AsTotal()
	sheet.Range(firstBox, leftSide, row, leftSide+1).Boxed()
	return sheet.Cell(row, leftSide+1)
}

// expensesBox is the expenses from top: «مصروفات», each main category's line (redix-api #193 R25), «مجموع المصروفات», then the previous report's
// expenses and the difference from them (BR-09); the current report's expenses are its total, so they stand once. It answers the total's address.
func expensesBox(sheet *statement.Worksheet, report Snapshot, sheets map[uuid.UUID]statement.Placed, top int) string {
	labeled(sheet, top, leftSide, "مصروفات").AsTotal()
	row := top + 1
	for _, category := range report.Categories {
		categoryLine(sheet, row, leftSide, category, sheets)
		row++
	}
	total := sheet.Cell(row, leftSide+1).Address()
	figured(sheet, row, leftSide, "مجموع المصروفات", sumOf("E", top+1, row-1)).AsTotal()
	amounted(sheet, row+1, leftSide, "مصروفات التقرير السابق", report.PreviousExpenses)
	figured(sheet, row+2, leftSide, "فرق المصروفات", fmt.Sprintf("%s-E%d", total, row+1))
	sheet.Range(top, leftSide, row+2, leftSide+1).Boxed()
	return total
}

// surplusBox is the surplus, «الربح» and رأس المال less توزيعات الأرباح (the owner, 27 Dec 2026, BR-07), the profit alone in a report issued
// before the partners' equity (redix-api #226 G9); the accounts' total less it; and whether the two agree to the halala, in words (the owner,
// 28 Dec 2026).
func surplusBox(sheet *statement.Worksheet, report Snapshot, rows summaryRows, accountsTotal string) {
	surplus := fmt.Sprintf("B%d", rows.profit)
	if report.HoldsPartners() {
		surplus += fmt.Sprintf("+B%d-B%d", rows.capital, rows.distributions)
	}
	figured(sheet, rows.surplus, rightSide, "الفائض\n( المبلغ المفروض بالحساب)", surplus).AsTotal().Wrap()
	figured(sheet, rows.surplus+1, rightSide, "الفرق (الحسابات - الفائض)", fmt.Sprintf("%s-B%d", accountsTotal, rows.surplus))
	labeled(sheet, rows.surplus+2, rightSide, "المطابقة")
	sheet.Cell(rows.surplus+2, rightSide+1).Formula = fmt.Sprintf(`IF(ROUND(%s,2)=ROUND(B%d,2),"مطابق","غير مطابق")`, accountsTotal, rows.surplus)
	sheet.Range(rows.surplus, rightSide, rows.surplus+2, rightSide+1).Boxed()
}

// capitalBox is رأس المال on a line of its own (the owner, 28 Dec 2026); a report issued before the partners' equity reads its capital among
// its revenue, as issued, and holds none (redix-api #226 G9).
func capitalBox(sheet *statement.Worksheet, report Snapshot, sheets map[uuid.UUID]statement.Placed, row int) {
	if report.HoldsPartners() {
		categoryLine(sheet, row, rightSide, builtInLine(report.PartnersCategories, structure.Capital), sheets).Boxed()
	}
}

// revenueBox is «ايرادات», each revenue category's line in the structure's order (AC-46.7), and «مجموع الايرادات»; «المبيعات» stands in the
// sales and profit box, a sale never being revenue (BR-06, redix-api #229).
func revenueBox(sheet *statement.Worksheet, report Snapshot, sheets map[uuid.UUID]statement.Placed, rows summaryRows) {
	labeled(sheet, rows.revenue, rightSide, "ايرادات").AsTotal()
	for at, category := range report.RevenueCategories {
		categoryLine(sheet, rows.revenue+1+at, rightSide, category, sheets)
	}
	figured(sheet, rows.revenueTotal, rightSide, "مجموع الايرادات", sumOf("B", rows.revenue+1, rows.revenueTotal-1)).AsTotal()
	sheet.Range(rows.revenue, rightSide, rows.revenueTotal, rightSide+1).Boxed()
}

// salesBox is the sales and profit as the home shows them, whether the project sells or not (redix-api #229 D5): «المبيعات»; the cost, the
// expenses less the revenue, under the home's name for it; «الربح», the sales less the cost; its percent of the cost, 0 while the cost is 0;
// and «توزيعات الأرباح», which a report issued before the partners' equity does not hold (#226 G9).
func salesBox(sheet *statement.Worksheet, report Snapshot, sheets map[uuid.UUID]statement.Placed, rows summaryRows, words reportWords, expensesTotal string) {
	sales := CategoryTotal{Name: "المبيعات"}
	for _, line := range report.SalesCategories {
		sales.Items = append(sales.Items, line.Items...)
	}
	categoryLine(sheet, rows.sales, rightSide, sales, sheets)
	cost := rows.sales + 1
	figured(sheet, cost, rightSide, words.cost, fmt.Sprintf("%s-B%d", expensesTotal, rows.revenueTotal)).AsBody()
	figured(sheet, rows.profit, rightSide, "الربح", fmt.Sprintf("B%d-B%d", rows.sales, cost)).AsBody()
	labeled(sheet, rows.profit+1, rightSide, "نسبة الربح من التكلفة").AsBody()
	sheet.Cell(rows.profit+1, rightSide+1).ShareFormula(fmt.Sprintf("IF(B%d=0,0,B%d/B%d)", cost, rows.profit, cost))
	if report.HoldsPartners() {
		categoryLine(sheet, rows.distributions, rightSide, builtInLine(report.PartnersCategories, structure.Distributions), sheets)
	}
	sheet.Range(rows.sales, rightSide, rows.distributions, rightSide+1).Boxed()
}

// pendingBox is what waited for approval when the report was issued: a line each for the expenses, the revenue and the partners' equity, with
// its count and amount, only while one waits (UC-053 A10); with nothing waiting it is not drawn.
func pendingBox(sheet *statement.Worksheet, report Snapshot, words reportWords, top int) {
	row := top
	for _, waiting := range []struct {
		label  string
		count  int64
		amount fixed.Number
	}{
		{words.expenses, report.PendingCount, report.PendingAmount},
		{words.revenue, report.PendingRevenueCount, report.PendingRevenueAmount},
		{words.partners, report.PendingPartnersCount, report.PendingPartnersAmount},
	} {
		if waiting.count > 0 {
			amounted(sheet, row, rightSide, fmt.Sprintf("%s (%d)", waiting.label, waiting.count), waiting.amount)
			row++
		}
	}
	if row > top {
		sheet.Range(top, rightSide, row-1, rightSide+1).Boxed()
	}
}

// builtInLine is the line of the partners' equity that holds the built-in item builtIn: رأس المال or توزيعات الأرباح (redix-api #226 D7).
func builtInLine(lines []CategoryTotal, builtIn structure.BuiltIn) CategoryTotal {
	for _, line := range lines {
		if slices.ContainsFunc(line.Items, func(item ItemTotal) bool { return item.BuiltIn == builtIn }) {
			return line
		}
	}
	return CategoryTotal{}
}

// categoryLine is category's line in column: its name, plain text (the owner, 28 Dec 2026), and what its sheets come to (redix-api #193 R25);
// it answers the line's two cells.
func categoryLine(sheet *statement.Worksheet, row, column int, category CategoryTotal, sheets map[uuid.UUID]statement.Placed) statement.Range {
	var totals []string
	for _, item := range category.Items {
		if placed, found := sheets[item.ID]; found {
			totals = append(totals, placed.Total)
		}
	}
	return figured(sheet, row, column, category.Name, cmp.Or(strings.Join(totals, "+"), "0")).AsBody()
}

// sumOf is the sum of the column's rows from first to last; 0 when there are none.
func sumOf(letter string, first, last int) string {
	if last < first {
		return "0"
	}
	return fmt.Sprintf("SUM(%s%d:%s%d)", letter, first, letter, last)
}

// labeled is a label in column with nothing beside it yet; it answers the two cells.
func labeled(sheet *statement.Worksheet, row, column int, label string) statement.Range {
	sheet.Cell(row, column).Set(label)
	return sheet.Range(row, column, row, column+1)
}

// amounted is a label in column and an amount beside it; it answers the two cells.
func amounted(sheet *statement.Worksheet, row, column int, label string, amount fixed.Number) statement.Range {
	sheet.Cell(row, column+1).Money(amount.Float())
	return labeled(sheet, row, column, label)
}

// figured is a label in column and a formula shown as an amount beside it; it answers the two cells.
func figured(sheet *statement.Worksheet, row, column int, label, formula string) statement.Range {
	sheet.Cell(row, column+1).MoneyFormula(formula)
	return labeled(sheet, row, column, label)
}

// periodicWorkbook is the report as a workbook with live totals (UC-055); 404 for a number not issued.
func (s Routes) periodicWorkbook(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	number := web.Int(r, "number")
	file, found, err := PeriodicWorkbookOf(r, s.database.Queries(), s.links, web.ID(r, "projectId"), number)
	if err == nil && !found {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	s.sendFile(w, r, file, statement.WorkbookType, PeriodicFileName(number, false), err)
}

// PeriodicWorkbookOf is projectID's report that number names, as a workbook with live totals (UC-055), each receipt linked on the address r came to, as periodicWorkbook answers it: the rule both doors call, the
// app's route and the web's (redix-api #171). found is false for a number not issued; the error is the database's or the workbook's.
func PeriodicWorkbookOf(r *http.Request, read *store.Queries, links attachments.Links, projectID uuid.UUID, number int64) ([]byte, bool, error) {
	report, found, err := PeriodicReportOf(r.Context(), read, projectID, number)
	if err != nil || !found {
		return nil, found, err
	}
	var ids []uuid.UUID
	for _, item := range report.Items {
		ids = append(ids, item.EntryIDs()...)
	}
	fileLinks, linksErr := links.OfEntries(r.Context(), read, ids, r)
	words, wordsErr := reportWordsOf(r.Context(), read)
	zone, zoneErr := zones.Of(r.Context(), read, projectID)
	if err := errors.Join(linksErr, wordsErr, zoneErr); err != nil {
		return nil, true, err
	}
	file, err := periodicWorkbookOf(report, fileLinks, words, zone)
	return file, true, err
}
