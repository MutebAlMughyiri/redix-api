// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// vatOfTheQuarter is the VAT statement's workbook of the quarter the tests stand in, and vatSheet its one sheet.
const (
	vatOfTheQuarter = "/vat-statement/xlsx?from=2026-10-01&to=2026-12-31"
	vatSheet        = "ضريبة الربع الرابع 2026"
)

// bought is an approved purchase of amount on the item's table from «شركة النخيل», with what extra adds; its id.
func (a project) bought(amount float64, extra map[string]any) string {
	a.t.Helper()
	var supplier string
	if a.Database.Read.QueryRow("SELECT id FROM suppliers WHERE name = 'شركة النخيل'").Scan(&supplier) != nil {
		_, added := a.Ask("POST", a.path+"/suppliers", `{"name":"شركة النخيل","vatNumber":"325856719869553"}`, a.token)
		supplier = testapi.Field(added, "id").(string)
	}
	fields := map[string]any{"paymentMethodId": a.method, "supplierId": supplier}
	maps.Copy(fields, extra)
	id := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.entryBody(id, a.item, a.table, amount, true, fields), a.token); code != 201 {
		a.t.Fatalf("buying for %v: %d %v", amount, code, answer)
	}
	a.approve(id)
	return id
}

// issued issues the next periodic report, the database failing at each call first, and is its path.
func (a project) issued() string {
	a.t.Helper()
	code, report := a.AskEachCallFailing("POST", a.path+"/periodic-reports", ``, a.token)
	if code != 200 {
		a.t.Fatalf("issuing: %d %v", code, report)
	}
	return fmt.Sprintf("%s/periodic-reports/%v", a.path, testapi.Field(report, "number"))
}

// answered is what path answers the project's manager, the database failing at each call first.
func (a project) answered(path string) any {
	a.t.Helper()
	code, answer := a.AskEachCallFailing("GET", path, ``, a.token)
	if code != 200 {
		a.t.Fatalf("%s: %d %v", path, code, answer)
	}
	return answer
}

// figures is each of names' figures in answer.
func figures(answer any, names ...string) []any {
	var said []any
	for _, name := range names {
		said = append(said, testapi.Field(answer, name))
	}
	return said
}

// D18, AC-47.1, D19: the VAT workbook works the VAT and the amount before it out of every total at the rate the config value vatRatePercent holds,
// by live formulas totaled at the foot, whatever the party's VAT number.
func TestD18_AC47_1_D19_TheVatWorkbookWorksVatOutOfEachTotalAtTheConfiguredRate(t *testing.T) {
	a := approved(t, started)
	a.bought(115, nil)
	a.approve(a.sent(a.item, a.table, 230))
	book := a.Workbook(a.path+vatOfTheQuarter, a.token)
	if got := book.Row(vatSheet, 2); !slices.Equal(got, []string{"التاريخ", "اسم الشركة", "البيان", "الرقم الضريبي", "إجمالي قيمة الفاتورة", "الضريبة", "أصل المبلغ قبل الضريبة"}) {
		t.Errorf("the titles: %q", got)
	}
	if got := book.Row(vatSheet, 3)[:5]; !slices.Equal(got, []string{"46342", "شركة النخيل", "التسليح", "325856719869553", "115"}) {
		t.Errorf("the purchase: %q", got)
	}
	for cell, want := range map[string]string{"F3": "15", "G3": "100", "F4": "30", "G4": "200", "E5": "345", "F5": "45", "G5": "300", "F7": "45"} {
		if got := book.Value(vatSheet, cell); got != want || book.Formula(vatSheet, cell) == "" {
			t.Errorf("%s: %s by %q, want %s by a formula", cell, got, book.Formula(vatSheet, cell), want)
		}
	}
	a.Exec("UPDATE config_values SET value = '5' WHERE key = 'vatRatePercent'")
	if got := a.Workbook(a.path+vatOfTheQuarter, a.token).Formula(vatSheet, "F3"); got != "E3*5/(100+5)" {
		t.Errorf("at 5%%: %s", got)
	}
}

// redix-api #129: a purchase with no supplier is on the VAT statement with neither a party nor a VAT number.
func TestR129_APurchaseWithNoSupplierIsOnTheVatStatementWithNoPartyAndNoVatNumber(t *testing.T) {
	a := approved(t, started)
	a.approve(a.sent(a.item, a.table, 115))
	if got := a.Workbook(a.path+vatOfTheQuarter, a.token).Row(vatSheet, 3)[:5]; !slices.Equal(got, []string{"46342", "", "التسليح", "", "115"}) {
		t.Errorf("the row: %q", got)
	}
}

