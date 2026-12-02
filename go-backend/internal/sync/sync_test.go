// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package sync_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// project is an approved project with a bank account, its manager's token and its path.
type project struct {
	*testapi.API
	t           *testing.T
	token, path string
}

func approved(t *testing.T) project {
	a := project{API: testapi.New(t), t: t}
	a.token, a.path = a.ApprovedProject()
	a.Ask("POST", a.path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, a.token)
	a.Ask("POST", a.path+"/payment-methods", `{"name":"شبكة"}`, a.token)
	return a
}

// field is someone in the field: they record entries and add suppliers, and charge no account but their own; their id and token.
func (a project) field(name string) (uuid.UUID, string) {
	id, token := a.Person(name)
	for _, permission := range []string{"ReadProject", "AddSupplier", "RecordEntries", "DeleteEntries", "AttachFiles", "SeeReports"} {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), strings.TrimPrefix(a.path, "/projects/"),
			id, permission)
	}
	return id, token
}

// synced is what a sync since stamp answers token's holder: the new stamp, and each list by its address.
func (a project) synced(stamp, token string) (string, map[string]json.RawMessage) {
	a.t.Helper()
	answered := a.Send("GET", a.path+"/sync?since="+stamp, ``, "Authorization", "Bearer "+token)
	if answered.Code != 200 {
		a.t.Fatalf("sync: %d %s", answered.Code, answered.Body.String())
	}
	var synced struct {
		Stamp string                     `json:"stamp"`
		Lists map[string]json.RawMessage `json:"lists"`
	}
	if err := json.Unmarshal(answered.Body.Bytes(), &synced); err != nil {
		a.t.Fatal(err)
	}
	return synced.Stamp, synced.Lists
}

// UC-030: a first sync answers every list the app keeps, each at the address the app reads it at, and each holds what its own read answers.
func TestUC030_AFirstSyncAnswersEveryListAtItsAddressHoldingWhatItsOwnReadAnswers(t *testing.T) {
	a := approved(t)
	stamp, lists := a.synced("", a.token)
	if stamp == "" {
		t.Error("no stamp")
	}
	for _, address := range []string{"/categories/offered?itemType=purchases", "/categories/offered?itemType=contractorPayments", "/entry-tables", "/suppliers",
		"/suppliers/search?text=", "/contracts", "/accounts", "/accounts/offered", "/payment-methods", "/payment-methods/offered", "/entries/mine"} {
		kept, held := lists[a.path+address]
		if !held {
			t.Errorf("%s is not answered", address)
			continue
		}
		read := a.Send("GET", a.path+address, ``, "Authorization", "Bearer "+a.token)
		if strings.TrimSpace(read.Body.String()) != strings.TrimSpace(string(kept)) {
			t.Errorf("%s kept %s, read %s", address, kept, read.Body.String())
		}
	}
	columns := 0
	for address := range lists {
		if strings.HasSuffix(address, "/columns") {
			columns++
		}
	}
	if columns == 0 {
		t.Error("no item's columns are answered")
	}
}

// redix-api #141 D1: a sync that cannot read one of its lists, whichever it is, answers 500 and no list.
func TestUC030_ASyncThatCannotReadOneOfItsListsAnswers500(t *testing.T) {
	a := approved(t)
	for call := int64(1); ; call += 10 {
		answered, failed := a.SendFailing(call, "GET", a.path+"/sync?since=", ``, "Authorization", "Bearer "+a.token)
		if !failed {
			return
		}
		if answered.Code != 500 {
			t.Errorf("failing at call %d: %d %s", call, answered.Code, answered.Body)
		}
	}
}

// UC-030: a sync since the current stamp answers the same stamp and no list.
func TestUC030_NothingChangedAnswersNoLists(t *testing.T) {
	a := approved(t)
	stamp, _ := a.synced("", a.token)
	if again, lists := a.synced(stamp, a.token); again != stamp || len(lists) != 0 {
		t.Errorf("nothing changed: %s %v", again, lists)
	}
}

// AC-05.1: an item Finance added reaches the field at the next sync, in its offered lists and in Add entry's tables, with no visit to Add entry
// first.
func TestAC05_1_AnItemFinanceAddedReachesTheFieldAtTheNextSync(t *testing.T) {
	a := approved(t)
	_, field := a.field("B")
	stamp, _ := a.synced("", field)
	_, category := a.Ask("POST", a.path+"/categories", `{"name":"الدرج"}`, a.token)
	code, item := a.Ask("POST", a.path+"/categories/"+testapi.Field(category, "id").(string)+"/items", `{"name":"بند الدرج","type":"purchases"}`, a.token)
	if code != 201 {
		t.Fatalf("the item: %d %v", code, item)
	}
	id := testapi.Field(item, "id").(string)
	next, lists := a.synced(stamp, field)
	if next == stamp {
		t.Fatal("the stamp did not change")
	}
	for _, address := range []string{"/categories/offered?itemType=purchases", "/entry-tables"} {
		if !strings.Contains(string(lists[a.path+address]), id) {
			t.Errorf("%s does not hold the new item: %s", address, lists[a.path+address])
		}
	}
	if _, held := lists[a.path+"/items/"+id+"/columns"]; !held {
		t.Error("the new item's columns are not answered")
	}
}

