// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package statement

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
)

// Sheet is what a statement sheet other than the summary holds (FR-46): its tables one under another, the label of each table's share, "" when it
// prints none, whether each table prints its partner's lines (redix-api #226), and the label of what remains under a contract's table and a
// partner's, the word contracts.remaining as every door names it (findings row 649).
type Sheet struct {
	Name           string
	Tables         []Table
	PercentLabel   string
	PrintsPartners bool
	RemainingLabel string
}

// Table is one table of a sheet: its title, its columns, its amount, its rows, and its contract's value, 0 for none; NumberHeader heads its first
// column, each row's Number, «رقم القيد» on a table of entries (AC-54.6). Share is its share as the server worked it out, of the whole capital for
// «رأس المال»'s (redix-api #226 D12), and Partner its partner's figures.
type Table struct {
	Title         string
	Columns       []Column
	Amount        Column
	Rows          []Row
	ContractValue float64
	NumberHeader  string
	Share         fixed.Share
	Partner       Partner
}

// Partner is what a partner's table in «توزيعات الأرباح» prints under its total, as the server worked it out (entries.PartnerShare, redix-api #226
// G7): their capital, their share, the profit rate, their profit and what is due; what remains is what is due less the total, worked out where it
// prints. Cells, in a workbook that holds what these come from, makes each line a formula reading them instead.
type Partner struct {
	Capital, Profit, Due fixed.Number
	Share, Rate          fixed.Share
	Cells                PartnerCells
}

// PartnerCells are the cells a partner's lines read in a workbook that holds them (the owner, 28 Dec 2026): their table's total on «رأس المال»'s
// sheet, the whole capital there, and الخلاصة's net profit. A workbook without them, one item's, leaves them empty and prints the server's figures.
type PartnerCells struct {
	Capital, WholeCapital, NetProfit string
}

// CellKind is how a column's cells are written: as they are, centered, as a day, as an amount centered, the price of one, or as a number column's
// value centered with two decimals, such as an area (the owner, 28 Dec 2026).
type CellKind int

// The cell kinds, in the order CellKind names them.
const (
	Text CellKind = iota
	Centered
	Day
	Price
	Measure
)

// cellKinds is how each CellKind writes its cells (findings row 765): the workbook's number format, "" for none, the text a figure reads as, nil
// for none, and whether centered.
var cellKinds = [...]struct {
	format   string
	text     func(fixed.Number) string
	centered bool
}{Text: {}, Day: {}, Centered: {centered: true}, Price: {MoneyFormat, Money, true}, Measure: {NumberFormat, fixed.Number.Grouped, true}}

// Column is a column of a table: its header, how its cells are written, the choices a list's cells take (redix-api #129), whether a cell may be
// left empty - unless entry requires the column (the owner, 13 Nov 2026) - and whether it is «المرفق», whose cell opens its row's file.
type Column struct {
	Header      string
	Kind        CellKind
	Choices     []string
	AllowsBlank bool
	IsFile      bool
}

// Row is a row of a table; Number is nil for none, and each of Cells nil when nothing was given. FileLink is the signed link to its entry's own
// file, "" for none (the owner, 16 Nov 2026).
type Row struct {
	Number           any
	Cells            []any
	Amount           float64
	IsNew            bool
	IsInsideContract bool
	FileLink         string
}

// Placed is a sheet as its workbook placed it: its name, which a link opens, the address of its last total, which the summary's line reads, and
// each table's total, in the tables' order, which a partner's lines read on «رأس المال»'s sheet.
type Placed struct {
	Name, Total string
	Totals      []string
}

const (
	numberWidth = 4.25
	// landscapeWidth is how many columns wide, its number and its amount counted, a table prints across the page (redix-api #129).
	landscapeWidth = 8
	// contractValueLabel is the first line under a contract's table after الاجمالي, the sheet's RemainingLabel the second (R32).
	contractValueLabel = "قيمة العقد"
	// capitalLabel, partnerShareLabel, profitRateLabel, profitLabel and dueLabel are a partner's lines, in this order after الاجمالي, then
	// the sheet's RemainingLabel (redix-api #226 G10).
	capitalLabel      = "رأس المال"
	partnerShareLabel = "نسبة الشريك"
	profitRateLabel   = "نسبة الربح"
	profitLabel       = "الربح"
	dueLabel          = "المستحقات"
)

