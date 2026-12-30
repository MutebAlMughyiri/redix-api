// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// The numbered periodic report that replaces the manual statement (UC-053, FR-29): issued once from what is approved,
// and kept as issued, every figure, so nothing approved later changes it (BR-26).

type reportAccount struct {
	Name    string               `json:"name"`
	Type    accounts.AccountType `json:"type"`
	Balance fixed.Number         `json:"balance"`
}

// Snapshot is everything a periodic report shows, as it was when issued (BRS section 6.1). It is kept as the JSON it
// answers with, and read back as it was written; a report kept before the Go API, its kinds written as numbers, reads the same, and one kept before
// the partners' equity was built in reads its capital in the revenue, as issued, with no partners' lines (redix-api #226 G9). Accounts and
// AccountsTotal are what the approved entries say each account holds at the issue, and ReconciliationDifference what the latest check found on
// ReconciledAt, the zero moment for none (the owner, 27 Dec 2026, redix-api #227 D1); a report issued before carries the balances last counted,
// as issued, and no day. SalesCategories is «المبيعات»'s line apart from the revenue's and Sales its total; NetCost, NetProfit and ProfitPercent
// are worked out from the revenue, sales and expenses as issued (worked), so a report issued before sales stood apart reads its sales among its
// revenue, as issued (redix-api #229 D5).
type Snapshot struct {
	ProjectName              string               `json:"projectName"`
	Number                   int64                `json:"number"`
	IssuedAt                 moment.Moment        `json:"issuedAt"`
	PreviousExpenses         fixed.Number         `json:"previousExpenses"`
	Expenses                 fixed.Number         `json:"expenses"`
	Surplus                  fixed.Number         `json:"surplus"`
	Categories               []CategoryTotal      `json:"categories"`
	Accounts                 []reportAccount      `json:"accounts"`
	AccountsTotal            fixed.Number         `json:"accountsTotal"`
	ReconciliationDifference fixed.Number         `json:"reconciliationDifference"`
	ReconciledAt             moment.Moment        `json:"reconciledAt"`
	PendingCount             int64                `json:"pendingCount"`
	PendingAmount            fixed.Number         `json:"pendingAmount"`
	Items                    []entries.ItemReport `json:"items"`
	RevenueCategories        []CategoryTotal      `json:"revenueCategories"`
	PendingRevenueCount      int64                `json:"pendingRevenueCount"`
	PendingRevenueAmount     fixed.Number         `json:"pendingRevenueAmount"`
	ExpensesDifference       fixed.Number         `json:"expensesDifference"`
	Revenue                  fixed.Number         `json:"revenue"`
	SalesCategories          []CategoryTotal      `json:"salesCategories"`
	Sales                    fixed.Number         `json:"sales"`
	NetCost                  fixed.Number         `json:"netCost"`
	PartnersCategories       []CategoryTotal      `json:"partnersCategories"`
	Capital                  fixed.Number         `json:"capital"`
	NetProfit                fixed.Number         `json:"netProfit"`
	ProfitPercent            fixed.Share          `json:"profitPercent"`
	Distributions            fixed.Number         `json:"distributions"`
	PendingPartnersCount     int64                `json:"pendingPartnersCount"`
	PendingPartnersAmount    fixed.Number         `json:"pendingPartnersAmount"`
}

// Report is a report issued.
type Report struct {
	Number   int64         `json:"number"`
	IssuedAt moment.Moment `json:"issuedAt"`
	Expenses fixed.Number  `json:"expenses"`
}

// Key names a report, by its number, on a page, as the next page's before names it (redix-api #235 R2).
func (r Report) Key() string { return strconv.FormatInt(r.Number, 10) }

// LatestOf is the project's latest report; while none was issued, one numbered 0, of no expenses, issued before anything was approved.
func LatestOf(c changes.Change) (store.LatestPeriodicReportRow, error) {
	latest, err := c.Q.LatestPeriodicReport(c.Ctx, c.ProjectID)
	for _, report := range latest {
		return report, err
	}
	return store.LatestPeriodicReportRow{}, err
}

