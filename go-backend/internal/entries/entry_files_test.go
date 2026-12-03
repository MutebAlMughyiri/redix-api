// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// shared puts file on entry as token's holder: the status and the answer.
func (a project) shared(entry, file, token string) (int, any) {
	return a.Ask("POST", a.path+"/entries/"+entry+"/invoice", `{"attachmentId":"`+file+`"}`, token)
}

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
	a.takesContracts()
	if code, answer := a.Ask("POST", a.path+"/contracts", fmt.Sprintf(`{"supplierId":"%v","itemId":"%s","value":%d,"isOpenValue":%t}`, testapi.Field(supplier, "id"), a.item,
		value, value == 0), a.token); code != 200 {
		a.t.Fatalf("the contract: %d %v", code, answer)
	}
	var contract string
	if err := a.Database.Read.QueryRow("SELECT id FROM contracts WHERE supplier_id = ?", testapi.Field(supplier, "id")).Scan(&contract); err != nil {
		a.t.Fatal(err)
	}
	return contract
}

// takesContracts makes the item one of purchases and contracts, its contracts asked the payments' set.
func (a project) takesContracts() {
	a.t.Helper()
	a.Ask("PUT", a.path+"/items/"+a.item+"/type", `{"type":"both","contractsSetId":"`+a.SetID(a.token, a.path, testapi.PaymentsSet)+`"}`, a.token)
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
// a contractor's payment a receipt, even on a contract disabled since, a partner's money a bank receipt, anything else another file.
func TestAC49_7_D5_EveryKindThatPaysSomethingIsListedAndEachFileTakesItsTablesRole(t *testing.T) {
	a := approved(t, started)
	withFile, draft := uuid.NewString(), uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.purchase(withFile, 200, true, a.kept("own.pdf")), a.token)
	a.Ask("POST", a.path+"/entries", a.purchase(draft, 1150, false, ""), a.token)
	payment, contract := a.contractPayment(3000, a.kept("receipt.pdf"))
	sale, table := a.sale()
	revenue := a.sent(sale, table, 70)
	capital := a.movement(a.partnerNamed("C", ""), 500, false, true, a.token)
	if listed := a.entryIDs("/entries?attachable=true", a.token); len(listed) != 5 {
		t.Errorf("the entries a file may go on: %v", listed)
	}
	if code, answer := a.Ask("POST", a.path+"/contracts/"+contract+"/disable", ``, a.token); code != 200 {
		t.Fatalf("disable the contract: %d %v", code, answer)
	}
	for entry, roles := range map[string][]string{draft: {"invoice"}, payment: {"receipt", "receipt"}, capital: {"bankReceipt"}, revenue: {"other"}} {
		if code, answer := a.AskEachCallFailing("POST", a.path+"/entries/"+entry+"/invoice", `{"attachmentId":"`+a.kept(entry+".pdf")+`"}`, a.token); code != 200 {
			t.Fatalf("share onto %s: %d %v", entry, code, answer)
		}
		if got := a.rolesOf(entry); !slices.Equal(got, roles) {
			t.Errorf("%s holds %v, want %v", entry, got, roles)
		}
	}
}

// AC-49.7, D1, redix-api #119: a deduction, a credit note and a removed entry are not listed and cannot take a file: the first two refused as
// entryNotAttachable, a removed one not found, as on every route of an entry.
func TestAC49_7_D1_ADeductionACreditNoteAndARemovedEntryAreNotListedAndCannotTakeOne(t *testing.T) {
	a := approved(t, started)
	deduction := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.entryBody(deduction, a.item, a.table, -50, false, map[string]any{"paymentMethodId": a.method,
		"description": "خصم من المورد"}), a.token); code != 201 {
		t.Fatalf("the deduction: %d %v", code, answer)
	}
	_, _, credit := a.entryType()
	creditNote := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.typed(creditNote, 30, credit, false, nil), a.token); code != 201 {
		t.Fatalf("the credit note: %d %v", code, answer)
	}
	removed := a.approvedExpense(200)
	_, remover := a.remover()
	a.removed(removed, remover)
	if listed := a.entryIDs("/entries?attachable=true", a.token); len(listed) != 0 {
		t.Errorf("listed: %v", listed)
	}
	for entry, refused := range map[string][2]any{deduction: {409, "entryNotAttachable"}, creditNote: {409, "entryNotAttachable"}, removed: {404, "notFound"}} {
		if code, answer := a.shared(entry, a.kept(entry+".pdf"), a.token); code != refused[0] || testapi.Field(answer, "code") != refused[1] {
			t.Errorf("%s: %d %v", entry, code, answer)
		}
	}
}

