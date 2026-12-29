// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
)

// reportsShown is Reports as the app's screen shows it (UC-053): the periodic reports issued, newest first, the number the next one takes and what
// waits; whether Issue is being asked, and what came of it.
type reportsShown struct {
	issued   []reports.Report
	next     reports.Next
	asking   bool
	location *time.Location
	said     said
}

// waitingCount is how many entries wait for approval, which Issue's question says the report shows apart.
func (s reportsShown) waitingCount() string {
	return strconv.FormatInt(s.next.Waiting.Count(), 10)
}

// balancesLine says that the next report carries each account as the approved entries say, and the difference the latest check found and when
// (redix-api #227); or that nothing was counted yet. It fills the words as the app does, {1} the total counted, which they no longer say.
func (s reportsShown) balancesLine(p page) string {
	latest := s.next.Reconciliation
	if latest.At.IsZero() {
		return p.words.Of("reconciliations.never")
	}
	return p.words.Of("reports.issueBalances", dayText(latest.At, s.location), money(latest.ActualTotal), money(latest.Difference))
}

// reportsOf is Reports for p's caller, through the rules the app's routes answer (reports.Issued, reports.NextOf). The error is the database's.
func (s site) reportsOf(ctx context.Context, p page, said said) (reportsShown, error) {
	read := s.Database.Queries()
	shown := reportsShown{said: said}
	issued, err := reports.Issued(ctx, read, p.project.ID)
	next, nextErr := reports.NextOf(ctx, read, p.project.ID)
	shown.issued, shown.next, shown.location = issued, next, p.location()
	return shown, errors.Join(err, nextErr)
}

// reportsTab is Reports in its tab (UC-053, redix-api #171): the periodic reports, Issue asked first, and the item reports of each side.
func (s site) reportsTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.reportsOf(r.Context(), p, said{asking: r.URL.Query().Get("asking")})
	if err != nil {
		return nil, err
	}
	shown.asking = shown.said.asking == "issue" && p.refusal(access.GenerateReports) == ""
	return reportsPage(p, shown), nil
}

// issueReport issues the next report through reports.IssueNext, the rule the app's route runs, the number the person confirmed issued once (findings
// row 685), and answers Reports saying it was issued, or why not in the app's words. 403 without GenerateReports, whatever tables are seen (#106 R7); a finished project issues nothing (AC-04.1).
func (s site) issueReport(w http.ResponseWriter, r *http.Request, p page) {
	if !p.may(access.GenerateReports) {
		forbidden(w)
		return
	}
	err := s.change(r, p, func(c changes.Change) error {
		seen, _ := strconv.ParseInt(r.PostFormValue("number"), 10, 64)
		_, err := reports.IssueNext(c, seen)
		return err
	})
	refusal, err := refusalOf("reports", err)
	if err != nil {
		failed(w, r, err)
		return
	}
	shown := said{refusal: refusal}
	if refusal == "" {
		shown.notice = "reports.issued"
	}
	listed, err := s.reportsOf(r.Context(), p, shown)
	if err != nil {
		failed(w, r, err)
		return
	}
	draw(w, r, http.StatusOK, reportsPage(p, listed))
}
