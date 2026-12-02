// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package testapi

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Workbook is a workbook a route answered, read back cell by cell.
type Workbook struct {
	t    *testing.T
	file *excelize.File
}

// Workbook is the workbook GET path answers token's holder; anything but 200 fails the test.
func (a *API) Workbook(path, token string) Workbook {
	a.t.Helper()
	answered := a.Send("GET", path, ``, "Authorization", "Bearer "+token)
	if answered.Code != 200 {
		a.t.Fatalf("%s answered %d: %s", path, answered.Code, answered.Body)
	}
	file, err := excelize.OpenReader(bytes.NewReader(answered.Body.Bytes()))
	if err != nil {
		a.t.Fatalf("%s is not a workbook: %v", path, err)
	}
	a.t.Cleanup(func() { _ = file.Close() })
	return Workbook{t: a.t, file: file}
}

// Sheets is the name of every sheet, in their order.
func (w Workbook) Sheets() []string { return w.file.GetSheetList() }

// Value is what the cell shows: its text, or its formula worked out.
func (w Workbook) Value(sheet, cell string) string {
	w.t.Helper()
	if w.Formula(sheet, cell) != "" {
		value, err := w.file.CalcCellValue(sheet, cell, excelize.Options{RawCellValue: true})
		if err != nil {
			w.t.Fatalf("%s!%s: %v", sheet, cell, err)
		}
		return value
	}
	value, err := w.file.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
	if err != nil {
		w.t.Fatalf("%s!%s: %v", sheet, cell, err)
	}
	return value
}

// Formula is the cell's formula, or "" when it holds a value.
func (w Workbook) Formula(sheet, cell string) string {
	formula, _ := w.file.GetCellFormula(sheet, cell)
	return formula
}

// Row is the text of each cell of the row numbered row, from the first column to its last filled one.
func (w Workbook) Row(sheet string, row int) []string {
	w.t.Helper()
	rows, err := w.file.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		w.t.Fatalf("%s: %v", sheet, err)
	}
	if row > len(rows) {
		return nil
	}
	return rows[row-1]
}

// Beside is the address of the cell one column after the one showing label, where the label's figure stands.
func (w Workbook) Beside(sheet, label string) string {
	w.t.Helper()
	found, err := w.file.SearchSheet(sheet, label)
	if err != nil || len(found) != 1 {
		w.t.Fatalf("%s shows «%s» at %v: %v", sheet, label, found, err)
	}
	column, row, _ := excelize.CellNameToCoordinates(found[0])
	cell, _ := excelize.CoordinatesToCellName(column+1, row)
	return cell
}

// Column is the text of each cell of the column, from the first row to the sheet's last filled one.
func (w Workbook) Column(sheet, column string) []string {
	w.t.Helper()
	columns, err := w.file.GetCols(sheet, excelize.Options{RawCellValue: true})
	number, _ := excelize.ColumnNameToNumber(column)
	if err != nil || number > len(columns) {
		w.t.Fatalf("%s has no column %s: %v", sheet, column, err)
	}
	return columns[number-1]
}

// Choices is the list the cells from cell down choose from, as their validation names it, and whether one may stay empty; "" when they take any
// value.
func (w Workbook) Choices(sheet, cell string) (string, bool) {
	w.t.Helper()
	validations, err := w.file.GetDataValidations(sheet)
	if err != nil {
		w.t.Fatalf("%s: %v", sheet, err)
	}
	for _, validation := range validations {
		if first, _, _ := strings.Cut(validation.Sqref, ":"); first == cell {
			return validation.Formula1, validation.AllowBlank
		}
	}
	return "", false
}
