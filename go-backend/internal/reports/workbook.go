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
	"time"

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
// standing alone, points at its own sheets, and no sheet serves two lines (AC-46.10); each line's name opens its first sheet, and no sheet links
// back (the owner, 28 Dec 2026). Every total is a live formula, a partner's lines too, new rows are green (BR-26), and every sheet prints with the
// project and the report's number at its foot.

const (
	summaryName = "الخلاصة"
	// revenueSide and expensesSide are the columns each side of the summary starts in.
	revenueSide  = 1
	expensesSide = 4
)

// reportWords are the words the report files read from the translations: the labels of what waits, as the summary's lines name them, and of
// what remains under a contract's table and a partner's, «المتبقي» as every door names it (findings row 649).
type reportWords struct {
	expenses, revenue, partners, remaining string
}

// periodicWorkbookOf is report as a workbook, each «المرفق» opening its entry's file by its link in fileLinks.
func periodicWorkbookOf(report Snapshot, fileLinks map[uuid.UUID]string, words reportWords, zone string) ([]byte, error) {
	book := statement.NewBook(report.ProjectName + " · التقرير " + strconv.FormatInt(report.Number, 10))
	summary := book.AddSheet(summaryName, 21.5, 13.13, 5.25, 22, 15.5, 15.63)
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

// fillSummary fills الخلاصة in the statement's layout. Each side lists its lines in order (AC-46.7). A category is one line, the sheets in it not
// listed (redix-api #193 R25). Under the revenue, as the home shows them (redix-api #229 D5): «صافي التكلفة», the expenses less the revenue;
// «المبيعات»; «الربح», the sales less the net cost; and its percent of the net cost, 0 while it is 0. Then «رأس المال» and «توزيعات الأرباح»,
// under no heading of their own (the owner, 28 Dec 2026), the profit and the capital less the distributions making the surplus (the owner,
// 27 Dec 2026, BR-07). A report issued before
// sales stood apart reads no sales, its sales among its revenue, every figure as issued; one issued before the partners' equity makes the surplus
// of the profit alone (redix-api #226 D7, G9).
func fillSummary(sheet *statement.Worksheet, report Snapshot, sheets map[uuid.UUID]statement.Placed, words reportWords, zone string) {
	title := sheet.Range(1, 1, 1, 5).Merge()
	title.First().Set(report.ProjectName)
	title.Bold().Size(15).Center()
	issuedAt := report.IssuedAt.In(zones.Location(zone))
	heading(sheet, 2, "رقم التقرير:").Centered(strconv.FormatInt(report.Number, 10)).Format("@")
	heading(sheet, 3, "تاريخ التقرير:").Date(time.Date(issuedAt.Year(), issuedAt.Month(), issuedAt.Day(), 0, 0, 0, 0, time.UTC))
	heading(sheet, 4, "وقت التقرير:").Centered(issuedAt.Format("03:04 PM"))
	lastAccount := 1
	for _, account := range report.Accounts {
		lastAccount++
		sheet.Cell(lastAccount, expensesSide).Set(account.Name)
		sheet.Cell(lastAccount, expensesSide+1).Money(account.Balance.Float())
		if account.Type == accounts.CashCustody {
			sheet.Range(lastAccount, expensesSide, lastAccount, expensesSide+1).AsNew()
		}
	}
	lastAccount = max(2, lastAccount)
	accountsTitle := sheet.Range(2, 6, 3, 6).Merge()
	accountsTitle.First().Centered("إجمالي\nالحسابات")
	accountsTitle.Fill(statement.Gray).Wrap().Boxed()
	accountsTotal := sheet.Range(4, 6, 5, 6).Merge()
	accountsTotal.First().MoneyFormula(fmt.Sprintf("SUM(E2:E%d)", lastAccount)).Align("center")
	accountsTotal.AsNew().Boxed()
	top, revenue := summaryRows(report)
	labeled(sheet, top, revenueSide, "ايرادات").AsTotal()
	labeled(sheet, top, expensesSide, "مصروفات").AsTotal()
	expensesTotal := top + 1 + len(report.Categories)
	row := top + 1
	for _, category := range report.RevenueCategories {
		categoryLine(sheet, row, revenueSide, category, sheets)
		row++
	}
	figured(sheet, revenue, revenueSide, "مجموع الايرادات", sumOf("B", top+1, revenue-1)).AsTotal()
	netCost, sales, profit := revenue+2, revenue+3, revenue+4
	figured(sheet, netCost, revenueSide, "صافي التكلفة", fmt.Sprintf("E%d-B%d", expensesTotal, revenue)).AsBody()
	salesLine := CategoryTotal{Name: "المبيعات"}
	for _, line := range report.SalesCategories {
		salesLine.Items = append(salesLine.Items, line.Items...)
	}
	categoryLine(sheet, sales, revenueSide, salesLine, sheets)
	figured(sheet, profit, revenueSide, "الربح", fmt.Sprintf("B%d-B%d", sales, netCost)).AsBody()
	labeled(sheet, profit+1, revenueSide, "نسبة الربح من التكلفة").AsBody()
	sheet.Cell(profit+1, revenueSide+1).PercentFormula(fmt.Sprintf("IF(B%d=0,0,B%d/B%d)", netCost, profit, netCost))
	surplusFormula, row := fmt.Sprintf("B%d", profit), profit+2
	for _, category := range report.PartnersCategories {
		row++
		categoryLine(sheet, row, revenueSide, category, sheets)
		surplusFormula += partnersTerm(category, row)
	}
	surplus := row + 1
	figured(sheet, surplus, revenueSide, "الفائض\n( المبلغ المفروض بالحساب)", surplusFormula).AsTotal().Wrap()
	row = top + 1
	for _, category := range report.Categories {
		categoryLine(sheet, row, expensesSide, category, sheets)
		row++
	}
	figured(sheet, expensesTotal, expensesSide, "مجموع المصروفات", sumOf("E", top+1, expensesTotal-1)).AsTotal()
	amounted(sheet, 5, revenueSide, "مصروفات التقرير السابق", report.PreviousExpenses)
	figured(sheet, 6, revenueSide, "مصروفات التقرير الحالي", fmt.Sprintf("E%d", expensesTotal))
	figured(sheet, 7, revenueSide, "فرق المصروفات", "B6-B5")
	for row := 5; row <= 7; row++ {
		sheet.Cell(row, revenueSide+1).Align("center")
	}
	if report.PendingCount > 0 {
		amounted(sheet, 8, revenueSide, fmt.Sprintf("%s (%d)", words.expenses, report.PendingCount), report.PendingAmount)
	}
	pending := surplus
	if report.PendingRevenueCount > 0 {
		pending++
		amounted(sheet, pending, revenueSide, fmt.Sprintf("%s (%d)", words.revenue, report.PendingRevenueCount), report.PendingRevenueAmount)
	}
	if report.PendingPartnersCount > 0 {
		pending++
		amounted(sheet, pending, revenueSide, fmt.Sprintf("%s (%d)", words.partners, report.PendingPartnersCount), report.PendingPartnersAmount)
	}
	sheet.Cell(6, 6).Formula = fmt.Sprintf("ROUND(F4,2)=ROUND(B%d,2)", surplus)
	sheet.Cell(7, 6).MoneyFormula(fmt.Sprintf("F4-B%d", surplus)).Align("center")
}

// summaryRows are الخلاصة's rows its two sides open on, two under its last account and never above row 9, and its revenue's total stands on.
func summaryRows(report Snapshot) (top, revenue int) {
	top = max(9, len(report.Accounts)+3)
	return top, top + 1 + len(report.RevenueCategories)
}

// netProfitCell is الخلاصة's «الربح» as another sheet's formula names it, where fillSummary writes it: four rows under the revenue's total,
// after «صافي التكلفة» and «المبيعات» (redix-api #229 D5). It is what a partner's profit rate reads (the owner, 28 Dec 2026).
func netProfitCell(report Snapshot) string {
	_, revenue := summaryRows(report)
	return statement.Reference(summaryName, fmt.Sprintf("B%d", revenue+4))
}

// partnersTerm is a line of the partners' equity at row as the surplus takes it: «توزيعات الأرباح» taken off, any other added (the owner, 27 Dec
// 2026).
func partnersTerm(category CategoryTotal, row int) string {
	if slices.ContainsFunc(category.Items, func(item ItemTotal) bool { return item.BuiltIn == structure.Distributions }) {
		return fmt.Sprintf("-B%d", row)
	}
	return fmt.Sprintf("+B%d", row)
}

// categoryLine is category's line in column, what its sheets come to and its name opening the first of them (R25, D27).
func categoryLine(sheet *statement.Worksheet, row, column int, category CategoryTotal, sheets map[uuid.UUID]statement.Placed) {
	var totals []string
	first := ""
	for _, item := range category.Items {
		if placed, found := sheets[item.ID]; found {
			totals, first = append(totals, placed.Total), cmp.Or(first, placed.Name)
		}
	}
	line := figured(sheet, row, column, category.Name, cmp.Or(strings.Join(totals, "+"), "0")).AsBody()
	if first != "" {
		line.First().LinkTo(first)
	}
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

// heading is a bold label of the heading, at the top right; it answers the bold cell beside it.
func heading(sheet *statement.Worksheet, row int, label string) *statement.Cell {
	sheet.Range(row, 1, row, 2).Bold()
	sheet.Cell(row, 1).Set(label)
	return sheet.Cell(row, 2)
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
