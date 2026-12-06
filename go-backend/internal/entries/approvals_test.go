// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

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