// AC-29.3: reports are numbered with no gaps, the list shows the newest first, the next says its number and what waits, and one not issued is not
// found.
func TestAC29_3_ReportsAreNumberedWithNoGapsAndTheNextSaysWhatWaits(t *testing.T) {
	a := approved(t, started)
	a.sent(a.item, a.table, 70)
	next := a.answered(a.path + "/periodic-reports/next")
	if waiting := figures(testapi.Field(next, "waiting"), "expensesCount", "expensesAmount", "revenueCount", "revenueAmount"); testapi.Field(next, "number") != 1.0 ||
		!slices.Equal(waiting, []any{1.0, 70.0, 0.0, 0.0}) {
		t.Errorf("the next: %v", next)
	}
	first, second := a.issued(), a.issued()
	if !strings.HasSuffix(first, "/1") || !strings.HasSuffix(second, "/2") {
		t.Errorf("issued %s and %s", first, second)
	}
	var reports []any
	for _, report := range a.answered(a.path + "/periodic-reports").([]any) {
		reports = append(reports, figures(report, "number", "expenses")...)
	}
	if !slices.Equal(reports, []any{2.0, 0.0, 1.0, 0.0}) {
		t.Errorf("the reports: %v", reports)
	}
	for _, file := range []string{"", "/pdf", "/xlsx"} {
		if code, _ := a.Ask("GET", a.path+"/periodic-reports/3"+file, ``, a.token); code != 404 {
			t.Errorf("a report not issued%s: %d", file, code)
		}
	}
}

// AC-29.2, BR-26, BR-09: an entry approved later leaves the report already issued as it was, and is new in the next, whose difference starts from
// the previous report's expenses.
func TestAC29_2_BR26_BR09_AnEntryApprovedLaterLeavesTheIssuedReportAndIsNewInTheNext(t *testing.T) {
	a := approved(t, started)
	a.bought(100, nil)
	first := a.issued()
	a.Clock.Advance(time.Minute)
	a.bought(40, nil)
	second := a.issued()
	for _, want := range []struct {
		path           string
		figures, isNew []any
	}{{first, []any{0.0, 100.0, 100.0, -100.0}, []any{true}}, {second, []any{100.0, 140.0, 40.0, -140.0}, []any{false, true}}} {
		report := a.answered(want.path)
		if got := figures(report, "previousExpenses", "expenses", "expensesDifference", "surplus"); !slices.Equal(got, want.figures) {
			t.Errorf("%s: %v, want %v", want.path, got, want.figures)
		}
		var isNew []any
		for _, row := range testapi.Field(testapi.Field(testapi.Field(report, "items").([]any)[0], "subgroups").([]any)[0], "rows").([]any) {
			isNew = append(isNew, testapi.Field(row, "isNew"))
		}
		if !slices.Equal(isNew, want.isNew) {
			t.Errorf("%s's rows are new: %v, want %v", want.path, isNew, want.isNew)
		}
	}
}

// BR-03, FR-34: a report's summary adds up as the statement does: the capital less the approved expenses is the surplus, the expenses are their
// categories', and what waits is in neither.
func TestBR03_FR34_AReportsSummaryAddsUpAsTheStatementDoes(t *testing.T) {
	a := approved(t, started)
	a.moved(a.partnerNamed("شريك", ""), 1000, false)
	a.bought(300, nil)
	a.sent(a.item, a.table, 5)
	report := a.answered(a.issued())
	if got := figures(report, "capital", "revenue", "expenses", "surplus", "surplusWithoutSales", "pendingCount", "pendingAmount"); !slices.Equal(got,
		[]any{1000.0, 1000.0, 300.0, 700.0, 700.0, 1.0, 5.0}) {
		t.Errorf("the figures: %v", got)
	}
	if got := categoryTotal(report, "الحديد"); got != 300.0 {
		t.Errorf("the category: %v", got)
	}
}