// Add writes content as a sheet of the book, its name unique among the book's, and answers its name, the address of its last total as another
// sheet's formula names it, اجمالي الكل or its one table's الاجمالي, and each table's الاجمالي. Tables go one under another with a blank row between;
// each has a title, a header and its numbered rows, then its lines: الاجمالي; قيمة العقد and المتبقي for a contract of a value (R32); a
// partner's lines when the sheet prints them (redix-api #226); its share when the sheet prints one. With more than one table come اجمالي الكل and,
// with shares, نسبة الكل. Every amount sits in the
// last column; each list column's cells read their choices from the book's «القوائم»; the sheet prints its tables alone, across the page from
// eight columns.
func (b *Book) Add(content Sheet) Placed {
	widest := 0
	for _, table := range content.Tables {
		widest = max(widest, len(table.Columns))
	}
	sheet := b.AddSheet(content.Name, numberWidth)
	last := widest + 2
	hasWhole := len(content.Tables) > 1
	var totals []string
	var percents []*Cell
	row := 1
	for _, table := range content.Tables {
		total, first := b.table(sheet, &row, last, table)
		if table.ContractValue != 0 {
			value := line(sheet, row, last, contractValueLabel).Money(table.ContractValue).Address()
			line(sheet, row+1, last, content.RemainingLabel).MoneyFormula(value + "-" + insideOf(table, total, first, last))
			row += 2
		}
		if content.PrintsPartners {
			row = partnerLines(sheet, row, last, table.Partner, total, content.RemainingLabel)
		}
		if hasWhole && content.PercentLabel != "" {
			percents = append(percents, line(sheet, row, last, content.PercentLabel).Share(table.Share))
			row++
		}
		totals = append(totals, total)
		row++
	}
	lastTotal := totals[0]
	if hasWhole {
		whole := line(sheet, row, last, "اجمالي الكل").MoneyFormula(strings.Join(totals, "+"))
		lastTotal = whole.Address()
		if len(percents) > 0 {
			row++
			var addresses []string
			for _, percent := range percents {
				addresses = append(addresses, percent.Address())
			}
			line(sheet, row, last, "نسبة الكل").PercentFormula(strings.Join(addresses, "+"))
		}
	} else {
		row -= 2
	}
	sheet.Fit()
	sheet.Print(b.Footer)
	if last >= landscapeWidth {
		sheet.Landscape()
	}
	sheet.PrintArea(1, 1, row, last)
	placed := Placed{Name: sheet.Name, Total: Reference(sheet.Name, lastTotal)}
	for _, total := range totals {
		placed.Totals = append(placed.Totals, Reference(sheet.Name, total))
	}
	return placed
}

// table writes the table's title, header, rows and الاجمالي from row, leaving row on the row after; it answers the address of الاجمالي and the row
// of the first line. A list column's cells take a validation reading its block of the book's lists, an empty cell allowed where entry allows one.
func (b *Book) table(sheet *Worksheet, row *int, last int, table Table) (string, int) {
	sheet.Range(*row, 1, *row, last).Merge().AsTitle().First().Set(table.Title)
	*row++
	stretch := last - 2 - len(table.Columns)
	sheet.Range(*row, 1, *row, last).AsHeader()
	sheet.Cell(*row, 1).Set(table.NumberHeader)
	for column, header := range table.Columns {
		span(sheet, *row, column, stretch).Set(header.Header)
	}
	sheet.Cell(*row, last).Set(table.Amount.Header)
	*row++
	first := *row
	for _, entry := range table.Rows {
		sheet.Cell(*row, 1).Centered(entry.Number)
		for column, kind := range table.Columns {
			cell := span(sheet, *row, column, stretch)
			write(cell, kind.Kind, entry.Cells[column])
			if kind.IsFile && entry.FileLink != "" {
				cell.Opens(entry.FileLink)
			}
		}
		sheet.Cell(*row, last).Money(entry.Amount)
		body := sheet.Range(*row, 1, *row, last).AsBody()
		if entry.IsNew {
			body.AsNew()
		}
		*row++
	}
	for column, listed := range table.Columns {
		if len(listed.Choices) > 0 && *row > first {
			place := span(sheet, first, column, stretch).Column
			sheet.Validate(first, *row-1, place, b.Lists.RangeOf(listed.Header, listed.Choices), listed.AllowsBlank)
		}
	}
	letter := ColumnLetter(last)
	sum := "0"
	if *row > first {
		sum = fmt.Sprintf("SUM(%s%d:%s%d)", letter, first, letter, *row-1)
	}
	total := line(sheet, *row, last, "الاجمالي").MoneyFormula(sum).Address()
	*row++
	return total, first
}

