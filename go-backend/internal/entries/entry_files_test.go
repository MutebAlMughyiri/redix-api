// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// filesOf is every file entry holds, as its own route answers them.
func (a project) filesOf(entry string) []map[string]any {
	a.t.Helper()
	_, read := a.Ask("GET", a.path+"/entries/"+entry, ``, a.token)
	var files []map[string]any
	for _, file := range testapi.Field(read, "attachments").([]any) {
		files = append(files, file.(map[string]any))
	}
	return files
}

// rolesOf is the role of each file entry holds, the oldest first.
func (a project) rolesOf(entry string) []string {
	var roles []string
	for _, file := range a.filesOf(entry) {
		roles = append(roles, file["role"].(string))
	}
	return roles
}

// contractOf is a contract of the item with a new contractor named contractor, worth value, or of an open value when it is 0; its id.
func (a project) contractOf(contractor string, value int) string {
	a.t.Helper()
	_, supplier := a.Ask("POST", a.path+"/suppliers", `{"name":"`+contractor+`"}`, a.token)
	if code, answer := a.Ask("POST", a.path+"/contracts", fmt.Sprintf(`{"supplierId":"%v","itemId":"%s","setId":"%s","value":%d,"isOpenValue":%t}`,
		testapi.Field(supplier, "id"), a.item, a.SetID(a.token, a.path, testapi.PaymentsSet), value, value == 0), a.token); code != 200 {
		a.t.Fatalf("the contract: %d %v", code, answer)
	}
	var contract string
	if err := a.Database.Read.QueryRow("SELECT id FROM contracts WHERE supplier_id = ?", testapi.Field(supplier, "id")).Scan(&contract); err != nil {
		a.t.Fatal(err)
	}
	return contract
}

// paymentBody is the request of a payment of amount on contract, sent for approval when submit, with what extra adds.
func (a project) paymentBody(id, contract string, amount float64, submit bool, extra map[string]any) string {
	fields := map[string]any{"paymentMethodId": a.method}
	maps.Copy(fields, extra)
	return a.entryBody(id, a.item, contract, amount, submit, fields)
}

// contractPayment is a contractor's payment of amount on a contract of the item, sent with the file receipt; the payment's id and the
// contract's.
func (a project) contractPayment(amount float64, receipt string) (string, string) {
	a.t.Helper()
	contract, id := a.contractOf("مؤسسة الإتقان", 34000), uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.paymentBody(id, contract, amount, true, map[string]any{"attachmentId": receipt}), a.token); code != 201 {
		a.t.Fatalf("the payment: %d %v", code, answer)
	}
	return id, contract
}

// AC-49.7, D5: every kind that pays something is listed, with or without a file, and each file takes its table's role: a purchase's an invoice,
// a contractor's payment a receipt, even on a contract disabled since, anything else another file.
func TestAC49_7_D5_EveryKindThatPaysSomethingIsListedAndEachFileTakesItsTablesRole(t *testing.T) {
	a := approved(t, started)
	withFile, draft := uuid.NewString(), uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.purchase(withFile, 200, true, a.kept("own.pdf")), a.token)
	a.Ask("POST", a.path+"/entries", a.purchase(draft, 1150, false, ""), a.token)
	payment, contract := a.contractPayment(3000, a.kept("receipt.pdf"))
	sale, table := a.sale()
	revenue := a.sent(sale, table, 70)
	capital := a.movement(a.capitalTable("C"), 500, false, true, a.token)
	if listed := a.entryIDs("/entries?attachable=true", a.token); len(listed) != 5 {
		t.Errorf("the entries a file may go on: %v", listed)
	}
	if code, answer := a.Ask("POST", a.path+"/contracts/"+contract+"/disable", ``, a.token); code != 200 {
		t.Fatalf("disable the contract: %d %v", code, answer)
	}
	for entry, roles := range map[string][]string{draft: {"invoice"}, payment: {"receipt", "receipt"}, capital: {"other"}, revenue: {"other"}} {
		if code, answer := a.AskEachCallFailing("POST", a.path+"/entries/"+entry+"/invoice", `{"attachmentId":"`+a.kept(entry+".pdf")+`"}`, a.token); code != 200 {
			t.Fatalf("share onto %s: %d %v", entry, code, answer)
		}
		if got := a.rolesOf(entry); !slices.Equal(got, roles) {
			t.Errorf("%s holds %v, want %v", entry, got, roles)
		}
	}
}
