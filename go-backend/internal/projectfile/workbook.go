// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

// A project workbook is the project file written as sheets (redix-api #199): it is read into the same file and brought in by the same Importer.Import, so
// it holds no rule of its own. Every sheet is one list of the file, a header row of the translations' Arabic words, then one row per member; a list
// inside a part is one row per member, its part's names repeated. A yes is «نعم», empty is no. Sheets the layout does not name are ignored.

// arabic is every word in Arabic by its key: a workbook's sheets, headers and values are written in it, whatever the app's language (R9, D6).
type arabic map[string]string

// sheet is the name of the sheet laid out as at.
func (says arabic) sheet(at layout) string { return says["projectWorkbook.sheet."+at.name] }

// header is the header of the column key names.
func (says arabic) header(key string) string { return says["projectWorkbook."+key] }

// layout is a sheet of a project workbook: the key of its name, and of each of its headers in order.
type layout struct {
	name    string
	headers []string
}

// The sheets of a project workbook (R3): «البنود», the only one required, names every line, item and table, a row for each column a table ticks;
// every other is one list of the file.
var (
	itemsSheet = layout{"items", []string{"category", "isRevenue", "categoryDisabled", "item", "side", "itemDisabled", "table", "kind",
		"contractAmount", "capitalTable", "column", "isRequired", "sheet"}}
	columnsSheet   = layout{"columns", []string{"column", "holds", "showInReports", "choice", "choiceDisabled"}}
	accountsSheet  = layout{"accounts", []string{"account", "accountType", "disabled", "actualBalance"}}
	methodsSheet   = layout{"paymentMethods", []string{"paymentMethod", "methodDisabled", "paysFrom"}}
	suppliersSheet = layout{"suppliers", []string{"supplier", "vatNumber", "mobile", "disabled"}}
	reportSheet    = layout{"report", []string{"reportNumber", "date", "time"}}
)

// numberHeader heads a table's sheet's first column, where each row's «#» is written and read.
const numberHeader = "#"
