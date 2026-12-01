// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
)

// A report's files: the periodic report's and an item's or a contract's, as a PDF or a workbook (UC-053, redix-api #171, #148).

// mayTakeReportFiles says whether p's caller may take a report's PDF: GenerateReports, a finished project's too, as the app's file buttons and the
// routes' gate say (redix-api #131).
func (p page) mayTakeReportFiles() bool { return p.may(access.GenerateReports) }

// periodicFile hands the periodic report the path numbers as a PDF or a workbook, through the rules the app's routes answer
// (reports.PeriodicPdfOf, reports.PeriodicWorkbookOf). 403 without GenerateReports or every table; 404 for a number not issued.
func (s site) periodicFile(w http.ResponseWriter, r *http.Request) {
	p, ok := s.filing(w, r)
	if !ok {
		return
	}
	if !p.caller.Access.SeesEveryTable(p.project.ID) {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return
	}
	number, _ := strconv.ParseInt(r.PathValue("number"), 10, 64)
	isPdf := r.PathValue("format") == "pdf"
	var file []byte
	var found bool
	var err error
	if isPdf {
		file, found, err = reports.PeriodicPdfOf(r.Context(), s.Database.Queries(), s.Typst, p.project.ID, number, p.caller)
	} else {
		file, found, err = reports.PeriodicWorkbookOf(r, s.Database.Queries(), s.Links, p.project.ID, number, p.caller)
	}
	switch {
	case err != nil:
		failed(w)
	case !found:
		http.NotFound(w, r)
	default:
		web.SendFile(w, reports.ContentTypeOf(isPdf), reports.PeriodicFileName(number, isPdf), file)
	}
}

// reportFile hands an item's report, or a contract's, as a PDF or a workbook, through the rules the app's routes answer (entries.ItemReportIn,
// entries.ContractReportOf, reports.ReportPdfOf, reports.ReportWorkbookOf). 403 without GenerateReports; 404 for one the caller may not see.
func (s site) reportFile(w http.ResponseWriter, r *http.Request) {
	p, ok := s.filing(w, r)
	if !ok {
		return
	}
	c := changes.Change{Ctx: r.Context(), Q: s.Database.Queries(), ProjectID: p.project.ID, Access: p.caller.Access}
	id, _ := uuid.Parse(r.PathValue("id"))
	reportOf, known := reportsOfKind[r.PathValue("kind")]
	if !known {
		http.NotFound(w, r)
		return
	}
	report, err := reportOf(c, id)
	var file []byte
	var contentType, extension string
	if err == nil {
		file, contentType, extension, err = reports.ReportFileOf(r, c, s.Typst, s.Links, report, r.PathValue("format") == "pdf")
	}
	if refused := (changes.Refusal{}); errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		failed(w)
		return
	}
	web.SendFile(w, contentType, r.PathValue("kind")+extension, file)
}

// reportsOfKind is the report a file is asked of, by its kind in the path: an item's or a contract's; any other kind is not found (findings row
// 388).
var reportsOfKind = map[string]func(c changes.Change, id uuid.UUID) (entries.ItemReport, error){"item": entries.ItemReportIn, "contract": entries.ContractReportOf}

// filing is the page a report file is asked from, for whoever may take report files; false once it has answered 404 outside a project or for a
// format there is none of, or 403.
func (s site) filing(w http.ResponseWriter, r *http.Request) (page, bool) {
	p, ok := s.working(w, r)
	if !ok {
		return p, false
	}
	if format := r.PathValue("format"); !p.inProject() || (format != "pdf" && format != "xlsx") {
		http.NotFound(w, r)
		return p, false
	}
	if !p.mayTakeReportFiles() {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return p, false
	}
	return p, true
}

// fileAddress is where the report shown is taken as a file: a contract's for a query naming one, otherwise its item's.
func (shown itemReportShown) fileAddress() string {
	if contractID, _ := uuid.Parse(shown.query.Get("contract")); contractID != uuid.Nil {
		return "/report-file/contract/" + contractID.String()
	}
	return "/report-file/item/" + shown.report.ItemID.String()
}

// reportFormat is a report file's format: its word's name and its path.
type reportFormat struct{ name, path string }

// reportFormats are a report's files, in the app's order: its PDF, then its Excel.
var reportFormats = []reportFormat{{"pdf", "pdf"}, {"excel", "xlsx"}}
