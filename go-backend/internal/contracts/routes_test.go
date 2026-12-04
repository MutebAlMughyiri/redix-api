// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// project is an approved project with a supplier and an expense item, and its manager's token.
type project struct {
	*testapi.API
	t                           *testing.T
	token, path, supplier, item string
}

func approved(t *testing.T) project {
	a := project{API: testapi.New(t), t: t}
	a.token, a.path = a.ApprovedProject()
	a.supplier = a.supplierNamed("مؤسسة الإتقان")
	a.item = a.itemOf("العظم", "expenses")
	return a
}

// supplierNamed adds an approved supplier called name; its id.
func (a project) supplierNamed(name string) string {
	a.t.Helper()
	code, answer := a.Ask("POST", a.path+"/suppliers", `{"name":"`+name+`"}`, a.token)
	if code != 201 {
		a.t.Fatalf("supplier: %d %v", code, answer)
	}
	return testapi.Field(answer, "id").(string)
}

// itemOf adds an item called name on side, standing alone; its id.
func (a project) itemOf(name, side string) string {
	a.t.Helper()
	code, item := a.NewItem(a.token, a.path, "", name, side)
	if code != 201 {
		a.t.Fatalf("item: %d %v", code, item)
	}
	return testapi.Field(item, "id").(string)
}

// set is the id of the project's column set called name.
func (a project) set(name string) string { return a.SetID(a.token, a.path, name) }

// terms is a contract's body: its parties, its columns and the fields extra sets.
func (a project) terms(extra map[string]any) string {
	body := map[string]any{"supplierId": a.supplier, "itemId": a.item, "setId": a.set(testapi.PaymentsSet), "value": 1000, "isOpenValue": false}
	for name, value := range extra {
		body[name] = value
	}
	sent, _ := json.Marshal(body)
	return string(sent)
}

// added adds the contract body as the manager, wanting 200; its id.
func (a project) added(body string) string {
	a.t.Helper()
	if code, answer := a.AskEachCallFailing("POST", a.path+"/contracts", body, a.token); code != 200 {
		a.t.Fatalf("contract: %d %v", code, answer)
	}
	listed := a.listed()
	return testapi.Field(listed[len(listed)-1], "id").(string)
}

// listed is the project's contracts, in their order.
func (a project) listed() []any {
	a.t.Helper()
	code, contracts := a.Ask("GET", a.path+"/contracts", ``, a.token)
	if code != 200 {
		a.t.Fatalf("contracts: %d %v", code, contracts)
	}
	return contracts.([]any)
}

// one is the listed contract id.
func (a project) one(id string) map[string]any {
	a.t.Helper()
	for _, contract := range a.listed() {
		if testapi.Field(contract, "id") == id {
			return contract.(map[string]any)
		}
	}
	a.t.Fatalf("contract %s is not listed", id)
	return nil
}

// refused wants the body sent with method to path refused with status and code.
func (a project) refused(method, path, body string, status int, code string) {
	a.t.Helper()
	if got, answer := a.Ask(method, a.path+path, body, a.token); got != status || testapi.Field(answer, "code") != code {
		a.t.Errorf("%s %s %s: %d %v, want %d %s", method, path, body, got, answer, status, code)
	}
}

// FR-07: Finance adds a contract with its contractor, item and value, which answers its parties, that no payment names it, and its whole value
// remaining.
func TestFR07_FinanceAddsAContractWithItsContractorItemAndValue(t *testing.T) {
	a := approved(t)
	contract := a.one(a.added(a.terms(nil)))
	if contract["supplierName"] != "مؤسسة الإتقان" || contract["itemName"] != "العظم" || contract["setId"] != a.set(testapi.PaymentsSet) || contract["value"] != 1000.0 || contract["remaining"] != 1000.0 ||
		contract["paid"] != 0.0 || contract["supplierId"] != a.supplier || contract["itemId"] != a.item || contract["hasPayments"] != false {
		t.Errorf("the contract: %v", contract)
	}
}

