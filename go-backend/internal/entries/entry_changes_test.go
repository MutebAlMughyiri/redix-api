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

// listedRows is each row of the entries list at query as token's holder sees it, by its id.
func (a project) listedRows(query, token string) map[string]map[string]any {
	a.t.Helper()
	_, rows := a.Ask("GET", a.path+"/entries"+query, ``, token)
	listed := map[string]map[string]any{}
	for _, row := range rows.([]any) {
		listed[testapi.Field(row, "id").(string)] = row.(map[string]any)
	}
	return listed
}

// UC-033, BR-42: everyone in the project sees its entries with their status, and only their own drafts; a draft is its author's alone until
// sent: someone else neither reads, sends, changes, describes, deletes nor attaches to it, and reads and changes it once sent, as Finance.
func TestBR42_ADraftIsItsAuthorsAloneUntilItIsSent(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	_, reader := a.member("R", "ReadProject", "SeeReports")
	sent, draft := a.sent(a.item, a.table, 100), a.draftOf(field, 200, nil)
	if listed := a.listedRows("", reader); listed[sent]["status"] != "pendingApproval" || listed[draft] != nil {
		t.Errorf("someone who reads: %v", listed)
	}
	if listed := a.listedRows("", field); listed[draft]["status"] != "draft" {
		t.Errorf("the author: %v", listed)
	}
	if code, _ := a.Ask("GET", a.path+"/entries/"+draft, ``, a.token); code != 404 {
		t.Errorf("Finance reads another's draft: %d", code)
	}
	for _, ask := range [][3]string{{"POST", "/entries/" + draft + "/submit", ``}, {"PUT", "/entries/" + draft, a.purchase(draft, 300, false, "")},
		{"PUT", "/entries/" + draft + "/description", `{"description":"x"}`}, {"DELETE", "/entries/" + draft, ``},
		{"POST", "/entries/" + draft + "/invoice", `{"attachmentId":"` + uuid.NewString() + `"}`}} {
		if code, _ := a.Ask(ask[0], a.path+ask[1], ask[2], a.token); code != 403 {
			t.Errorf("Finance, %s %s: %d", ask[0], ask[1], code)
		}
	}
	a.submitted(draft, field)
	if code, _ := a.Ask("GET", a.path+"/entries/"+draft, ``, a.token); code != 200 {
		t.Errorf("Finance reads it once sent: %d", code)
	}
	if code, answer := a.Ask("PUT", a.path+"/entries/"+draft, a.purchase(draft, 300, true, ""), a.token); code != 200 {
		t.Errorf("Finance changes it before approval: %d %v", code, answer)
	}
}

// UC-033: the field cannot change what waits for a decision nor someone else's entry; an author changes their draft, which holds the new
// values, and an edit goes through the checks of a new entry.
func TestUC033_WhoChangesWhichEntry(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	_, other := a.member("D", fieldPermissions...)
	draft, theirs := a.draftOf(field, 200, nil), a.draftOf(other, 100, nil)
	if code, _ := a.Ask("PUT", a.path+"/entries/"+theirs, a.purchase(theirs, 300, false, ""), field); code != 403 {
		t.Errorf("someone else's draft: %d", code)
	}
	if code, answer := a.AskEachCallFailing("PUT", a.path+"/entries/"+draft, a.entryBody(draft, a.item, a.table, 250, false, map[string]any{"paymentMethodId": a.method,
		"description": "بلاط"}), field); code != 200 {
		t.Fatalf("the author's draft: %d %v", code, answer)
	}
	if _, read := a.Ask("GET", a.path+"/entries/"+draft, ``, field); testapi.Field(testapi.Field(read, "entry"), "amount") != 250.0 ||
		testapi.Field(testapi.Field(read, "entry"), "description") != "بلاط" {
		t.Errorf("the new values: %v", read)
	}
	if code, answer := a.Ask("PUT", a.path+"/entries/"+draft, a.purchase(draft, 0, false, ""), field); code != 400 || testapi.Field(answer, "code") != "invalidAmount" {
		t.Errorf("an edit to no amount: %d %v", code, answer)
	}
	a.submitted(draft, field)
	if code, _ := a.Ask("PUT", a.path+"/entries/"+draft, a.purchase(draft, 300, false, ""), field); code != 409 {
		t.Errorf("changing what waits: %d", code)
	}
	if code, _ := a.Ask("DELETE", a.path+"/entries/"+draft, ``, field); code != 409 {
		t.Errorf("deleting what waits: %d", code)
	}
}

// UC-033: a rejected entry is fixed and sent again in one edit; every change is a History line with the values before and after, and keeps who
// entered it and when.
func TestUC033_ARejectedEntryIsFixedInOneEditAndEveryChangeIsInTheHistory(t *testing.T) {
	a := approved(t, started)
	author, field := a.member("C", fieldPermissions...)
	id := a.fieldEntry(field, true)
	a.Ask("POST", a.path+"/entries/"+id+"/reject", `{"reason":"المبلغ"}`, a.token)
	a.Clock.Advance(60e9)
	if code, answer := a.Ask("PUT", a.path+"/entries/"+id, a.purchase(id, 175, true, ""), field); code != 200 || testapi.Field(answer, "status") != "pendingApproval" {
		t.Fatalf("fixed and sent: %d %v", code, answer)
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Entries' AND record_id = ? AND action = 'Submit' AND before LIKE '%"Amount":100%' AND after LIKE '%"Amount":175%'`, id); got != 1 {
		t.Errorf("the change's History line, before and after: %d", got)
	}
	_, read := a.Ask("GET", a.path+"/entries/"+id, ``, a.token)
	if entry := testapi.Field(read, "entry"); testapi.Field(entry, "createdByUserId") != author.String() || !strings.HasPrefix(testapi.Field(entry, "createdAt").(string), "2026-11-16T10:00") {
		t.Errorf("who entered it and when: %v", entry)
	}
}

