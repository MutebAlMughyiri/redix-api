// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"net/http"
	"strconv"
	"time"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// A periodic report as issued: its summary lines and sections (UC-054, redix-api #171, #148).

// reportLine is a line of a periodic report's section: its label and figure, an amount or a percent, strong for a total, as the app's report
// draws it.
type reportLine struct {
	id, label, figure string
	strong            bool
}

// reportSection is a section of a periodic report: its title and its lines.
type reportSection struct {
	name, title string
	lines       []reportLine
}

// periodicSections are a periodic report's sections in the app's order (PeriodicReportScreen): the accounts and what they hold, the expenses
// against the previous report's, the revenue by category with the net cost, the sales, the profit and its percent under it as the home shows them
// (redix-api #229 D5), and «رأس المال» and «توزيعات الأرباح» of a report holding them, under no heading of their own (the owner, 28 Dec 2026,
// redix-api #226 G9), then the expenses by category, and the surplus with what waits.
func periodicSections(p shell.Page, report reports.Snapshot) []reportSection {
	line := func(section, name, label string, amount fixed.Number) reportLine {
		return reportLine{id: "periodicReport.line." + section + "." + name, label: label, figure: shell.Money(amount)}
	}
	strong := func(id, label string, amount fixed.Number) reportLine {
		return reportLine{id: id, label: label, figure: shell.Money(amount), strong: true}
	}
	accounts := reportSection{name: "accounts", title: p.Words.Of(translations.AccountsTitle)}
	for at, account := range report.Accounts {
		accounts.lines = append(accounts.lines, line("accounts", strconv.Itoa(at), account.Name, account.Balance))
	}
	accounts.lines = append(accounts.lines, strong("periodicReport.line.accounts.total", p.Words.Of(translations.ReportsAccountsTotal), report.AccountsTotal))
	revenue := reportSection{name: "revenue", title: p.Words.Of(translations.SummaryRevenue)}
	for at, category := range report.RevenueCategories {
		revenue.lines = append(revenue.lines, line("revenue", strconv.Itoa(at), category.Name, category.Total))
	}
	revenue.lines = append(revenue.lines, strong("periodicReport.line.revenue.total", p.Words.Of(translations.SummaryRevenue), report.Revenue),
		line("revenue", "netCost", p.Words.Of(translations.SummaryNetCost), report.NetCost), line("revenue", "sales", p.Words.Of(translations.ItemsSales), report.Sales),
		line("revenue", "netProfit", p.Words.Of(translations.SummaryNetProfit), report.NetProfit),
		reportLine{id: "periodicReport.line.revenue.profitPercent", label: p.Words.Of(translations.SummaryProfitPercent), figure: statement.SharePercent(report.ProfitPercent)})
	if report.HoldsPartners() {
		revenue.lines = append(revenue.lines, line("partners", "capital", p.Words.Of(translations.ItemsCapital), report.Capital),
			line("partners", "distributions", p.Words.Of(translations.ItemsDistributions), report.Distributions))
	}
	sections := []reportSection{accounts, {name: "expenses", title: p.Words.Of(translations.SummaryExpenses), lines: []reportLine{
		line("expenses", "previous", p.Words.Of(translations.ReportsPrevious), report.PreviousExpenses),
		line("expenses", "current", p.Words.Of(translations.ReportsCurrent), report.Expenses),
		strong("periodicReport.difference", p.Words.Of(translations.ReportsDifference), report.ExpensesDifference),
	}}, revenue}
	categories := reportSection{name: "categories", title: p.Words.Of(translations.SummaryByCategory)}
	for at, category := range report.Categories {
		categories.lines = append(categories.lines, line("categories", strconv.Itoa(at), category.Name, category.Total))
	}
	categories.lines = append(categories.lines, strong("periodicReport.line.categories.total", p.Words.Of(translations.SummaryExpenses), report.Expenses))
	surplus := reportSection{name: "surplus", title: p.Words.Of(translations.ReportsSurplus), lines: []reportLine{
		strong("periodicReport.surplus", p.Words.Of(translations.ReportsSurplus), report.Surplus),
		line("surplus", "reconciliation", reconciledLabel(p, report), report.ReconciliationDifference),
	}}
	if report.PendingCount > 0 {
		surplus.lines = append(surplus.lines, line("surplus", "pendingExpenses",
			shell.Counted(p.Words.Of(translations.ReportsPendingExpenses), report.PendingCount), report.PendingAmount))
	}
	if report.PendingRevenueCount > 0 {
		surplus.lines = append(surplus.lines, line("surplus", "pendingRevenue",
			shell.Counted(p.Words.Of(translations.ReportsPendingRevenue), report.PendingRevenueCount), report.PendingRevenueAmount))
	}
	if report.PendingPartnersCount > 0 {
		surplus.lines = append(surplus.lines, line("surplus", "pendingPartners",
			shell.Counted(p.Words.Of(translations.ReportsPendingPartnersEquity), report.PendingPartnersCount), report.PendingPartnersAmount))
	}
	return append(sections, categories, surplus)
}

// reconciledLabel is «فرق المطابقة» with the day the check found it, as the PDF says it (redix-api #227 D3); a report with no check, or issued
// before, has no day.
func reconciledLabel(p shell.Page, report reports.Snapshot) string {
	label := p.Words.Of(translations.ReconciliationsDifference)
	if report.ReconciledAt.IsZero() {
		return label
	}
	return label + " (" + shell.DayText(report.ReconciledAt, p.Location()) + ")"
}

// periodicReportShown is a periodic report as it was issued, as the caller may see it, and the day it was issued in the project's time zone.
type periodicReportShown struct {
	report   reports.Snapshot
	found    bool
	location *time.Location
}

// periodicReportTab is the periodic report ?number= in its tab, as the app's screen shows it (UC-053), through the rule the app's route answers
// (reports.PeriodicReportOf).
func (s site) periodicReportTab(r *http.Request, p shell.Page) (templ.Component, error) {
	number, _ := strconv.ParseInt(r.URL.Query().Get("number"), 10, 64)
	report, found, err := reports.PeriodicReportOf(r.Context(), s.Database.Queries(), p.Project.ID, number)
	return periodicReportPage(p, periodicReportShown{report: report, found: found, location: p.Location()}), err
}