// FR-07, UC-021: a contract holds the documents it is added or amended with, each once and each a History line, and takes none the project does
// not hold; amended to another item, it goes last among that item's tables.
func TestFR07_UC021_AContractHoldsItsDocumentsEachOnceAndGoesLastOnAnItemItIsMovedTo(t *testing.T) {
	a := approved(t)
	var files []string
	for _, name := range []string{"first.pdf", "second.pdf"} {
		code, answer := a.AskWithFile(a.path+"/attachments", name, []byte("%PDF-1.4 "+name), a.token, nil)
		if code >= 300 {
			t.Fatalf("keeping %s: %d %v", name, code, answer)
		}
		files = append(files, answer["id"].(string))
	}
	id := a.added(a.terms(map[string]any{"attachmentIds": files[:1]}))
	a.refused("PUT", "/contracts/"+id, a.terms(map[string]any{"attachmentIds": []string{uuid.NewString()}}), 400, "unknownAttachment")
	other := a.itemOf("اللياسة", "expenses")
	if code, answer := a.AskEachCallFailing("PUT", a.path+"/contracts/"+id, a.terms(map[string]any{"attachmentIds": files, "itemId": other}), a.token); code != 200 {
		t.Fatalf("amending: %d %v", code, answer)
	}
	contract := a.one(id)
	if documents := contract["documents"].([]any); len(documents) != 2 || contract["itemId"] != other {
		t.Errorf("the contract: %v", contract)
	}
	if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'ContractAttachments' AND action = 'Attach' AND record_id = ?", id); got != 2 {
		t.Errorf("History lines of its documents: %d", got)
	}
}

// AC-07.2: an open-value contract keeps no value.
func TestAC07_2_AnOpenValueContractKeepsNoValue(t *testing.T) {
	a := approved(t)
	if contract := a.one(a.added(a.terms(map[string]any{"value": 500, "isOpenValue": true}))); contract["value"] != 0.0 || contract["isOpenValue"] != true {
		t.Errorf("the open-value contract: %v", contract)
	}
}

// NFR-04: a value is above zero with at most two decimals; a unit price and a quantity are not below zero with at most two decimals; notes hold
// at most 1000 characters.
func TestNFR04_AContractsFiguresAndNotesAreChecked(t *testing.T) {
	a := approved(t)
	for _, refused := range []struct {
		extra map[string]any
		code  string
	}{
		{map[string]any{"value": 0}, "invalidValue"}, {map[string]any{"value": -1}, "invalidValue"}, {map[string]any{"value": 1.005}, "invalidValue"},
		{map[string]any{"unitPrice": -1}, "invalidUnitPrice"}, {map[string]any{"unitPrice": 1.005}, "invalidUnitPrice"},
		{map[string]any{"quantity": -1}, "invalidQuantity"}, {map[string]any{"quantity": 1.005}, "invalidQuantity"},
		{map[string]any{"notes": strings.Repeat("ن", 1001)}, "invalidNotes"},
	} {
		a.refused("POST", "/contracts", a.terms(refused.extra), 400, refused.code)
	}
	a.added(a.terms(map[string]any{"value": 1.25, "unitPrice": 0, "quantity": 2.5, "notes": strings.Repeat("ن", 1000)}))
}