// AC-29.1, AC-45.2, FR-29: the issued report holds every figure as worked out by hand - the purchases less the credit note, each partner's share of
// the capital, the other revenue - in its summary and in its sheets, each figure of the summary reading its sheet.
func TestAC29_1_AC45_2_TheIssuedReportHoldsEveryFigureAsWorkedOutByHand(t *testing.T) {
	a := approved(t, started)
	_, _, credit := a.entryType()
	a.bought(1250.5, nil)
	a.bought(749.5, nil)
	a.bought(200, map[string]any{"columnValues": map[string]string{"entryType": credit}})
	item, table := a.itemOf(structure.OtherRevenue)
	a.approve(a.revenue(item, table, 300, ""))
	salem, khaled := a.partnerNamed("سالم", ""), a.partnerNamed("خالد", "")
	a.moved(salem, 6000, false)
	a.moved(khaled, 4000, false)
	a.moved(salem, 1000, true)
	path := a.issued()
	if got := figures(a.answered(path), "expenses", "capital", "otherRevenue", "revenue", "surplus"); !slices.Equal(got, []any{1800.0, 9000.0, 300.0, 9300.0, 7500.0}) {
		t.Errorf("the report: %v", got)
	}
	book := a.Workbook(path+"/xlsx", a.token)
	for label, want := range map[string]string{"رأس المال": "9000", "إيرادات أخرى": "300", "مجموع الايرادات": "9300", "مجموع المصروفات": "1800", "مصروفات التقرير الحالي": "1800",
		"فرق المصروفات": "1800", "الفائض بدون البيع": "7500", "الفائض\n( المبلغ المفروض بالحساب)": "7500"} {
		cell := book.Beside("الخلاصة", label)
		if got := book.Value("الخلاصة", cell); got != want || book.Formula("الخلاصة", cell) == "" {
			t.Errorf("%s, %s: %s by %q, want %s by a formula", label, cell, got, book.Formula("الخلاصة", cell), want)
		}
	}
	for cell, want := range map[string]string{"A1": "سالم", "G5": "5000", "A8": "خالد", "G11": "4000", "G14": "9000", "G15": "1"} {
		if got := book.Value("رأس المال", cell); got != want {
			t.Errorf("رأس المال %s: %s, want %s", cell, got, want)
		}
	}
	for cell, want := range map[string]string{"K3": "1250.5", "K4": "749.5", "K5": "-200", "K6": "1800"} {
		if got := book.Value("التسليح", cell); got != want {
			t.Errorf("التسليح %s: %s, want %s", cell, got, want)
		}
	}
}

// AC-46.1, redix-api #129: the workbook is laid out as the statement - the project, the report's number and its day, the account beside them, the
// revenue on the one side and the expenses on the other - and every total is live; a partner's movement names its «نوع الحركة».
func TestAC46_1_R129_TheWorkbookIsLaidOutAsTheStatementAndEveryTotalIsLive(t *testing.T) {
	a := approved(t, started)
	a.moved(a.partnerNamed("شريك", ""), 1000, false)
	a.bought(115, map[string]any{"description": "P1"})
	book := a.Workbook(a.issued()+"/xlsx", a.token)
	if got := book.Sheets(); !slices.Equal(got, []string{"الخلاصة", "رأس المال", "التسليح", "القوائم"}) {
		t.Errorf("the sheets: %q", got)
	}
	for cell, want := range map[string]string{"A1": "مشروع A", "B2": "1", "B3": "46342", "B5": "0", "A9": "ايرادات", "D9": "مصروفات", "D2": "حساب المؤسسة"} {
		if got := book.Value("الخلاصة", cell); got != want {
			t.Errorf("%s: %s, want %s", cell, got, want)
		}
	}
	for label, want := range map[string]string{"رأس المال": "'رأس المال'!G4", "فرق المصروفات": "B6-B5", "مجموع الايرادات": "SUM(B10:B13)",
		"مجموع المصروفات": "SUM(E10:E15)"} {
		cell := book.Beside("الخلاصة", label)
		if got := book.Formula("الخلاصة", cell); got != want {
			t.Errorf("%s, %s: %s, want %s", label, cell, got, want)
		}
	}
	if label, total := book.Value("الخلاصة", "D15"), book.Formula("الخلاصة", "E15"); label != "الحديد" || total != "'التسليح'!K4" {
		t.Errorf("the category: %s %s", label, total)
	}
	if got := book.Row("رأس المال", 3); !slices.Equal(got, []string{"1", "إضافة مبلغ", "", "46342", "حساب المؤسسة", "", "1000"}) {
		t.Errorf("the movement: %q", got)
	}
	if got := book.Row("التسليح", 3); got[1] != "P1" || book.Formula("التسليح", "K4") != "SUM(K3:K3)" {
		t.Errorf("the purchase: %q", got)
	}
}

