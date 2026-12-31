// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"net/http"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Routes reads a project's figures, and issues its periodic reports.
type Routes struct {
	database db.DB
	writer   changes.Writer
	links    attachments.Links
	typst    statement.Typst
	words    translations.Book
	// folder keeps the project's files, which the VAT statement's ZIP reads (redix-app #113).
	folder string
}

// Map routes the summary, for whoever holds SeeSummary, and the periodic reports: read by whoever holds SeeReports, issued by whoever holds
// GenerateReports (redix-api #131 D2), every report's files for whoever sees that report and holds DownloadReports, whichever tables they see
// (findings rows 498, 527), and the VAT statement for whoever holds SeeVat and sees every table, its workbook and its files, kept under folder,
// for whoever holds DownloadVatStatement too (#208 R3, #106 R12, redix-app #113).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock, folder string, links attachments.Links, typst statement.Typst,
	words translations.Book) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}, links: links, typst: typst, words: words, folder: folder}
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
	// Reads an item's report: its tables and their entries, as the item's sheet prints them.
	router.Handle("GET", project+"/reports/items/{itemId:guid}", gate.Needs(access.SeeItemReports, s.itemReportRoute))
	// Reads one contract's report: its item's report holding that contract's table alone, its total that table's own.
	router.Handle("GET", project+"/reports/contracts/{contractId:guid}", gate.Needs(access.SeeContractReports, s.contractReportRoute))
	// Downloads an item's report as an Excel workbook.
	router.Handle("GET", project+"/reports/items/{itemId:guid}/xlsx", gate.Needs(access.SeeItemReports, gate.Holding(access.DownloadReports, s.itemFile(Workbook))))
	// Downloads an item's report as a PDF.
	router.Handle("GET", project+"/reports/items/{itemId:guid}/pdf", gate.Needs(access.SeeItemReports, gate.Holding(access.DownloadReports, s.itemFile(PDF))))
	// Downloads one contract's report as an Excel workbook.
	router.Handle("GET", project+"/reports/contracts/{contractId:guid}/xlsx", gate.Needs(access.SeeContractReports, gate.Holding(access.DownloadReports, s.contractFile(Workbook))))
	// Downloads one contract's report as a PDF.
	router.Handle("GET", project+"/reports/contracts/{contractId:guid}/pdf", gate.Needs(access.SeeContractReports, gate.Holding(access.DownloadReports, s.contractFile(PDF))))
	// Reads the VAT statement for the days from and to name: its approved expenses, how many, their total and how many have no file.
	router.Handle("GET", project+"/vat-statement", gate.Needs(access.SeeVat, access.Whole(s.vatStatement)))
	// Downloads the VAT statement for the days from and to name, as the accountant's Excel workbook.
	router.Handle("GET", project+"/vat-statement/xlsx", gate.Needs(access.SeeVat, gate.Holding(access.DownloadVatStatement, access.Whole(s.vatWorkbook))))
	// Downloads every file of the VAT statement's expenses for the days from and to name, as one ZIP.
	router.Handle("GET", project+"/vat-statement/zip", gate.Needs(access.SeeVat, gate.Holding(access.DownloadVatStatement, access.Whole(s.vatFiles))))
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

// issue issues the next report now, numbered after the latest so numbering has no gaps (AC-29.3), and answers it as the list shows it. Its
// optional number, ?number=, is the one the person saw on Issue, so a repeat issues it once (findings row 685); none issues the next.
func (s Routes) issue(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	seen, _ := strconv.ParseInt(r.URL.Query().Get("number"), 10, 64)
	var issued Report
	if !s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		issued, err = IssueNext(c, s.words, seen)
		return err
	}) {
		return
	}
	web.JSON(w, r, http.StatusOK, issued)
}

