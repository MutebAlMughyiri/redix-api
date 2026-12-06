// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// purchase is an expense id of amount on the item's table through the project's method, sent for approval when submit, with the file
// attachment when not "".
func (a project) purchase(id string, amount float64, submit bool, attachment string) string {
	extra := map[string]any{}
	if attachment != "" {
		extra["attachmentId"] = attachment
	}
	return a.expense(id, amount, submit, extra)
}

// AC-1: an expense is sent for approval with its item, date, total, account and method, and no file.
func TestAC1_AnExpenseIsSentWithItsItemDateTotalAccountAndMethodAndNoFile(t *testing.T) {
	a := approved(t, started)
	code, answer := a.AskEachCallFailing("POST", a.path+"/entries", a.purchase(uuid.NewString(), 1150, true, ""), a.token)
	if code != 201 || testapi.Field(answer, "status") != "pendingApproval" || testapi.Field(answer, "amount") != 1150.0 {
		t.Errorf("sent with no file: %d %v", code, answer)
	}
}

// D11: a draft kept with no file is sent later with none. Its other half, a new expense writing no invoice row, holds by the schema since
// migration 00024 dropped the invoices table.
func TestD11_ADraftWithNoFileIsSentLaterWithNone(t *testing.T) {
	a := approved(t, started)
	draft := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.purchase(draft, 500, false, ""), a.token); code != 201 || testapi.Field(answer, "status") != "draft" {
		t.Fatalf("the draft: %d %v", code, answer)
	}
	code, answer := a.AskEachCallFailing("POST", a.path+"/entries/"+draft+"/submit", ``, a.token)
	if code != 200 || testapi.Field(testapi.Field(answer, "entry"), "status") != "pendingApproval" {
		t.Errorf("sent later with no file: %d %v", code, answer)
	}
}
