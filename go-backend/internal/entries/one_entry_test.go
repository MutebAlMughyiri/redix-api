// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// entryBody is an entry id of amount on item's table today, as Add entry sends it, sent for approval when submit, with what extra adds or
// changes.
func (a project) entryBody(id, item, table string, amount float64, submit bool, extra map[string]any) string {
	body := map[string]any{"id": id, "itemId": item, "tableId": table, "date": a.Clock.Now().Format("2006-01-02"), "amount": amount, "accountId": a.account,
		"description": "", "columnValues": map[string]string{}, "submit": submit}
	maps.Copy(body, extra)
	sent, _ := json.Marshal(body)
	return string(sent)
}

// tablesOffered is every table Add entry offers token's holder.
func (a project) tablesOffered(token string) []string {
	a.t.Helper()
	code, categories := a.Ask("GET", a.path+"/entry-tables", ``, token)
	if code != 200 {
		a.t.Fatalf("entry tables: %d %v", code, categories)
	}
	var tables []string
	for _, category := range categories.([]any) {
		for _, item := range testapi.Field(category, "items").([]any) {
			for _, table := range testapi.Field(item, "tables").([]any) {
				tables = append(tables, testapi.Field(table, "id").(string))
			}
		}
	}
	return tables
}

// BR-30, redix-app #110 R11: Add entry offers a partner and a revenue table only to whoever holds MoveMoney, and an expense table to whoever holds
// RecordEntries; the route answers unknownTable for any other, so the picker and the route offer the same tables.
func TestBR30_R11_ThePickerAndTheRouteOfferTheSameTables(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	_, sale := a.sale()
	_, recorder := a.member("B", "ReadProject", "AddSupplier", "RecordEntries", "DeleteEntries", "AttachFiles", "SeeReports")
	_, reader := a.member("C", "ReadProject", "SeeReports")
	if offered := a.tablesOffered(a.token); !slices.Contains(offered, partner) || !slices.Contains(offered, sale) || !slices.Contains(offered, a.table) {
		t.Errorf("whoever holds both: %v", offered)
	}
	if offered := a.tablesOffered(recorder); slices.Contains(offered, partner) || slices.Contains(offered, sale) || !slices.Contains(offered, a.table) {
		t.Errorf("whoever records entries but moves no money: %v", offered)
	}
	body := a.entryBody(uuid.NewString(), a.capitalItem(), partner, 100, true, nil)
	if code, answer := a.Ask("POST", a.path+"/entries", body, recorder); code != 400 || testapi.Field(answer, "code") != "unknownTable" {
		t.Errorf("a partner's money without MoveMoney: %d %v", code, answer)
	}
	if offered := a.tablesOffered(reader); len(offered) != 0 {
		t.Errorf("whoever only reads: %v", offered)
	}
}

// redix-app #110 R13, R14: a partner's money sent for approval waits as an expense does; rejected, it is fixed and sent again.
func TestR110_R13_R14_ARejectedPartnerEntryIsFixedAndSentAgain(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	id := a.movement(partner, 500, false, true, a.token)
	if code, answer := a.Ask("GET", a.path+"/entries/"+id, ``, a.token); code != 200 || testapi.Field(testapi.Field(answer, "entry"), "status") != "pendingApproval" {
		t.Fatalf("sent: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", a.path+"/entries/"+id+"/reject", `{"reason":"أرفق إيصال التحويل"}`, a.token); code != 200 {
		t.Fatalf("reject: %d %v", code, answer)
	}
	code, answer := a.AskEachCallFailing("PUT", a.path+"/entries/"+id, a.entryBody(id, a.capitalItem(), partner, 600, true, nil), a.token)
	if code != 200 || testapi.Field(answer, "status") != "pendingApproval" || testapi.Field(answer, "amount") != 600.0 {
		t.Errorf("fixed and sent again: %d %v", code, answer)
	}
}

// redix-app #110 R14: an entry read to be changed names its table, whatever its kind: a partner's money, revenue, a purchase's draft.
func TestR110_R14_AnEntryReadToBeChangedNamesItsTableWhateverItsKind(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	sale, saleTable := a.sale()
	draft := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.entryBody(draft, a.item, a.table, 1150, false, map[string]any{"paymentMethodId": a.method}), a.token); code != 201 {
		t.Fatalf("draft: %d %v", code, answer)
	}
	for id, want := range map[string][2]string{
		a.movement(partner, 500, false, true, a.token): {"capitalIn", partner},
		a.sent(sale, saleTable, 70):                    {"revenue", saleTable},
		draft:                                          {"purchase", a.table},
	} {
		_, answer := a.Ask("GET", a.path+"/entries/"+id, ``, a.token)
		if testapi.Field(testapi.Field(answer, "entry"), "kind") != want[0] || testapi.Field(answer, "tableId") != want[1] {
			t.Errorf("%s: %v", want[0], answer)
		}
	}
}

