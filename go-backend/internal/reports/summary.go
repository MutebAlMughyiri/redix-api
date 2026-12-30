// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package reports keeps what is read of a project's figures: its summary (UC-049, FR-34) and the reports built from it (redix-api #140).
package reports

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// Routes reads a project's figures, and issues its periodic reports.
type Routes struct {
	database db.DB
	writer   changes.Writer
	links    attachments.Links
	typst    statement.Typst
	// folder keeps the project's files, which the VAT statement's ZIP reads (redix-app #113).
	folder string
	paging config.Paging
}

// Map routes the summary, for whoever holds SeeSummary, and the periodic reports: read by whoever holds SeeReports, issued by whoever holds
// GenerateReports (redix-api #131 D2), every report's files for whoever sees that report and holds DownloadReports, whichever tables they see
// (findings rows 498, 527), and the VAT statement for whoever holds SeeVat and sees every table, its workbook and its files, kept under folder,
// for whoever holds DownloadVatStatement too (#208 R3, #106 R12, redix-app #113).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock, folder string, links attachments.Links, typst statement.Typst,
	paging config.Paging) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}, links: links, typst: typst, folder: folder, paging: paging}
	const project = "/projects/{projectId:guid}"
	const reports = project + "/periodic-reports"
	// Reads the project's summary: revenue, expenses, the surplus, the reconciliation's difference, what waits, and each category's total with its
	// items'.
	router.Handle("GET", "/projects/{projectId:guid}/summary", gate.Needs(access.SeeSummary, s.summary))
	// Reads what waits for approval, as three figures, for whoever sees the approvals, with See summary or without it: the home's card saying so, as
	// the web's home draws it (findings row 638).
	router.Handle("GET", project+"/waiting", gate.Needs(access.SeeApprovals, s.waiting))
	// Lists the periodic reports issued, newest first, a page at a time after the report before names by its number, take of them.
	router.Handle("GET", reports, gate.Needs(access.SeeReports, s.periodicReports))
	// Answers the number the next periodic report takes, and what waits for approval.
	router.Handle("GET", reports+"/next", gate.Needs(access.SeeReports, s.nextPeriodicReport))
	// Reads a periodic report as it was issued.
	router.Handle("GET", reports+"/{number:int}", gate.Needs(access.SeeReports, s.periodicReport))
	// Issues the next periodic report now, numbered after the latest, and answers it.
	router.Handle("POST", reports, gate.Changes(access.GenerateReports, s.issue))
	// Downloads a periodic report as an Excel workbook with live totals.
	router.Handle("GET", reports+"/{number:int}/xlsx", gate.Needs(access.SeeReports, gate.Holding(access.DownloadReports, s.periodicWorkbook)))
	// Downloads a periodic report as a PDF.
	router.Handle("GET", reports+"/{number:int}/pdf", gate.Needs(access.SeeReports, gate.Holding(access.DownloadReports, s.periodicPdf)))
	// Downloads an item's report as an Excel workbook.
	router.Handle("GET", project+"/reports/items/{itemId:guid}/xlsx", gate.Needs(access.SeeItemReports, gate.Holding(access.DownloadReports, s.itemFile(false))))
	// Downloads an item's report as a PDF.
	router.Handle("GET", project+"/reports/items/{itemId:guid}/pdf", gate.Needs(access.SeeItemReports, gate.Holding(access.DownloadReports, s.itemFile(true))))
	// Downloads one contract's report as an Excel workbook.
	router.Handle("GET", project+"/reports/contracts/{contractId:guid}/xlsx", gate.Needs(access.SeeContractReports, gate.Holding(access.DownloadReports, s.contractFile(false))))
	// Downloads one contract's report as a PDF.
	router.Handle("GET", project+"/reports/contracts/{contractId:guid}/pdf", gate.Needs(access.SeeContractReports, gate.Holding(access.DownloadReports, s.contractFile(true))))
	// Reads the VAT statement for the days from and to name: its approved expenses, how many, their total and how many have no file.
	router.Handle("GET", project+"/vat-statement", gate.Needs(access.SeeVat, access.Whole(s.vatStatement)))
	// Downloads the VAT statement for the days from and to name, as the accountant's Excel workbook.
	router.Handle("GET", project+"/vat-statement/xlsx", gate.Needs(access.SeeVat, gate.Holding(access.DownloadVatStatement, access.Whole(s.vatWorkbook))))
	// Downloads every file of the VAT statement's expenses for the days from and to name, as one ZIP.
	router.Handle("GET", project+"/vat-statement/zip", gate.Needs(access.SeeVat, gate.Holding(access.DownloadVatStatement, access.Whole(s.vatFiles))))
}

