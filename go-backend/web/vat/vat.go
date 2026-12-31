// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package vat

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// The VAT refund page, opened from More's «استرداد ضريبة القيمة المضافة» as the app's from Project settings (the owner, 28 Dec 2026, redix-app
// #113): a period chosen by its days, or by a quarter of a year, its approved expenses, and their workbook and files, read only.

// vatShown is the VAT refund page as its query asks it: the year whose quarters its buttons fill, the statement of the period, its first and last
// day, and why the period could not be read or its files not be taken, "" while they can.
type vatShown struct {
	year         int
	vat          reports.VatStatement
	refusal      string
	filesRefusal string
}

// vatTab is the VAT refund page for whoever holds SeeVat and sees every table (#106 R12): the period the query names, the current quarter when it
// names none, with the years from the project's start to this one on offer.
func (s site) vatTab(r *http.Request, p shell.Page) (templ.Component, error) {
	if reason := p.WholeLacking(access.SeeVat); reason != "" {
		return shell.RefusedTab(p, reason), nil
	}
	today := zones.Today(p.Project.TimeZone, s.Clock.Now())
	query := r.URL.Query()
	if !query.Has("from") && !query.Has("to") {
		query = quarterQuery(today, 0)
	}
	shown, err := s.vatShownOf(r, p, query)
	shown.year, _ = strconv.Atoi(query.Get("year"))
	shown.year = cmp.Or(shown.year, shown.vat.First.Year(), today.Year())
	return vatPage(p, shown, years(p.Project.StartDate.Year(), today.Year())), err
}

// vatShownOf is the statement of the period query names, through the rules the app's routes answer (reports.VatOf, reports.EntryMissingAFile):
// a reversed or unreadable period said as invalidPeriod, and a file not kept as the entry whose file it is.
func (s site) vatShownOf(r *http.Request, p shell.Page, query url.Values) (vatShown, error) {
	vat, err := reports.VatOf(changes.Change{Ctx: r.Context(), Q: s.Database.Queries(), ProjectID: p.Project.ID}, query)
	shown := vatShown{vat: vat}
	if errors.As(err, new(changes.Refusal)) {
		shown.refusal = p.Words.Of(translations.ReportsInvalidPeriod)
		return shown, nil
	}
	if err != nil {
		return shown, err
	}
	missing, err := reports.EntryMissingAFile(shown.vat, s.AttachmentsFolder)
	if missing != 0 {
		shown.filesRefusal = p.Words.Of(translations.VatAttachmentMissing, strconv.FormatInt(missing, 10))
	}
	return shown, err
}

// quarterQuery is the query of quarter, 1 to 4, of day's year, or of the quarter day falls in for 0: its year, its first day and its last.
func quarterQuery(day time.Time, quarter int) url.Values {
	if quarter == 0 {
		quarter = int(day.Month()-1)/3 + 1
	}
	start := time.Date(day.Year(), time.Month(quarter*3-2), 1, 0, 0, 0, 0, time.UTC)
	return url.Values{"year": {strconv.Itoa(day.Year())}, "from": {start.Format(time.DateOnly)}, "to": {start.AddDate(0, 3, -1).Format(time.DateOnly)}}
}

// years are the years from first to last, the latest first, as the app's YearChips offer them.
func years(first, last int) []int {
	var offered []int
	for year := last; year >= first; year-- {
		offered = append(offered, year)
	}
	return offered
}

// yearAddress is the page with year's quarters on its buttons, the period kept.
func (shown vatShown) yearAddress(year int) string {
	return "/tab/vat?" + url.Values{"year": {strconv.Itoa(year)}, "from": {shown.vat.First.Format(time.DateOnly)}, "to": {shown.vat.Last.Format(time.DateOnly)}}.Encode()
}

// quarterAddress is the page of quarter, 1 to 4, of the year shown.
func (shown vatShown) quarterAddress(quarter int) string {
	return "/tab/vat?" + quarterQuery(time.Date(shown.year, 1, 1, 0, 0, 0, 0, time.UTC), quarter).Encode()
}

// isQuarter says whether the period shown is quarter, 1 to 4, of the year shown.
func (shown vatShown) isQuarter(quarter int) bool {
	asked := quarterQuery(time.Date(shown.year, 1, 1, 0, 0, 0, 0, time.UTC), quarter)
	return asked.Get("from") == shown.vat.First.Format(time.DateOnly) && asked.Get("to") == shown.vat.Last.Format(time.DateOnly)
}

// fileAddress is where the statement shown is taken as format, xlsx or zip.
func (shown vatShown) fileAddress(p shell.Page, format string) string {
	return p.ProjectAddress("/vat-file/"+format) + "&" + url.Values{"from": {shown.vat.First.Format(time.DateOnly)}, "to": {shown.vat.Last.Format(time.DateOnly)}}.Encode()
}

// fileReason is why the statement shown may not be taken as a file, "" while it may: every table seen and DownloadVatStatement held, then a
// period holding an expense (the owner, 28 Dec 2026: an empty period takes neither file).
func (shown vatShown) fileReason(p shell.Page) string {
	if reason := cmp.Or(p.WholeLacking(access.DownloadVatStatement), shown.refusal); reason != "" || len(shown.vat.Expenses) > 0 {
		return reason
	}
	return p.Words.Of(translations.VatEmpty)
}

// filesReason is why the files of the statement shown may not be taken as one ZIP: fileReason's, then a file not kept.
func (shown vatShown) filesReason(p shell.Page) string {
	return cmp.Or(shown.fileReason(p), shown.filesRefusal)
}

// vatFile hands the VAT statement of the period the query names as send hands it, its workbook or its files' ZIP, through the rules the app's
// routes answer (reports.VatWorkbookOf, reports.SendVatFiles): 403 without SeeVat, DownloadVatStatement or every table; 404 outside a project.
func (s site) vatFile(send func(http.ResponseWriter, *http.Request, changes.Change)) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !p.InProject() {
			http.NotFound(w, r)
			return
		}
		for _, needs := range []access.Permission{access.SeeVat, access.DownloadVatStatement} {
			if p.WholeLacking(needs) != "" {
				s.Forbidden(w, r, p, needs)
				return
			}
		}
		send(w, r, changes.Change{Ctx: r.Context(), Q: s.Database.Queries(), ProjectID: p.Project.ID})
	}
}

// vatWorkbook sends the VAT statement's workbook.
func (s site) vatWorkbook(w http.ResponseWriter, r *http.Request, c changes.Change) {
	file, name, err := reports.VatWorkbookOf(r, c)
	if !changes.Answered(w, r, err) {
		web.SendFile(w, statement.WorkbookType, name, file)
	}
}

// vatFiles sends the VAT statement's files, in one ZIP.
func (s site) vatFiles(w http.ResponseWriter, r *http.Request, c changes.Change) {
	reports.SendVatFiles(w, r, c, s.AttachmentsFolder)
}

// vatRowID is the id of the list's row of the expense numbered number, and of its cells under it.
func vatRowID(number int64) string { return fmt.Sprintf("vat.row.%d", number) }
