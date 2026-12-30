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
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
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
	stream, err := file.NewStreamWriter(s.Name)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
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
	for _, merge := range s.merges {
		errs = append(errs, stream.MergeCell(Address(merge[0], merge[1]), Address(merge[2], merge[3])))
	}
	for _, validation := range s.validations {
		errs = append(errs, file.AddDataValidation(s.Name, validation))
	}
	if s.footer != "" {
		errs = append(errs, file.SetHeaderFooter(s.Name, &excelize.HeaderFooterOptions{OddFooter: "&L&A&C&P / &N&R" + strings.ReplaceAll(s.footer, "&", "&&")}))
	}
	if s.printArea != [4]int{} {
		area := Reference(s.Name, absolute(s.printArea[0], s.printArea[1])+":"+absolute(s.printArea[2], s.printArea[3]))
		errs = append(errs, file.SetDefinedName(&excelize.DefinedName{Name: "_xlnm.Print_Area", RefersTo: area, Scope: s.Name}))
	}
	return errors.Join(append(errs, stream.Flush())...)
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

// Cell is one cell: what it holds, how it looks, and what it opens. A formula is what is written when it has one; a value beside it then only
// sizes its column, the figure the formula is known to show.
type Cell struct {
	Row, Column int
	Value       any
	Formula     string
	look        look
	link        string
}

// Address is the cell's A1 address.
func (c *Cell) Address() string { return Address(c.Row, c.Column) }

// Set writes value: text, a number, a day, or nil for nothing.
func (c *Cell) Set(value any) *Cell {
	c.Value = value
	return c
}

// Centered writes value, centered.
func (c *Cell) Centered(value any) *Cell {
	c.look.horizontal = "center"
	return c.Set(value)
}

// Money writes amount as an amount: separators, two decimals, a negative in brackets, to the left.
func (c *Cell) Money(amount float64) *Cell {
	c.Value = amount
	return c.asMoney()
}

// MoneyFormula writes formula shown as an amount.
func (c *Cell) MoneyFormula(formula string) *Cell {
	c.Formula = formula
	return c.asMoney()
}

// PercentFormula writes formula shown as a percentage with two decimals, to the left as an amount is.
func (c *Cell) PercentFormula(formula string) *Cell {
	c.Formula, c.look.format, c.look.horizontal = formula, percentFormat, "left"
	return c
}

// ShareFormula writes formula shown as a percentage with ten decimals, to the left as an amount is: the profit as a percent of the cost (the
// owner, 28 Dec 2026).
func (c *Cell) ShareFormula(formula string) *Cell {
	c.Formula, c.look.format, c.look.horizontal = formula, shareFormat, "left"
	return c
}

// Share writes of as a percentage with ten decimals, to the left as an amount is (redix-api #226 D14).
func (c *Cell) Share(of fixed.Share) *Cell {
	c.Value, c.look.format, c.look.horizontal = of.Float(), shareFormat, "left"
	return c
}

// Date writes day as the statement does, centered.
func (c *Cell) Date(day time.Time) *Cell {
	c.Value, c.look.format, c.look.horizontal = day, DateFormat, "center"
	return c
}

// Format shows the cell's value in format.
func (c *Cell) Format(format string) *Cell {
	c.look.format = format
	return c
}

// Align places the cell's content: "center" or "left".
func (c *Cell) Align(horizontal string) *Cell {
	c.look.horizontal = horizontal
	return c
}

// Opens makes the cell open link, an address outside the workbook, such as a file's signed link.
func (c *Cell) Opens(link string) *Cell {
	c.link = link
	return c
}

func (c *Cell) asMoney() *Cell {
	c.look.format, c.look.horizontal = MoneyFormat, "left"
	return c
}

// width is how many characters the cell's content takes, its longest line, as a fit reads it; a share as wide as the widest one shows, whatever
// it holds, so its ten decimals never show as ##### (the owner, 28 Dec 2026).
func (c *Cell) width() float64 {
	if c.look.format == shareFormat {
		return float64(len(widestShare))
	}
	var text string
	switch value := c.Value.(type) {
	case nil:
		return 0
	case string:
		text = value
	case time.Time:
		text = "00.00.0000"
	case float64:
		text = fmt.Sprintf("%.2f", value)
		if c.look.format == MoneyFormat {
			text = moneyText(value)
		}
	default:
		text = fmt.Sprint(value)
	}
	widest := 0
	for line := range strings.SplitSeq(text, "\n") {
		widest = max(widest, utf8.RuneCountInString(line))
	}
	return float64(widest)
}

// streamed is the cell as the stream writer writes it, in style: its formula when it has one, otherwise its value.
func (c *Cell) streamed(style int) excelize.Cell {
	if c.Formula != "" {
		return excelize.Cell{StyleID: style, Formula: c.Formula}
	}
	return excelize.Cell{StyleID: style, Value: c.Value}
}

// look is everything a cell's style adds up to.
type look struct {
	fill, color, horizontal, format string
	bold, wrap, middle              bool
	size                            float64
	left, top, right, bottom        int
}