// periodicReports is the reports issued, newest first.
func (s Routes) periodicReports(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	issued, err := Issued(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	paging.Answer(w, r, caller.Paging, issued, err)
}

// nextPeriodicReport is the number the next report takes, and what waits for approval, which it shows as two lines (UC-053 step 2).
func (s Routes) nextPeriodicReport(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	next, err := NextOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	web.Reply(w, r, next, err)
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

// itemReportRoute is the report of an item of the project: 404 for an item of another project.
func (s Routes) itemReportRoute(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access, Language: caller.Language}
	report, err := ItemReportIn(c, s.words, web.ID(r, "itemId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, report)
	}
}

// contractReportRoute is the report of one contract, as the Contracts screen opens it (the owner, 12 Nov 2026): its item's report holding that
// contract's table alone; 404 for a contract of another project.
func (s Routes) contractReportRoute(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access, Language: caller.Language}
	report, err := ContractReportOf(c, s.words, web.ID(r, "contractId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, report)
	}
}

// itemFile is an item's report as a PDF, or as a workbook.
func (s Routes) itemFile(format Format) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access}
		report, err := ItemReportIn(c, s.words, web.ID(r, "itemId"))
		if changes.Answered(w, r, err) {
			return
		}
		s.sendReport(w, r, c, report, "item", format)
	}
}

// contractFile is one contract's report as a PDF or a workbook, from the item report's own writers (the owner, 12 Nov 2026); 404 for a contract of
// another project.
func (s Routes) contractFile(format Format) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access}
		report, err := ContractReportOf(c, s.words, web.ID(r, "contractId"))
		if changes.Answered(w, r, err) {
			return
		}
		s.sendReport(w, r, c, report, "contract", format)
	}
}

// sendReport sends report as name.pdf, or as name.xlsx whose «المرفق» cells open their files by links on the address r came to (the owner, 16 Nov
// 2026).
func (s Routes) sendReport(w http.ResponseWriter, r *http.Request, c changes.Change, report ItemReport, name string, format Format) {
	file, err := ReportFileOf(r, c, s.words, s.typst, s.links, report, format)
	contentType, extension := format.FileType()
	s.sendFile(w, r, file, contentType, name+extension, err)
}

// sendFile sends file as an attachment named name through web.SendFile, the one way the API hands a file it makes (redix-api #76 row 274).
func (s Routes) sendFile(w http.ResponseWriter, r *http.Request, file []byte, contentType, name string, err error) {
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	web.SendFile(w, contentType, name, file)
}

// periodicPdf is the report as a PDF laid out as report 23 (UC-054); 404 for a number not issued.
func (s Routes) periodicPdf(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	number := web.Int(r, "number")
	file, found, err := PeriodicPdfOf(r.Context(), s.database.Queries(), s.words, s.typst, web.ID(r, "projectId"), number)
	if err == nil && !found {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	s.sendFile(w, r, file, pdfType, PeriodicFileName(number, PDF), err)
}

// vatWorkbook downloads the VAT statement's workbook (D18, D19).
func (s Routes) vatWorkbook(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}
	file, name, err := VatWorkbookOf(r, c)
	if !changes.Answered(w, r, err) {
		web.SendFile(w, statement.WorkbookType, name, file)
	}
}

// vatStatement reads the VAT statement of the period the query names.
func (s Routes) vatStatement(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	vat, err := VatOf(changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}, r.URL.Query())
	view := vatStatementView{Expenses: []vatExpense{}, Count: len(vat.Expenses), Total: vat.Total(), WithoutFiles: vat.WithoutFiles()}
	if err == nil {
		view.EntryMissingAFile, err = EntryMissingAFile(vat, s.folder)
	}
	if changes.Answered(w, r, err) {
		return
	}
	for _, expense := range vat.Expenses {
		view.Expenses = append(view.Expenses, vatExpense{Number: expense.Number, Date: expense.Date, Party: expense.Party, VatNumber: expense.VatNumber,
			Description: expense.Description, Total: expense.Total, Files: len(expense.Files)})
	}
	web.JSON(w, r, http.StatusOK, view)
}

// vatFiles downloads the VAT statement's files as one ZIP.
func (s Routes) vatFiles(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	SendVatFiles(w, r, changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}, s.folder)
}

// periodicWorkbook is the report as a workbook with live totals (UC-055); 404 for a number not issued.
func (s Routes) periodicWorkbook(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	number := web.Int(r, "number")
	file, found, err := PeriodicWorkbookOf(r, s.database.Queries(), s.words, s.links, web.ID(r, "projectId"), number)
	if err == nil && !found {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	s.sendFile(w, r, file, statement.WorkbookType, PeriodicFileName(number, Workbook), err)
}