// BR-15, BR-33, redix-api #193 R24: the contractor is an active supplier of the project, the item an expense one that is not disabled, and the columns a
// set of the project's.
func TestBR15_R193_R24_TheContractorIsAnActiveSupplierTheItemAnActiveExpenseOneAndTheColumnsTheProjects(t *testing.T) {
	a := approved(t)
	disabled := a.supplierNamed("مورد معطل")
	a.Ask("POST", a.path+"/suppliers/"+disabled+"/disable", ``, a.token)
	otherToken, other := a.ApprovedProject()
	_, theirs := a.Ask("POST", other+"/suppliers", `{"name":"مورد آخر"}`, otherToken)
	for _, supplier := range []string{uuid.NewString(), disabled, testapi.Field(theirs, "id").(string)} {
		a.refused("POST", "/contracts", a.terms(map[string]any{"supplierId": supplier}), 400, "unknownSupplier")
	}
	revenue, idle := a.itemOf("الإيجار", "revenue"), a.itemOf("الحراسة", "expenses")
	a.Ask("POST", a.path+"/items/"+idle+"/disable", ``, a.token)
	for _, item := range []string{revenue, idle} {
		a.refused("POST", "/contracts", a.terms(map[string]any{"itemId": item}), 400, "itemNotOffered")
	}
	theirSet := a.SetID(otherToken, other, testapi.PaymentsSet)
	if code, answer := a.Ask("POST", a.path+"/contracts", a.terms(map[string]any{"setId": theirSet}), a.token); code != 404 {
		t.Errorf("another project's columns: %d %v", code, answer)
	}
}

// UC-020: an amendment changes the terms and keeps the contractor, may make the contract open-value, and is refused as adding is.
func TestUC020_AnAmendmentChangesTheTermsAndKeepsTheContractor(t *testing.T) {
	a := approved(t)
	id := a.added(a.terms(nil))
	if code, answer := a.AskEachCallFailing("PUT", a.path+"/contracts/"+id, `{"value":2000,"isOpenValue":false,"notes":"ملحق"}`, a.token); code != 200 {
		t.Fatalf("amend: %d %v", code, answer)
	}
	if contract := a.one(id); contract["value"] != 2000.0 || contract["notes"] != "ملحق" || contract["supplierId"] != a.supplier {
		t.Errorf("amended: %v", contract)
	}
	a.refused("PUT", "/contracts/"+id, `{"value":-5,"isOpenValue":false}`, 400, "invalidValue")
	a.Ask("PUT", a.path+"/contracts/"+id, `{"value":0,"isOpenValue":true}`, a.token)
	if contract := a.one(id); contract["isOpenValue"] != true || contract["value"] != 0.0 {
		t.Errorf("made open-value: %v", contract)
	}
}

// UC-020: a contract's parties change while no payment names it, in a History line old and new, new ones refused as adding refuses them; any
// payment, a draft too, holds them, the refusal changing nothing, while the terms still change.
func TestUC020_AContractsPartiesChangeWhileItHasNoPaymentsAndAnyPaymentHoldsThem(t *testing.T) {
	a := approved(t)
	id := a.added(a.terms(nil))
	second := a.supplierNamed("مؤسسة البناء")
	a.refused("PUT", "/contracts/"+id, `{"value":1000,"isOpenValue":false,"supplierId":"`+uuid.NewString()+`"}`, 400, "unknownSupplier")
	if code, answer := a.AskEachCallFailing("PUT", a.path+"/contracts/"+id, `{"value":1000,"isOpenValue":false,"supplierId":"`+second+`"}`, a.token); code != 200 {
		t.Fatalf("new contractor: %d %v", code, answer)
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Contracts' AND record_id = ? AND action = 'Update' AND before LIKE ? AND after LIKE ?`, id,
		"%"+a.supplier+"%", "%"+second+"%"); got != 1 {
		t.Errorf("History lines with the old and new contractor: %d", got)
	}
	var account, method string
	a.Ask("POST", a.path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, a.token)
	if err := a.Database.Read.QueryRow("SELECT id FROM accounts").Scan(&account); err != nil {
		t.Fatal(err)
	}
	a.Ask("POST", a.path+"/payment-methods", `{"name":"شبكة"}`, a.token)
	if err := a.Database.Read.QueryRow("SELECT id FROM payment_methods WHERE project_id = ?", strings.TrimPrefix(a.path, "/projects/")).Scan(&method); err != nil {
		t.Fatal(err)
	}
	draft, _ := json.Marshal(map[string]any{"id": uuid.NewString(), "itemId": a.item, "tableId": id, "date": "2026-11-16", "movement": "plus", "amount": 300, "accountId": account,
		"paymentMethodId": method, "description": "", "columnValues": map[string]string{}})
	if code, answer := a.Ask("POST", a.path+"/entries", string(draft), a.token); code != 201 {
		t.Fatalf("a draft payment: %d %v", code, answer)
	}
	if code, answer := a.AskEachCallFailing("PUT", a.path+"/contracts/"+id, `{"value":1000,"isOpenValue":false,"supplierId":"`+a.supplier+`"}`, a.token); code != 409 ||
		testapi.Field(answer, "code") != "contractHasPayments" {
		t.Errorf("new parties on a contract with a payment: %d %v", code, answer)
	}
	if contract := a.one(id); contract["supplierId"] != second || contract["hasPayments"] != true {
		t.Errorf("after the refusal: %v", contract)
	}
	if code, answer := a.Ask("PUT", a.path+"/contracts/"+id, `{"value":3000,"isOpenValue":false}`, a.token); code != 200 || a.one(id)["value"] != 3000.0 {
		t.Errorf("its terms: %d %v", code, answer)
	}
}

