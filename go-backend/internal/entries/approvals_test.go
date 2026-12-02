// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// decided approves ids in one request as token's holder: what was approved, and the entries that failed with their codes.
func (a project) decided(token string, ids ...string) ([]any, map[string]any) {
	a.t.Helper()
	sent, _ := json.Marshal(map[string]any{"entryIds": ids})
	code, answer := a.Ask("POST", a.path+"/entries/approve", string(sent), token)
	if code != 200 {
		a.t.Fatalf("approve %v: %d %v", ids, code, answer)
	}
	failed := map[string]any{}
	for _, failure := range testapi.Field(answer, "failed").([]any) {
		failed[testapi.Field(failure, "entryId").(string)] = testapi.Field(failure, "code")
	}
	return testapi.Field(answer, "approved").([]any), failed
}

// pendingSupplier is a supplier the field's token adds, waiting for approval, and an expense of amount on it sent for approval: their ids.
func (a project) pendingSupplier(field string, amount float64) (supplier, entry string) {
	a.t.Helper()
	code, answer := a.Ask("POST", a.path+"/suppliers", `{"name":"مورد من الموقع"}`, field)
	if code != 201 || testapi.Field(answer, "status") != "pendingApproval" {
		a.t.Fatalf("the field's supplier: %d %v", code, answer)
	}
	supplier = testapi.Field(answer, "id").(string)
	return supplier, a.onSupplier(field, supplier, amount)
}

// onSupplier is an expense of amount on supplier, sent for approval as token's holder; its id.
func (a project) onSupplier(token, supplier string, amount float64) string {
	a.t.Helper()
	id := uuid.NewString()
	body := a.entryBody(id, a.item, a.table, amount, true, map[string]any{"paymentMethodId": a.method, "supplierId": supplier})
	if code, answer := a.Ask("POST", a.path+"/entries", body, token); code != 201 {
		a.t.Fatalf("expense on the supplier: %d %v", code, answer)
	}
	return id
}

// supplierStatus is where the supplier id stands.
func (a project) supplierStatus(id string) any {
	a.t.Helper()
	_, suppliers := a.Ask("GET", a.path+"/suppliers", ``, a.token)
	for _, supplier := range suppliers.([]any) {
		if testapi.Field(supplier, "id") == id {
			return testapi.Field(supplier, "status")
		}
	}
	return nil
}

// AC-19.1: a rejection needs a reason, and returns the entry to its author with it.
func TestAC19_1_ARejectionNeedsAReasonAndReturnsTheEntryToItsAuthorWithIt(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	id := a.fieldEntry(field, true)
	if code, answer := a.Ask("POST", a.path+"/entries/"+id+"/reject", `{"reason":"  "}`, a.token); code != 400 || testapi.Field(answer, "code") != "reasonRequired" {
		t.Errorf("no reason: %d %v", code, answer)
	}
	if code, answer := a.AskEachCallFailing("POST", a.path+"/entries/"+id+"/reject", `{"reason":"أرفق الفاتورة"}`, a.token); code != 200 {
		t.Fatalf("reject: %d %v", code, answer)
	}
	_, mine := a.Ask("GET", a.path+"/entries/mine", ``, field)
	if row := mine.([]any)[0]; testapi.Field(row, "status") != "rejected" || testapi.Field(row, "rejectionReason") != "أرفق الفاتورة" {
		t.Errorf("the author's: %v", row)
	}
}

// AC-19.2: a bulk approval approves what it may and names every failure: a draft, and what is decided already, which cannot be decided again.
func TestAC19_2_ABulkApprovalNamesEveryFailureAndApprovesTheRestAndNothingIsDecidedTwice(t *testing.T) {
	a := approved(t, started)
	first, second := a.sent(a.item, a.table, 1150), a.sent(a.item, a.table, 1150)
	draft := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.purchase(draft, 200, false, ""), a.token)
	approved, failed := a.decided(a.token, first, second, draft)
	if !slices.Equal(approved, []any{first, second}) || len(failed) != 1 || failed[draft] == nil {
		t.Errorf("approved %v, failed %v", approved, failed)
	}
	if code, answer := a.Ask("POST", a.path+"/entries/"+first+"/reject", `{"reason":"خطأ"}`, a.token); code != 409 {
		t.Errorf("rejecting what is approved: %d %v", code, answer)
	}
	if again, failed := a.decided(a.token, first); len(again) != 0 || failed[first] == nil {
		t.Errorf("approving again: %v %v", again, failed)
	}
}

