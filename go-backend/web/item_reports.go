// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// The item reports: Expenses and Revenue, their items, and one item's or one contract's report (UC-049, redix-api #171, #148).

// reportSide is one side of the item reports, as the app's SummarySide: the expenses or the revenue.
type reportSide struct {
	name, word string
	of         func(summary reports.Summary) ([]reports.CategoryTotal, fixed.Total)
}

// expensesSide and revenueSide are the item reports' sides, each a tab of its own, opened from Reports.
var (
	expensesSide = reportSide{"expenses", "summary.expenses", func(summary reports.Summary) ([]reports.CategoryTotal, fixed.Total) {
		return summary.Categories, summary.Expenses
	}}
	revenueSide = reportSide{"revenue", "summary.revenue", func(summary reports.Summary) ([]reports.CategoryTotal, fixed.Total) {
		return summary.RevenueCategories, summary.Revenue
	}}
)

// itemReports is a side's item reports as the app's ItemReportsScreen shows them (UC-050): each category's total and share of the side, its items
// the search keeps, each opening its report.
type itemReports struct {
	side       reportSide
	categories []reports.CategoryTotal
	total      fixed.Total
	text       string
}

// itemCount is how many items the side's categories hold.
func (shown itemReports) itemCount() int {
	count := 0
	for _, category := range shown.categories {
		count += len(category.Items)
	}
	return count
}

// itemsOf is what the search keeps of category's items, and whether the category shows, as the app's search groups them.
func (shown itemReports) itemsOf(category reports.CategoryTotal) ([]reports.ItemTotal, bool) {
	return searchGroup(shown.text, category.Name, category.Items, func(item reports.ItemTotal) string { return item.Name })
}

// itemReportsIn is side's item reports in its tab, from the summary the app's screen reads (reports.SummaryOf), as the caller sees it (BR-31).
func (s site) itemReportsIn(side reportSide, r *http.Request, p page) (templ.Component, error) {
	summary, err := reports.SummaryOf(r.Context(), s.Database.Queries(), p.project.ID, p.caller.Access.Unseen(p.project.ID))
	categories, total := side.of(summary)
	return itemReportsPage(p, itemReports{side: side, categories: categories, total: total, text: strings.TrimSpace(r.URL.Query().Get("text"))}), err
}

// expensesTab is the expenses' item reports, by category.
func (s site) expensesTab(r *http.Request, p page) (templ.Component, error) {
	return s.itemReportsIn(expensesSide, r, p)
}

// revenueTab is the revenue's item reports, by category.
func (s site) revenueTab(r *http.Request, p page) (templ.Component, error) {
	return s.itemReportsIn(revenueSide, r, p)
}

// itemReportShown is an item's report as the app's ItemReportScreen shows it (UC-050), or a contract's - its item's report holding that contract
// alone -, with the search typed, where it came from, and whether its category holds other items too.
type itemReportShown struct {
	report            entries.ItemReport
	found             bool
	query             url.Values
	text              string
	categoryOfSeveral bool
}

// holdsOneTable says whether the item holds one table, which is then the item itself: the page shows it at once, with no list of one row before
// it and no step of its own in the way back (the owner, 8 Dec 2026). A contract's report holds its contract alone, not the item's tables.
func (shown itemReportShown) holdsOneTable() bool {
	return shown.query.Get("contract") == "" && len(shown.report.Tables) == 1
}

// table is the table the page shows alone: the item's one table, or the one ?table= names, or the contract ?contract= does, when the item holds it.
func (shown itemReportShown) table() (entries.TableReport, bool) {
	if shown.holdsOneTable() {
		return shown.report.Tables[0], true
	}
	id, _ := uuid.Parse(cmp.Or(shown.query.Get("table"), shown.query.Get("contract")))
	at := slices.IndexFunc(shown.report.Tables, func(table entries.TableReport) bool { return table.ID == id })
	if at < 0 {
		return entries.TableReport{}, false
	}
	return shown.report.Tables[at], true
}

// recordQuery is what the page was opened for, its item, contract and table, as the search toggle asks for the page again.
func (shown itemReportShown) recordQuery() string {
	return url.Values{"item": {shown.query.Get("item")}, "contract": {shown.query.Get("contract")}, "table": {shown.query.Get("table")}}.Encode()
}

// side is the side the item is on, Expenses or Revenue, which the way back opens.
func (shown itemReportShown) side() reportSide {
	if shown.report.Type.IsRevenue() {
		return revenueSide
	}
	return expensesSide
}

// entryCount is how many entries the item's tables hold.
func (shown itemReportShown) entryCount() int {
	count := 0
	for _, table := range shown.report.Tables {
		count += len(table.Rows)
	}
	return count
}

