// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// paid records a payment of amount on contract, sent for approval when submit, with what extra adds; its id and what the API answered.
func (a project) paid(contract string, amount float64, submit bool, extra map[string]any) (string, any) {
	a.t.Helper()
	id := uuid.NewString()
	code, answer := a.Ask("POST", a.path+"/entries", a.paymentBody(id, contract, amount, submit, extra), a.token)
	if code != 201 {
		a.t.Fatalf("paying %v: %d %v", amount, code, answer)
	}
	return id, answer
}

// stands fails the test unless answer says the contract's paid, pending, remaining and overrun so; remaining is its name in answer.
func (a project) stands(answer any, remaining string, want ...any) {
	a.t.Helper()
	if got := figures(answer, "paid", "pending", remaining, "isOverrun"); !slices.Equal(got, want) {
		a.t.Errorf("the contract stands at %v, want %v", got, want)
	}
}

// contract is the contract id as Contracts lists it.
func (a project) contract(id string) any {
	a.t.Helper()
	_, contracts := a.Ask("GET", a.path+"/contracts", ``, a.token)
	at := slices.IndexFunc(contracts.([]any), func(contract any) bool { return testapi.Field(contract, "id") == id })
	if at < 0 {
		a.t.Fatalf("%s is not listed", id)
	}
	return contracts.([]any)[at]
}

// itemReport is the item's report, and its one contract there.
func (a project) itemReport() (any, any) {
	a.t.Helper()
	code, report := a.Ask("GET", a.path+"/reports/items/"+a.item, ``, a.token)
	if code != 200 || len(testapi.Field(report, "contracts").([]any)) != 1 {
		a.t.Fatalf("the item's report: %d %v", code, report)
	}
	return report, testapi.Field(report, "contracts").([]any)[0]
}

// AC-07.1, BR-10, FR-12, FR-21: a payment waits beside what is paid until it is approved; a 34,000 contract paid 30,000 leaves 4,000, and 5,000 more is
// saved with an alert, leaving (1,000). The alert while entering counts what waits, so two payments waiting cannot overrun it unseen.
func TestAC07_1_BR10_FR12_FR21_APaymentIsPaidOnceApprovedAndOneThatOverrunsIsSavedWithAnAlertCountingWhatWaits(t *testing.T) {
	a := approved(t, started)
	contract, first := a.contractOf("مؤسسة الإتقان", 34000), uuid.NewString()
	code, answer := a.AskEachCallFailing("POST", a.path+"/entries", a.paymentBody(first, contract, 30000, true, nil), a.token)
	if code != 201 {
		t.Fatalf("paying: %d %v", code, answer)
	}
	a.stands(answer, "remainingAfter", 0.0, 0.0, 4000.0, false)
	a.stands(a.contract(contract), "remaining", 0.0, 30000.0, 34000.0, false)
	_, answer = a.paid(contract, 5000, false, nil)
	a.stands(answer, "remainingAfter", 0.0, 30000.0, -1000.0, true)
	a.approve(first)
	a.stands(a.contract(contract), "remaining", 30000.0, 0.0, 4000.0, false)
	second, answer := a.paid(contract, 5000, true, nil)
	a.stands(answer, "remainingAfter", 30000.0, 0.0, -1000.0, true)
	a.approve(second)
	a.stands(a.contract(contract), "remaining", 35000.0, 0.0, -1000.0, true)
	if got := a.Count(`SELECT count(*) FROM history WHERE record_id = ? AND (table_name = 'Entries' AND action = 'Submit' OR table_name = 'ContractorPaymentDetails'
		AND action = 'Create')`, first); got != 2 {
		t.Errorf("the payment and its contract are in the history on %d lines, want 2", got)
	}
}

