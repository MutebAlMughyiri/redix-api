// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"net/http"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// The item reports: Expenses and Revenue, their items, and one item's or one contract's report (UC-049, redix-api #171, #148).

// reportSide is one side of the item reports, as the app's SummarySide: the expenses or the revenue.
type reportSide struct {
	name, word string
	side       structure.Side
	of         func(summary reports.Summary) ([]reports.CategoryTotal, fixed.Number)
}

// expensesSide and revenueSide are the item reports' sides, each a tab of its own, opened from Reports.
var (
	expensesSide = reportSide{"expenses", translations.SummaryExpenses, structure.Expenses, func(summary reports.Summary) ([]reports.CategoryTotal, fixed.Number) {
		return summary.Categories, summary.Expenses
	}}
	revenueSide = reportSide{"revenue", translations.SummaryRevenue, structure.Revenue, func(summary reports.Summary) ([]reports.CategoryTotal, fixed.Number) {
		return summary.RevenueCategories, summary.Revenue
	}}
)

// itemReports is a side's item reports as the app's ItemReportsScreen shows them (UC-050): each category's total and share of the side, its items
// the search keeps, each opening its report, and its «إضافة قيد».
type itemReports struct {
	side       reportSide
	categories []reports.CategoryTotal
	total      fixed.Number
	text       string
	addEntry   entries.EntryButton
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
	return shell.SearchGroup(shown.text, category.Name, category.Items, func(item reports.ItemTotal) string { return item.Name })
}

// itemReportsIn is side's item reports in its tab, from the summary the app's screen reads (reports.SummaryOf), as the caller sees it (BR-31), its
// Add entry kept to the side's tables (redix-api #228 R13).
func (s site) itemReportsIn(side reportSide, r *http.Request, p shell.Page) (templ.Component, error) {
	summary, err := reports.SummaryOf(r.Context(), s.Database.Queries(), p.Project.ID, p.Caller)
	categories, total := side.of(summary)
	shown := itemReports{side: side, categories: categories, total: total, text: strings.TrimSpace(r.URL.Query().Get("text"))}
	if err == nil {
		c := changes.Change{Ctx: r.Context(), Q: s.Database.Queries(), ProjectID: p.Project.ID, Access: p.Caller.Access, Language: p.Caller.Language}
		shown.addEntry, err = entries.AddEntryOn(p, c, entries.EntryScope{Sides: []structure.Side{side.side}})
	}
	return itemReportsPage(p, shown), err
}

// expensesTab is the expenses' item reports, by category.
func (s site) expensesTab(r *http.Request, p shell.Page) (templ.Component, error) {
	return s.itemReportsIn(expensesSide, r, p)
}

// revenueTab is the revenue's item reports, by category.
func (s site) revenueTab(r *http.Request, p shell.Page) (templ.Component, error) {
	return s.itemReportsIn(revenueSide, r, p)
}

// capitalTab is «رأس المال»'s report, a built-in item of every project, as the app's Project settings button opens it (redix-api #226 R6).
func (s site) capitalTab(r *http.Request, p shell.Page) (templ.Component, error) {
	return s.builtInTab(r, p, p.Project.CapitalItemID)
}

// distributionsTab is «توزيعات الأرباح»'s report, as capitalTab is «رأس المال»'s.
func (s site) distributionsTab(r *http.Request, p shell.Page) (templ.Component, error) {
	return s.builtInTab(r, p, p.Project.DistributionsItemID)
}

// salesTab is «المبيعات»'s report, where sales are entered, as capitalTab is «رأس المال»'s (redix-api #229 D1).
func (s site) salesTab(r *http.Request, p shell.Page) (templ.Component, error) {
	return s.builtInTab(r, p, p.Project.SalesItemID)
}

// builtInTab is the report of the built-in item itemID, as itemReportTab draws any item's.
func (s site) builtInTab(r *http.Request, p shell.Page, itemID uuid.UUID) (templ.Component, error) {
	query := r.URL.Query()
	query.Set("item", itemID.String())
	asked := r.Clone(r.Context())
	asked.URL.RawQuery = query.Encode()
	return s.itemReportTab(asked, p)
}