// AC-18.1, FR-18: the inbox lists what waits, oldest first, with its file when it has one; a draft and what is decided are not in it.
func TestAC18_1_TheInboxIsOldestFirstWithTheFileAndHoldsNoDraftNorWhatIsDecided(t *testing.T) {
	a := approved(t, started)
	older := a.sent(a.item, a.table, 100)
	a.Clock.Advance(60e9)
	filed := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.purchase(filed, 1150, true, a.kept("invoice.pdf")), a.token)
	a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 70, false, ""), a.token)
	a.approve(a.sent(a.item, a.table, 50))
	_, inbox := a.Ask("GET", a.path+"/entries/pending", ``, a.token)
	rows := inbox.([]any)
	if len(rows) != 2 || testapi.Field(rows[0], "id") != older || testapi.Field(rows[1], "id") != filed || testapi.Field(rows[1], "fileName") != "invoice.pdf" ||
		testapi.Field(rows[0], "fileName") != "" {
		t.Errorf("the inbox: %v", rows)
	}
}

// UC-032: only whoever decides entries sees the inbox or decides; whoever manages users, records entries or only reads is refused.
func TestUC032_OnlyWhoeverDecidesEntriesSeesTheInboxOrDecides(t *testing.T) {
	a := approved(t, started)
	id := a.sent(a.item, a.table, 100)
	_, managing := a.member("A", "ReadProject", "ManageUsers", "SeeReports", "GenerateReports")
	_, field := a.member("B", fieldPermissions...)
	_, reader := a.member("C", "ReadProject", "SeeReports")
	for who, token := range map[string]string{"whoever manages users": managing, "the field": field, "whoever reads": reader} {
		for _, ask := range [][3]string{{"GET", "/entries/pending", ``}, {"POST", "/entries/approve", `{"entryIds":["` + id + `"]}`},
			{"POST", "/entries/" + id + "/reject", `{"reason":"x"}`}} {
			if code, _ := a.Ask(ask[0], a.path+ask[1], ask[2], token); code != 403 {
				t.Errorf("%s, %s %s: %d", who, ask[0], ask[1], code)
			}
		}
	}
}

// UC-032: an approved entry counts at once and marks when it was approved; a rejected one sent again waits in the inbox and counts only once
// approved.
func TestUC032_AnEntryCountsOnlyOnceApprovedAndMarksWhen(t *testing.T) {
	a := approved(t, started)
	id := a.sent(a.item, a.table, 500)
	if code, answer := a.Ask("POST", a.path+"/entries/"+id+"/reject", `{"reason":"ناقص"}`, a.token); code != 200 {
		t.Fatalf("reject: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", a.path+"/entries/"+id+"/submit", ``, a.token); code != 200 {
		t.Fatalf("sent again: %d %v", code, answer)
	}
	if ids := a.entryIDs("/entries/pending", a.token); !slices.Equal(ids, []any{id}) || testapi.Field(a.summary(a.token), "expenses") != 0.0 {
		t.Errorf("sent again: inbox %v, expenses %v", ids, testapi.Field(a.summary(a.token), "expenses"))
	}
	a.Clock.Advance(300e9)
	a.approve(id)
	_, read := a.Ask("GET", a.path+"/entries/"+id, ``, a.token)
	if at := testapi.Field(testapi.Field(read, "entry"), "approvedAt"); !strings.HasPrefix(at.(string), "2026-11-16T10:05") || testapi.Field(a.summary(a.token), "expenses") != 500.0 {
		t.Errorf("approved at %v, expenses %v", at, testapi.Field(a.summary(a.token), "expenses"))
	}
}

// UC-032: an account's balance moves only with what is approved.
func TestUC032_AnAccountsBalanceMovesOnlyWithWhatIsApproved(t *testing.T) {
	a := approved(t, started)
	counted := a.sent(a.item, a.table, 300)
	a.sent(a.item, a.table, 50)
	a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 70, false, ""), a.token)
	a.approve(counted)
	if _, accounts := a.Ask("GET", a.path+"/accounts", ``, a.token); testapi.Field(accounts.([]any)[0], "balance") != -300.0 {
		t.Errorf("the balance: %v", accounts)
	}
}