// redix-app #119 D4: a credit note prints as a row of its own, its amount taken away, in the table its purchase prints in.
func TestApp119_D4_ACreditNotePrintsAsItsOwnMinusRowInTheStatementsFormat(t *testing.T) {
	a := approved(t, started)
	_, _, credit := a.entryType()
	a.bought(1150, nil)
	a.bought(320, map[string]any{"columnValues": map[string]string{"entryType": credit}})
	book := a.Workbook(a.issued()+"/xlsx", a.token)
	if got := book.Row("التسليح", 4); got[0] != "2" || got[6] != "مرتجع" || got[10] != "-320" || book.Value("التسليح", "K5") != "830" {
		t.Errorf("the credit note: %q, the total %s", got, book.Value("التسليح", "K5"))
	}
}

// Findings row 147: what waits is two figures, the expenses, and the revenue with the partners' money, a withdrawal taken away; the summary, the next
// report and the report as issued agree.
func TestRow147_WhatWaitsIsExpensesAndRevenueWithPartnersMoneyApartAndTheSummaryTheNextAndTheIssuedReportAgree(t *testing.T) {
	a := approved(t, started)
	a.waiting()
	want := []any{1.0, 5.0, 3.0, 270.0}
	for _, route := range []string{"/summary", "/periodic-reports/next"} {
		if got := figures(testapi.Field(a.answered(a.path+route), "waiting"), "expensesCount", "expensesAmount", "revenueCount", "revenueAmount"); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", route, got, want)
		}
	}
	if got := figures(a.answered(a.issued()), "pendingCount", "pendingAmount", "pendingRevenueCount", "pendingRevenueAmount"); !slices.Equal(got, want) {
		t.Errorf("the report: %v, want %v", got, want)
	}
}

// waiting is an expense of 5 and revenue of 270 waiting for approval: 300 a partner puts in, 100 they take out and 70 of other revenue.
func (a project) waiting() {
	a.t.Helper()
	partner := a.partnerNamed("شريك", "")
	a.moved(partner, 1000, false)
	a.sent(a.item, a.table, 5)
	a.movement(partner, 300, false, true, a.token)
	a.movement(partner, 100, true, true, a.token)
	item, table := a.itemOf(structure.OtherRevenue)
	a.revenue(item, table, 70, "")
}

// Findings row 147: the workbook shows the expenses that wait beside their difference and the revenue that waits under the surplus.
func TestRow147_TheWorkbookShowsWaitingExpensesBesideTheirDifferenceAndWaitingRevenueUnderTheSurplus(t *testing.T) {
	a := approved(t, started)
	a.waiting()
	book := a.Workbook(a.issued()+"/xlsx", a.token)
	if label, amount := book.Value("الخلاصة", "A8"), book.Value("الخلاصة", "B8"); label != "مصروفات بانتظار الاعتماد (1)" || amount != "5" {
		t.Errorf("the expenses that wait: %s %s", label, amount)
	}
	if label, amount := book.Value("الخلاصة", "A19"), book.Value("الخلاصة", "B19"); !strings.HasSuffix(label, "(3)") || amount != "270" {
		t.Errorf("the revenue that waits: %s %s", label, amount)
	}
}

// redix-api #129 R1, AC-33.1: a purchase table prints its item's columns in their order, each under its own name, its amount last and no bill number;
// a list's cell holds its choice and the file's says «فتح المرفق».
func TestR129_R1_AC33_1_APurchaseTablePrintsItsItemsColumnsInTheirOrderEachUnderItsOwnNameAndNoInvoiceNumber(t *testing.T) {
	a := approved(t, started)
	_, _, credit := a.entryType()
	a.bought(320, map[string]any{"description": "بلاط", "attachmentId": a.kept("invoice.pdf"), "columnValues": map[string]string{"entryType": credit,
		"unitPrice": "64", "quantity": "5"}})
	book := a.Workbook(a.path+"/reports/items/"+a.item+"/xlsx", a.token)
	for row, want := range map[int][]string{1: {"التسليح"}, 2: {"رقم القيد", "الوصف", "المورد", "التاريخ", "سعر الحبة", "العدد", "نوع القيد", "الحساب", "طريقة الدفع", "المرفق", "التكلفة"},
		3: {"1", "بلاط", "شركة النخيل", "46342", "64", "5", "مرتجع", "حساب المؤسسة", "شبكة", "فتح المرفق", "-320"}} {
		if got := book.Row("التسليح", row); !slices.Equal(got, want) {
			t.Errorf("row %d: %q, want %q", row, got, want)
		}
	}
}

