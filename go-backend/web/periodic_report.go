// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"strconv"
	"time"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
)

// A periodic report as issued: its summary lines and sections (UC-054, redix-api #171, #148).

// reportLine is a line of a periodic report's section: its label and amount, strong for a total, as the app's report draws it.
type reportLine struct {
	id, label string
	amount    fixed.Number
	strong    bool
}

// reportSection is a section of a periodic report: its title and its lines.
type reportSection struct {
	name, title string
	lines       []reportLine
}

// periodicSections are a periodic report's sections in the app's order (PeriodicReportScreen): the accounts and what they hold, the expenses
// against the previous report's, the revenue by category, the partners' equity of a report holding it (redix-api #226 G9), the expenses by
// category, and the surplus with what waits.
func periodicSections(p page, report reports.Snapshot) []reportSection {
	line := func(section, name, label string, amount fixed.Number) reportLine {
		return reportLine{id: "periodicReport.line." + section + "." + name, label: label, amount: amount}
	}
	strong := func(id, label string, amount fixed.Number) reportLine {
		return reportLine{id: id, label: label, amount: amount, strong: true}
	}
	accounts := reportSection{name: "accounts", title: p.words.Of("accounts.title")}
	for at, account := range report.Accounts {
		accounts.lines = append(accounts.lines, line("accounts", strconv.Itoa(at), account.Name, account.Balance))
	}
	accounts.lines = append(accounts.lines, strong("periodicReport.line.accounts.total", p.words.Of("reports.accountsTotal"), report.AccountsTotal))
	revenue := reportSection{name: "revenue", title: p.words.Of("summary.revenue")}
	for at, category := range report.RevenueCategories {
		revenue.lines = append(revenue.lines, line("revenue", strconv.Itoa(at), category.Name, category.Total))
	}
	revenue.lines = append(revenue.lines, strong("periodicReport.line.revenue.total", p.words.Of("summary.revenue"), report.Revenue))
	sections := []reportSection{accounts, {name: "expenses", title: p.words.Of("summary.expenses"), lines: []reportLine{
		line("expenses", "previous", p.words.Of("reports.previous"), report.PreviousExpenses),
		line("expenses", "current", p.words.Of("reports.current"), report.Expenses),
		strong("periodicReport.difference", p.words.Of("reports.difference"), report.ExpensesDifference),
	}}, revenue}
	if report.HoldsPartners() {
		sections = append(sections, reportSection{name: "partners", title: p.words.Of("categories.sidePartnersEquity"), lines: []reportLine{
			line("partners", "capital", p.words.Of("items.capital"), report.Capital),
			line("partners", "netProfit", p.words.Of("summary.netProfit"), report.NetProfit),
			line("partners", "distributions", p.words.Of("items.distributions"), report.Distributions),
		}})
	}
	categories := reportSection{name: "categories", title: p.words.Of("summary.byCategory")}
	for at, category := range report.Categories {
		categories.lines = append(categories.lines, line("categories", strconv.Itoa(at), category.Name, category.Total))
	}
	categories.lines = append(categories.lines, strong("periodicReport.line.categories.total", p.words.Of("summary.expenses"), report.Expenses))
	surplus := reportSection{name: "surplus", title: p.words.Of("reports.surplus"), lines: []reportLine{
		strong("periodicReport.surplus", p.words.Of("reports.surplus"), report.Surplus),
		line("surplus", "reconciliation", reconciledLabel(p, report), report.ReconciliationDifference),
	}}
	if report.PendingCount > 0 {
		surplus.lines = append(surplus.lines, line("surplus", "pendingExpenses",
			counted(p.words.Of("reports.pendingExpenses"), report.PendingCount), report.PendingAmount))
	}
	if report.PendingRevenueCount > 0 {
		surplus.lines = append(surplus.lines, line("surplus", "pendingRevenue",
			counted(p.words.Of("reports.pendingRevenue"), report.PendingRevenueCount), report.PendingRevenueAmount))
	}
	if report.PendingPartnersCount > 0 {
		surplus.lines = append(surplus.lines, line("surplus", "pendingPartners",
			counted(p.words.Of("reports.pendingPartnersEquity"), report.PendingPartnersCount), report.PendingPartnersAmount))
	}
	return append(sections, categories, surplus)
}

// reconciledLabel is «فرق المطابقة» with the day the check found it, as the PDF says it (redix-api #227 D3); a report with no check, or issued
// before, has no day.
func reconciledLabel(p page, report reports.Snapshot) string {
	label := p.words.Of("reconciliations.difference")
	if report.ReconciledAt.IsZero() {
		return label
	}
	return label + " (" + dayText(report.ReconciledAt, p.location()) + ")"
}

// periodicReportShown is a periodic report as it was issued, as the caller may see it, and the day it was issued in the project's time zone.
type periodicReportShown struct {
	report   reports.Snapshot
	found    bool
	location *time.Location
}

// periodicReportTab is the periodic report ?number= in its tab, as the app's screen shows it (UC-053), through the rule the app's route answers
// (reports.PeriodicReportOf).
func (s site) periodicReportTab(r *http.Request, p page) (templ.Component, error) {
	number, _ := strconv.ParseInt(r.URL.Query().Get("number"), 10, 64)
	report, found, err := reports.PeriodicReportOf(r.Context(), s.Database.Queries(), p.project.ID, number)
	return periodicReportPage(p, periodicReportShown{report: report, found: found, location: p.location()}), err
}
