// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Format is what a report's file is (UC-053, redix-api #171): a PDF, or a workbook Excel opens.
type Format int64

// The formats, in the app's order.
const (
	PDF Format = iota
	Workbook
)

// formats is each format's part of a file's address, its name in an element's id, its word, its media type and its file name's extension: the
// one place they are decided, for every report file either door hands (findings row 388).
var formats = [...]struct{ path, name, word, contentType, extension string }{
	PDF:      {"pdf", "pdf", translations.ReportsPdf, pdfType, ".pdf"},
	Workbook: {"xlsx", "excel", translations.ReportsExcel, statement.WorkbookType, ".xlsx"},
}

// Formats are a report's files, in the app's order: its PDF, then its Excel.
var Formats = []Format{PDF, Workbook}

// Path is the format's part of a file's address: "pdf".
func (f Format) Path() string { return formats[f].path }

// Name is the format's name in an element's id: "excel".
func (f Format) Name() string { return formats[f].name }

// Word is the key of the format's word.
func (f Format) Word() string { return formats[f].word }

// FileType is the format's media type and its file name's extension.
func (f Format) FileType() (contentType, extension string) {
	return formats[f].contentType, formats[f].extension
}