// Waiting is what waits for approval, as three figures (findings row 147, redix-api #226 D10): expenses, which lower the surplus once approved,
// revenue, which raises it, and the partners' equity, capital raising it and a distribution lowering it.
type Waiting struct {
	ExpensesCount  int64        `json:"expensesCount"`
	ExpensesAmount fixed.Number `json:"expensesAmount"`
	RevenueCount   int64        `json:"revenueCount"`
	RevenueAmount  fixed.Number `json:"revenueAmount"`
	PartnersCount  int64        `json:"partnersCount"`
	PartnersAmount fixed.Number `json:"partnersAmount"`
}

// Count is how many entries wait, of every kind together (findings row 377).
func (w Waiting) Count() int64 { return w.ExpensesCount + w.RevenueCount + w.PartnersCount }

// WaitingOf is what waits in the project now, but the entries of the tables in unseen (#106 R6); the one owner of "what waits" for the summary
// and the periodic report. A sale waits with the revenue, recorded and approved by the same people (redix-api #229 G6).
func WaitingOf(ctx context.Context, q *store.Queries, projectID uuid.UUID, unseen string) (Waiting, error) {
	rows, err := q.WaitingByKind(ctx, store.WaitingByKindParams{ProjectID: projectID, PendingApproval: ledger.PendingApproval, Unseen: unseen})
	var waiting Waiting
	for _, row := range rows {
		amount := fixed.Number(row.Total)
		switch {
		case row.Kind.IsExpense():
			waiting.ExpensesCount += row.Entries
			waiting.ExpensesAmount += amount
		case row.Kind == ledger.Revenue || row.Kind == ledger.Sale:
			waiting.RevenueCount += row.Entries
			waiting.RevenueAmount += amount
		default:
			waiting.PartnersCount += row.Entries
			waiting.PartnersAmount += row.Kind.Signed(amount)
		}
	}
	return waiting, err
}

// ItemTotals is what each item of the project came to (ItemTotals, BR-02, BR-05), but the entries of the tables in unseen (#106 R6); an item with
// nothing is not among them, and comes to nothing.
func ItemTotals(ctx context.Context, q *store.Queries, projectID uuid.UUID, unseen string) (map[uuid.UUID]ItemTotal, error) {
	rows, err := q.ItemTotalsOf(ctx, store.ItemTotalsOfParams{ProjectID: projectID, Approved: ledger.Approved, Unseen: unseen})
	totals := map[uuid.UUID]ItemTotal{}
	for _, row := range rows {
		totals[row.ItemID] = ItemTotal{Total: fixed.Number(row.Total), EntryCount: int(row.Entries), TableCount: int(row.Tables)}
	}
	return totals, err
}

// ItemTotal is what an item came to, as the summary and a periodic report show it, and which built-in item it is, left out for the owner's own
// (redix-api #226 D0).
type ItemTotal struct {
	ID      uuid.UUID         `json:"id"`
	Name    string            `json:"name"`
	Total   fixed.Number      `json:"total"`
	Side    structure.Side    `json:"side"`
	BuiltIn structure.BuiltIn `json:"builtIn,omitzero"`
	// EntryCount and TableCount are how many approved entries the item holds and how many of its tables hold one, as its own report counts them,
	// beside its name on the side's page (the owner, 24 Nov 2026, findings row 328); left out while 0, so a periodic report kept before them is
	// answered as it was issued (BR-26).
	EntryCount int `json:"entryCount,omitzero"`
	TableCount int `json:"tableCount,omitzero"`
}

