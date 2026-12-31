// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// itemReportShown is an item's report as the app's ItemReportScreen shows it (UC-050), or a contract's - its item's report holding that contract
// alone -, with the search typed, where it came from, and its «إضافة قيد».
type itemReportShown struct {
	report   reports.ItemReport
	found    bool
	query    url.Values
	text     string
	addEntry entries.EntryButton
}

// holdsOneTable says whether the item holds one table, which is then the item itself: the page shows it at once, with no list of one row before
// it and no step of its own in the way back (the owner, 8 Dec 2026). A contract's report holds its contract alone, not the item's tables, and a
// built-in item's tables are its partners, each listed with whose share it is, as the app keeps their cards (redix-api #226).
func (shown itemReportShown) holdsOneTable() bool {
	return shown.query.Get("contract") == "" && len(shown.report.Tables) == 1 && shown.report.BuiltIn == structure.NotBuiltIn
}

// table is the table the page shows alone: the item's one table, or the one ?table= names, or the contract ?contract= does, when the item holds it.
func (shown itemReportShown) table() (reports.TableReport, bool) {
	if shown.holdsOneTable() {
		return shown.report.Tables[0], true
	}
	id, _ := uuid.Parse(cmp.Or(shown.query.Get("table"), shown.query.Get("contract")))
	at := slices.IndexFunc(shown.report.Tables, func(table reports.TableReport) bool { return table.ID == id })
	if at < 0 {
		return reports.TableReport{}, false
	}
	return shown.report.Tables[at], true
}

// scope is the tables the page's «إضافة قيد» keeps Add entry to: the one it shows alone, or every one of its item's, one holding nothing yet
// included, which the report leaves out (redix-api #228).
func (shown itemReportShown) scope() entries.EntryScope {
	scope := entries.EntryScope{Sides: []structure.Side{shown.report.Side}, Item: shown.report.ItemID}
	if table, one := shown.table(); one {
		scope.Table = table.ID
	}
	return scope
}

// recordQuery is what the page was opened for, its item, contract and table, as the search toggle asks for the page again.
func (shown itemReportShown) recordQuery() string {
	return url.Values{"item": {shown.query.Get("item")}, "contract": {shown.query.Get("contract")}, "table": {shown.query.Get("table")}}.Encode()
}

