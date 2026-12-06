// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"slices"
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

// descriptionRequired makes the purchases' «الوصف» required, as their manager does.
func (a project) descriptionRequired() { a.requires(testapi.PurchasesSet, "الوصف", true) }

// UC-028, D3: a draft with its file is sent and waits for approval.
func TestUC028_ADraftWithItsFileIsSentAndIsPending(t *testing.T) {
	a := approved(t, started)
	id := a.draftOf(a.token, 200, map[string]any{"attachmentId": a.kept("invoice.pdf")})
	code, answer := a.AskEachCallFailing("POST", a.path+"/entries/"+id+"/submit", ``, a.token)
	if code != 200 || testapi.Field(testapi.Field(answer, "entry"), "status") != "pendingApproval" {
		t.Errorf("sent: %d %v", code, answer)
	}
}

// FR-41: sending names every required column left empty, as entryIncomplete; what a draft holds is what answers its columns.
func TestFR41_EveryRequiredColumnLeftEmptyIsNamedAndWhatADraftHoldsAnswersIt(t *testing.T) {
	a := approved(t, started)
	_, key := a.columnOf("اللون", "text", true)
	a.descriptionRequired()
	empty := a.draftOf(a.token, 200, nil)
	code, answer := a.AskEachCallFailing("POST", a.path+"/entries/"+empty+"/submit", ``, a.token)
	missing := testapi.Field(answer, "missing")
	if code != 400 || testapi.Field(answer, "code") != "entryIncomplete" || missing == nil || !slices.Contains(missing.([]any), any(a.keyOf("الوصف"))) ||
		!slices.Contains(missing.([]any), any(key)) {
		t.Errorf("an empty draft: %d %v", code, answer)
	}
	held := a.draftOf(a.token, 200, map[string]any{"description": "أسمنت", "columnValues": map[string]string{key: "أبيض"}})
	if code, answer := a.submitted(held, a.token); code != 200 {
		t.Errorf("a draft holding them: %d %v", code, answer)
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
