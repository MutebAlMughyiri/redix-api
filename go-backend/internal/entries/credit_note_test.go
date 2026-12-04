// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// takenOut is an expense id of amount taken out, with why, sent for approval when submit (redix-api #193 R48).
func (a project) takenOut(id string, amount float64, submit bool, why string) string {
	return a.expense(id, amount, submit, map[string]any{"movement": "minus", "description": why})
}

// redix-api #193 R47, R48: every entry says its movement type, and the amount typed, always above zero, is kept as it says; one that says none, or
// something else, is refused movementNeeded.
func TestR193_R47_R48_TheMovementTypeDecidesTheTotalsDirectionAndEveryEntrySaysIt(t *testing.T) {
	a := approved(t, started)
	for movement, want := range map[string]float64{"plus": 320, "minus": -320} {
		body := a.expense(uuid.NewString(), 320, false, map[string]any{"movement": movement, "description": "بلاط"})
		code, answer := a.Ask("POST", a.path+"/entries", body, a.token)
		if code != 201 || testapi.Field(answer, "amount") != want {
			t.Errorf("%s: %d %v", movement, code, answer)
		}
	}
	for _, movement := range []any{"", nil, 3, "sideways", "notChosen"} {
		code, answer := a.Ask("POST", a.path+"/entries", a.expense(uuid.NewString(), 320, false, map[string]any{"movement": movement}), a.token)
		if code != 400 || testapi.Field(answer, "code") != "movementNeeded" {
			t.Errorf("movement %v: %d %v", movement, code, answer)
		}
	}
}

// redix-api #193 R49, R4: a list's choice moves no amount, and one that is stopped, or of another list, is refused a new entry.
func TestR193_R49_R4_AListsChoiceMovesNoAmountAndOneNotOfferedIsRefused(t *testing.T) {
	a := approved(t, started)
	column, choices := a.Column(a.token, a.path, testapi.PurchasesSet, "نوع القيد"), map[string]string{}
	for _, choice := range column["choices"].([]any) {
		choices[testapi.Field(choice, "name").(string)] = testapi.Field(choice, "id").(string)
	}
	for name, id := range choices {
		code, answer := a.Ask("POST", a.path+"/entries", a.chosen(column, id), a.token)
		if code != 201 || testapi.Field(answer, "amount") != 320.0 {
			t.Errorf("%s: %d %v", name, code, answer)
		}
	}
	list := "/lists/" + column["listId"].(string)
	a.asked("PUT", list+"/choices/"+choices["مرتجع"], map[string]any{"name": "مرتجع", "isOffered": false})
	for _, id := range []string{choices["مرتجع"], uuid.NewString()} {
		code, answer := a.Ask("POST", a.path+"/entries", a.chosen(column, id), a.token)
		if code != 400 || testapi.Field(answer, "code") != "invalidColumnValue" || testapi.Field(answer, "columnKey") != column["key"] {
			t.Errorf("a choice not offered: %d %v", code, answer)
		}
	}
}

// chosen is a draft expense of 320 with choice in column, a list's.
func (a project) chosen(column map[string]any, choice string) string {
	return a.expense(uuid.NewString(), 320, false, map[string]any{"columnValues": map[string]string{column["key"].(string): choice}})
}

// AC-14.2, D4: a credit note is an amount taken out, a negative total of its own that takes from the item: a bill of 1150 and 320 taken out leave the
// item 830; it is typed as a plain amount, a negative one refused invalidAmount.
func TestAC14_2_D4_ACreditNoteIsANegativeTotalOfItsOwnThatTakesFromTheItem(t *testing.T) {
	a := approved(t, started)
	bill, note := uuid.NewString(), uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.expense(bill, 1150, true, nil), a.token)
	if code, answer := a.AskEachCallFailing("POST", a.path+"/entries", a.takenOut(note, 320, true, "مرتجع"), a.token); code != 201 || testapi.Field(answer, "amount") != -320.0 {
		t.Fatalf("the credit note: %d %v", code, answer)
	}
	a.approve(bill, note)
	if _, report := a.Ask("GET", a.path+"/reports/items/"+a.item, ``, a.token); testapi.Field(report, "total") != 830.0 {
		t.Errorf("the item's total: %v", testapi.Field(report, "total"))
	}
	code, answer := a.Ask("POST", a.path+"/entries", a.takenOut(uuid.NewString(), -10, false, "مرتجع"), a.token)
	if code != 400 || testapi.Field(answer, "code") != "invalidAmount" {
		t.Errorf("a credit note typed negative: %d %v", code, answer)
	}
}

// D4: a credit note needs no bill and is held to no bill's total, and it is approved alone, wherever its bill stands; what a credit note could
// return is no longer asked.
func TestD4_ACreditNoteNeedsNoBillIsHeldToNoneAndIsApprovedAlone(t *testing.T) {
	a := approved(t, started)
	if code, answer := a.Ask("POST", a.path+"/entries", a.takenOut(uuid.NewString(), 500, false, "مرتجع"), a.token); code != 201 || testapi.Field(answer, "amount") != -500.0 {
		t.Errorf("with no bill: %d %v", code, answer)
	}
	a.Ask("POST", a.path+"/entries", a.expense(uuid.NewString(), 100, true, nil), a.token)
	if code, answer := a.Ask("POST", a.path+"/entries", a.takenOut(uuid.NewString(), 100.01, false, "مرتجع"), a.token); code != 201 || testapi.Field(answer, "amount") != -100.01 {
		t.Errorf("above the bill: %d %v", code, answer)
	}
	note := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.takenOut(note, 100, true, "مرتجع"), a.token)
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
	a.Ask("POST", a.path+"/entries", a.expense(bill, 1000, true, nil), a.token)
	code, answer := a.Ask("POST", a.path+"/entries", a.takenOut(deduction, 136, true, "خصم تأخير التوريد"), a.token)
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
	if code, answer := a.Ask("POST", a.path+"/close", ``, a.token); code != 200 {
		t.Fatalf("close: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", a.path+"/entries", a.takenOut(uuid.NewString(), 10, false, "مرتجع"), a.token); code != 409 || testapi.Field(answer, "code") != "projectFinished" {
		t.Errorf("a credit note in a finished project: %d %v", code, answer)
	}
}
