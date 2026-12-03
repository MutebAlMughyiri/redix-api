// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// entryType is the purchases' «نوع القيد» column, and the ids of its choices «شراء» and «مرتجع».
func (a project) entryType() (column map[string]any, purchase, credit string) {
	a.t.Helper()
	column = a.Column(a.token, a.path, testapi.PurchasesSet, "نوع القيد")
	for _, choice := range column["choices"].([]any) {
		switch testapi.Field(choice, "name") {
		case "شراء":
			purchase = testapi.Field(choice, "id").(string)
		case "مرتجع":
			credit = testapi.Field(choice, "id").(string)
		}
	}
	return column, purchase, credit
}

// typed is a purchase id of amount whose «نوع القيد» is choice, none when "", sent for approval when submit, with what extra adds.
func (a project) typed(id string, amount float64, choice string, submit bool, extra map[string]any) string {
	values := map[string]string{}
	if choice != "" {
		values[a.keyOf("نوع القيد")] = choice
	}
	fields := map[string]any{"paymentMethodId": a.method, "columnValues": values}
	maps.Copy(fields, extra)
	return a.entryBody(id, a.item, a.table, amount, submit, fields)
}

// redix-api #193 R9: «نوع القيد» is a column of a list like any other, its choices «شراء» (+) and «مرتجع» (−).
func TestR193_R9_NawAlQaydIsAColumnOfAListOfShiraPlusAndMurtajaMinus(t *testing.T) {
	a := approved(t, started)
	column, purchase, credit := a.entryType()
	if column["holds"] != "list" || column["isRequired"] != false || len(column["choices"].([]any)) != 2 || purchase == "" || credit == "" {
		t.Fatalf("«نوع القيد»: %v", column)
	}
	for _, choice := range column["choices"].([]any) {
		if want := map[string]string{"شراء": "plus", "مرتجع": "minus"}[testapi.Field(choice, "name").(string)]; testapi.Field(choice, "sign") != want {
			t.Errorf("%v", choice)
		}
	}
}

// redix-api #193 R9, R4: a list the project made itself decides the direction of an entry's amount in every total, as «نوع القيد» does; a choice
// given another sign later moves no figure already recorded, and one stopped is refused a new entry.
func TestR193_R9_R4_AListOfTheProjectsOwnDecidesTheDirectionOfAnAmount(t *testing.T) {
	a := approved(t, started)
	a.removesColumn(testapi.PurchasesSet, "نوع القيد")
	made := a.asked("POST", "/lists", map[string]any{"name": "حركة المبلغ"})
	list := "/lists/" + testapi.Field(made, "id").(string)
	for name, sign := range map[string]string{"إضافة مبلغ": "plus", "سحب مبلغ": "minus"} {
		a.asked("POST", list+"/choices", map[string]any{"name": name, "sign": sign, "isOffered": true})
	}
	a.asked("POST", strings.TrimPrefix(a.columns(testapi.PurchasesSet), a.path), map[string]any{"name": "الحركة", "holds": "list", "listId": testapi.Field(made, "id"), "isRequired": false, "showInReports": true})
	column, choices := a.Column(a.token, a.path, testapi.PurchasesSet, "الحركة"), map[string]string{}
	for _, choice := range column["choices"].([]any) {
		choices[testapi.Field(choice, "name").(string)] = testapi.Field(choice, "id").(string)
	}
	added, taken := uuid.NewString(), uuid.NewString()
	for id, choice := range map[string]string{added: "إضافة مبلغ", taken: "سحب مبلغ"} {
		amount := map[string]float64{added: 1000, taken: 300}[id]
		a.Ask("POST", a.path+"/entries", a.expense(id, amount, true, map[string]any{"columnValues": map[string]string{column["key"].(string): choices[choice]}}), a.token)
	}
	a.approve(added, taken)
	total := func() any {
		_, report := a.Ask("GET", a.path+"/reports/items/"+a.item, ``, a.token)
		return testapi.Field(report, "total")
	}
	if total() != 700.0 {
		t.Errorf("1000 added and 300 taken: %v", total())
	}
	taking := list + "/choices/" + choices["سحب مبلغ"]
	a.asked("PUT", taking, map[string]any{"name": "سحب مبلغ", "sign": "none", "isOffered": false})
	if total() != 700.0 {
		t.Errorf("a sign changed later moved what is recorded: %v", total())
	}
	a.refused("POST", a.path+"/entries", a.expense(uuid.NewString(), 50, false, map[string]any{"columnValues": map[string]string{column["key"].(string): choices["سحب مبلغ"]}}),
		a.token, 400, "invalidColumnValue")
}