// UC-020: every change of a contract is a History line; disabled, a contract stays on the list and is enabled again; contracts show in the order
// added.
func TestUC020_EveryChangeIsInTheHistoryADisabledContractStaysListedAndTheOrderIsTheAddingOrder(t *testing.T) {
	a := approved(t)
	first := a.added(a.terms(nil))
	a.Ask("PUT", a.path+"/contracts/"+first, `{"value":2000,"isOpenValue":false}`, a.token)
	if code, answer := a.AskEachCallFailing("POST", a.path+"/contracts/"+first+"/disable", ``, a.token); code != 200 {
		t.Fatalf("disable: %d %v", code, answer)
	}
	if contract := a.one(first); contract["isActive"] != false {
		t.Errorf("disabled: %v", contract)
	}
	if code, answer := a.AskEachCallFailing("POST", a.path+"/contracts/"+first+"/enable", ``, a.token); code != 200 || a.one(first)["isActive"] != true {
		t.Errorf("enabled: %d %v", code, answer)
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Contracts' AND record_id = ?`, first); got < 4 {
		t.Errorf("History lines of four changes: %d", got)
	}
	second, third := a.added(a.terms(map[string]any{"value": 2})), a.added(a.terms(map[string]any{"value": 3}))
	var order []any
	for _, contract := range a.listed() {
		order = append(order, testapi.Field(contract, "id"))
	}
	if !slices.Equal(order, []any{first, second, third}) {
		t.Errorf("the order: %v", order)
	}
}

// BR-31, BR-33, AC-04.1: everyone with access reads the contracts and only Finance changes them; one project's contracts are never another's;
// a finished project refuses every change and stays readable.
func TestBR31_BR33_AC04_1_WhoReadsAndChangesContracts(t *testing.T) {
	a := approved(t)
	id := a.added(a.terms(nil))
	readerID, reader := a.Person("reader")
	a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ReadProject')`, uuid.NewString(), strings.TrimPrefix(a.path, "/projects/"),
		readerID)
	if code, listed := a.Ask("GET", a.path+"/contracts", ``, reader); code != 200 || len(listed.([]any)) != 1 {
		t.Errorf("the reader reads: %d %v", code, listed)
	}
	if code, _ := a.Ask("POST", a.path+"/contracts", a.terms(nil), reader); code != 403 {
		t.Errorf("the reader adds: %d", code)
	}
	otherToken, other := a.ApprovedProject()
	if code, _ := a.Ask("POST", other+"/contracts/"+id+"/disable", ``, otherToken); code != 404 {
		t.Errorf("another project's route: %d", code)
	}
	a.Ask("POST", a.path+"/close", ``, a.token)
	a.refused("POST", "/contracts", a.terms(nil), 409, "projectFinished")
	a.refused("PUT", "/contracts/"+id, `{"value":2000,"isOpenValue":false}`, 409, "projectFinished")
	a.refused("POST", "/contracts/"+id+"/disable", ``, 409, "projectFinished")
	if len(a.listed()) != 1 {
		t.Error("a finished project's contracts are not readable")
	}
}