// redix-api #129 R2: a table whose item has neither the unit price nor the quantity prints neither.
func TestR129_R2_ATableWithoutTheUnitPriceAndTheQuantityPrintsNeither(t *testing.T) {
	a := approved(t, started)
	for _, key := range []string{"unitPrice", "quantity"} {
		var column string
		if err := a.Database.Read.QueryRow("SELECT id FROM item_columns WHERE item_id = ? AND key = ?", a.item, key).Scan(&column); err != nil {
			t.Fatal(err)
		}
		if code, answer := a.Ask("DELETE", a.path+"/items/"+a.item+"/columns/"+column, ``, a.token); code != 200 {
			t.Fatalf("deleting %s: %d %v", key, code, answer)
		}
	}
	a.bought(115, nil)
	if got := a.Workbook(a.path+"/reports/items/"+a.item+"/xlsx", a.token).Row("التسليح", 2); !slices.Equal(got, []string{"رقم القيد", "الوصف", "المورد", "التاريخ", "نوع القيد",
		"الحساب", "طريقة الدفع", "المرفق", "التكلفة"}) {
		t.Errorf("the columns: %q", got)
	}
}

// AC-54.6: every row of an item's table shows its entry's number under «رقم القيد», and a draft, which holds the number between, is not there.
func TestAC54_6_EveryRowOfAnItemsTableShowsItsEntrysNumberUnderRaqmAlQaydAndADraftIsNotThere(t *testing.T) {
	a := approved(t, started)
	a.bought(50, nil)
	a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 70, false, ""), a.token)
	a.bought(100, nil)
	if got := a.Workbook(a.path+"/reports/items/"+a.item+"/xlsx", a.token).Column("التسليح", "A"); !slices.Equal(got, []string{"التسليح", "رقم القيد", "1", "3", "الاجمالي"}) {
		t.Errorf("the numbers: %q", got)
	}
}

// redix-api #129: every list cell chooses from its block on the hidden «القوائم», the signs beside the choices, the first column of
// رأس المال's tables, «نوع الحركة», too; an empty supplier is allowed and an empty account is not.
func TestR129_EveryListCellReadsItsBlockOnTheHiddenListsSheetTheSupplierLeftEmptyIfNone(t *testing.T) {
	a := approved(t, started)
	a.moved(a.partnerNamed("شريك", ""), 1000, false)
	a.bought(320, nil)
	book := a.Workbook(a.issued()+"/xlsx", a.token)
	titles := book.Column("القوائم", "A")
	for _, list := range []struct {
		sheet, cell, title string
		allowsBlank        bool
		signs              []string
	}{{"رأس المال", "B3", "نوع الحركة", true, []string{"إضافة مبلغ +", "سحب مبلغ −"}}, {"التسليح", "C3", "المورد", true, nil}, {"التسليح", "H3", "الحساب", false, nil},
		{"التسليح", "I3", "طريقة الدفع", true, nil}, {"التسليح", "G3", "نوع القيد", true, []string{"شراء +", "مرتجع −"}}} {
		first := slices.Index(titles, list.title) + 3
		source, allowsBlank := book.Choices(list.sheet, list.cell)
		if !strings.HasPrefix(source, fmt.Sprintf("'القوائم'!$A$%d:", first)) || allowsBlank != list.allowsBlank {
			t.Errorf("%s!%s chooses from %s, empty allowed %v; «%s» starts at %d", list.sheet, list.cell, source, allowsBlank, list.title, first)
		}
		for i, want := range list.signs {
			if got := strings.Join(book.Row("القوائم", first+i), " "); got != want {
				t.Errorf("«%s»'s choice: %s, want %s", list.title, got, want)
			}
		}
	}
}

