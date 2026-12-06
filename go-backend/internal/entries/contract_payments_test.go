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
	if got := a.Count(`SELECT count(*) FROM history WHERE record_id = ? AND (table_name = 'Entries' AND action = 'Submit' OR table_name = 'EntryTables'
		AND action = 'Create')`, first); got != 2 {
		t.Errorf("the payment and its table are in the history on %d lines, want 2", got)
	}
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
	if tables := testapi.Field(report, "tables").([]any); code != 200 || len(tables) != 1 || testapi.Field(tables[0], "id") != contract ||
		testapi.Field(tables[0], "total") != 3000.0 || testapi.Field(report, "total") != 3777.0 {
		t.Errorf("the contract's report: %d %v", code, report)
	}
	book := a.Workbook(route+"/xlsx", a.token)
	if got := book.Column("التسليح", "A"); !slices.Equal(got, []string{"دفعات مؤسسة الإتقان", "رقم القيد", "1", "الاجمالي", "قيمة العقد", "المبلغ المتبقي"}) {
		t.Errorf("the workbook: %q", got)
	}
	for cell, want := range map[string]string{"I3": "3000", "I4": "3000", "I5": "34000", "I6": "31000"} {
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