// partnerLines writes partner's lines under their table's الاجمالي, total, from row, and answers the row after them (redix-api #226 G7): the
// server's figures, which size the column. Where their cells are known each is written as a formula, as the server works it out (D14): their
// capital their table's total on «رأس المال»'s sheet, their share it over the whole capital, the profit rate the net profit over the whole
// capital, their profit the capital times the rate to the halala, and what is due the capital and the profit (the owner, 28 Dec 2026). What
// remains, under remainingLabel, is what is due less the total they took (the owner, 27 Dec 2026), so every line follows a row typed in.
func partnerLines(sheet *Worksheet, row, last int, partner Partner, total, remainingLabel string) int {
	capital := line(sheet, row, last, capitalLabel).Money(partner.Capital.Float())
	share := line(sheet, row+1, last, partnerShareLabel).Share(partner.Share)
	rate := line(sheet, row+2, last, profitRateLabel).Share(partner.Rate)
	profit := line(sheet, row+3, last, profitLabel).Money(partner.Profit.Float())
	due := line(sheet, row+4, last, dueLabel).Money(partner.Due.Float())
	if cells := partner.Cells; cells != (PartnerCells{}) {
		capital.Formula = cells.Capital
		share.Formula = capital.Address() + "/" + cells.WholeCapital
		rate.Formula = cells.NetProfit + "/" + cells.WholeCapital
		profit.Formula = "ROUND(" + capital.Address() + "*" + rate.Address() + ",2)"
		due.Formula = capital.Address() + "+" + profit.Address()
	}
	line(sheet, row+5, last, remainingLabel).MoneyFormula(due.Address() + "-" + total)
	return row + 6
}

// insideOf is the payments inside the contract: the total less those outside the contract (BR-04), whose rows start at first.
func insideOf(table Table, total string, first, last int) string {
	var outside []string
	for index, entry := range table.Rows {
		if !entry.IsInsideContract {
			outside = append(outside, fmt.Sprintf("%s%d", ColumnLetter(last), first+index))
		}
	}
	if len(outside) == 0 {
		return total
	}
	return "(" + total + "-(" + strings.Join(outside, "+") + "))"
}

// span is the cell of column on row, after the number; the first column takes stretch more, so the amount stays in the last.
func span(sheet *Worksheet, row, column, stretch int) *Cell {
	from, to := column+2+stretch, column+2+stretch
	if column == 0 {
		from, to = 2, 2+stretch
	}
	if to > from {
		return sheet.Range(row, from, row, to).Merge().First()
	}
	return sheet.Cell(row, from)
}

func write(cell *Cell, kind CellKind, value any) {
	if value == nil {
		return
	}
	if day, isDay := value.(time.Time); isDay && kind == Day {
		cell.Date(day)
		return
	}
	cell.Set(value)
	if format := cellKinds[kind].format; format != "" {
		cell.Format(format)
	}
	if cellKinds[kind].centered {
		cell.Align("center")
	}
}

// line is a line under a table: its label across every column but the last, gray and bold; it answers the cell its figure goes in.
func line(sheet *Worksheet, row, last int, label string) *Cell {
	sheet.Range(row, 1, row, last-1).Merge().First().Set(label)
	sheet.Range(row, 1, row, last).AsTotal()
	return sheet.Cell(row, last)
}

// ChoiceLists is the sheet «القوائم», hidden and last in a workbook (redix-api #129): every list a table's cells choose from, a block each, titled
// with the list's column, its choices under «الاختيار». Each list cell's validation reads its block, so the
// choices live in one place, as a column's definition keeps them.
type ChoiceLists struct {
	sheetName string
	blocks    []choiceBlock
	nextRow   int
}

type choiceBlock struct {
	title   string
	choices []string
	row     int
}

// newChoiceLists is the lists of the book; the sheet's own name is taken now, so every validation can name it before it is written.
func newChoiceLists(book *Book) *ChoiceLists {
	return &ChoiceLists{sheetName: book.SheetName("القوائم"), nextRow: 1}
}

// RangeOf is the cells of the block holding choices, the list of the column title, as a validation names them; one list shares one block.
func (l *ChoiceLists) RangeOf(title string, choices []string) string {
	index := slices.IndexFunc(l.blocks, func(block choiceBlock) bool { return block.title == title && slices.Equal(block.choices, choices) })
	if index < 0 {
		l.blocks = append(l.blocks, choiceBlock{title: title, choices: choices, row: l.nextRow})
		l.nextRow += len(choices) + 3
		index = len(l.blocks) - 1
	}
	block := l.blocks[index]
	return Reference(l.sheetName, fmt.Sprintf("$A$%d:$A$%d", block.row+2, block.row+1+len(choices)))
}

// AddTo adds the sheet to the book, hidden, after every other, when any table holds a list; nothing otherwise.
func (l *ChoiceLists) AddTo(book *Book) {
	if len(l.blocks) == 0 {
		return
	}
	sheet := book.addNamed(l.sheetName, 18)
	for _, block := range l.blocks {
		sheet.Range(block.row, 1, block.row, 1).AsTitle().First().Set(block.title)
		sheet.Range(block.row+1, 1, block.row+1, 1).AsHeader()
		sheet.Cell(block.row+1, 1).Set("الاختيار")
		for place, choice := range block.choices {
			sheet.Cell(block.row+2+place, 1).Set(choice)
		}
		sheet.Range(block.row+2, 1, block.row+1+len(block.choices), 1).AsBody()
	}
	sheet.Print(book.Footer)
	sheet.Hide()
}
