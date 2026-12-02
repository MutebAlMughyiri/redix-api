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

// draftOf is a purchase of amount the token's holder keeps as a draft, with what extra adds; its id.
func (a project) draftOf(token string, amount float64, extra map[string]any) string {
	a.t.Helper()
	id := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.expense(id, amount, false, extra), token); code != 201 {
		a.t.Fatalf("draft: %d %v", code, answer)
	}
	return id
}

// submitted sends the entry id for approval as token's holder: the status and the answer.
func (a project) submitted(id, token string) (int, any) {
	a.t.Helper()
	return a.Ask("POST", a.path+"/entries/"+id+"/submit", ``, token)
}

// descriptionRequired makes the item's «الوصف» required, as a manager's edit of the item's columns would have before core columns were held.
func (a project) descriptionRequired() {
	a.Exec(`UPDATE item_columns SET is_required = 1 WHERE item_id = ? AND key = 'description'`, a.item)
}

// UC-028, D3: a draft with its file is sent and waits for approval.
func TestUC028_ADraftWithItsFileIsSentAndIsPending(t *testing.T) {
	a := approved(t, started)
	id := a.draftOf(a.token, 200, map[string]any{"attachmentId": a.kept("invoice.pdf")})
	code, answer := a.AskEachCallFailing("POST", a.path+"/entries/"+id+"/submit", ``, a.token)
	if code != 200 || testapi.Field(testapi.Field(answer, "entry"), "status") != "pendingApproval" {
		t.Errorf("sent: %d %v", code, answer)
	}
}

// UC-028: an entry sent already, waiting or approved, is refused entryNotSubmittable.
func TestUC028_AnEntryAlreadySentCannotBeSentAgain(t *testing.T) {
	a := approved(t, started)
	waiting, approved := a.sent(a.item, a.table, 200), a.sent(a.item, a.table, 200)
	a.approve(approved)
	for _, id := range []string{waiting, approved} {
		if code, answer := a.submitted(id, a.token); code != 409 || testapi.Field(answer, "code") != "entryNotSubmittable" {
			t.Errorf("sent again: %d %v", code, answer)
		}
	}
}

// BR-33, AC-04.1: another project's entry is not found through its own route, someone outside the project is refused, and a finished project
// sends nothing.
func TestBR33_AC04_1_AnEntryOfAnotherProjectIsNotFoundSomeoneOutsideIsRefusedAndAFinishedProjectSendsNothing(t *testing.T) {
	a := approved(t, started)
	other := approved(t, started)
	ours := a.draftOf(a.token, 200, nil)
	theirs := other.draftOf(other.token, 200, nil)
	if code, _ := a.submitted(theirs, a.token); code != 404 {
		t.Errorf("another project's entry: %d", code)
	}
	_, outsider := a.Person("outsider")
	if code, _ := a.submitted(ours, outsider); code != 403 {
		t.Errorf("someone outside: %d", code)
	}
	if code, answer := a.Ask("POST", a.path+"/close", ``, a.token); code != 200 {
		t.Fatalf("close: %d %v", code, answer)
	}
	if code, answer := a.submitted(ours, a.token); code != 409 || testapi.Field(answer, "code") != "projectFinished" {
		t.Errorf("a finished project: %d %v", code, answer)
	}
}

// UC-028: a draft read back answers what its kind holds, and an empty part for every other kind: a purchase's draft has its expense and its
// supplier, and no contractor payment.
func TestUC028_ReadingADraftAnswersWhatItsKindHasAndEmptyForTheRest(t *testing.T) {
	a := approved(t, started)
	_, supplier := a.Ask("POST", a.path+"/suppliers", `{"name":"شركة النخيل"}`, a.token)
	id := a.draftOf(a.token, 1150, map[string]any{"description": "أسمنت", "supplierId": testapi.Field(supplier, "id")})
	_, read := a.Ask("GET", a.path+"/entries/"+id, ``, a.token)
	if testapi.Field(testapi.Field(read, "expense"), "itemId") != a.item || testapi.Field(testapi.Field(read, "purchase"), "supplierId") != testapi.Field(supplier, "id") ||
		testapi.Field(testapi.Field(read, "contractorPayment"), "contractId") != uuid.Nil.String() {
		t.Errorf("the draft read back: %v", read)
	}
}

// FR-41: sending names every required column left empty, as entryIncomplete; what a draft holds is what answers its columns.
func TestFR41_EveryRequiredColumnLeftEmptyIsNamedAndWhatADraftHoldsAnswersIt(t *testing.T) {
	a := approved(t, started)
	if code, answer := a.Ask("POST", a.path+"/items/"+a.item+"/columns", `{"name":"اللون","dataType":"text","isRequired":true,"showInReports":true,"choices":[]}`,
		a.token); code != 200 {
		t.Fatalf("column: %d %v", code, answer)
	}
	var key string
	if err := a.Database.Read.QueryRow("SELECT key FROM item_columns WHERE item_id = ? AND name = 'اللون'", a.item).Scan(&key); err != nil {
		t.Fatal(err)
	}
	a.descriptionRequired()
	empty := a.draftOf(a.token, 200, nil)
	code, answer := a.AskEachCallFailing("POST", a.path+"/entries/"+empty+"/submit", ``, a.token)
	missing := testapi.Field(answer, "missing")
	if code != 400 || testapi.Field(answer, "code") != "entryIncomplete" || missing == nil || !slices.Contains(missing.([]any), any("description")) ||
		!slices.Contains(missing.([]any), any(key)) {
		t.Errorf("an empty draft: %d %v", code, answer)
	}
	held := a.draftOf(a.token, 200, map[string]any{"description": "أسمنت", "columnValues": map[string]string{key: "أبيض"}})
	if code, answer := a.submitted(held, a.token); code != 200 {
		t.Errorf("a draft holding them: %d %v", code, answer)
	}
}