// AC-49.8, AC-49.10, R5, R9: an entry with a file is listed and keeps both after the attach; its own route carries every file it holds, the
// oldest first, each with its role, name, type and the moment it came, in UTC, and the inbox opens its own file, the oldest.
func TestAC49_8_AC49_10_R5_R9_AnEntryKeepsEveryFileTheOldestFirst(t *testing.T) {
	a := approved(t, started)
	entry, own := uuid.NewString(), a.kept("own.pdf")
	a.Ask("POST", a.path+"/entries", a.purchase(entry, 1150, true, own), a.token)
	a.Clock.Advance(60e9)
	second := a.kept("second.pdf")
	if listed := a.entryIDs("/entries?attachable=true", a.token); !slices.Equal(listed, []any{entry}) {
		t.Errorf("listed: %v", listed)
	}
	if code, answer := a.shared(entry, second, a.token); code != 200 || testapi.Field(answer, "status") != "pendingApproval" {
		t.Fatalf("share: %d %v", code, answer)
	}
	files := a.filesOf(entry)
	if len(files) != 2 || files[0]["attachmentId"] != own || files[1]["attachmentId"] != second {
		t.Fatalf("the files: %v", files)
	}
	for i, name := range []string{"own.pdf", "second.pdf"} {
		if file := files[i]; file["role"] != "invoice" || file["fileName"] != name || file["contentType"] != "application/pdf" ||
			!strings.HasSuffix(file["uploadedAt"].(string), "Z") {
			t.Errorf("file %d: %v", i, file)
		}
	}
	_, inbox := a.Ask("GET", a.path+"/entries/pending", ``, a.token)
	if got := testapi.Field(inbox.([]any)[0], "attachmentId"); got != own {
		t.Errorf("the inbox opens %v, want the entry's own file", got)
	}
}

// AC-49.10: an entry with no file carries none, and none of another entry's.
func TestAC49_10_AnEntryWithNoFileCarriesNone(t *testing.T) {
	a := approved(t, started)
	with, without := uuid.NewString(), uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.purchase(with, 200, true, a.kept("own.pdf")), a.token)
	a.Ask("POST", a.path+"/entries", a.purchase(without, 300, true, ""), a.token)
	if files := a.filesOf(without); len(files) != 0 {
		t.Errorf("the entry with no file carries %v", files)
	}
}

// R5: an edit keeps the file shared onto the entry, and a file chosen in the form replaces only the entry's own.
func TestR5_AnEditKeepsTheSharedFileAndAFileChosenInTheFormReplacesOnlyItsOwn(t *testing.T) {
	a := approved(t, started)
	entry, own := uuid.NewString(), a.kept("own.pdf")
	a.Ask("POST", a.path+"/entries", a.purchase(entry, 1150, false, own), a.token)
	shared := a.kept("shared.pdf")
	a.shared(entry, shared, a.token)
	if code, answer := a.Ask("PUT", a.path+"/entries/"+entry, a.entryBody(entry, a.item, a.table, 1150, false, map[string]any{"paymentMethodId": a.method,
		"attachmentId": own, "description": "بعد المشاركة"}), a.token); code != 200 {
		t.Fatalf("the edit: %d %v", code, answer)
	}
	chosen := a.kept("chosen.pdf")
	if code, answer := a.Ask("PUT", a.path+"/entries/"+entry, a.purchase(entry, 1150, false, chosen), a.token); code != 200 {
		t.Fatalf("the edit with a new file: %d %v", code, answer)
	}
	var held []any
	for _, file := range a.filesOf(entry) {
		held = append(held, file["attachmentId"])
	}
	if len(held) != 2 || !slices.Contains(held, any(shared)) || !slices.Contains(held, any(chosen)) {
		t.Errorf("the entry holds %v, want the shared file and the chosen one", held)
	}
}

