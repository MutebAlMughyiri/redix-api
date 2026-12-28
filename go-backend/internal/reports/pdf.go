// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// The reports as PDFs (UC-054, FR-33, FR-45): the periodic report's summary laid out as report 23, then every item
// drawn from the very tables its workbook writes (findings row 130); an item's or a contract's report alone; and the contracts with what each
// has left. Words are the statement's own Arabic, as report 23 prints them.

const pdfType = "application/pdf"

// periodicDocumentOf is the periodic report as a PDF's pages: the summary, then a page per item.
func periodicDocumentOf(report Snapshot, words reportWords, zone string) statement.Document {
	document := statement.Document{Pages: []statement.Page{summaryPage(report, words, zone)}}
	for _, item := range report.Items {
		document.Pages = append(document.Pages, statement.PdfPage(sheetOf(item, nil, words)))
	}
	return document
}

// summaryPage is the report's summary as report 23 lays it out: the accounts, the expenses against the previous report's, the revenue with the net
// cost, the sales, the profit and its percent under it as the home shows them (redix-api #229 D5), then «رأس المال» and «توزيعات الأرباح» under no
// heading of their own (the owner, 28 Dec 2026), the expenses by category,
// the surplus and the reconciliation, and what waits.
func summaryPage(report Snapshot, words reportWords, zone string) statement.Page {
	issuedAt := report.IssuedAt.In(zones.Location(zone))
	page := statement.Page{Title: fmt.Sprintf("%s · تقرير رقم %d · %s", report.ProjectName, report.Number, issuedAt.Format("02.01.2006 15:04")), TitleSize: 14}
	add := func(blocks ...statement.Block) { page.Blocks = append(page.Blocks, blocks...) }
	add(statement.Heading("أرصدة الحسابات", 6))
	for _, account := range report.Accounts {
		add(statement.AmountLine(account.Name, account.Balance, false))
	}
	add(statement.AmountLine("إجمالي الحسابات", report.AccountsTotal, true))
	add(statement.Heading("المصروفات", 6), statement.AmountLine("مصروفات التقرير السابق", report.PreviousExpenses, false),
		statement.AmountLine("مصروفات التقرير الحالي", report.Expenses, false), statement.AmountLine("الفرق", report.ExpensesDifference, true))
	add(statement.Heading("الإيرادات", 6))
	for _, category := range report.RevenueCategories {
		add(statement.AmountLine(category.Name, category.Total, false))
	}
	add(statement.AmountLine("مجموع الإيرادات", report.Revenue, true))
	add(statement.AmountLine("صافي التكلفة", report.NetCost, false), statement.AmountLine("المبيعات", report.Sales, false),
		statement.AmountLine("الربح", report.NetProfit, false), statement.Line("نسبة الربح من التكلفة", statement.SharePercent(report.ProfitPercent), false))
	if report.HoldsPartners() {
		add(statement.AmountLine("رأس المال", report.Capital, false), statement.AmountLine("توزيعات الأرباح", report.Distributions, false))
	}
	add(statement.Heading("المصروفات حسب التصنيف", 6))
	for _, category := range report.Categories {
		add(statement.AmountLine(category.Name, category.Total, false))
	}
	add(statement.AmountLine("مجموع المصروفات", report.Expenses, true))
	add(statement.Heading("الفائض", 6), statement.AmountLine("الفائض", report.Surplus, true),
		statement.AmountLine(reconciledLabel(report, zone), report.ReconciliationDifference, true))
	if report.PendingCount > 0 {
		add(statement.AmountLine(fmt.Sprintf("%s (%d)", words.expenses, report.PendingCount), report.PendingAmount, false))
	}
	if report.PendingRevenueCount > 0 {
		add(statement.AmountLine(fmt.Sprintf("%s (%d)", words.revenue, report.PendingRevenueCount), report.PendingRevenueAmount, false))
	}
	if report.PendingPartnersCount > 0 {
		add(statement.AmountLine(fmt.Sprintf("%s (%d)", words.partners, report.PendingPartnersCount), report.PendingPartnersAmount, false))
	}
	return page
}

// reconciledLabel is «فرق المطابقة» with the day the check found it, which no entry approved after it moves (redix-api #227 D3); a report with
// no check, or issued before, has no day.
func reconciledLabel(report Snapshot, zone string) string {
	if report.ReconciledAt.IsZero() {
		return "فرق المطابقة"
	}
	return "فرق المطابقة (" + report.ReconciledAt.In(zones.Location(zone)).Format("02.01.2006") + ")"
}

// periodicPdf is the report as a PDF laid out as report 23 (UC-054); 404 for a number not issued.
func (s Routes) periodicPdf(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	number := web.Int(r, "number")
	file, found, err := PeriodicPdfOf(r.Context(), s.database.Queries(), s.typst, web.ID(r, "projectId"), number)
	if err == nil && !found {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	s.sendFile(w, r, file, pdfType, PeriodicFileName(number, true), err)
}

// PeriodicPdfOf is projectID's report that number names, as a PDF laid out as report 23 (UC-054), as periodicPdf answers it: the rule both doors call, the app's route and the web's (redix-api #171). found is
// false for a number not issued; the error is the database's or typst's.
func PeriodicPdfOf(ctx context.Context, read *store.Queries, typst statement.Typst, projectID uuid.UUID, number int64) ([]byte, bool, error) {
	report, found, err := PeriodicReportOf(ctx, read, projectID, number)
	if err != nil || !found {
		return nil, found, err
	}
	words, wordsErr := reportWordsOf(ctx, read)
	zone, zoneErr := zones.Of(ctx, read, projectID)
	if err := errors.Join(wordsErr, zoneErr); err != nil {
		return nil, true, err
	}
	file, err := typst.KeptPdf(periodicDocumentOf(report, words, zone))
	return file, true, err
}

// PeriodicFileName is the name the file of the report that number names is handed under, its PDF or its workbook.
func PeriodicFileName(number int64, isPdf bool) string {
	_, extension := FileType(isPdf)
	return fmt.Sprintf("report-%d%s", number, extension)
}

// reportWordsOf is the words the report files read from the translations, in Arabic.
func reportWordsOf(ctx context.Context, read *store.Queries) (reportWords, error) {
	expenses, err := read.ArabicWord(ctx, "reports.pendingExpenses")
	revenue, revenueErr := read.ArabicWord(ctx, "reports.pendingRevenue")
	partners, partnersErr := read.ArabicWord(ctx, "reports.pendingPartnersEquity")
	remaining, remainingErr := read.ArabicWord(ctx, "contracts.remaining")
	cost, costErr := read.ArabicWord(ctx, "summary.netCost")
	return reportWords{expenses: expenses, revenue: revenue, partners: partners, remaining: remaining, cost: cost},
		errors.Join(err, revenueErr, partnersErr, remainingErr, costErr)
}