// hasContracts says whether a table of the item's is a contract's, whose value, paid and remaining the list shows (redix-api #193 R32).
func (shown itemReportShown) hasContracts() bool {
	return slices.ContainsFunc(shown.report.Tables, func(table entries.TableReport) bool { return table.Kind == structure.ContractTable })
}

// kept is what the search keeps of one table's rows.
func (shown itemReportShown) kept(rows []entries.ReportRow) []entries.ReportRow {
	return slices.DeleteFunc(slices.Clone(rows), func(row entries.ReportRow) bool { return !searchHolds(shown.text, reportRowText(row)) })
}

// lastDate is the day of the latest of rows; nothing for a contract not paid yet.
func lastDate(rows []entries.ReportRow) string {
	if len(rows) == 0 {
		return ""
	}
	return dateText(slices.MaxFunc(rows, func(a, b entries.ReportRow) int { return a.Date.Compare(b.Date.Time) }).Date.Time)
}

// reportValue is a row's value in column, the at-th of its table, an amount column's written as money, as the app's report writes it.
func reportValue(row entries.ReportRow, at int, column entries.ReportColumn) string {
	if at >= len(row.Values) {
		return ""
	}
	if number, err := fixed.Parse(row.Values[at]); err == nil && column.Holds == structure.Money {
		return statement.Money(number)
	}
	return row.Values[at]
}

// rowsOf is what the search keeps of the rows of the table called name, and whether the table shows, as the app's search groups them.
func (shown itemReportShown) rowsOf(name string, rows []entries.ReportRow) ([]entries.ReportRow, bool) {
	return searchGroup(shown.text, name, rows, reportRowText)
}

// reportRowText is what the search finds in a report's row: its values, its date and its amount, as the app's _textOf.
func reportRowText(row entries.ReportRow) string {
	return strings.Join(append(slices.Clone(row.Values), dateText(row.Date.Time), row.Amount.Plain(), statement.Money(row.Amount)), " ")
}

// itemReportTab is an item's report in its tab, or a contract's for ?contract=, through the rules the app's routes answer (entries.ItemReportIn,
// entries.ContractReportOf); an item or contract the caller may not see says so.
func (s site) itemReportTab(r *http.Request, p page) (templ.Component, error) {
	query := r.URL.Query()
	c := changes.Change{Ctx: r.Context(), Q: s.Database.Queries(), ProjectID: p.project.ID, Access: p.caller.Access}
	var report entries.ItemReport
	var err error
	if contractID, _ := uuid.Parse(query.Get("contract")); contractID != uuid.Nil {
		report, err = entries.ContractReportOf(c, contractID)
	} else {
		itemID, _ := uuid.Parse(query.Get("item"))
		report, err = entries.ItemReportIn(c, itemID)
	}
	shown := itemReportShown{report: report, found: err == nil, query: query, text: strings.TrimSpace(query.Get("text"))}
	if refused := (changes.Refusal{}); errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		err = nil
	}
	if err != nil || !shown.found {
		return itemReportPage(p, shown), err
	}
	lines, err := structure.Lines(r.Context(), c.Q, p.project.ID)
	line, _, _ := structure.LineOfItem(lines, report.ItemID)
	shown.categoryOfSeveral = !line.StandsAlone && len(line.Items) > 1
	return itemReportPage(p, shown), err
}

// contractLine is what a contract's report says beside its total: its value, or that it is not set, what was paid and, but for a contract with no value, what
// remains.
func contractLine(p page, table entries.TableReport) string {
	remaining := ""
	if !table.HasNoValue {
		remaining = p.words.Of("reports.remaining") + ": " + money(table.Remaining)
	}
	return parts(p.words.Of("reports.contractValue")+": "+valueOf(p, table), p.words.Of("reports.paid")+": "+money(table.Paid), remaining)
}

// valueOf is a contract's value, or that it is open; nothing for a table that is no contract's.
func valueOf(p page, table entries.TableReport) string {
	switch {
	case table.Kind != structure.ContractTable:
		return ""
	case table.HasNoValue:
		return p.words.Of("reports.valueNotSet")
	}
	return statement.Money(table.Value)
}

// paidOf is what was paid of a contract; nothing for a table that is no contract's.
func paidOf(table entries.TableReport) string {
	if table.Kind != structure.ContractTable {
		return ""
	}
	return money(table.Paid)
}

// remainingOf is what remains of a contract, in brackets once overrun, or a dash for a contract with no value; nothing for a table that is no contract's.
func remainingOf(table entries.TableReport) string {
	switch {
	case table.Kind != structure.ContractTable:
		return ""
	case table.HasNoValue:
		return "—"
	}
	return money(table.Remaining)
}
