// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"bytes"
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

// The workbooks' layout, each built from a report put together here and read back cell by cell with its
// formulas worked out.

// descriptionColumn is «الوصف», the first column of a table here, as of every table but رأس المال's (redix-api #129).
var descriptionColumn = entries.ReportColumn{Name: "الوصف", Holds: structure.Description, Choices: []entries.ReportChoice{}}

// purchaseColumns are five columns of a purchase table, as an item's own: the description, the date, the supplier, the unit price and the
// quantity.
var purchaseColumns = []entries.ReportColumn{descriptionColumn, {Name: "التاريخ", Holds: structure.EntryDate, IsRequired: true},
	{Name: "المورد", Holds: structure.Supplier, Choices: []entries.ReportChoice{{Name: "شركة النخيل"}}},
	{Name: "سعر الحبة", Holds: structure.Money}, {Name: "العدد", Holds: structure.Number}}

// dateColumns are the two columns revenue or a payment prints here: its description and its date.
var dateColumns = []entries.ReportColumn{descriptionColumn, {Name: "التاريخ", Holds: structure.EntryDate, IsRequired: true}}

func amountOf(amount float64) fixed.Number { return fixed.Number(math.Round(amount * 10000)) }

func countedOf(amount float64) fixed.Total { return fixed.Counted(amountOf(amount)) }

// row is a row of amount described as description in its first column, dated in its second, nothing in the others.
func row(amount float64, description string) entries.ReportRow {
	return entries.ReportRow{EntryID: uuid.New(), Date: moment.Date{Time: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}, Amount: amountOf(amount),
		Values: []string{description, "2026-09-01", "", "", ""}}
}

func newRow(amount float64, description string) entries.ReportRow {
	line := row(amount, description)
	line.IsNew = true
	return line
}

func outsideRow(amount float64) entries.ReportRow {
	line := row(amount, "")
	line.IsOutsideContract = true
	return line
}

func tableOfRows(name string, columns []entries.ReportColumn, amountName string, rows ...entries.ReportRow) entries.TableReport {
	table := entries.TableReport{ID: uuid.New(), Kind: structure.NamedTable, Name: name, Rows: rows, Columns: columns, AmountName: amountName}
	for _, line := range rows {
		table.Total = table.Total.Plus(fixed.Counted(line.Amount))
	}
	return table
}

func namedTable(name string, rows ...entries.ReportRow) entries.TableReport {
	return tableOfRows(name, purchaseColumns, "التكلفة", rows...)
}

func revenueTable(name string, rows ...entries.ReportRow) entries.TableReport {
	return tableOfRows(name, dateColumns, "المبلغ", rows...)
}

// payments is a contract's table (redix-api #193 R24), the rows paid against its value unless they are outside it.
func payments(contractor string, value float64, isOpen bool, rows ...entries.ReportRow) entries.TableReport {
	contract := tableOfRows(contractor, dateColumns, "الدفعة", rows...)
	contract.Kind, contract.Value, contract.IsOpenValue = structure.ContractTable, amountOf(value), isOpen
	return contract
}

// item is an item holding tables, one with no name taking the item's (redix-api #193 R30).
func item(name, category string, tables ...entries.TableReport) entries.ItemReport {
	report := entries.ItemReport{ItemID: uuid.New(), ItemName: name, CategoryName: category, Tables: tables}
	for at, table := range tables {
		tables[at].Name = cmp.Or(table.Name, name)
		report.Total = report.Total.Plus(table.Total)
	}
	return report
}

// capitalOf is رأس المال as any revenue sheet (redix-api #193 R33): a table for each one's money, its sheet giving each one's share.
func capitalOf(money ...struct {
	name   string
	amount float64
}) entries.ItemReport {
	var tables []entries.TableReport
	for _, one := range money {
		tables = append(tables, revenueTable(one.name, row(one.amount, "")))
	}
	capital := item("رأس المال", "رأس المال", tables...)
	capital.Type, capital.ShowsTablePercentages = structure.Revenue, true
	return capital
}

