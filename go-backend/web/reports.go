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
// waits, for whoever sees every table; whether Issue is being asked, and what came of it.
type reportsShown struct {
	issued   []reports.Report
	next     reports.Next
	whole    bool
	asking   bool
	location *time.Location
	said     said
}

// waitingCount is how many entries wait for approval, which Issue's question says the report shows apart.
func (s reportsShown) waitingCount() string {
	return strconv.FormatInt(s.next.Waiting.Count(), 10)
}

// mayIssue says whether p's caller may issue the next report: GenerateReports, seeing every table, in a project not finished, as the app's
// button and the route's gate say.
func (p page) mayIssue(shown reportsShown) bool {
	return shown.whole && !p.finished() && p.may(access.GenerateReports)
}

// reportsOf is Reports for p's caller, through the rules the app's routes answer (reports.Issued, reports.NextOf). The error is the database's.
func (s site) reportsOf(ctx context.Context, p page, said said) (reportsShown, error) {
	read := s.Database.Queries()
	shown := reportsShown{whole: p.caller.Access.SeesEveryTable(p.project.ID), said: said}
	if !shown.whole {
		return shown, nil
	}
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
	shown.asking = shown.said.asking == "issue" && p.mayIssue(shown)
	return reportsPage(p, shown), nil
}

// issueReport issues the next report through reports.IssueNext, the rule the app's route runs, and answers Reports saying it was issued, or why
// not in the app's words. 403 without GenerateReports or every table; a finished project issues nothing (AC-04.1).
func (s site) issueReport(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	if !p.inProject() {
		http.NotFound(w, r)
		return
	}
	if !p.may(access.GenerateReports) || !p.caller.Access.SeesEveryTable(p.project.ID) {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	shown := said{notice: "reports.issued"}
	if p.finished() {
		shown = said{refusal: "reports.projectFinished"}
	} else {
		err := s.change(r, p, func(c changes.Change) error {
			_, err := reports.IssueNext(c)
			return err
		})
		if shown.refusal, err = refusalOf("reports", err); err != nil {
			failed(w)
			return
		}
	}
	listed, err := s.reportsOf(r.Context(), p, shown)
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, reportsPage(p, listed))
}