// BR-10: a draft and a rejected payment count for nothing.
func TestBR10_ADraftAndARejectedPaymentCountForNothing(t *testing.T) {
	a := approved(t, started)
	contract := a.contractOf("مؤسسة الإتقان", 34000)
	a.paid(contract, 5000, false, nil)
	rejected, _ := a.paid(contract, 7000, true, nil)
	if code, answer := a.Ask("POST", a.path+"/entries/"+rejected+"/reject", `{"reason":"المبلغ"}`, a.token); code != 200 {
		t.Fatalf("rejecting: %d %v", code, answer)
	}
	a.stands(a.contract(contract), "remaining", 0.0, 0.0, 34000.0, false)
}

// AC-07.2, AC-31.1: an open-value contract only adds up, with nothing remaining and no alert, in the item's report too, which leaves a valued contract
// its value less what was paid.
func TestAC07_2_AC31_1_AnOpenValueContractAddsUpWithNothingRemainingAndAValuedOneLeavesItsValueLessWhatWasPaid(t *testing.T) {
	a := approved(t, started)
	open := a.contractOf("مؤسسة الإتقان", 0)
	first, _ := a.paid(open, 12000, true, nil)
	a.approve(first)
	_, answer := a.paid(open, 5000, false, nil)
	a.stands(answer, "remainingAfter", 12000.0, 0.0, 0.0, false)
	a.stands(a.contract(open), "remaining", 12000.0, 0.0, 0.0, false)
	if _, reported := a.itemReport(); !slices.Equal(figures(reported, "paid", "remaining", "isOverrun"), []any{12000.0, 0.0, false}) {
		t.Errorf("the open-value contract: %v", reported)
	}
	other := a.another()
	payment, _ := other.paid(other.contractOf("مؤسسة الإتقان", 10000), 4000, true, nil)
	other.approve(payment)
	if _, reported := other.itemReport(); !slices.Equal(figures(reported, "value", "paid", "remaining", "isOverrun"), []any{10000.0, 4000.0, 6000.0, false}) {
		t.Errorf("the valued contract: %v", reported)
	}
}

// AC-14.1, redix-api #96 D14: a deduction takes from what was paid on the contract and from the item's total, and says why.
func TestAC14_1_D14_ADeductionTakesFromThePaidAndTheItemsTotalAndSaysWhyInItsNotes(t *testing.T) {
	a := approved(t, started)
	contract := a.contractOf("مؤسسة الإتقان", 34000)
	payment, _ := a.paid(contract, 1000, true, nil)
	a.refused("POST", a.path+"/entries", a.paymentBody(uuid.NewString(), contract, -136, true, nil), a.token, 400, "deductionNeedsDescription")
	deduction, answer := a.paid(contract, -136, true, map[string]any{"description": "خصم من المبلط"})
	a.stands(answer, "remainingAfter", 0.0, 1000.0, 33136.0, false)
	a.approve(payment, deduction)
	a.stands(a.contract(contract), "remaining", 864.0, 0.0, 33136.0, false)
	if report, _ := a.itemReport(); testapi.Field(report, "total") != 864.0 {
		t.Errorf("the item's total: %v", report)
	}
}

// AC-13.1, redix-api #129 R1: a payment outside the contract enters the item's total and leaves the remaining alone; the report's and the files' table
// prints each payment's place in the contract, and no column only a purchase has.
func TestAC13_1_R129_R1_APaymentOutsideTheContractEntersTheItemsTotalLeavesTheRemainingAndPrintsItsPlace(t *testing.T) {
	a := approved(t, started)
	contract := a.contractOf("مؤسسة الإتقان", 34000)
	inside, _ := a.paid(contract, 1000, true, nil)
	outside, answer := a.paid(contract, 2000, true, map[string]any{"isOutsideContract": true})
	a.stands(answer, "remainingAfter", 0.0, 1000.0, 33000.0, false)
	a.approve(inside, outside)
	a.stands(a.contract(contract), "remaining", 1000.0, 0.0, 33000.0, false)
	report, reported := a.itemReport()
	if testapi.Field(report, "total") != 3000.0 || !slices.Equal(figures(reported, "paid", "paymentsTotal"), []any{1000.0, 3000.0}) {
		t.Errorf("the item's report: %v", report)
	}
	book := a.Workbook(a.path+"/reports/items/"+a.item+"/xlsx", a.token)
	for row, want := range map[int][]string{1: {"دفعات مؤسسة الإتقان"}, 2: {"رقم القيد", "الوصف", "التاريخ", "الاتفاق", "الحساب", "طريقة الدفع", "المرفق", "الدفعة"},
		3: {"1", "", "46342", "داخل الاتفاق", "حساب المؤسسة", "شبكة", "", "1000"}, 4: {"2", "", "46342", "خارج الاتفاق", "حساب المؤسسة", "شبكة", "", "2000"}} {
		if got := book.Row("التسليح", row); !slices.Equal(got, want) {
			t.Errorf("row %d: %q, want %q", row, got, want)
		}
	}
}