// snapshotOf is the report that number names, issued at from what is approved now: what was approved since the previous one is marked new, whatever
// its date, and the expenses' difference starts from the previous report's (BR-09, BR-26). Every item with a total has its report, the expenses'
// first, then the revenue's, then the partners' equity's, each counting every table whoever issues it (#106 R7).
func snapshotOf(c changes.Change, number int64, at moment.Moment, previous fixed.Number) (Snapshot, error) {
	project, err := changes.Found(c.Q.ProjectWithID(c.Ctx, c.ProjectID))
	sides, categoriesErr := categoriesOf(c.Ctx, c.Q, c.ProjectID, access.Everything, "")
	reconciliation, reconciliationErr := accounts.LatestOf(c.Ctx, c.Q, c.ProjectID)
	waiting, waitingErr := WaitingOf(c.Ctx, c.Q, c.ProjectID, access.Everything)
	if err := errors.Join(err, categoriesErr, reconciliationErr, waitingErr); err != nil {
		return Snapshot{}, err
	}
	figures, partners := reconciliation.Figures, sides[structure.PartnersEquity]
	revenue, sales := apart(sides[structure.Revenue])
	report := Snapshot{ProjectName: project.Name, Number: number, IssuedAt: at, PreviousExpenses: previous, Expenses: figures.Expenses,
		Surplus: figures.Surplus(), Categories: sides[structure.Expenses], AccountsTotal: reconciliation.BooksTotal(),
		ReconciliationDifference: reconciliation.Difference, ReconciledAt: reconciliation.At, PendingCount: waiting.ExpensesCount,
		PendingAmount: waiting.ExpensesAmount, RevenueCategories: revenue, PendingRevenueCount: waiting.RevenueCount,
		PendingRevenueAmount: waiting.RevenueAmount, ExpensesDifference: figures.Expenses - previous, Revenue: figures.Revenue,
		SalesCategories: sales, Sales: figures.Sales, PartnersCategories: partners, Capital: builtInTotal(partners, structure.Capital),
		Distributions: builtInTotal(partners, structure.Distributions), PendingPartnersCount: waiting.PartnersCount,
		PendingPartnersAmount: waiting.PartnersAmount}
	for _, balance := range reconciliation.Balances {
		report.Accounts = append(report.Accounts, reportAccount{Name: balance.AccountName, Type: balance.Type, Balance: balance.BooksBalance})
	}
	whole := c
	whole.Access = access.SeeingEverything
	itemReports, err := entries.ItemReportsOf(whole)
	if err != nil {
		return Snapshot{}, err
	}
	for _, category := range slices.Concat(sides[structure.Expenses], sides[structure.Revenue], partners) {
		for _, total := range category.Items {
			if total.Total == 0 {
				continue
			}
			itemReport, err := itemReports.Of(total.ID)
			if err != nil {
				return Snapshot{}, err
			}
			report.Items = append(report.Items, itemReport)
		}
	}
	return worked(report), nil
}

// worked is report with its net cost, net profit and profit percent worked out from its revenue, sales and expenses by accounts.Figures, the
// one owner of them (BR-07, redix-api #229 D3): when it is issued and again when it is read, so a report issued before they were kept reads them
// from its figures as issued, its sales then among its revenue and, before the partners' equity, its capital too (#226 G9).
func worked(report Snapshot) Snapshot {
	money := accounts.Figures{Revenue: report.Revenue, Sales: report.Sales, Expenses: report.Expenses}
	report.NetCost, report.NetProfit, report.ProfitPercent = money.NetCost(), money.NetProfit(), money.ProfitPercent()
	return report
}

// HoldsPartners says whether the report holds the partners' equity: one issued since it was built in, its two lines among its categories; one issued
// before reads its capital in the revenue, as issued, with no partners' lines (redix-api #226 G9).
func (s Snapshot) HoldsPartners() bool { return len(s.PartnersCategories) > 0 }

// issue issues the next report now, numbered after the latest so numbering has no gaps (AC-29.3), and answers it as the list shows it. Its
// optional number, ?number=, is the one the person saw on Issue, so a repeat issues it once (findings row 685); none issues the next.
func (s Routes) issue(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	seen, _ := strconv.ParseInt(r.URL.Query().Get("number"), 10, 64)
	var issued Report
	if !s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		issued, err = IssueNext(c, seen)
		return err
	}) {
		return
	}
	web.JSON(w, r, http.StatusOK, issued)
}

// IssueNext issues the change's project's next report now, numbered after the latest so numbering has no gaps (AC-29.3), as issue does: the rule
// both doors call, the app's route and the web's Reports (redix-api #171). The number the person saw on Issue already issued, it issues
// nothing and answers the latest, so a press repeated after a lost answer, or two people pressing at once, issue one report (findings row 685);
// none, the next. The error is the database's.
func IssueNext(c changes.Change, seen int64) (Report, error) {
	latest, err := LatestOf(c)
	if err != nil || 0 < seen && seen <= latest.Number {
		return Report{Number: latest.Number, IssuedAt: latest.IssuedAt, Expenses: latest.ExpensesTotal}, err
	}
	return Issue(c, latest, latest.Number+1, c.Now)
}