type tableMoney = struct {
	name   string
	amount float64
}

func category(name string, kind structure.ItemType, items ...entries.ItemReport) CategoryTotal {
	line := CategoryTotal{ID: uuid.New(), Name: name, Items: []ItemTotal{}}
	for _, one := range items {
		line.Items = append(line.Items, ItemTotal{ID: one.ItemID, Name: one.ItemName, Total: one.Total, Type: kind})
		line.Total = line.Total.Plus(one.Total)
	}
	return line
}

func reportOf(items ...entries.ItemReport) Snapshot {
	report := Snapshot{ProjectName: "مشروع A", Number: 1, IssuedAt: moment.Of(time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)), Items: items}
	for _, one := range items {
		report.Expenses = report.Expenses.Plus(one.Total)
	}
	return report
}

// opened is a workbook read back.
type opened struct {
	t    *testing.T
	file *excelize.File
}

func open(t *testing.T, content []byte, err error) opened {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return opened{t: t, file: file}
}

func itemWorkbook(t *testing.T, report entries.ItemReport) opened {
	content, err := workbookOf("مشروع A", report, nil)
	return open(t, content, err)
}

func periodicWorkbook(t *testing.T, report Snapshot) opened {
	content, err := periodicWorkbookOf(report, nil, waitingWords{expenses: "قيود بانتظار الاعتماد", revenue: "ايرادات بانتظار الاعتماد"}, zones.Riyadh)
	return open(t, content, err)
}

func (o opened) first() string { return o.file.GetSheetList()[0] }

// text is what the cell holds, as it was written.
func (o opened) text(sheet, cell string) string {
	value, err := o.file.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
	if err != nil {
		o.t.Fatal(err)
	}
	return value
}

