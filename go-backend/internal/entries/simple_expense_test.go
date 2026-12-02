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
	extra := map[string]any{"paymentMethodId": a.method}
	if attachment != "" {
		extra["attachmentId"] = attachment
	}
	return a.entryBody(id, a.item, a.table, amount, submit, extra)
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

// D14: a deduction, an expense below zero, says why in its description; a blank one is refused deductionNeedsDescription.
func TestD14_ADeductionSaysWhyInItsDescription(t *testing.T) {
	a := approved(t, started)
	for _, description := range []string{"", "   "} {
		body := a.entryBody(uuid.NewString(), a.item, a.table, -136, false, map[string]any{"paymentMethodId": a.method, "description": description})
		if code, answer := a.Ask("POST", a.path+"/entries", body, a.token); code != 400 || testapi.Field(answer, "code") != "deductionNeedsDescription" {
			t.Errorf("a deduction described %q: %d %v", description, code, answer)
		}
	}
	body := a.entryBody(uuid.NewString(), a.item, a.table, -136, false, map[string]any{"paymentMethodId": a.method, "description": "خصم من المورد"})
	if code, answer := a.Ask("POST", a.path+"/entries", body, a.token); code != 201 || testapi.Field(answer, "amount") != -136.0 {
		t.Errorf("a deduction that says why: %d %v", code, answer)
	}
}

// BR-22: one file is on one expense: the same file on a second expense is refused invoiceAlreadyAttached, and the same file sent again is the
// same file, refused the same way; a file kept and on no entry is free to use.
func TestBR22_OneFileIsOnOneExpense(t *testing.T) {
	a := approved(t, started)
	file := a.kept("invoice.pdf")
	if code, answer := a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 1150, false, file), a.token); code != 201 {
		t.Fatalf("the first expense: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 1150, false, file), a.token); code != 409 ||
		testapi.Field(answer, "code") != "invoiceAlreadyAttached" {
		t.Errorf("the same file on a second expense: %d %v", code, answer)
	}
	again := a.kept("invoice.pdf")
	if again != file {
		t.Errorf("the same file sent again is a new file: %s, first %s", again, file)
	}
	if code, answer := a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 1150, false, again), a.token); code != 409 ||
		testapi.Field(answer, "code") != "invoiceAlreadyAttached" {
		t.Errorf("the same file sent again, on a second expense: %d %v", code, answer)
	}
	a.kept("unused.pdf")
	free := a.kept("free.pdf")
	if code, answer := a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 1150, false, free), a.token); code != 201 {
		t.Errorf("a file kept and on no entry: %d %v", code, answer)
	}
}