// Issue issues the change's project's report that number names at the moment at, from what is approved now: a numbered Snapshot that never
// changes (BR-26). What was approved since the previous one is marked new, whatever its date, and the
// expenses' difference starts from the previous report's (BR-09). The route issues the next number now; a project file's load, the file's number
// at the file's time (redix-api #132 D9).
func Issue(c changes.Change, previous store.LatestPeriodicReportRow, number int64, at moment.Moment) (Report, error) {
	report, err := snapshotOf(c, number, at, fixedTotalOf(previous))
	if err != nil {
		return Report{}, err
	}
	kept, err := encode.JSON(report)
	if err != nil {
		return Report{}, err
	}
	row := store.AddPeriodicReportParams{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Number: report.Number, IssuedAt: at,
		IssuedByUserID: c.Actor, ExpensesTotal: report.Expenses, Snapshot: string(kept)}
	if err := c.Q.AddPeriodicReport(c.Ctx, row); err != nil {
		return Report{}, err
	}
	return Report{Number: row.Number, IssuedAt: row.IssuedAt, Expenses: report.Expenses}, c.Record(history.Create, "PeriodicReports", row.ID, nil,
		map[string]any{"ProjectId": row.ProjectID, "Number": row.Number, "IssuedAt": row.IssuedAt, "IssuedByUserId": row.IssuedByUserID,
			"ExpensesTotal": row.ExpensesTotal})
}

// fixedTotalOf is the previous report's expenses, which the next one's difference starts from (BR-09): kept with four decimals, nothing while no
// report was issued.
func fixedTotalOf(previous store.LatestPeriodicReportRow) fixed.Number {
	if previous.Number == 0 {
		return 0
	}
	return previous.ExpensesTotal
}

// periodicReports is the reports issued, newest first.
func (s Routes) periodicReports(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	issued, err := Issued(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	paging.Answer(w, r, caller.Paging, issued, err)
}

// Issued is the reports issued in projectID, newest first, as periodicReports answers them: the rule both doors call, the app's route and the
// web's Reports (redix-api #171). The error is the database's.
func Issued(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]Report, error) {
	rows, err := read.PeriodicReportsOf(ctx, projectID)
	var issued []Report
	for _, row := range rows {
		issued = append(issued, Report{Number: row.Number, IssuedAt: row.IssuedAt, Expenses: row.ExpensesTotal})
	}
	return issued, err
}

// Next is the number the next report takes, what waits for approval, and the latest check of the accounts, whose difference it will carry, as
// GET /projects/{projectId}/periodic-reports/next answers it (UC-053) and the web's Issue asks it: Issue says when it was found (redix-api #227).
type Next struct {
	Number         int64                   `json:"number"`
	Waiting        Waiting                 `json:"waiting"`
	Reconciliation accounts.Reconciliation `json:"reconciliation"`
}

// nextPeriodicReport is the number the next report takes, and what waits for approval, which it shows as two lines (UC-053 step 2).
func (s Routes) nextPeriodicReport(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	next, err := NextOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	web.Reply(w, r, next, err)
}

// NextOf is the number projectID's next report takes, what waits for approval and the latest check of the accounts, as nextPeriodicReport
// answers it: the rule both doors call, the app's route and the web's Reports (redix-api #171). The error is the database's.
func NextOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) (Next, error) {
	latest, err := LatestOf(changes.Change{Ctx: ctx, Q: read, ProjectID: projectID})
	if err != nil {
		return Next{}, err
	}
	waiting, err := WaitingOf(ctx, read, projectID, access.Everything)
	reconciliation, reconciliationErr := accounts.LatestOf(ctx, read, projectID)
	return Next{latest.Number + 1, waiting, reconciliation}, errors.Join(err, reconciliationErr)
}

// periodicReport is a report as it was issued; 404 for a number not issued.
func (s Routes) periodicReport(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	report, found, err := PeriodicReportOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), web.Int(r, "number"))
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	if !found {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	web.Reply(w, r, report, err)
}

// PeriodicReportOf is projectID's report that number names, as it was issued and worked, for whoever sees every table of the project (BR-26, BR-31): the rule every
// door calls, the app's routes and the web's report (redix-api #171). Found is false for a number not issued; the error is the database's.
func PeriodicReportOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, number int64) (Snapshot, bool, error) {
	kept, err := read.PeriodicReportSnapshot(ctx, store.PeriodicReportSnapshotParams{ProjectID: projectID, Number: number})
	if err != nil || len(kept) == 0 {
		return Snapshot{}, false, err
	}
	var report Snapshot
	err = json.Unmarshal([]byte(kept[0]), &report)
	return worked(report), true, err
}
