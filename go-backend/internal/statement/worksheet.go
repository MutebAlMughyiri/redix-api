// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package statement

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Worksheet is one sheet of the workbook as it is built.
type Worksheet struct {
	Name        string
	cells       map[[2]int]*Cell
	merges      [][4]int
	validations []*excelize.DataValidation
	widths      map[int]float64
	footer      string
	landscape   bool
	printArea   [4]int
	hidden      bool
	formats     map[int]string
	heights     map[int]float64
	zoom        float64
	headers     int
	rows        int
}

// Cell is the cell on row and column, counted from 1.
func (s *Worksheet) Cell(row, column int) *Cell {
	key := [2]int{row, column}
	if s.cells[key] == nil {
		s.cells[key] = &Cell{Row: row, Column: column}
	}
	return s.cells[key]
}

// Head writes header, bold, as the next header of a list sheet's first row (redix-api #199).
func (s *Worksheet) Head(header string) {
	s.headers++
	s.Range(1, s.headers, 1, s.headers).Bold()
	s.widen(s.Cell(1, s.headers).Set(header))
}

// Append writes values as the next row of a list sheet under its headers, a cell for each that is not empty.
func (s *Worksheet) Append(values ...string) {
	s.rows++
	for column, value := range values {
		if value != "" {
			s.widen(s.Cell(s.rows+1, column+1).Set(value))
		}
	}
}

// widen makes the column of cell as wide as its content, at most 45 characters, as Fit does.
func (s *Worksheet) widen(cell *Cell) {
	s.widths[cell.Column] = min(maxWidth, max(s.widths[cell.Column], cell.width()+padding))
}

// FormatColumn shows every cell of column in format, those typed into it later too.
func (s *Worksheet) FormatColumn(column int, format string) { s.formats[column] = format }

// Range is the cells from row1, column1 to row2, column2.
func (s *Worksheet) Range(row1, column1, row2, column2 int) Range {
	return Range{sheet: s, top: row1, left: column1, bottom: row2, right: column2}
}

// Print says how the sheet prints (redix-api #129): A4, one page wide and as many tall as it needs, and at its foot the
// sheet's name on the left, the page of the pages in the center, and footer, the project and the report's number, on the right.
func (s *Worksheet) Print(footer string) { s.footer = footer }

// Height makes row points high, as a row of the accountant's VAT workbook is (the owner, 30 Dec 2026, redix-app #113).
func (s *Worksheet) Height(row int, points float64) { s.heights[row] = points }

// Zoom shows the sheet at percent of its size.
func (s *Worksheet) Zoom(percent float64) { s.zoom = percent }

// Landscape prints the sheet across the page.
func (s *Worksheet) Landscape() { s.landscape = true }

// PrintArea prints only the cells from row1, column1 to row2, column2.
func (s *Worksheet) PrintArea(row1, column1, row2, column2 int) {
	s.printArea = [4]int{row1, column1, row2, column2}
}

// Hide hides the sheet.
func (s *Worksheet) Hide() { s.hidden = true }

// Validate makes the cells of the column from row1 to row2 choose from the list at source, an empty cell allowed when allowsBlank.
func (s *Worksheet) Validate(row1, row2, column int, source string, allowsBlank bool) {
	validation := excelize.NewDataValidation(allowsBlank)
	validation.Sqref = Address(row1, column) + ":" + Address(row2, column)
	validation.SetSqrefDropList(source)
	s.validations = append(s.validations, validation)
}

// Fit fits every column to its content, never narrower than it was set and at most 45 characters, past which its text wraps;
// rows keep no height of their own, so Excel grows each to its wrapped text.
func (s *Worksheet) Fit() {
	merged := s.mergedCells()
	content := map[int]float64{}
	for key, cell := range s.cells {
		if !merged[key] {
			content[key[1]] = max(content[key[1]], cell.width())
		}
	}
	for column, width := range content {
		s.widths[column] = min(maxWidth, max(s.widths[column], width+padding))
	}
}

// mergedCells is every cell one of the sheet's merges takes, read once for the sheet: a long table merges a span on each of its rows (redix-api
// #232).
func (s *Worksheet) mergedCells() map[[2]int]bool {
	merged := map[[2]int]bool{}
	for _, merge := range s.merges {
		for row := merge[0]; row <= merge[2]; row++ {
			for column := merge[1]; column <= merge[3]; column++ {
				merged[[2]int{row, column}] = true
			}
		}
	}
	return merged
}