// styleIn is the look's style among file's styles, kept in styles by look, made the first time a cell asks for it.
func (l look) styleIn(file *excelize.File, styles map[look]int, plain bool) (int, error) {
	if style, known := styles[l]; known {
		return style, nil
	}
	style, err := file.NewStyle(l.style(plain))
	if err == nil {
		styles[l] = style
	}
	return style, err
}

// The lines of a table: a hair line, the medium line round a title, and the thin line of the accountant's VAT workbook.
const (
	hair   = 7
	medium = 2
	thin   = 1
)

// style is the look as one style: in the statement's font, centered upright, or - plain - in Excel's own, Calibri 11 at the cell's foot.
func (l look) style(plain bool) *excelize.Style {
	family, size, vertical := font, float64(fontSize), "center"
	if plain {
		family, size, vertical = "Calibri", 11, ""
	}
	if l.size > 0 {
		size = l.size
	}
	if l.middle {
		vertical = "center"
	}
	style := &excelize.Style{Font: &excelize.Font{Family: family, Size: size, Bold: l.bold, Color: l.color},
		Alignment: &excelize.Alignment{Horizontal: l.horizontal, Vertical: vertical, WrapText: l.wrap}}
	if l.fill != "" {
		style.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{l.fill}}
	}
	if l.format != "" {
		format := l.format
		style.CustomNumFmt = &format
	}
	for side, line := range map[string]int{"left": l.left, "top": l.top, "right": l.right, "bottom": l.bottom} {
		if line != 0 {
			style.Border = append(style.Border, excelize.Border{Type: side, Color: "000000", Style: line})
		}
	}
	return style
}

// Range is a block of cells whose looks change together.
type Range struct {
	sheet                    *Worksheet
	top, left, bottom, right int
}

// First is the range's first cell.
func (r Range) First() *Cell { return r.sheet.Cell(r.top, r.left) }

// Merge makes the range one cell.
func (r Range) Merge() Range {
	if r.top != r.bottom || r.left != r.right {
		r.sheet.merges = append(r.sheet.merges, [4]int{r.top, r.left, r.bottom, r.right})
	}
	return r
}

func (r Range) each(change func(cell *Cell, row, column int)) Range {
	for row := r.top; row <= r.bottom; row++ {
		for column := r.left; column <= r.right; column++ {
			change(r.sheet.Cell(row, column), row, column)
		}
	}
	return r
}

// outline draws line round the range.
func (r Range) outline(line int) Range {
	return r.each(func(cell *Cell, row, column int) {
		if row == r.top {
			cell.look.top = line
		}
		if row == r.bottom {
			cell.look.bottom = line
		}
		if column == r.left {
			cell.look.left = line
		}
		if column == r.right {
			cell.look.right = line
		}
	})
}

// Boxed draws a medium line round the range.
func (r Range) Boxed() Range { return r.outline(medium) }

// Fill paints the range color.
func (r Range) Fill(color string) Range {
	return r.each(func(cell *Cell, _, _ int) { cell.look.fill = color })
}

// Bold makes the range's text bold.
func (r Range) Bold() Range { return r.each(func(cell *Cell, _, _ int) { cell.look.bold = true }) }

// Size sets the range's text size.
func (r Range) Size(size float64) Range {
	return r.each(func(cell *Cell, _, _ int) { cell.look.size = size })
}

// Center centers the range's content.
func (r Range) Center() Range {
	return r.each(func(cell *Cell, _, _ int) { cell.look.horizontal = "center" })
}

// Middle centers the range's content upright.
func (r Range) Middle() Range { return r.each(func(cell *Cell, _, _ int) { cell.look.middle = true }) }

// Color writes the range's text in color.
func (r Range) Color(color string) Range {
	return r.each(func(cell *Cell, _, _ int) { cell.look.color = color })
}

// Framed draws a thin line round the range.
func (r Range) Framed() Range { return r.outline(thin) }

// Gridded draws a thin line round each cell of the range.
func (r Range) Gridded() Range {
	return r.each(func(cell *Cell, _, _ int) {
		cell.look.left, cell.look.top, cell.look.right, cell.look.bottom = thin, thin, thin, thin
	})
}

// Wrap wraps the range's text.
func (r Range) Wrap() Range { return r.each(func(cell *Cell, _, _ int) { cell.look.wrap = true }) }

// AsTitle is a table's title row: gray, a medium line round it, centered.
func (r Range) AsTitle() Range { return r.Fill(Gray).outline(medium).Center() }

// AsHeader is a header row: gray, a hair line under it, centered.
func (r Range) AsHeader() Range {
	return r.Fill(Gray).each(func(cell *Cell, _, _ int) { cell.look.bottom, cell.look.horizontal = hair, "center" })
}

// AsBody is lines of a table: hair lines all round, text wrapping where its column is full.
func (r Range) AsBody() Range {
	return r.each(func(cell *Cell, _, _ int) {
		cell.look.wrap, cell.look.left, cell.look.top, cell.look.right, cell.look.bottom = true, hair, hair, hair, hair
	})
}

// AsTotal is a total: bold on gray.
func (r Range) AsTotal() Range { return r.Bold().Fill(Gray) }

// AsNew marks a row new since the last report: green (BR-26).
func (r Range) AsNew() Range { return r.Fill(Green) }