// redix-api #131 D2: the report screens open for whoever holds SeeReports and for no one else.
func TestR131_D2_TheReportScreensOpenForWhoeverSeesReportsAndForNoOneElse(t *testing.T) {
	a := approved(t, started)
	a.bought(115, nil)
	a.issued()
	_, reader := a.member("B", "ReadProject", "SeeReports")
	_, other := a.member("C", "ReadProject", "RecordEntries", "MoveMoney")
	for _, route := range []string{"/periodic-reports", "/periodic-reports/next", "/periodic-reports/1", "/reports/items/" + a.item} {
		if code, _ := a.Ask("GET", a.path+route, ``, reader); code != 200 {
			t.Errorf("%s for whoever sees reports: %d", route, code)
		}
		if code, _ := a.Ask("GET", a.path+route, ``, other); code != 403 {
			t.Errorf("%s for anyone else: %d", route, code)
		}
	}
}

// redix-api #131 D2, FR-33, AC-33.1: issuing and every file need GenerateReports, which neither MoveMoney nor SeeReports stands for; every report
// comes as a PDF and as a workbook, and each route answers a failing database.
func TestR131_D2_FR33_AC33_1_IssuingAndEveryFileNeedGenerateReportsAndMoveMoneyNoLongerDoes(t *testing.T) {
	a := approved(t, started)
	a.bought(115, nil)
	payment, contract := a.contractPayment(100, a.kept("receipt.pdf"))
	a.approve(payment)
	a.issued()
	_, generator := a.member("B", "ReadProject", "GenerateReports")
	_, other := a.member("C", "ReadProject", "SeeReports", "MoveMoney")
	for route, begins := range map[string]string{"/periodic-reports/1/pdf": "%PDF", "/periodic-reports/1/xlsx": "PK", "/reports/items/" + a.item + "/pdf": "%PDF",
		"/reports/items/" + a.item + "/xlsx": "PK", "/reports/contracts/" + contract + "/pdf": "%PDF", "/reports/contracts/" + contract + "/xlsx": "PK", vatOfTheQuarter: "PK"} {
		if answered := a.EachCallFails("GET", a.path+route, ``, "Authorization", "Bearer "+generator); answered.Code != 200 || !strings.HasPrefix(answered.Body.String(), begins) {
			t.Errorf("%s for whoever generates reports: %d", route, answered.Code)
		}
		if code, _ := a.Ask("GET", a.path+route, ``, other); code != 403 {
			t.Errorf("%s for anyone else: %d", route, code)
		}
	}
	if code, _ := a.Ask("POST", a.path+"/periodic-reports", ``, other); code != 403 {
		t.Errorf("issuing for anyone else: %d", code)
	}
	if code, answer := a.Ask("POST", a.path+"/periodic-reports", ``, generator); code != 200 || testapi.Field(answer, "number") != 2.0 {
		t.Errorf("issuing for whoever generates reports: %d %v", code, answer)
	}
}

// BR-31, redix-api #131 D1, #106 R7: رأس المال's file holds only the partners its reader sees, its total theirs; the periodic report and its files, one document for
// everyone, are refused to whoever is unticked from a partner.
func TestBR31_R131_D1_ACapitalFileHoldsOnlyThePartnersItsReaderSees(t *testing.T) {
	a := approved(t, started)
	salem, khaled := a.partnerNamed("سالم", ""), a.partnerNamed("خالد", "")
	a.moved(salem, 300, false)
	a.moved(khaled, 100, false)
	a.issued()
	narrowed, token := a.member("B", "ReadProject", "SeeReports", "GenerateReports")
	if code, answer := a.Ask("POST", a.path+"/users/"+narrowed.String()+"/tables", `{"seen":false,"tableIds":["`+salem+`"]}`, a.token); code != 200 {
		t.Fatalf("unticking the partner: %d %v", code, answer)
	}
	for reader, want := range map[string][]bool{a.token: {true, true}, token: {false, true}} {
		book := a.Workbook(a.path+"/reports/items/"+a.capitalItem()+"/xlsx", reader)
		titles := book.Column("رأس المال", "A")
		if total := book.Value("رأس المال", "G4"); reader == token && total != "100" {
			t.Errorf("the total of the partners seen: %s", total)
		}
		if got := []bool{slices.Contains(titles, "سالم"), slices.Contains(titles, "خالد")}; !slices.Equal(got, want) {
			t.Errorf("the partners: %q", titles)
		}
	}
	for _, route := range []string{"/periodic-reports/1", "/periodic-reports/1/xlsx", "/periodic-reports/1/pdf"} {
		if code, _ := a.Ask("GET", a.path+route, ``, token); code != 403 {
			t.Errorf("%s for whoever is unticked from a partner: %d", route, code)
		}
	}
}