// UC-027: editing a waiting payment counts it once, keeps the contract's other waiting payments and answers how the contract stands.
func TestUC027_EditingAWaitingPaymentCountsItOnceKeepsTheOthersAndAnswersOk(t *testing.T) {
	a := approved(t, started)
	contract := a.contractOf("مؤسسة الإتقان", 10000)
	first, _ := a.paid(contract, 3000, true, nil)
	a.paid(contract, 1000, true, nil)
	code, answer := a.Ask("PUT", a.path+"/entries/"+first, a.paymentBody(first, contract, 4000, true, nil), a.token)
	if code != 200 {
		t.Fatalf("editing: %d %v", code, answer)
	}
	a.stands(answer, "remainingAfter", 0.0, 1000.0, 5000.0, false)
	a.stands(a.contract(contract), "remaining", 0.0, 5000.0, 10000.0, false)
}

// UC-027, redix-api #96 R11, D16: a payment is kept under its item's general table, even when the item has named ones, and, as a receipt is optional,
// with no file; its receipt is linked as a receipt, and a file already on an entry is refused.
func TestUC027_R11_D16_APaymentGoesUnderItsItemsGeneralTableAndItsFileIfAnyIsAReceiptOfItsOwn(t *testing.T) {
	a := approved(t, started)
	contract := a.contractOf("مؤسسة الإتقان", 34000)
	if code, answer := a.Ask("POST", a.path+"/items/"+a.item+"/subgroups", `{"name":"الدور الأرضي"}`, a.token); code != 200 {
		t.Fatalf("the named table: %d %v", code, answer)
	}
	payment, _ := a.paid(contract, 3000, true, nil)
	if got := a.Count("SELECT count(*) FROM expense_details WHERE entry_id = ? AND item_id = ? AND subgroup_id = ?", payment, a.item, a.table); got != 1 {
		t.Error("the payment is not under its item's general table")
	}
	if got := a.rolesOf(payment); len(got) != 0 {
		t.Errorf("a payment with no receipt holds %v", got)
	}
	file := a.kept("receipt.pdf")
	withReceipt, _ := a.paid(contract, 3000, true, map[string]any{"attachmentId": file})
	if got := a.rolesOf(withReceipt); !slices.Equal(got, []string{"receipt"}) {
		t.Errorf("the file: %v", got)
	}
	a.refused("POST", a.path+"/entries", a.paymentBody(uuid.NewString(), contract, 3000, false, map[string]any{"attachmentId": file}), a.token, 409, "invoiceAlreadyAttached")
}

// AC-16.3: a payment sent again lands once and answers the entry.
func TestAC16_3_APaymentSentAgainLandsOnce(t *testing.T) {
	a := approved(t, started)
	contract := a.contractOf("مؤسسة الإتقان", 34000)
	payment, _ := a.paid(contract, 3000, false, nil)
	code, answer := a.Ask("POST", a.path+"/entries", a.paymentBody(payment, contract, 3000, false, nil), a.token)
	if code != 200 || !slices.Equal(figures(answer, "id", "number", "status"), []any{payment, 1.0, "draft"}) {
		t.Errorf("sent again: %d %v", code, answer)
	}
	if got := a.Count("SELECT count(*) FROM entries"); got != 1 {
		t.Errorf("%d entries", got)
	}
}

