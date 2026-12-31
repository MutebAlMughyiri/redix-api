// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package reports draws Reports: the periodic reports and Issue, each side's item reports, an item's or a contract's report, and their files, in
// the web's shell (findings row 779, place 5).
package reports

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs and lists into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("POST /reports/issue", s.InProjectForm(s.issueReport))
	for _, format := range reports.Formats {
		mux.HandleFunc("GET /report-file/periodic/{number}/"+format.Path(), s.Working(s.periodicFile(format)))
		mux.HandleFunc("GET /report-file/{kind}/{id}/"+format.Path(), s.Working(s.reportFile(format)))
	}
	s.Contents["reports"] = s.reportsTab
	s.Contents["expenses"] = s.expensesTab
	s.Contents["revenue"] = s.revenueTab
	s.Contents["capital"] = s.capitalTab
	s.Contents["distributions"] = s.distributionsTab
	s.Contents["sales"] = s.salesTab
	s.Contents["itemReport"] = s.itemReportTab
	s.Contents["periodicReport"] = s.periodicReportTab
	s.Nexts["reports"] = s.reportsNext
}