// number is the cell's number, its formula worked out.
func (o opened) number(sheet, cell string) float64 {
	o.t.Helper()
	value := o.text(sheet, cell)
	if o.formula(sheet, cell) != "" {
		calculated, err := o.file.CalcCellValue(sheet, cell, excelize.Options{RawCellValue: true})
		if err != nil {
			o.t.Fatalf("%s!%s: %v", sheet, cell, err)
		}
		value = calculated
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil {
		o.t.Fatalf("%s!%s holds %q, not a number", sheet, cell, value)
	}
	return number
}

func (o opened) formula(sheet, cell string) string {
	formula, _ := o.file.GetCellFormula(sheet, cell)
	return formula
}

func (o opened) style(sheet, cell string) *excelize.Style {
	id, _ := o.file.GetCellStyle(sheet, cell)
	style, err := o.file.GetStyle(id)
	if err != nil {
		o.t.Fatal(err)
	}
	return style
}

func (o opened) fill(sheet, cell string) string {
	if colors := o.style(sheet, cell).Fill.Color; len(colors) > 0 {
		return strings.ToUpper(strings.TrimPrefix(colors[0], "FF"))
	}
	return ""
}

func (o opened) link(sheet, cell string) string {
	_, target, _ := o.file.GetCellHyperLink(sheet, cell)
	return target
}

// mergeOf is the merged range the cell belongs to; "" for none.
func (o opened) mergeOf(sheet, cell string) string {
	merges, _ := o.file.GetMergeCells(sheet)
	column, row, _ := excelize.CellNameToCoordinates(cell)
	for _, merge := range merges {
		left, top, _ := excelize.CellNameToCoordinates(merge.GetStartAxis())
		right, bottom, _ := excelize.CellNameToCoordinates(merge.GetEndAxis())
		if column >= left && column <= right && row >= top && row <= bottom {
			return merge.GetStartAxis() + ":" + merge.GetEndAxis()
		}
	}
	return ""
}

// find is the one cell of the sheet that holds text.
func (o opened) find(sheet, text string) string {
	o.t.Helper()
	rows, _ := o.file.GetRows(sheet)
	var found []string
	for row, cells := range rows {
		for column, value := range cells {
			if name, _ := excelize.CoordinatesToCellName(column+1, row+1); value == text && o.mergeOf(sheet, name) == "" {
				found = append(found, name)
			}
		}
	}
	if len(found) != 1 {
		o.t.Fatalf("%s holds %q in %v", sheet, text, found)
	}
	return found[0]
}

func (o opened) holds(sheet string, wanted func(string) bool) bool {
	rows, _ := o.file.GetRows(sheet)
	return slices.ContainsFunc(rows, func(cells []string) bool { return slices.ContainsFunc(cells, wanted) })
}

func (o opened) want(got, want any, what string) {
	o.t.Helper()
	if got != want {
		o.t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func TestAC_46_2_R32_AContractsTotalItsValueAndWhatRemainsAreLinesUnderItsTableInThisOrder(t *testing.T) {
	paint := item("بويه", "التشطيب", namedTable("", newRow(100, "P1")),
		payments("مؤسسة الدهان", 1000, false, row(400, ""), outsideRow(100), row(100, "")))
	book := itemWorkbook(t, paint)
	sheet := book.first()
	book.want(book.text(sheet, "A1"), "بويه", "A1")
	book.want(book.text(sheet, "A4"), "الاجمالي", "A4")
	book.want(book.number(sheet, "G4"), 100.0, "G4")
	book.want(book.fill(sheet, "B3"), "B6D7A8", "a new row is green")
	book.want(book.text(sheet, "A6"), "دفعات مؤسسة الدهان", "A6")
	book.want(book.mergeOf(sheet, "G6"), "A6:G6", "the title row holds only the title")
	book.want(book.text(sheet, "G7"), "الدفعة", "G7")
	book.want(book.number(sheet, "G8"), 400.0, "G8")
	book.want(book.text(sheet, "A11"), "الاجمالي", "A11")
	book.want(book.number(sheet, "G11"), 600.0, "G11")
	book.want(book.text(sheet, "A12"), "قيمة العقد", "A12")
	book.want(book.number(sheet, "G12"), 1000.0, "G12")
	book.want(book.text(sheet, "A13"), "المبلغ المتبقي", "A13")
	book.want(book.number(sheet, "G13"), 500.0, "what remains leaves out the payment outside the contract")
	book.want(book.text(sheet, "A15"), "اجمالي الكل", "A15")
	book.want(book.number(sheet, "G15"), 700.0, "G15")
}

func TestAC_46_2_R32_AContractOfOpenValueShowsOnlyItsTotal(t *testing.T) {
	guard := item("الحراسة", "العظم", payments("الحارس", 0, true, row(200, "")))
	book := itemWorkbook(t, guard)
	sheet := book.first()
	book.want(book.text(sheet, "A4"), "الاجمالي", "A4")
	book.want(book.number(sheet, "D4"), 200.0, "D4")
	if book.holds(sheet, func(text string) bool { return text == "المبلغ المتبقي" || text == "قيمة العقد" }) {
		t.Error("a contract of open value shows a value or what remains")
	}
}

func TestAC_46_3_ItemsOfOneNameInTwoCategoriesEachNameTheirCategoryOnTheirSheet(t *testing.T) {
	book := periodicWorkbook(t, reportOf(item("السباكة", "العظم", namedTable("", row(100, "P1"))), item("السباكة", "التشطيب", namedTable("", row(100, "P2")))))
	sheets := book.file.GetSheetList()
	book.want(strings.Join(sheets[1:3], "|"), "السباكة · العظم|السباكة · التشطيب", "the sheets")
}

func TestAC_46_7_UC_109_TheRevenueSideIsEachRevenueCategoryInTheStructuresOrderRasAlMalFirstEachOnItsOwnSheet(t *testing.T) {
	capital := capitalOf(tableMoney{"سالم", 500})
	refunds := item("استرجاع الضرائب", "استرجاع ضرائب", revenueTable("", row(200, ""), newRow(100, "")))
	refunds.Type = structure.Revenue
	sales := item("البيع", "فلوس البيع المودعة بالحساب", revenueTable("", row(1000, "S-1")))
	sales.Type = structure.Revenue
	report := reportOf(capital, refunds, sales)
	report.RevenueCategories = []CategoryTotal{category("رأس المال", structure.Revenue, capital), category("استرجاع ضرائب", structure.Revenue, refunds),
		category("فلوس البيع المودعة بالحساب", structure.Revenue, sales), category("إيجارات", structure.Revenue)}
	book := periodicWorkbook(t, report)
	book.want(book.text("استرجاع الضرائب", "D2"), "المبلغ", "the refunds' amount")
	book.want(book.number("استرجاع الضرائب", "D5"), 300.0, "the refunds' total")
	book.want(book.fill("استرجاع الضرائب", "B4"), "B6D7A8", "a new refund is green")
	book.want(book.text(summaryName, "A10"), "رأس المال", "A10")
	book.want(book.formula(summaryName, "B10"), "'رأس المال'!D4", "B10")
	book.want(book.number(summaryName, "B10"), 500.0, "B10")
	book.want(book.text(summaryName, "A11"), "استرجاع ضرائب", "A11")
	book.want(book.formula(summaryName, "B11"), "'استرجاع الضرائب'!D5", "B11")
	book.want(book.number(summaryName, "B11"), 300.0, "B11")
	book.want(book.text(summaryName, "A12"), "فلوس البيع المودعة بالحساب", "A12")
	book.want(book.text(summaryName, "A13"), "إيجارات", "A13")
	book.want(book.text(summaryName, "A14"), "مجموع الايرادات", "A14")
	book.want(book.number(summaryName, "B14"), 1800.0, "B14")
	book.want(book.text(summaryName, "A16"), "الفائض\n( المبلغ المفروض بالحساب)", "A16")
	book.want(book.number(summaryName, "B16"), 1800.0, "B16")
}

func TestR129_TheSheetsFollowTheSummarysReadingOrderAndTheHiddenListsSheetIsLast(t *testing.T) {
	capital := capitalOf(tableMoney{"سالم", 500})
	fees := item("الرسوم", "الرسوم والفواتير", namedTable("", row(100, "R1")))
	tiles := item("بلاط", "تكلفة التشطيب", namedTable("", row(30, "B1")))
	paint := item("بوية", "تكلفة التشطيب", namedTable("", row(20, "P1")))
	report := reportOf(paint, fees, capital, tiles)
	report.RevenueCategories = []CategoryTotal{category("رأس المال", structure.Revenue, capital)}
	report.Categories = []CategoryTotal{category("الرسوم والفواتير", structure.Expenses, fees), category("تكلفة التشطيب", structure.Expenses, tiles, paint)}
	book := periodicWorkbook(t, report)
	book.want(strings.Join(book.file.GetSheetList(), "|"), "الخلاصة|رأس المال|الرسوم|بلاط|بوية|القوائم", "the sheets")
	for _, sheet := range book.file.GetSheetList() {
		visible, _ := book.file.GetSheetVisible(sheet)
		book.want(visible, sheet != "القوائم", sheet+" shows")
	}
}

func TestR129_EachSummaryLinesNameOpensItsSheetAndEachSheetLinksBackOutsideWhatPrints(t *testing.T) {
	fees := item("الرسوم", "الرسوم والفواتير", namedTable("", row(100, "R1")))
	tiles := item("بلاط", "تكلفة التشطيب", namedTable("", row(30, "B1")))
	paint := item("بوية", "تكلفة التشطيب", namedTable("", row(20, "P1")))
	report := reportOf(fees, tiles, paint)
	report.Categories = []CategoryTotal{category("الرسوم والفواتير", structure.Expenses, fees), category("تكلفة التشطيب", structure.Expenses, tiles, paint)}
	book := periodicWorkbook(t, report)
	book.want(book.text(summaryName, "D10"), "الرسوم والفواتير", "D10")
	book.want(book.link(summaryName, "D10"), "'الرسوم'!A1", "a category of one item opens its sheet")
	book.want(book.link(summaryName, "D11"), "'بلاط'!A1", "a category of more items opens the first of its sheets (D27)")
	book.want(book.text("الرسوم", "I1"), "← الخلاصة", "the way back")
	book.want(book.link("الرسوم", "I1"), "'الخلاصة'!A1", "the way back opens the summary")
	book.want(printAreaOf(book, "الرسوم"), "'الرسوم'!$A$1:$G$4", "what prints")
}

func printAreaOf(book opened, sheet string) string {
	for _, name := range book.file.GetDefinedName() {
		if name.Name == "_xlnm.Print_Area" && name.Scope == sheet {
			return name.RefersTo
		}
	}
	return ""
}

func TestR129_EverySheetPrintsOnA4OneWideWithTheProjectAndReportNumberAtItsFootAndAcrossThePageFromEightColumns(t *testing.T) {
	wide := append(slices.Clone(purchaseColumns), entries.ReportColumn{Name: "الحساب", Holds: structure.Account, IsRequired: true,
		Choices: []entries.ReportChoice{{Name: "حساب المؤسسة"}}})
	narrow := item("الرسوم", "الرسوم والفواتير", namedTable("", row(100, "R1")))
	line := row(30, "B1")
	line.Values = []string{"B1", "2026-09-01", "", "", "", "حساب المؤسسة"}
	broadTable := namedTable("", line)
	broadTable.Columns = wide
	broad := item("بلاط", "التشطيب", broadTable)
	book := periodicWorkbook(t, reportOf(narrow, broad))
	for _, sheet := range book.file.GetSheetList() {
		layout, err := book.file.GetPageLayout(sheet)
		if err != nil || *layout.Size != 9 || *layout.FitToWidth != 1 || *layout.FitToHeight != 0 {
			t.Errorf("%s does not print on A4 one page wide: %+v %v", sheet, layout, err)
		}
		footer, _ := book.file.GetHeaderFooter(sheet)
		book.want(footer.OddFooter, "&L&A&C&P / &N&Rمشروع A · التقرير 1", sheet+"'s foot")
	}
	portrait, _ := book.file.GetPageLayout("الرسوم")
	landscape, _ := book.file.GetPageLayout("بلاط")
	book.want(*portrait.Orientation, "portrait", "a table of seven columns")
	book.want(*landscape.Orientation, "landscape", "a table of eight columns")
	book.want(printAreaOf(book, "الرسوم"), "'الرسوم'!$A$1:$G$4", "what prints")
}

func TestAC_46_5_ASheetOfOneTableHasNoGrandTotalNorPercentageAndTheSummaryPointsAtItsTotal(t *testing.T) {
	iron := item("حديد", "العظم", namedTable("", row(300, "H1")))
	iron.ShowsTablePercentages = true
	report := reportOf(iron)
	report.Categories = []CategoryTotal{category("الحديد", structure.Expenses, iron)}
	book := periodicWorkbook(t, report)
	if book.holds("حديد", func(text string) bool {
		return text == "اجمالي الكل" || text == "النسبة" || text == "نسبة الكل"
	}) {
		t.Error("a sheet of one table has a grand total or a percentage")
	}
	book.want(book.formula(summaryName, "E10"), "'حديد'!G4", "E10")
	book.want(book.number(summaryName, "E10"), 300.0, "E10")
}

func TestAC_46_6_R193_R33_RasAlMalIsASheetAsAnyOtherEachTablesShareUnderItsTotalAndTheWholeUnderThem(t *testing.T) {
	capital := capitalOf(tableMoney{"سالم", 150}, tableMoney{"خالد", 50})
	report := reportOf(capital)
	report.RevenueCategories = []CategoryTotal{category("رأس المال", structure.Revenue, capital)}
	book := periodicWorkbook(t, report)
	const sheet = "رأس المال"
	book.want(book.text(sheet, "A1"), "سالم", "A1")
	book.want(book.text(sheet, "A4"), "الاجمالي", "A4")
	book.want(book.number(sheet, "D4"), 150.0, "D4")
	book.want(book.text(sheet, "A5"), "النسبة", "A5")
	book.want(book.number(sheet, "D5"), 0.75, "D5")
	book.want(book.text(sheet, "A7"), "خالد", "A7")
	book.want(book.number(sheet, "D11"), 0.25, "D11")
	book.want(book.text(sheet, "A13"), "اجمالي الكل", "A13")
	book.want(book.number(sheet, "D13"), 200.0, "D13")
	book.want(book.text(sheet, "A14"), "نسبة الكل", "A14")
	book.want(book.number(sheet, "D14"), 1.0, "D14")
	book.want(book.formula(summaryName, "B10"), "'رأس المال'!D13", "B10")
}

func TestAC_46_8_R30_EachTableIsTitledWithItsNameAndOneWithoutANameWithTheItems(t *testing.T) {
	book := itemWorkbook(t, item("بلاط", "التشطيب", namedTable("", row(100, "B1")), namedTable("الفلة الجنوبية", row(50, "B2"))))
	sheet := book.first()
	book.want(book.text(sheet, "A1"), "بلاط", "A1")
	book.want(book.text(sheet, "A6"), "الفلة الجنوبية", "A6")
	book.want(book.text(sheet, "A11"), "اجمالي الكل", "A11")
	book.want(book.number(sheet, "G11"), 150.0, "G11")
}

func TestAC_46_8_TheSheetPrintsTheItemsTablesInTheOrderTheyWerePutIn(t *testing.T) {
	book := itemWorkbook(t, item("الحفر", "العظم", payments("مقاول الحفر", 0, true, row(200, "")), namedTable("", row(100, "H1"))))
	book.want(book.text(book.first(), "A1"), "دفعات مقاول الحفر", "A1")
	book.want(book.text(book.first(), "A6"), "الحفر", "A6")
}

func TestAC_46_9_AnItemThatChoosesPercentagesShowsEachTablesShareUnderItsTotalAndTheWholeUnderTheGrandTotal(t *testing.T) {
	tiles := item("بلاط", "التشطيب", namedTable("", row(300, "B1")), namedTable("الفلة الجنوبية", row(100, "B2")))
	tiles.ShowsTablePercentages = true
	book := itemWorkbook(t, tiles)
	sheet := book.first()
	book.want(book.text(sheet, "A5"), "النسبة", "A5")
	book.want(book.number(sheet, "G5"), 0.75, "G5")
	book.want(book.text(sheet, "A11"), "النسبة", "A11")
	book.want(book.number(sheet, "G11"), 0.25, "G11")
	book.want(book.text(sheet, "A13"), "اجمالي الكل", "A13")
	book.want(book.number(sheet, "G13"), 400.0, "G13")
	book.want(book.text(sheet, "A14"), "نسبة الكل", "A14")
	book.want(book.number(sheet, "G14"), 1.0, "G14")
}

func TestAC_46_10_R25_AMainCategoryIsOneLineWithItsTotalItsSheetsNotListedAndASheetStandingAloneIsItsOwnLine(t *testing.T) {
	fees := item("الرسوم", "الرسوم والفواتير", namedTable("", row(100, "R1")), namedTable("التأمين", row(20, "R2")))
	tiles := item("بلاط", "تكلفة التشطيب", namedTable("", row(30, "B1")))
	paint := item("بوية", "تكلفة التشطيب", namedTable("", row(20, "P1")))
	empty := item("ستائر", "تكلفة التشطيب")
	report := reportOf(fees, tiles, paint)
	report.Categories = []CategoryTotal{category("الرسوم والفواتير", structure.Expenses, fees), category("تكلفة التشطيب", structure.Expenses, empty, tiles, paint),
		category("ستائر المعرض", structure.Expenses, empty)}
	book := periodicWorkbook(t, report)
	book.want(book.formula(summaryName, "E10"), "'الرسوم'!G11", "E10")
	book.want(book.number(summaryName, "E10"), 120.0, "E10")
	book.want(book.text(summaryName, "D11"), "تكلفة التشطيب", "D11")
	book.want(book.formula(summaryName, "E11"), "'بلاط'!G4+'بوية'!G4", "the category's sheets, one that holds nothing left out")
	book.want(book.number(summaryName, "E11"), 50.0, "E11")
	book.want(book.number(summaryName, "E12"), 0.0, "a category whose sheets hold nothing")
	book.want(book.link(summaryName, "D12"), "", "a category whose sheets hold nothing opens none")
	for _, hidden := range []string{"بلاط", "بوية", "ستائر"} {
		if book.holds(summaryName, func(text string) bool {
			return strings.Contains(text, hidden) && text != "ستائر المعرض" || strings.HasPrefix(text, "تفاصيل")
		}) {
			t.Errorf("the summary lists %s, a sheet of a main category", hidden)
		}
	}
}

func TestAC_46_11_EveryColumnFitsItsContentAndTextPastFortyFiveCharactersWraps(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("دفعات المكتب الهندسي ", 6))
	line := entries.ReportRow{EntryID: uuid.New(), Date: moment.Date{Time: time.Date(2025, 7, 5, 0, 0, 0, 0, time.UTC)}, Amount: amountOf(500000),
		Values: []string{long, "2025-07-05", "", "", ""}}
	content, err := workbookOf("مشروع A", item("الرسوم", "الرسوم والفواتير", namedTable("", line)), nil)
	book := open(t, content, err)
	sheet := book.first()
	width, _ := book.file.GetColWidth(sheet, "B")
	book.want(width, 45.0, "a long text's column")
	book.want(book.style(sheet, "B3").Alignment.WrapText, true, "a long text wraps")
	dateWidth, _ := book.file.GetColWidth(sheet, "C")
	amountWidth, _ := book.file.GetColWidth(sheet, "G")
	if dateWidth < 10 || amountWidth < 10 {
		t.Errorf("a date and an amount show whole: %v, %v", dateWidth, amountWidth)
	}
	if strings.Contains(string(content), "customHeight") {
		t.Error("a row keeps a height of its own")
	}
}

func TestAC_54_6_G6_TheWorkbookShowsTheNumberAndAReportIssuedBeforeEntriesHadOneLeavesItEmpty(t *testing.T) {
	numbered := row(100, "بلاط")
	numbered.Number = 312
	book := itemWorkbook(t, item("البلاط", "التشطيب", namedTable("", numbered, row(50, "حديد"))))
	sheet := book.first()
	book.want(book.text(sheet, "A2"), "رقم القيد", "A2")
	book.want(book.number(sheet, "A3"), 312.0, "A3")
	book.want(book.text(sheet, "A4"), "", "a row of a report issued before entries had a number shows none")
}

func TestRow267_TheVatWorkbookIsInExcelsOwnLookCalibri11WithNoPageSetup(t *testing.T) {
	quarter := entries.VatQuarter{Start: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		Purchases: []entries.VatRow{{Date: moment.Date{Time: time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)}, Party: "شركة النخيل", VatNumber: "300000000000003",
			Description: "حديد", Total: amountOf(115)}}}
	content, err := vatWorkbookOf([]entries.VatQuarter{quarter}, "15")
	book := open(t, content, err)
	sheet := book.first()
	if font := book.style(sheet, "A1").Font; font.Family != "Calibri" || font.Size != 11 {
		t.Errorf("the VAT workbook's font is %s %v", font.Family, font.Size)
	}
	if props, _ := book.file.GetSheetProps(sheet); props.FitToPage != nil && *props.FitToPage {
		t.Error("the VAT workbook is fitted to a page")
	}
}
