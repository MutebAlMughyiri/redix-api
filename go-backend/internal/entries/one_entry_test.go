// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"maps"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// entryBody is an entry id of amount on item's table today, as Add entry sends it, sent for approval when submit, with what extra adds or
// changes.
func (a project) entryBody(id, item, table string, amount float64, submit bool, extra map[string]any) string {
	body := map[string]any{"id": id, "itemId": item, "tableId": table, "date": a.Clock.Now().Format("2006-01-02"), "movement": "plus", "amount": amount, "accountId": a.account,
		"description": "", "columnValues": map[string]string{}, "submit": submit}
	maps.Copy(body, extra)
	sent, _ := json.Marshal(body)
	return string(sent)
}

// redix-app #110 R13, R14: revenue sent for approval waits as an expense does; rejected, it is fixed and sent again.
func TestR110_R13_R14_ARejectedRevenueEntryIsFixedAndSentAgain(t *testing.T) {
	a := approved(t, started)
	capital := a.capitalTable("شريك")
	id := a.movement(capital, 500, false, true, a.token)
	if code, answer := a.Ask("GET", a.path+"/entries/"+id, ``, a.token); code != 200 || testapi.Field(testapi.Field(answer, "entry"), "status") != "pendingApproval" {
		t.Fatalf("sent: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", a.path+"/entries/"+id+"/reject", `{"reason":"أرفق إيصال التحويل"}`, a.token); code != 200 {
		t.Fatalf("reject: %d %v", code, answer)
	}
	code, answer := a.AskEachCallFailing("PUT", a.path+"/entries/"+id, a.entryBody(id, a.capitalItem(), capital, 600, true, nil), a.token)
	if code != 200 || testapi.Field(answer, "status") != "pendingApproval" || testapi.Field(answer, "amount") != 600.0 {
		t.Errorf("fixed and sent again: %d %v", code, answer)
	}
}

// redix-app #110 G3: a draft moved to another kind of table becomes that kind and keeps nothing of the old: a purchase moved to a revenue
// table is revenue, with no expense left.
func TestR110_G3_ADraftMovedToAnotherKindOfTableBecomesThatKindAndKeepsNothingOfTheOld(t *testing.T) {
	a := approved(t, started)
	capital := a.capitalTable("شريك")
	id := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.entryBody(id, a.item, a.table, 200, false, map[string]any{"paymentMethodId": a.method, "description": "بلاط"}),
		a.token); code != 201 {
		t.Fatalf("draft: %d %v", code, answer)
	}
	if code, answer := a.AskEachCallFailing("PUT", a.path+"/entries/"+id, a.entryBody(id, a.capitalItem(), capital, 200, false, nil), a.token); code != 200 {
		t.Fatalf("moved: %d %v", code, answer)
	}
	_, answer := a.Ask("GET", a.path+"/entries/"+id, ``, a.token)
	if testapi.Field(testapi.Field(answer, "entry"), "kind") != "revenue" || testapi.Field(answer, "tableId") != capital ||
		testapi.Field(testapi.Field(answer, "entry"), "description") != "" || testapi.Field(testapi.Field(answer, "entry"), "supplierId") != nil {
		t.Errorf("moved to the revenue table: %v", answer)
	}
	if got := a.Count("SELECT count(*) FROM entry_tables WHERE entry_id = ?", id); got != 1 {
		t.Errorf("tables of the entry: %d", got)
	}
}