// redix-api #129: the sign of the choice taken decides the total's direction, no choice counts it as typed, and a choice not of the list is
// refused invalidColumnValue.
func TestR129_TheSignOfTheChoiceDecidesTheTotalsDirectionAndAChoiceNotOfTheListIsRefused(t *testing.T) {
	a := approved(t, started)
	_, purchase, credit := a.entryType()
	for choice, want := range map[string]float64{purchase: 320, credit: -320, "": 320} {
		if code, answer := a.Ask("POST", a.path+"/entries", a.typed(uuid.NewString(), 320, choice, false, nil), a.token); code != 201 || testapi.Field(answer, "amount") != want {
			t.Errorf("choice %q: %d %v", choice, code, answer)
		}
	}
	code, answer := a.Ask("POST", a.path+"/entries", a.typed(uuid.NewString(), 1150, uuid.NewString(), false, nil), a.token)
	if code != 400 || testapi.Field(answer, "code") != "invalidColumnValue" || testapi.Field(answer, "columnKey") != a.keyOf("نوع القيد") {
		t.Errorf("a choice not of the list: %d %v", code, answer)
	}
}

// AC-14.2, D4: a credit note is a negative total of its own that takes from the item: a bill of 1150 and a «مرتجع» of 320 leave the item 830;
// a credit note is typed as a plain amount, a negative one refused invalidAmount.
func TestAC14_2_D4_ACreditNoteIsANegativeTotalOfItsOwnThatTakesFromTheItem(t *testing.T) {
	a := approved(t, started)
	_, _, credit := a.entryType()
	bill, note := uuid.NewString(), uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.typed(bill, 1150, "", true, nil), a.token)
	if code, answer := a.AskEachCallFailing("POST", a.path+"/entries", a.typed(note, 320, credit, true, nil), a.token); code != 201 || testapi.Field(answer, "amount") != -320.0 {
		t.Fatalf("the credit note: %d %v", code, answer)
	}
	a.approve(bill, note)
	if _, report := a.Ask("GET", a.path+"/reports/items/"+a.item, ``, a.token); testapi.Field(report, "total") != 830.0 {
		t.Errorf("the item's total: %v", testapi.Field(report, "total"))
	}
	code, answer := a.Ask("POST", a.path+"/entries", a.typed(uuid.NewString(), -10, credit, false, map[string]any{"description": "مرتجع"}), a.token)
	if code != 400 || testapi.Field(answer, "code") != "invalidAmount" {
		t.Errorf("a credit note typed negative: %d %v", code, answer)
	}
}

// D4: a credit note needs no bill and is held to no bill's total, and it is approved alone, wherever its bill stands; what a credit note could
// return is no longer asked.
func TestD4_ACreditNoteNeedsNoBillIsHeldToNoneAndIsApprovedAlone(t *testing.T) {
	a := approved(t, started)
	_, _, credit := a.entryType()
	if code, answer := a.Ask("POST", a.path+"/entries", a.typed(uuid.NewString(), 500, credit, false, nil), a.token); code != 201 || testapi.Field(answer, "amount") != -500.0 {
		t.Errorf("with no bill: %d %v", code, answer)
	}
	a.Ask("POST", a.path+"/entries", a.typed(uuid.NewString(), 100, "", true, nil), a.token)
	if code, answer := a.Ask("POST", a.path+"/entries", a.typed(uuid.NewString(), 100.01, credit, false, nil), a.token); code != 201 || testapi.Field(answer, "amount") != -100.01 {
		t.Errorf("above the bill: %d %v", code, answer)
	}
	note := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.typed(note, 100, credit, true, nil), a.token)
	if code, answer := a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+note+`"]}`, a.token); code != 200 || len(testapi.Field(answer, "approved").([]any)) != 1 {
		t.Errorf("approved alone, its bill waiting: %d %v", code, answer)
	}
	if code, _ := a.Ask("GET", a.path+"/expenses/creditable", ``, a.token); code != 404 {
		t.Errorf("what a credit note could return: %d", code)
	}
}

// AC-14.1: a deduction of 136 says why in its description and reduces the item's total.
func TestAC14_1_ADeductionOf136ReducesTheItemTotalAndSaysWhy(t *testing.T) {
	a := approved(t, started)
	bill, deduction := uuid.NewString(), uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.typed(bill, 1000, "", true, nil), a.token)
	code, answer := a.Ask("POST", a.path+"/entries", a.typed(deduction, -136, "", true, map[string]any{"description": "خصم تأخير التوريد"}), a.token)
	if code != 201 || testapi.Field(answer, "amount") != -136.0 {
		t.Fatalf("the deduction: %d %v", code, answer)
	}
	a.approve(bill, deduction)
	if _, report := a.Ask("GET", a.path+"/reports/items/"+a.item, ``, a.token); testapi.Field(report, "total") != 864.0 {
		t.Errorf("the item's total: %v", testapi.Field(report, "total"))
	}
}

// AC-04.1: a finished project records no credit note.
func TestAC04_1_AFinishedProjectRecordsNoCreditNote(t *testing.T) {
	a := approved(t, started)
	_, _, credit := a.entryType()
	if code, answer := a.Ask("POST", a.path+"/close", ``, a.token); code != 200 {
		t.Fatalf("close: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", a.path+"/entries", a.typed(uuid.NewString(), 10, credit, false, nil), a.token); code != 409 || testapi.Field(answer, "code") != "projectFinished" {
		t.Errorf("a credit note in a finished project: %d %v", code, answer)
	}
}
