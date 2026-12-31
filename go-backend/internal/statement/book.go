// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package statement is the statement workbook (FR-46, redix-api #129): how it looks, as the project's own statement does, and the one layout of
// its sheets, which the periodic report, an item's report and the contracts report share. A
// sheet is built cell by cell - a value, a formula, a look added to - and written out once, row by row, each cell in
// the one style its looks add up to.
package statement

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

// The statement's colors: the gray of header rows and totals, and the green of cash a person holds, of the accounts' total and of a row new since
// the last report (BR-26).
const (
	Gray  = "D9D9D9"
	Green = "B6D7A8"
)

// WorkbookType is what a workbook is, as its download names it.
const WorkbookType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// How a number and a date are written in a workbook (NFR-13): an amount with separators, two decimals and a negative in brackets; any other
// number with separators and two decimals (the owner, 28 Dec 2026); a date of the periodic report, and of the VAT statement as the accountant's
// file has it (FR-47).
const (
	MoneyFormat   = "#,##0.00;(#,##0.00)"
	NumberFormat  = "#,##0.00"
	DateFormat    = "dd.mm.yyyy"
	VatDateFormat = "yyyy-mm-dd"
	percentFormat = "0.00%"
	// shareFormat is how a fixed.Share is written: a percentage with ten decimals (redix-api #226 D14).
	shareFormat = "0.0000000000%"
	// widestShare is the widest a share or a profit rate shows in shareFormat: a loss, or a whole capital paid out.
	widestShare = "-100.0000000000%"
)

const (
	font     = "Arial"
	fontSize = 10
	maxWidth = 45
	padding  = 1.5
)

// Book is one statement workbook and what its sheets share: the names taken, the hidden «القوائم» its list cells read, and the footer
// every sheet prints.
type Book struct {
	sheets []*Worksheet
	taken  map[string]bool
	Lists  *ChoiceLists
	Footer string
	plain  bool
}

// NewBook is a workbook whose sheets print footer at their foot, right.
func NewBook(footer string) *Book {
	book := &Book{taken: map[string]bool{}, Footer: footer}
	book.Lists = newChoiceLists(book)
	return book
}

// NewWorkbook is a workbook in Excel's own look rather than the statement's: Calibri 11, no page setup and no footer, as the VAT statement's
// workbook for the accountant keeps it (the owner, 17 Nov 2026, #76 row 267).
func NewWorkbook() *Book {
	book := NewBook("")
	book.plain = true
	return book
}

// SheetName is a name Excel accepts for a sheet, not yet taken in the book: no forbidden character, at most 28 letters
// and a copy's number, taken now.
func (b *Book) SheetName(name string) string {
	clean := strings.TrimSpace(strings.Map(func(letter rune) rune {
		if strings.ContainsRune(`[]:*?/\`, letter) {
			return ' '
		}
		return letter
	}, name))
	if clean == "" {
		clean = "-"
	}
	if utf8.RuneCountInString(clean) > 28 {
		clean = string([]rune(clean)[:28])
	}
	unique := clean
	for number := 2; b.taken[unique]; number++ {
		unique = fmt.Sprintf("%s %d", clean, number)
	}
	b.taken[unique] = true
	return unique
}

// AddSheet adds a sheet named name, unique in the book: right to left, A4 portrait one page wide, its columns widths characters wide.
func (b *Book) AddSheet(name string, widths ...float64) *Worksheet {
	return b.addNamed(b.SheetName(name), widths...)
}

// addNamed adds a sheet of a name already taken for it.
func (b *Book) addNamed(name string, widths ...float64) *Worksheet {
	sheet := &Worksheet{Name: name, cells: map[[2]int]*Cell{}, widths: map[int]float64{}, formats: map[int]string{}, heights: map[int]float64{}}
	for column, width := range widths {
		sheet.widths[column+1] = width
	}
	b.sheets = append(b.sheets, sheet)
	return sheet
}

// Bytes is the workbook as a file, its sheets in the order they were added. Every sheet is made, and the hidden ones hidden, before any is
// written: hiding a sheet reads every sheet of the workbook, and a sheet already written would be read back and written twice (redix-api #232).
func (b *Book) Bytes() ([]byte, error) {
	file := excelize.NewFile()
	defer func() { _ = file.Close() }()
	var errs []error
	for index, sheet := range b.sheets {
		if index == 0 {
			errs = append(errs, file.SetSheetName("Sheet1", sheet.Name))
		} else {
			_, err := file.NewSheet(sheet.Name)
			errs = append(errs, err)
		}
	}
	for _, sheet := range b.sheets {
		if sheet.hidden {
			errs = append(errs, file.SetSheetVisible(sheet.Name, false))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	styles := map[look]int{}
	for _, sheet := range b.sheets {
		if err := sheet.writeTo(file, styles, b.plain); err != nil {
			return nil, err
		}
	}
	var written bytes.Buffer
	_, err := file.WriteTo(&written)
	return written.Bytes(), err
}

// Reference is the address of cell on the sheet sheetName, as another sheet's formula, a validation or a link names it.
func Reference(sheetName, cell string) string {
	return "'" + strings.ReplaceAll(sheetName, "'", "''") + "'!" + cell
}