// CategoryTotal is what a line of the summary came to, a main category or an item standing alone, with its items' (redix-api #193 R18, R19).
type CategoryTotal struct {
	ID          uuid.UUID    `json:"id"`
	Name        string       `json:"name"`
	Total       fixed.Number `json:"total"`
	Items       []ItemTotal  `json:"items"`
	StandsAlone bool         `json:"standsAlone"`
	// EntryCount is how many approved entries its items hold (findings row 328), left out while 0 as an item's is.
	EntryCount int `json:"entryCount,omitzero"`
}

// categoriesOf is each line's total with its items', by side, the expenses', the revenue's and the partners' equity's (redix-api #109, #226): the
// one owner of the lines the summary and a periodic report show. A disabled item holding no approved entry is left out, and so is a line that shows
// no item but an active category holding none yet (D19, findings row 487); a disabled item holding approved money stays, so the lines still add up
// to their side. A built-in item is named in language, "" for a periodic report, which prints it as it was made.
func categoriesOf(ctx context.Context, q *store.Queries, projectID uuid.UUID, unseen, language string) (map[structure.Side][]CategoryTotal, error) {
	totals, err := ItemTotals(ctx, q, projectID, unseen)
	lines, linesErr := structure.Lines(ctx, q, projectID, language)
	if err := errors.Join(err, linesErr); err != nil {
		return nil, err
	}
	sides := map[structure.Side][]CategoryTotal{}
	for _, line := range lines {
		total := CategoryTotal{ID: line.ID, Name: line.Name, StandsAlone: line.StandsAlone}
		for _, item := range line.Items {
			counted := totals[item.ID]
			if !item.IsActive && counted.EntryCount == 0 {
				continue
			}
			total.Items = append(total.Items, ItemTotal{ID: item.ID, Name: item.Name, Total: counted.Total, Side: structure.Side(item.Side),
				BuiltIn: structure.BuiltIn(item.BuiltIn), EntryCount: counted.EntryCount, TableCount: counted.TableCount})
			total.Total, total.EntryCount = total.Total+counted.Total, total.EntryCount+counted.EntryCount
		}
		if len(total.Items) == 0 && (!line.IsActive || len(line.Items) > 0) {
			continue
		}
		sides[line.Side] = append(sides[line.Side], total)
	}
	return sides, nil
}

// builtInTotal is what the built-in item builtIn came to among lines, the partners' equity's: the capital or the distributions (redix-api #226 D7).
func builtInTotal(lines []CategoryTotal, builtIn structure.BuiltIn) fixed.Number {
	for _, line := range lines {
		for _, item := range line.Items {
			if item.BuiltIn == builtIn {
				return item.Total
			}
		}
	}
	return 0
}

// apart is the revenue's lines without «المبيعات», and its line apart: a sale is never revenue (BR-06, redix-api #229), so the summary and a
// periodic report show it on a line of its own.
func apart(lines []CategoryTotal) (revenue, sales []CategoryTotal) {
	for _, line := range lines {
		if slices.ContainsFunc(line.Items, func(item ItemTotal) bool { return item.BuiltIn == structure.Sales }) {
			sales = append(sales, line)
		} else {
			revenue = append(revenue, line)
		}
	}
	return revenue, sales
}

