// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package statement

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

// The lines of a table: a hair line, the medium line round a title, and the thin line of the accountant's VAT workbook.
const (
	hair   = 7
	medium = 2
	thin   = 1
)