// FR-21: sending is a History line; a refused sending is not.
func TestFR21_SendingIsInTheHistoryAndARefusalIsNot(t *testing.T) {
	a := approved(t, started)
	a.descriptionRequired()
	refused, sent := a.draftOf(a.token, 200, nil), a.draftOf(a.token, 200, map[string]any{"description": "أسمنت"})
	if code, _ := a.submitted(refused, a.token); code != 400 {
		t.Fatalf("an empty draft sent: %d", code)
	}
	if code, answer := a.submitted(sent, a.token); code != 200 {
		t.Fatalf("send: %d %v", code, answer)
	}
	for id, want := range map[string]int{refused: 0, sent: 1} {
		if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Entries' AND record_id = ? AND action = 'Submit'`, id); got != want {
			t.Errorf("Submit lines of %s: %d, want %d", id, got, want)
		}
	}
}

// UC-028: whoever holds no RecordEntries cannot send an entry; the field sends their own and not another's; Finance sends anyone's rejected
// entry, but not a draft of someone else's.
func TestUC028_WhoSendsWhichEntry(t *testing.T) {
	a := approved(t, started)
	_, reader := a.member("A", "ReadProject", "SeeReports")
	_, managing := a.member("B", "ReadProject", "ManageUsers", "SeeReports", "GenerateReports")
	_, field := a.member("C", fieldPermissions...)
	_, other := a.member("D", fieldPermissions...)
	draft := a.draftOf(field, 200, nil)
	for who, token := range map[string]string{"whoever only reads": reader, "whoever manages users": managing, "another of the field": other,
		"Finance, a draft not theirs": a.token} {
		if code, _ := a.submitted(draft, token); code != 403 {
			t.Errorf("%s: %d", who, code)
		}
	}
	if code, answer := a.submitted(draft, field); code != 200 {
		t.Fatalf("the field's own: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", a.path+"/entries/"+draft+"/reject", `{"reason":"ناقص"}`, a.token); code != 200 {
		t.Fatalf("reject: %d %v", code, answer)
	}
	if code, answer := a.submitted(draft, a.token); code != 200 || !strings.Contains(testapi.Field(testapi.Field(answer, "entry"), "status").(string), "pending") {
		t.Errorf("Finance sends the rejected entry: %d %v", code, answer)
	}
}

// D16: a contractor's payment kept as a draft is sent with or without its receipt, and waits on its contract.
func TestD16_ADraftContractorPaymentIsSentWithOrWithoutItsReceiptAndWaitsOnItsContract(t *testing.T) {
	a := approved(t, started)
	contract := a.contractOf("مؤسسة الإتقان", 1000)
	var ids []string
	for _, receipt := range []string{a.kept("receipt.pdf"), ""} {
		id := uuid.NewString()
		fields := map[string]any{}
		if receipt != "" {
			fields["attachmentId"] = receipt
		}
		if code, answer := a.Ask("POST", a.path+"/entries", a.paymentBody(id, contract, 300, false, fields), a.token); code != 201 {
			t.Fatalf("payment draft: %d %v", code, answer)
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		if code, answer := a.submitted(id, a.token); code != 200 {
			t.Errorf("sent: %d %v", code, answer)
		}
	}
	if _, contracts := a.Ask("GET", a.path+"/contracts", ``, a.token); testapi.Field(contracts.([]any)[0], "pending") != 600.0 {
		t.Errorf("the contract waits on: %v", contracts)
	}
}

// BR-35: a project is not closed while an entry of its own waits for approval; a draft, a rejected or an approved one holds nothing open, nor does one
// waiting in another project.
func TestBR35_AnEntryWaitingForApprovalAloneHoldsItsOwnProjectOpen(t *testing.T) {
	a := approved(t, started)
	other := a.another()
	a.draftOf(a.token, 100, nil)
	rejected, waiting := a.sent(a.item, a.table, 100), a.sent(a.item, a.table, 200)
	for _, step := range []struct {
		path, body string
		code       int
	}{{a.path + "/entries/" + rejected + "/reject", `{"reason":"x"}`, 200}, {a.path + "/close", ``, 409}, {other.path + "/close", ``, 200},
		{a.path + "/entries/approve", `{"entryIds":["` + waiting + `"]}`, 200}, {a.path + "/close", ``, 200}} {
		code, answer := a.AskEachCallFailing("POST", step.path, step.body, a.token)
		if code != step.code || code == 409 && testapi.Field(answer, "code") != "pendingEntries" {
			t.Errorf("%s: %d %v, want %d", step.path, code, answer, step.code)
		}
	}
}