// Summary is a project's figures at a glance, what GET /projects/{projectId}/summary answers and the home shows (UC-049): the surplus, the
// capital, the revenue and expenses with their lines, the net cost, and «البيع والربح» - the sales, the net profit, its percent of the net cost and
// the distributions - each worked out once by accounts.Figures (redix-api #229 D3).
type Summary struct {
	Revenue                  fixed.Number    `json:"revenue"`
	Sales                    fixed.Number    `json:"sales"`
	Expenses                 fixed.Number    `json:"expenses"`
	NetCost                  fixed.Number    `json:"netCost"`
	Surplus                  fixed.Number    `json:"surplus"`
	WasReconciled            bool            `json:"wasReconciled"`
	ReconciliationDifference fixed.Number    `json:"reconciliationDifference"`
	Waiting                  Waiting         `json:"waiting"`
	CompletionPercent        fixed.Number    `json:"completionPercent"`
	Categories               []CategoryTotal `json:"categories"`
	RevenueCategories        []CategoryTotal `json:"revenueCategories"`
	Capital                  fixed.Number    `json:"capital"`
	NetProfit                fixed.Number    `json:"netProfit"`
	ProfitPercent            fixed.Share     `json:"profitPercent"`
	Distributions            fixed.Number    `json:"distributions"`
}

// summary is revenue, expenses, the surplus, the reconciliation difference, what waits, each category's total with its items', the completion
// (UC-049, UC-063) and the partners' lines (redix-api #226 D7), read on every request so an approval shows at once (AC-34.1).
func (s Routes) summary(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	projectID := web.ID(r, "projectId")
	summary, err := SummaryOf(r.Context(), s.database.Queries(), projectID, caller)
	web.Reply(w, r, summary, err)
}

// waiting is what waits in the project for approval, as caller sees it: without the entries of the tables hidden from them (#106 R6).
func (s Routes) waiting(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	projectID := web.ID(r, "projectId")
	waiting, err := WaitingOf(r.Context(), s.database.Queries(), projectID, caller.Access.Unseen(projectID))
	web.Reply(w, r, waiting, err)
}

// SummaryOf is the project's summary as held sees it: without the entries of the tables hidden from them (#106 R6), and each side's categories
// without their items unless they see that side's report (findings row 522): the rule both doors call, the app's route and the web's home
// (redix-api #165, #80 D7), each built-in item named in caller's language (findings row 660). The error is the database's.
func SummaryOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller) (Summary, error) {
	held := caller.Access
	unseen := held.Unseen(projectID)
	figures, err := accounts.FiguresOf(ctx, read, projectID, unseen)
	if err != nil {
		return Summary{}, err
	}
	at, difference, err := accounts.Reconciled(ctx, read, projectID)
	if err != nil {
		return Summary{}, err
	}
	waiting, err := WaitingOf(ctx, read, projectID, unseen)
	if err != nil {
		return Summary{}, err
	}
	sides, err := categoriesOf(ctx, read, projectID, unseen, caller.Language)
	partners := sides[structure.PartnersEquity]
	revenue, _ := apart(sides[structure.Revenue])
	return Summary{Revenue: figures.Revenue, Sales: figures.Sales, Expenses: figures.Expenses, NetCost: figures.NetCost(), Surplus: figures.Surplus(),
		WasReconciled: !at.IsZero(), ReconciliationDifference: difference, Waiting: waiting, CompletionPercent: completionOf(figures),
		Categories: detailFor(held, projectID, access.SeeExpenses, sides[structure.Expenses]), Capital: builtInTotal(partners, structure.Capital),
		RevenueCategories: detailFor(held, projectID, access.SeeRevenue, revenue), NetProfit: figures.NetProfit(),
		ProfitPercent: figures.ProfitPercent(), Distributions: builtInTotal(partners, structure.Distributions)}, err
}

// completionOf is how far the project's money has been spent, expenses ÷ (expenses + surplus), what came in whatever it was: the figure revenue
// gave while the capital was revenue (redix-api #226 D8).
func completionOf(figures accounts.Figures) fixed.Number {
	return fixed.Percent(figures.Expenses, figures.Expenses+figures.Surplus())
}

// detailFor is categories as held sees them: each with its items, the detail its side's report shows, kept only while see is held; the category
// lines stay, the home showing them to whoever holds SeeSummary (findings row 522, the owner 12 Dec 2026).
func detailFor(held access.Access, projectID uuid.UUID, see access.Permission, categories []CategoryTotal) []CategoryTotal {
	if held.Holds(projectID, see) {
		return categories
	}
	for i := range categories {
		categories[i].Items = []ItemTotal{}
	}
	return categories
}