// UC-033, AC-50.2, AC-16.2: an entry's notes hold at most 2000 characters; an approved entry's notes may change, and deleting is not enough to remove it;
// an offline edit of an approved entry is refused and the server's version stays.
func TestAC50_2_NotesChangeOnAnyEntryAndAnApprovedEntryStaysAsTheServerKeepsIt(t *testing.T) {
	a := approved(t, started)
	id := a.sent(a.item, a.table, 100)
	a.approve(id)
	if code, answer := a.Ask("PUT", a.path+"/entries/"+id+"/description", `{"description":"`+strings.Repeat("ن", 2001)+`"}`, a.token); code != 400 {
		t.Errorf("notes past the limit: %d %v", code, answer)
	}
	if code, answer := a.AskEachCallFailing("PUT", a.path+"/entries/"+id+"/description", `{"description":"`+strings.Repeat("ن", 2000)+`"}`, a.token); code != 200 {
		t.Errorf("notes of the limit on an approved entry: %d %v", code, answer)
	}
	if code, _ := a.Ask("DELETE", a.path+"/entries/"+id, ``, a.token); code != 403 {
		t.Errorf("deleting an approved entry: %d", code)
	}
	if code, _ := a.Ask("PUT", a.path+"/entries/"+id, a.purchase(id, 999, true, ""), a.token); code != 409 {
		t.Errorf("an offline edit of an approved entry: %d", code)
	}
	if _, read := a.Ask("GET", a.path+"/entries/"+id, ``, a.token); testapi.Field(testapi.Field(read, "entry"), "amount") != 100.0 {
		t.Errorf("the server's version: %v", read)
	}
}

// UC-033: a bill not approved is removed, draft, waiting or rejected, leaving nothing but its History; deleting is a permission of its own.
func TestUC033_ABillNotApprovedIsRemovedLeavingNothingButItsHistory(t *testing.T) {
	a := approved(t, started)
	rejected := a.sent(a.item, a.table, 100)
	a.Ask("POST", a.path+"/entries/"+rejected+"/reject", `{"reason":"x"}`, a.token)
	waiting, draft := a.sent(a.item, a.table, 200), a.draftOf(a.token, 300, nil)
	for _, id := range []string{rejected, waiting, draft} {
		if code, answer := a.AskEachCallFailing("DELETE", a.path+"/entries/"+id, ``, a.token); code != 200 {
			t.Errorf("delete: %d %v", code, answer)
		}
		if a.Count("SELECT count(*) FROM entries WHERE id = ?", id) != 0 || a.Count("SELECT count(*) FROM history WHERE record_id = ?", id) == 0 {
			t.Errorf("%s: the row stayed or its History went", id)
		}
	}
	notDeleting := slices.DeleteFunc(slices.Clone(fieldPermissions), func(permission string) bool { return permission == "DeleteEntries" })
	_, field := a.member("C", notDeleting...)
	own := a.draftOf(field, 50, nil)
	if code, _ := a.Ask("DELETE", a.path+"/entries/"+own, ``, field); code != 403 {
		t.Errorf("one's own draft without DeleteEntries: %d", code)
	}
}

// Findings row 201, UC-083, redix-app #105 R3: an opened entry reads itself by its id, someone else's draft and an entry that is not are not
// found; a list row carries its notes, account and payment method; the list gives the newest as many as asked, every one when not asked.
func TestRow201_UC083_AnEntryRowReadsItselfAndTheListGivesTheNewestAsAsked(t *testing.T) {
	a := approved(t, started)
	_, other := a.member("D", fieldPermissions...)
	first := a.draftOf(a.token, 100, map[string]any{"description": "بلاط"})
	if code, row := a.AskEachCallFailing("GET", a.path+"/entries/"+first+"/row", ``, a.token); code != 200 || testapi.Field(row, "id") != first {
		t.Errorf("its own row: %d %v", code, row)
	}
	for _, id := range []string{first, uuid.NewString()} {
		if code, _ := a.Ask("GET", a.path+"/entries/"+id+"/row", ``, other); code != 404 {
			t.Errorf("someone else's draft or none: %d", code)
		}
	}
	if row := a.listedRows("", a.token)[first]; row["description"] != "بلاط" || row["accountName"] != "حساب المؤسسة" || row["paymentMethodName"] != "شبكة" {
		t.Errorf("the list row: %v", row)
	}
	a.draftOf(a.token, 200, nil)
	a.Clock.Advance(1)
	newest := a.draftOf(a.token, 300, nil)
	if all, two := a.entryIDs("/entries", a.token), a.entryIDs("/entries?take=2", a.token); len(all) != 3 || len(two) != 2 || two[0] != newest {
		t.Errorf("every one %v, the newest two %v", all, two)
	}
}