// UC-027, NFR-04, open question 4, BR-33, AC-38.1, AC-04.1: what cannot be kept is refused, saying why: the figures and the date typed, an empty id, an
// account the one entering may not charge, a contract disabled, of another project or of a disabled item, and any payment in a finished project.
func TestUC027_NFR04_AC38_1_AC04_1_APaymentThatCannotBeKeptIsRefusedSayingWhy(t *testing.T) {
	a := approved(t, started)
	contract := a.contractOf("مؤسسة الإتقان", 34000)
	route := a.path + "/entries"
	for _, typed := range []struct {
		id     string
		amount float64
		extra  map[string]any
		said   string
	}{{uuid.NewString(), 0, nil, "invalidAmount"}, {uuid.NewString(), 1.234, nil, "invalidAmount"}, {uuid.Nil.String(), 3000, nil, "invalidEntryId"},
		{uuid.NewString(), 3000, map[string]any{"description": strings.Repeat("م", 2001)}, "invalidDescription"},
		{uuid.NewString(), 3000, map[string]any{"date": "2026-10-31"}, "invalidDate"}, {uuid.NewString(), 3000, map[string]any{"date": "2026-11-18"}, "invalidDate"}} {
		a.refused("POST", route, a.paymentBody(typed.id, contract, typed.amount, false, typed.extra), a.token, 400, typed.said)
	}
	member, field := a.member("B", "ReadProject", "RecordEntries")
	a.refused("POST", route, a.paymentBody(uuid.NewString(), contract, 3000, false, nil), field, 400, "accountNotOffered")
	if code, answer := a.Ask("PUT", a.path+"/accounts/"+a.account, `{"name":"حساب المؤسسة","custodianId":"`+member.String()+`"}`, a.token); code != 200 {
		t.Fatalf("the custodian: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", route, a.paymentBody(uuid.NewString(), contract, 3000, false, nil), field); code != 201 {
		t.Errorf("from an account they hold: %d %v", code, answer)
	}
	another := a.another()
	a.refused("POST", another.path+"/entries", another.paymentBody(uuid.NewString(), contract, 3000, false, nil), a.token, 400, "unknownTable")
	for _, disabled := range []string{"/contracts/" + contract, "/items/" + a.item} {
		if code, answer := a.Ask("POST", a.path+disabled+"/disable", ``, a.token); code != 200 {
			t.Fatalf("disabling %s: %d %v", disabled, code, answer)
		}
		a.refused("POST", route, a.paymentBody(uuid.NewString(), contract, 3000, false, nil), a.token, 400, "unknownTable")
		if code, answer := a.Ask("POST", a.path+disabled+"/enable", ``, a.token); code != 200 {
			t.Fatalf("enabling %s: %d %v", disabled, code, answer)
		}
	}
	if code, answer := a.Ask("POST", a.path+"/close", ``, a.token); code != 200 {
		t.Fatalf("finishing: %d %v", code, answer)
	}
	a.refused("POST", route, a.paymentBody(uuid.NewString(), contract, 3000, false, nil), a.token, 409, "projectFinished")
}

// keysOf is the keys of the columns of set, in their order.
func (a project) keysOf(set string) []any {
	a.t.Helper()
	_, columns := a.Ask("GET", a.columns(set), ``, a.token)
	var keys []any
	for _, column := range columns.([]any) {
		keys = append(keys, testapi.Field(column, "key"))
	}
	return keys
}

// FR-41, FR-38, redix-api #129 R3: a payment is asked its item's required columns when sent, and nothing only a purchase has, a purchase nothing only a
// payment has; the tables Add entry offers name the columns each asks.
func TestFR41_R129_R3_APaymentIsAskedItsColumnsAndNothingOnlyAPurchaseHasAndAPurchaseNothingOnlyAPaymentHas(t *testing.T) {
	a := approved(t, started)
	contract := a.contractOf("مؤسسة الإتقان", 34000)
	for _, column := range []string{"سعر الحبة", "المورد"} {
		a.requires(testapi.PurchasesSet, column, true)
	}
	a.paid(contract, 3000, true, nil)
	a.asked("POST", strings.TrimPrefix(a.columns(testapi.PaymentsSet), a.path), map[string]any{"name": "المرحلة", "holds": "text", "isRequired": true, "showInReports": true})
	key := a.Column(a.token, a.path, testapi.PaymentsSet, "المرحلة")["key"].(string)
	a.refused("POST", a.path+"/entries", a.paymentBody(uuid.NewString(), contract, 3000, true, nil), a.token, 400, "requiredColumnMissing")
	a.paid(contract, 3000, true, map[string]any{"columnValues": map[string]string{key: "الدور الأرضي"}})
	_, categories := a.Ask("GET", a.path+"/entry-tables", ``, a.token)
	asked := map[any][]any{}
	for _, category := range categories.([]any) {
		for _, item := range testapi.Field(category, "items").([]any) {
			for _, table := range testapi.Field(item, "tables").([]any) {
				asked[testapi.Field(table, "id")] = testapi.Field(table, "columnKeys").([]any)
			}
		}
	}
	for table, want := range map[string][]any{
		a.table:  a.keysOf(testapi.PurchasesSet),
		contract: a.keysOf(testapi.PaymentsSet)} {
		if got := asked[table]; !slices.Equal(got, want) || slices.Contains(got, any(key)) != (table == contract) {
			t.Errorf("%s asks %v, want %v", table, got, want)
		}
	}
}

// The owner, 12 Nov 2026: a contract's report is its item's report holding that contract's table alone, and its PDF and its workbook hold its own
// payments, not another's on the same item; a contract of another project has no report and no file.
func TestOwner12Nov_AContractsReportAndFilesHoldItsOwnPaymentsAloneAndAnotherProjectsContractHasNone(t *testing.T) {
	a := approved(t, started)
	contract, other := a.contractOf("مؤسسة الإتقان", 34000), a.contractOf("شركة النخيل", 5000)
	first, _ := a.paid(contract, 3000, true, nil)
	second, _ := a.paid(other, 777, true, nil)
	a.approve(first, second)
	route := a.path + "/reports/contracts/" + contract
	code, report := a.AskEachCallFailing("GET", route, ``, a.token)
	if contracts := testapi.Field(report, "contracts").([]any); code != 200 || len(contracts) != 1 || testapi.Field(contracts[0], "id") != contract ||
		testapi.Field(contracts[0], "paymentsTotal") != 3000.0 || testapi.Field(report, "total") != 3777.0 {
		t.Errorf("the contract's report: %d %v", code, report)
	}
	book := a.Workbook(route+"/xlsx", a.token)
	if got := book.Column("التسليح", "A"); !slices.Equal(got, []string{"دفعات مؤسسة الإتقان", "رقم القيد", "1", "الاجمالي", "المتبقي", "مبلغ الاتفاق"}) {
		t.Errorf("the workbook: %q", got)
	}
	for cell, want := range map[string]string{"H3": "3000", "H4": "3000", "H5": "31000", "H6": "34000"} {
		if got := book.Value("التسليح", cell); got != want {
			t.Errorf("%s: %s, want %s", cell, got, want)
		}
	}
	if answered := a.Send("GET", route+"/pdf", ``, "Authorization", "Bearer "+a.token); answered.Code != 200 || !strings.HasPrefix(answered.Body.String(), "%PDF") {
		t.Errorf("the PDF: %d", answered.Code)
	}
	another := a.another()
	for _, file := range []string{"", "/pdf", "/xlsx"} {
		a.refused("GET", another.path+"/reports/contracts/"+contract+file, ``, a.token, 404, "")
	}
}