// AC-49.9, R7, R8: someone lists and puts a file on their own entries; whoever manages any entry lists and attaches to others' too, never
// their drafts; the list and the attach agree.
func TestAC49_9_R7_R8_EachListsAndAttachesToWhatTheyMayHandle(t *testing.T) {
	a := approved(t, started)
	mine := a.approvedExpense(200)
	_, field := a.member("C", fieldPermissions...)
	theirs, theirDraft := a.fieldEntry(field, true), a.fieldEntry(field, false)
	if listed := a.entryIDs("/entries?attachable=true", field); !slices.Contains(listed, any(theirs)) || slices.Contains(listed, any(mine)) {
		t.Errorf("the field's list: %v", listed)
	}
	if code, answer := a.shared(theirs, a.kept("theirs.pdf"), field); code != 200 {
		t.Errorf("onto their own: %d %v", code, answer)
	}
	if code, answer := a.shared(mine, a.kept("mine.pdf"), field); code != 403 || testapi.Field(answer, "code") != "notYourEntry" {
		t.Errorf("the field onto another's: %d %v", code, answer)
	}
	if listed := a.entryIDs("/entries?attachable=true", a.token); !slices.Contains(listed, any(theirs)) || slices.Contains(listed, any(theirDraft)) {
		t.Errorf("the manager's list: %v", listed)
	}
	if code, answer := a.shared(theirDraft, a.kept("draft.pdf"), a.token); code != 403 || testapi.Field(answer, "code") != "notYourEntry" {
		t.Errorf("the manager onto another's draft: %d %v", code, answer)
	}
}

// AC-49.5, R10, D15: a file goes on an entry of any status, which keeps it and its figures, a History line is written, and nobody is asked to
// decide again.
func TestAC49_5_R10_D15_AFileChangesNoStatusNoFigureAndAsksNobodyAgain(t *testing.T) {
	a := approved(t, started)
	_, decider := a.member("D", "ReadProject", "ApproveEntries")
	waiting, draft, approvedOne := a.sent(a.item, a.table, 200), uuid.NewString(), a.approvedExpense(115)
	a.Ask("POST", a.path+"/entries", a.purchase(draft, 200, false, ""), a.token)
	told := len(a.told(decider))
	for entry, status := range map[string]string{waiting: "pendingApproval", draft: "draft", approvedOne: "approved"} {
		if code, answer := a.shared(entry, a.kept(entry+".pdf"), a.token); code != 200 || testapi.Field(answer, "status") != status {
			t.Errorf("%s: %d %v", status, code, answer)
		}
	}
	if _, read := a.Ask("GET", a.path+"/entries/"+approvedOne, ``, a.token); testapi.Field(testapi.Field(read, "entry"), "amount") != 115.0 {
		t.Errorf("the approved entry's figures: %v", read)
	}
	if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'EntryAttachments' AND action = 'Create'"); got != 3 {
		t.Errorf("History lines of the files: %d", got)
	}
	if got := len(a.told(decider)); got != told {
		t.Errorf("the decider was told %d more", got-told)
	}
}

// G1, BR-22: a file already on an entry is refused, onto the same entry too, and a file there is none of is unknownAttachment.
func TestG1_BR22_AFileAlreadyOnAnEntryIsRefusedAndAnUnknownOne(t *testing.T) {
	a := approved(t, started)
	first, second := a.sent(a.item, a.table, 200), a.sent(a.item, a.table, 200)
	file := a.kept("invoice.pdf")
	a.shared(first, file, a.token)
	for _, entry := range []string{second, first} {
		if code, answer := a.shared(entry, file, a.token); code != 409 || testapi.Field(answer, "code") != "invoiceAlreadyAttached" {
			t.Errorf("again: %d %v", code, answer)
		}
	}
	if code, answer := a.shared(second, uuid.NewString(), a.token); code != 400 || testapi.Field(answer, "code") != "unknownAttachment" {
		t.Errorf("no such file: %d %v", code, answer)
	}
}