// side is the side the item is on, which the way back opens: Expenses or Revenue, or a built-in item's own tab, under the partners' equity
// (redix-api #226 R6) or, for «المبيعات», which the revenue's page does not list, under «البيع والربح» (#229 G14).
func (shown itemReportShown) side() reportSide {
	switch {
	case shown.report.BuiltIn == structure.Sales:
		return reportSide{name: shown.report.BuiltIn.Name(), word: translations.SummarySalesAndProfit}
	case shown.report.Side == structure.Revenue:
		return revenueSide
	case shown.report.Side == structure.PartnersEquity:
		return reportSide{name: shown.report.BuiltIn.Name(), word: structure.PartnersEquity.Word()}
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
	return slices.ContainsFunc(shown.report.Tables, func(table reports.TableReport) bool { return table.Kind == structure.ContractTable })
}

// kept is what the search keeps of one table's rows.
func (shown itemReportShown) kept(rows []reports.ReportRow) []reports.ReportRow {
	return slices.DeleteFunc(slices.Clone(rows), func(row reports.ReportRow) bool { return !shell.SearchHolds(shown.text, reportRowText(row)) })
}

// rowsOf is what the search keeps of the rows of the table called name, and whether the table shows, as the app's search groups them.
func (shown itemReportShown) rowsOf(name string, rows []reports.ReportRow) ([]reports.ReportRow, bool) {
	return shell.SearchGroup(shown.text, name, rows, reportRowText)
}

// lastDate is the day of the latest of rows; nothing for a contract not paid yet.
func lastDate(rows []reports.ReportRow) string {
	if len(rows) == 0 {
		return ""
	}
	return shell.DateText(slices.MaxFunc(rows, func(a, b reports.ReportRow) int { return a.Date.Compare(b.Date.Time) }).Date.Time)
}

// reportValue is a row's value in column, the at-th of its table, an amount column's written as money, a number column's with two decimals
// (the owner, 28 Dec 2026) and a date column's as the web writes a day, as the app's report writes them (ColumnHolds.shown). A row holds a value
// for each column its table prints (reports.ItemReports.tableOf).
func reportValue(row reports.ReportRow, at int, column reports.ReportColumn) string {
	number, err := fixed.Parse(row.Values[at])
	day, dayErr := time.Parse(time.DateOnly, row.Values[at])
	switch {
	case err == nil && column.Holds == structure.Money:
		return statement.Money(number)
	case err == nil && column.Holds == structure.Number:
		return number.Grouped()
	case dayErr == nil && column.Holds == structure.Date:
		return shell.DateText(day)
	}
	return row.Values[at]
}

// reportRowText is what the search finds in a report's row: its values, its date and its amount, as the app's _textOf.
func reportRowText(row reports.ReportRow) string {
	return strings.Join(append(slices.Clone(row.Values), shell.DateText(row.Date.Time), row.Amount.Plain(), statement.Money(row.Amount)), " ")
}

// itemReportTab is an item's report in its tab, or a contract's for ?contract=, through the rules the app's routes answer (reports.ItemReportIn,
// reports.ContractReportOf); an item or contract the caller may not see says so, and without SeeItemReports or SeeContractReports, which
// (redix-api #208 R3).
func (s site) itemReportTab(r *http.Request, p shell.Page) (templ.Component, error) {
	query := r.URL.Query()
	c := changes.Change{Ctx: r.Context(), Q: s.Database.Queries(), ProjectID: p.Project.ID, Access: p.Caller.Access, Language: p.Caller.Language}
	var report reports.ItemReport
	var err error
	contractID, _ := uuid.Parse(query.Get("contract"))
	needs := access.SeeItemReports
	if contractID != uuid.Nil {
		needs = access.SeeContractReports
	}
	if reason := p.Lacking(needs); reason != "" {
		return shell.RefusedTab(p, reason), nil
	}
	if contractID != uuid.Nil {
		report, err = reports.ContractReportOf(c, s.Words, contractID)
	} else {
		itemID, _ := uuid.Parse(query.Get("item"))
		report, err = reports.ItemReportIn(c, s.Words, itemID)
	}
	shown := itemReportShown{report: report, found: err == nil, query: query, text: strings.TrimSpace(query.Get("text"))}
	if refused := (changes.Refusal{}); errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		err = nil
	}
	if shown.found {
		shown.addEntry, err = entries.AddEntryOn(p, c, shown.scope())
	}
	return itemReportPage(p, shown), err
}

// contractLine is what a contract's report says beside its total: its value, or that it is not set, what was paid and, but for a contract with no value, what
// remains.
func contractLine(p shell.Page, table reports.TableReport) string {
	remaining := ""
	if !table.HasNoValue {
		remaining = shell.Labelled(p.Words.Of(translations.ReportsRemaining), shell.Money(table.Remaining))
	}
	return shell.PartsLine(shell.Labelled(p.Words.Of(translations.ReportsContractValue), valueOf(p, table)), shell.Labelled(p.Words.Of(translations.ReportsPaid), shell.Money(table.Paid)), remaining)
}

// valueOf is a contract's value, or that it is open; nothing for a table that is no contract's.
func valueOf(p shell.Page, table reports.TableReport) string {
	switch {
	case table.Kind != structure.ContractTable:
		return ""
	case table.HasNoValue:
		return p.Words.Of(translations.ReportsValueNotSet)
	}
	return statement.Money(table.Value)
}

// paidOf is what was paid of a contract; nothing for a table that is no contract's.
func paidOf(table reports.TableReport) string {
	if table.Kind != structure.ContractTable {
		return ""
	}
	return shell.Money(table.Paid)
}

// remainingOf is what remains of a contract, in brackets once overrun, or a dash for a contract with no value; nothing for a table that is no contract's.
func remainingOf(table reports.TableReport) string {
	switch {
	case table.Kind != structure.ContractTable:
		return ""
	case table.HasNoValue:
		return "—"
	}
	return shell.Money(table.Remaining)
}
