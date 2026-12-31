// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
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
func inReadingOrder(report Snapshot) []ItemReport {
	var listed []uuid.UUID
	for _, category := range slices.Concat(report.RevenueCategories, report.SalesCategories, report.PartnersCategories, report.Categories) {
		for _, item := range category.Items {
			listed = append(listed, item.ID)
		}
	}
	ordered := slices.Clone(report.Items)
	slices.SortStableFunc(ordered, func(a, b ItemReport) int {
		return slices.Index(listed, a.ItemID) - slices.Index(listed, b.ItemID)
	})
	return ordered
}

// PeriodicWorkbookOf is projectID's report that number names, as a workbook with live totals (UC-055), each receipt linked on the address r came to, as periodicWorkbook answers it: the rule both doors call, the
// app's route and the web's (redix-api #171). found is false for a number not issued; the error is the database's or the workbook's. It says
// words' Arabic.
func PeriodicWorkbookOf(r *http.Request, read *store.Queries, words translations.Book, links attachments.Links, projectID uuid.UUID, number int64) ([]byte, bool, error) {
	report, found, err := PeriodicReportOf(r.Context(), read, projectID, number)
	if err != nil || !found {
		return nil, found, err
	}
	var ids []uuid.UUID
	for _, item := range report.Items {
		ids = append(ids, item.EntryIDs()...)
	}
	fileLinks, linksErr := links.OfEntries(r.Context(), read, ids, r)
	zone, zoneErr := zones.Of(r.Context(), read, projectID)
	if err := errors.Join(linksErr, zoneErr); err != nil {
		return nil, true, err
	}
	file, err := periodicWorkbookOf(report, fileLinks, reportWordsOf(words), zone)
	return file, true, err
}
