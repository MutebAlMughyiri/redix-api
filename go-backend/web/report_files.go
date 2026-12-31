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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// A report's files: the periodic report's and an item's or a contract's, as a PDF or a workbook (UC-053, redix-api #171, #148).

// periodicFile hands the periodic report the path numbers as a PDF or a workbook, through the rules the app's routes answer
// (reports.PeriodicPdfOf, reports.PeriodicWorkbookOf). 403 without SeeReports or DownloadReports; 404 for a number not issued.
func (s site) periodicFile(w http.ResponseWriter, r *http.Request, p page) {
	if !s.filing(w, r, p, access.SeeReports) {
		return
	}
	number, _ := strconv.ParseInt(r.PathValue("number"), 10, 64)
	isPdf := r.PathValue("format") == "pdf"
	var file []byte
	var found bool
	var err error
	if isPdf {
		file, found, err = reports.PeriodicPdfOf(r.Context(), s.Database.Queries(), s.Words, s.Typst, p.project.ID, number)
	} else {
		file, found, err = reports.PeriodicWorkbookOf(r, s.Database.Queries(), s.Words, s.Links, p.project.ID, number)
	}
	switch {
	case err != nil:
		failed(w, r, err)
	case !found:
		http.NotFound(w, r)
	default:
		contentType, _ := reports.FileType(isPdf)
		web.SendFile(w, contentType, reports.PeriodicFileName(number, isPdf), file)
	}
}

// reportFile hands an item's report, or a contract's, as a PDF or a workbook, through the rules the app's routes answer (entries.ItemReportIn,
// entries.ContractReportOf, reports.ReportFileOf). 403 without the permission that sees the report or DownloadReports; 404 for one the caller may
// not see.
func (s site) reportFile(w http.ResponseWriter, r *http.Request, p page) {
	kind, known := reportsOfKind[r.PathValue("kind")]
	if !known {
		http.NotFound(w, r)
		return
	}
	if !s.filing(w, r, p, kind.see) {
		return
	}
	c := changes.Change{Ctx: r.Context(), Q: s.Database.Queries(), ProjectID: p.project.ID, Access: p.caller.Access}
	id, _ := uuid.Parse(r.PathValue("id"))
	report, err := kind.of(c, s.Words, id)
	isPdf := r.PathValue("format") == "pdf"
	var file []byte
	if err == nil {
		file, err = reports.ReportFileOf(r, c, s.Words, s.Typst, s.Links, report, isPdf)
	}
	if refused := (changes.Refusal{}); errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	contentType, extension := reports.FileType(isPdf)
	web.SendFile(w, contentType, r.PathValue("kind")+extension, file)
}

// reportKind is a report a file is asked of: how it is read, and the permission that sees it, which its file asks too (findings row 527).
type reportKind struct {
	of  func(c changes.Change, words translations.Book, id uuid.UUID) (entries.ItemReport, error)
	see access.Permission
}

// reportsOfKind is the report a file is asked of, by its kind in the path: an item's or a contract's; any other kind is not found (findings row
// 388).
var reportsOfKind = map[string]reportKind{"item": {entries.ItemReportIn, access.SeeItemReports}, "contract": {entries.ContractReportOf, access.SeeContractReports}}

// filing says whether p's caller may take a report file, holding see, the permission that sees the report, and downloading reports (findings
// row 527); false once it has answered 404 outside a project or for a format there is none of, or 403.
func (s site) filing(w http.ResponseWriter, r *http.Request, p page, see access.Permission) bool {
	if format := r.PathValue("format"); !p.inProject() || (format != "pdf" && format != "xlsx") {
		http.NotFound(w, r)
		return false
	}
	for _, needs := range []access.Permission{see, access.DownloadReports} {
		if !p.may(needs) {
			s.forbidden(w, r, p, needs)
			return false
		}
	}
	return true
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