// redix-app #110 R15: a partner's money posted twice is one entry: the second answers the first.
func TestR110_R15_APartnerEntryPostedTwiceIsOneEntry(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	id := uuid.NewString()
	body := a.entryBody(id, a.capitalItem(), partner, 500, true, nil)
	if code, answer := a.Ask("POST", a.path+"/entries", body, a.token); code != 201 {
		t.Fatalf("first: %d %v", code, answer)
	}
	code, answer := a.Ask("POST", a.path+"/entries", body, a.token)
	if code != 200 || testapi.Field(answer, "id") != id || testapi.Field(answer, "status") != "pendingApproval" {
		t.Errorf("the second: %d %v", code, answer)
	}
	if got := a.Count("SELECT count(*) FROM entries"); got != 1 {
		t.Errorf("entries kept: %d", got)
	}
}

// redix-app #110 R8, R13: a partner's money and revenue kept as drafts tell nobody.
func TestR110_R8_R13_APartnerEntryAndARevenueEntryAreKeptAsDraftsThatTellNobody(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	sale, saleTable := a.sale()
	before := a.Count("SELECT count(*) FROM notifications")
	for _, body := range []string{a.entryBody(uuid.NewString(), a.capitalItem(), partner, 500, false, nil), a.entryBody(uuid.NewString(), sale, saleTable, 70, false, nil)} {
		if code, answer := a.Ask("POST", a.path+"/entries", body, a.token); code != 201 || testapi.Field(answer, "status") != "draft" {
			t.Errorf("a draft: %d %v", code, answer)
		}
	}
	if got := a.Count("SELECT count(*) FROM notifications"); got != before {
		t.Errorf("drafts told %d people", got-before)
	}
}

// redix-app #110 G3: a draft moved to another kind of table becomes that kind and keeps nothing of the old: a purchase moved to a partner is
// their money, with no expense left.
func TestR110_G3_ADraftMovedToAnotherKindOfTableBecomesThatKindAndKeepsNothingOfTheOld(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	id := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.entryBody(id, a.item, a.table, 200, false, map[string]any{"paymentMethodId": a.method, "description": "بلاط"}),
		a.token); code != 201 {
		t.Fatalf("draft: %d %v", code, answer)
	}
	if code, answer := a.AskEachCallFailing("PUT", a.path+"/entries/"+id, a.entryBody(id, a.capitalItem(), partner, 200, false, nil), a.token); code != 200 {
		t.Fatalf("moved: %d %v", code, answer)
	}
	_, answer := a.Ask("GET", a.path+"/entries/"+id, ``, a.token)
	if testapi.Field(testapi.Field(answer, "entry"), "kind") != "capitalIn" || testapi.Field(answer, "tableId") != partner ||
		testapi.Field(testapi.Field(answer, "entry"), "description") != "" || testapi.Field(testapi.Field(answer, "entry"), "supplierId") != nil {
		t.Errorf("moved to the partner: %v", answer)
	}
	if got := a.Count("SELECT count(*) FROM expense_details WHERE entry_id = ?", id); got != 0 {
		t.Errorf("the purchase's details stayed: %d", got)
	}
}

// redix-app #110 D7, redix-api #193: revenue and a partner's money are above zero, and their columns ask no payment method; a method named that the
// project does not offer is refused, and none named is taken while its column is not required.
func TestR110_D7_R193_RevenueAndAPartnersMoneyAreAboveZeroAndAskNoPaymentMethod(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	sale, saleTable := a.sale()
	for _, refused := range []struct{ body, code string }{
		{a.entryBody(uuid.NewString(), sale, saleTable, -70, true, map[string]any{"description": "خصم"}), "invalidAmount"},
		{a.entryBody(uuid.NewString(), a.capitalItem(), partner, -70, true, map[string]any{"description": "خصم"}), "invalidAmount"},
		{a.entryBody(uuid.NewString(), a.item, a.table, 1150, false, map[string]any{"paymentMethodId": uuid.NewString()}), "unknownPaymentMethod"},
		{a.entryBody(uuid.NewString(), sale, saleTable, 70, false, map[string]any{"paymentMethodId": a.method}), "unknownColumn"},
	} {
		if code, answer := a.Ask("POST", a.path+"/entries", refused.body, a.token); code != 400 || testapi.Field(answer, "code") != refused.code {
			t.Errorf("%s: %d %v", refused.body, code, answer)
		}
	}
	if code, answer := a.Ask("POST", a.path+"/entries", a.entryBody(uuid.NewString(), sale, saleTable, 70, true, nil), a.token); code != 201 {
		t.Errorf("revenue with no method: %d %v", code, answer)
	}
}