// writeTo writes the sheet into file through excelize's stream writer, row by row, the way excelize writes a large sheet: a long table merges a
// span on each row, which the stream writes as they are, where the cell-by-cell writer checks every merge against every other (redix-api #232).
// What the stream writes first - the sheet's view and print properties - is set before it starts.
func (s *Worksheet) writeTo(file *excelize.File, styles map[look]int, plain bool) error {
	errs := s.pageTo(file, plain)
	stream, err := file.NewStreamWriter(s.Name)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	errs = append(errs, s.rowsTo(file, stream, styles, plain)...)
	for _, merge := range s.merges {
		errs = append(errs, stream.MergeCell(Address(merge[0], merge[1]), Address(merge[2], merge[3])))
	}
	for _, validation := range s.validations {
		errs = append(errs, file.AddDataValidation(s.Name, validation))
	}
	errs = append(errs, s.printingTo(file)...)
	return errors.Join(append(errs, stream.Flush())...)
}

// pageTo sets the sheet's view, right to left at its zoom, and - unless plain - its A4 page fitted to one page wide.
func (s *Worksheet) pageTo(file *excelize.File, plain bool) []error {
	rightToLeft, zoom := true, s.zoom
	errs := []error{file.SetSheetView(s.Name, -1, &excelize.ViewOptions{RightToLeft: &rightToLeft, ZoomScale: &zoom})}
	size, orientation, wide, tall, fits := 9, "portrait", 1, 0, true
	if s.landscape {
		orientation = "landscape"
	}
	if !plain {
		errs = append(errs, file.SetPageLayout(s.Name, &excelize.PageLayoutOptions{Size: &size, Orientation: &orientation, FitToWidth: &wide, FitToHeight: &tall}),
			file.SetSheetProps(s.Name, &excelize.SheetPropsOptions{FitToPage: &fits}))
	}
	return errs
}

// rowsTo streams the sheet's column widths and formats, then its cells row by row, each in its look's style, and sets each link a cell opens.
func (s *Worksheet) rowsTo(file *excelize.File, stream *excelize.StreamWriter, styles map[look]int, plain bool) []error {
	var errs []error
	for _, column := range slices.Sorted(maps.Keys(s.widths)) {
		errs = append(errs, stream.SetColWidth(column, column, s.widths[column]))
	}
	for _, column := range slices.Sorted(maps.Keys(s.formats)) {
		format := s.formats[column]
		style, err := file.NewStyle(&excelize.Style{CustomNumFmt: &format})
		errs = append(errs, err, stream.SetColStyle(column, column, style))
	}
	rows := map[int][]any{}
	for _, cell := range s.cells {
		style, err := cell.look.styleIn(file, styles, plain)
		values := rows[cell.Row]
		if len(values) < cell.Column {
			values = append(values, make([]any, cell.Column-len(values))...)
		}
		values[cell.Column-1], rows[cell.Row] = cell.streamed(style), values
		errs = append(errs, err)
		if cell.link != "" {
			// The link carries the cell's own words, which Google Sheets shows in place of the link's address when the link has none.
			words := fmt.Sprint(cell.Value)
			errs = append(errs, file.SetCellHyperLink(s.Name, cell.Address(), cell.link, "External", excelize.HyperlinkOpts{Display: &words}))
		}
	}
	for _, row := range slices.Sorted(maps.Keys(rows)) {
		errs = append(errs, stream.SetRow(Address(row, 1), rows[row], excelize.RowOpts{Height: s.heights[row]}))
	}
	return errs
}

// printingTo sets the footer every page prints - the sheet's name, the page and its number of pages, and the footer's words - and the area printed.
func (s *Worksheet) printingTo(file *excelize.File) []error {
	var errs []error
	if s.footer != "" {
		errs = append(errs, file.SetHeaderFooter(s.Name, &excelize.HeaderFooterOptions{OddFooter: "&L&A&C&P / &N&R" + strings.ReplaceAll(s.footer, "&", "&&")}))
	}
	if s.printArea != [4]int{} {
		area := Reference(s.Name, absolute(s.printArea[0], s.printArea[1])+":"+absolute(s.printArea[2], s.printArea[3]))
		errs = append(errs, file.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Area", RefersTo: area, Scope: s.Name}))
	}
	return errs
}

// Address is the A1 address of row and column.
func Address(row, column int) string {
	address, _ := excelize.CoordinatesToCellName(column, row)
	return address
}

// ColumnLetter is the letter of column.
func ColumnLetter(column int) string {
	letter, _ := excelize.ColumnNumberToName(column)
	return letter
}

func absolute(row, column int) string { return fmt.Sprintf("$%s$%d", ColumnLetter(column), row) }