// UC-032: each sending and decision is a History line saying who, and each decision is kept with who made it, a rejection with why.
func TestUC032_EachSendingAndDecisionIsRecordedWithWhoAndWhy(t *testing.T) {
	a := approved(t, started)
	decider, deciding := a.member("D", "ReadProject", "ApproveEntries")
	author, field := a.member("C", fieldPermissions...)
	id := a.fieldEntry(field, true)
	a.Ask("POST", a.path+"/entries/"+id+"/reject", `{"reason":"أرفق الفاتورة"}`, deciding)
	a.Ask("POST", a.path+"/entries/"+id+"/submit", ``, field)
	a.decided(deciding, id)
	for action, by := range map[string]uuid.UUID{"Submit": author, "Reject": decider, "Approve": decider} {
		if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Entries' AND record_id = ? AND action = ? AND user_id = ?`, id, action, by); got == 0 {
			t.Errorf("no %s line by %s", action, by)
		}
	}
	if got := a.Count(`SELECT count(*) FROM entry_decisions WHERE entry_id = ? AND user_id = ?`, id, decider); got != 2 {
		t.Errorf("the decisions kept: %d", got)
	}
	if got := a.Count(`SELECT count(*) FROM entry_decisions WHERE entry_id = ? AND reason = 'أرفق الفاتورة'`, id); got != 1 {
		t.Errorf("the rejection's reason kept: %d", got)
	}
}

// BR-33: an entry of another project is unknown through this project's approval.
func TestBR33_AnEntryOfAnotherProjectIsUnknownHere(t *testing.T) {
	a := approved(t, started)
	other := approved(t, started)
	theirs := other.sent(other.item, other.table, 1150)
	if code, answer := a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+theirs+`"]}`, a.token); code == 200 && len(testapi.Field(answer, "approved").([]any)) != 0 {
		t.Errorf("another project's entry approved here: %v", answer)
	}
}

// AC-44.1: rejecting the first expense on a pending supplier leaves the supplier pending; two of its expenses approved together approve it
// once, in one History line.
func TestAC44_1_RejectingLeavesThePendingSupplierAndTwoApprovedTogetherApproveItOnce(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	supplier, rejected := a.pendingSupplier(field, 200)
	a.Ask("POST", a.path+"/entries/"+rejected+"/reject", `{"reason":"ناقص"}`, a.token)
	if got := a.supplierStatus(supplier); got != "pendingApproval" {
		t.Errorf("after the rejection: %v", got)
	}
	first, second := a.onSupplier(field, supplier, 200), a.onSupplier(field, supplier, 90)
	if code, answer := a.AskEachCallFailing("POST", a.path+"/entries/approve", `{"entryIds":["`+first+`","`+second+`"]}`, a.token); code != 200 ||
		len(testapi.Field(answer, "approved").([]any)) != 2 {
		t.Fatalf("approved together: %d %v", code, answer)
	}
	if got := a.supplierStatus(supplier); got != "approved" {
		t.Errorf("after the approval: %v", got)
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Suppliers' AND record_id = ? AND action = 'Update' AND after LIKE '%Status%'`, supplier); got != 1 {
		t.Errorf("the supplier's approval lines: %d", got)
	}
}
