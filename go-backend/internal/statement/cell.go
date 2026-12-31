// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package statement

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
)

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
