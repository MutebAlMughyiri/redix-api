// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package statement

import (
	"fmt"
	"slices"
)

// ChoiceLists is the sheet «القوائم», hidden and last in a workbook (redix-api #129): every list a table's cells choose from, a block each, titled
// with the list's column, its choices under «الاختيار». Each list cell's validation reads its block, so the
// choices live in one place, as a column's definition keeps them.
type ChoiceLists struct {
	sheetName string
	blocks    []choiceBlock
	nextRow   int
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

type choiceBlock struct {
	title   string
	choices []string
	row     int
}

// newChoiceLists is the lists of the book; the sheet's own name is taken now, so every validation can name it before it is written.
func newChoiceLists(book *Book) *ChoiceLists {
	return &ChoiceLists{sheetName: book.SheetName("القوائم"), nextRow: 1}
}