// UC-030: a row leaving a list changes the stamp too: a disabled payment method leaves what Add entry offers.
func TestUC030_ARowThatLeftAListChangesTheStampToo(t *testing.T) {
	a := approved(t)
	stamp, lists := a.synced("", a.token)
	var methods []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(lists[a.path+"/payment-methods/offered"], &methods); err != nil || len(methods) != 1 {
		t.Fatalf("the methods offered: %s", lists[a.path+"/payment-methods/offered"])
	}
	if code, answer := a.Ask("POST", a.path+"/payment-methods/"+methods[0].ID+"/disable", ``, a.token); code != 200 {
		t.Fatalf("disable: %d %v", code, answer)
	}
	next, lists := a.synced(stamp, a.token)
	if next == stamp || strings.Contains(string(lists[a.path+"/payment-methods/offered"]), methods[0].ID) {
		t.Errorf("after the method left: %s %s", next, lists[a.path+"/payment-methods/offered"])
	}
}

// UC-030: the field keeps only the accounts they may charge: someone who charges no account but their own reads the project's bank account and
// is offered none.
func TestUC030_TheFieldKeepsOnlyTheAccountsTheyMayCharge(t *testing.T) {
	a := approved(t)
	_, field := a.field("B")
	_, managers := a.synced("", a.token)
	_, fields := a.synced("", field)
	if !strings.Contains(string(managers[a.path+"/accounts/offered"]), "حساب المؤسسة") {
		t.Errorf("the manager is not offered the bank account: %s", managers[a.path+"/accounts/offered"])
	}
	if strings.TrimSpace(string(fields[a.path+"/accounts/offered"])) != "[]" || !strings.Contains(string(fields[a.path+"/accounts"]), "حساب المؤسسة") {
		t.Errorf("the field: offered %s, reads %s", fields[a.path+"/accounts/offered"], fields[a.path+"/accounts"])
	}
}

// UC-030: each person keeps only their own entries' status: whoever wrote a draft lists it in entries/mine, and nobody else does.
func TestUC030_EachPersonKeepsOnlyTheStatusOfTheirOwnEntries(t *testing.T) {
	a := approved(t)
	_, field := a.field("B")
	var item, table, account, method string
	read := a.Database.Read
	if err := read.QueryRow(`SELECT items.id, subgroups.id FROM items JOIN subgroups ON subgroups.item_id = items.id JOIN categories ON categories.id = items.category_id
		WHERE categories.project_id = ? AND items.type = 0 LIMIT 1`, strings.TrimPrefix(a.path, "/projects/")).Scan(&item, &table); err != nil {
		t.Fatal(err)
	}
	if err := read.QueryRow("SELECT id FROM accounts").Scan(&account); err != nil {
		t.Fatal(err)
	}
	if err := read.QueryRow("SELECT id FROM payment_methods").Scan(&method); err != nil {
		t.Fatal(err)
	}
	draft := uuid.NewString()
	body, _ := json.Marshal(map[string]any{"id": draft, "itemId": item, "tableId": table, "date": "2026-11-16", "amount": 1150, "accountId": account,
		"paymentMethodId": method, "description": "", "columnValues": map[string]string{}})
	if code, answer := a.Ask("POST", a.path+"/entries", string(body), a.token); code != 201 {
		t.Fatalf("draft: %d %v", code, answer)
	}
	if _, mine := a.Ask("GET", a.path+"/entries/mine", ``, a.token); len(mine.([]any)) != 1 || testapi.Field(mine.([]any)[0], "id") != draft ||
		testapi.Field(mine.([]any)[0], "status") != "draft" {
		t.Errorf("the author's: %v", mine)
	}
	if _, theirs := a.Ask("GET", a.path+"/entries/mine", ``, field); len(theirs.([]any)) != 0 {
		t.Errorf("someone else's: %v", theirs)
	}
}

// UC-030: someone outside the project gets nothing.
func TestUC030_SomeoneOutsideTheProjectGetsNothing(t *testing.T) {
	a := approved(t)
	_, outsider := a.Person("outsider")
	if code, _ := a.Ask("GET", a.path+"/sync", ``, outsider); code != 403 {
		t.Errorf("an outsider's sync: %d", code)
	}
}
