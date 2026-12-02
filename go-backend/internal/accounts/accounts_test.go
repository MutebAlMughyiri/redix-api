// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// fieldWork is what a site engineer holds: they record entries, but pay only from the accounts they hold.
var fieldWork = []string{"ReadProject", "AddSupplier", "RecordEntries", "DeleteEntries", "AttachFiles", "SeeReports"}

// member adds a person holding permissions in the project at path; their id and token.
func member(api *testapi.API, path string, permissions ...string) (string, string) {
	id, token := api.Person("M")
	for _, permission := range permissions {
		api.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), strings.TrimPrefix(path, "/projects/"), id, permission)
	}
	return id.String(), token
}

// accounts is each account the list at route answers token's holder, by name.
func accounts(t *testing.T, api *testapi.API, route, token string) ([]string, map[string]map[string]any) {
	t.Helper()
	code, listed := api.Ask("GET", route, ``, token)
	if code != 200 {
		t.Fatalf("%s: %d %v", route, code, listed)
	}
	var names []string
	byName := map[string]map[string]any{}
	for _, account := range listed.([]any) {
		name := testapi.Field(account, "name").(string)
		names = append(names, name)
		byName[name] = account.(map[string]any)
	}
	return names, byName
}

// FR-10, R10, AC-22.2, BR-39: Finance adds a bank account, holding nothing until money moves into it, a bank account with a custodian, and a cash
// custody held by someone in the project; banks come first, then in the order they were added.
func TestFR10_R10_FinanceAddsAccountsHoldingNothingBanksFirstThenInTheOrderAdded(t *testing.T) {
	api := testapi.New(t)
	token, path := api.ApprovedProject()
	field, _ := member(api, path, fieldWork...)
	if code, answer := api.AskEachCallFailing("POST", path+"/accounts", `{"name":"كاش مع B","type":"cashCustody","custodianId":"`+field+`"}`, token); code != 200 {
		t.Fatalf("the custody: %d %v", code, answer)
	}
	for _, body := range []string{`{"name":"الأول","type":"bank"}`, `{"name":"الثاني","type":"bank","custodianId":"` + field + `"}`} {
		if code, answer := api.Ask("POST", path+"/accounts", body, token); code != 200 {
			t.Fatalf("%s: %d %v", body, code, answer)
		}
	}
	names, byName := accounts(t, api, path+"/accounts", token)
	if !slices.Equal(names, []string{"الأول", "الثاني", "كاش مع B"}) {
		t.Errorf("the order: %v", names)
	}
	for name, custodian := range map[string]string{"الأول": "", "الثاني": field, "كاش مع B": field} {
		if account := byName[name]; account["balance"] != 0.0 || account["isActive"] != true || account["isUsed"] != false || account["custodianId"] != custodian {
			t.Errorf("%s: %v", name, account)
		}
	}
}

// An account needs a name of 1 to 100 characters, a cash custody a custodian, on adding and on editing, and a custodian is someone in the
// project (BR-33); nothing refused is added.
func TestAnAccountsNameAndCustodianAreCheckedOnAddingAndEditing(t *testing.T) {
	api := testapi.New(t)
	token, path := api.ApprovedProject()
	field, _ := member(api, path, fieldWork...)
	outsider, _ := api.Person("O")
	custody := `{"name":"كاش مع B","type":"cashCustody","custodianId":"` + field + `"}`
	api.Ask("POST", path+"/accounts", custody, token)
	_, byName := accounts(t, api, path+"/accounts", token)
	id := byName["كاش مع B"]["id"].(string)
	for _, refused := range []struct{ method, route, body, code string }{
		{"POST", "/accounts", `{"name":"` + strings.Repeat("x", 101) + `","type":"bank"}`, "invalidName"},
		{"POST", "/accounts", `{"name":"   ","type":"bank"}`, "invalidName"},
		{"PUT", "/accounts/" + id, `{"name":"` + strings.Repeat("x", 101) + `","custodianId":"` + field + `"}`, "invalidName"},
		{"PUT", "/accounts/" + id, `{"name":"   ","custodianId":"` + field + `"}`, "invalidName"},
		{"POST", "/accounts", `{"name":"كاش","type":"cashCustody"}`, "custodianRequired"},
		{"PUT", "/accounts/" + id, `{"name":"كاش مع B"}`, "custodianRequired"},
		{"POST", "/accounts", `{"name":"كاش","type":"cashCustody","custodianId":"` + outsider.String() + `"}`, "unknownCustodian"},
		{"PUT", "/accounts/" + id, `{"name":"كاش مع B","custodianId":"` + outsider.String() + `"}`, "unknownCustodian"},
	} {
		if code, answer := api.Ask(refused.method, path+refused.route, refused.body, token); code != 400 || testapi.Field(answer, "code") != refused.code {
			t.Errorf("%s %s: %d %v", refused.method, refused.body[:min(30, len(refused.body))], code, answer)
		}
	}
	if names, byName := accounts(t, api, path+"/accounts", token); len(names) != 1 || byName["كاش مع B"]["custodianId"] != field {
		t.Errorf("after the refusals: %v", byName)
	}
	if code, answer := api.Ask("POST", path+"/accounts", `{"name":"`+strings.Repeat("x", 100)+`","type":"bank"}`, token); code != 200 {
		t.Errorf("a name of 100: %d %v", code, answer)
	}
}

// R21: an edit changes the name and the custodian, a bank account may be left with nobody, an account an entry names still changes its name,
// and a changed name is a History line, old and new, with its project.
func TestR21_AnEditChangesTheNameAndTheCustodianAndIsInTheHistory(t *testing.T) {
	api := testapi.New(t)
	token, path := api.ApprovedProject()
	first, _ := member(api, path, fieldWork...)
	second, _ := member(api, path, fieldWork...)
	api.Ask("POST", path+"/accounts", `{"name":"كاش مع B","type":"cashCustody","custodianId":"`+first+`"}`, token)
	api.Ask("POST", path+"/accounts", `{"name":"البطاقة","type":"bank","custodianId":"`+first+`"}`, token)
	_, byName := accounts(t, api, path+"/accounts", token)
	custody, card := byName["كاش مع B"]["id"].(string), byName["البطاقة"]["id"].(string)
	if code, answer := api.AskEachCallFailing("PUT", path+"/accounts/"+custody, `{"name":"كاش مع D","custodianId":"`+second+`"}`, token); code != 200 {
		t.Fatalf("the edit: %d %v", code, answer)
	}
	api.Ask("PUT", path+"/accounts/"+card, `{"name":"البطاقة"}`, token)
	_, byName = accounts(t, api, path+"/accounts", token)
	if byName["كاش مع D"]["custodianId"] != second || byName["كاش مع D"]["type"] != "cashCustody" || byName["البطاقة"]["custodianId"] != "" {
		t.Errorf("after the edits: %v", byName)
	}
	if got := api.Count(`SELECT count(*) FROM history WHERE table_name = 'Accounts' AND record_id = ? AND action = 'Update' AND before LIKE '%كاش مع B%'
		AND after LIKE '%كاش مع D%' AND project_id = ?`, custody, strings.TrimPrefix(path, "/projects/")); got != 1 {
		t.Errorf("the rename's History line: %d", got)
	}
}

// BR-15, open question 4: Finance is offered every active account and someone who pays from their own alone only what they hold while it is
// active; a disabled account leaves entry and stays on the list, and enabling brings it back.
func TestBR15_EachIsOfferedTheActiveAccountsTheyMayPayFrom(t *testing.T) {
	api := testapi.New(t)
	token, path := api.ApprovedProject()
	holder, holderToken := member(api, path, fieldWork...)
	_, nothing := member(api, path, fieldWork...)
	api.Ask("POST", path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, token)
	api.Ask("POST", path+"/accounts", `{"name":"كاش مع B","type":"cashCustody","custodianId":"`+holder+`"}`, token)
	if names, _ := accounts(t, api, path+"/accounts/offered", token); !slices.Equal(names, []string{"حساب المؤسسة", "كاش مع B"}) {
		t.Errorf("Finance: %v", names)
	}
	if names, byName := accounts(t, api, path+"/accounts/offered", holderToken); !slices.Equal(names, []string{"كاش مع B"}) || byName["كاش مع B"]["isMine"] != true {
		t.Errorf("who holds the custody: %v", byName)
	}
	if names, _ := accounts(t, api, path+"/accounts/offered", nothing); len(names) != 0 {
		t.Errorf("who holds nothing: %v", names)
	}
	_, byName := accounts(t, api, path+"/accounts", token)
	custody := byName["كاش مع B"]["id"].(string)
	if code, answer := api.AskEachCallFailing("POST", path+"/accounts/"+custody+"/disable", ``, token); code != 200 {
		t.Fatalf("disable: %d %v", code, answer)
	}
	if names, _ := accounts(t, api, path+"/accounts/offered", holderToken); len(names) != 0 {
		t.Errorf("a disabled custody is offered: %v", names)
	}
	if _, byName := accounts(t, api, path+"/accounts", token); byName["كاش مع B"]["isActive"] != false {
		t.Errorf("the list: %v", byName)
	}
	api.Ask("POST", path+"/accounts/"+custody+"/enable", ``, token)
	if names, _ := accounts(t, api, path+"/accounts/offered", holderToken); !slices.Equal(names, []string{"كاش مع B"}) {
		t.Errorf("enabled again: %v", names)
	}
}

// AC-22.1, BR-31, BR-33, AC-04.1: everyone in the project reads its accounts and only Finance changes them, a custodian seeing their custody
// and every other account; one project's accounts are never another's; a finished project refuses every change and stays readable.
func TestAC22_1_BR33_AC04_1_EveryoneReadsAccountsAndOnlyFinanceChangesThem(t *testing.T) {
	api := testapi.New(t)
	token, path := api.ApprovedProject()
	custodian, custodianToken := member(api, path, fieldWork...)
	api.Ask("POST", path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, token)
	api.Ask("POST", path+"/accounts", `{"name":"كاش مع B","type":"cashCustody","custodianId":"`+custodian+`"}`, token)
	_, byName := accounts(t, api, path+"/accounts", token)
	bank := byName["حساب المؤسسة"]["id"].(string)
	_, reader := member(api, path, "ReadProject", "SeeReports")
	_, usersManager := member(api, path, "ManageUsers", "ReadProject", "SeeReports", "GenerateReports")
	for _, someone := range []string{reader, usersManager, custodianToken} {
		if names, _ := accounts(t, api, path+"/accounts", someone); len(names) != 2 {
			t.Errorf("reads %v", names)
		}
		for _, change := range [][3]string{{"POST", "/accounts", `{"name":"آخر","type":"bank"}`}, {"PUT", "/accounts/" + bank, `{"name":"حسابي"}`},
			{"POST", "/accounts/" + bank + "/disable", ``}} {
			if code, _ := api.Ask(change[0], path+change[1], change[2], someone); code != 403 {
				t.Errorf("%v: %d", change, code)
			}
		}
	}
	otherToken, otherPath := api.ApprovedProject()
	if names, _ := accounts(t, api, otherPath+"/accounts", otherToken); len(names) != 0 {
		t.Errorf("another project lists %v", names)
	}
	for _, change := range [][3]string{{"PUT", "/accounts/" + bank, `{"name":"سرقة"}`}, {"POST", "/accounts/" + bank + "/disable", ``}} {
		if code, _ := api.Ask(change[0], otherPath+change[1], change[2], otherToken); code != 404 {
			t.Errorf("through another project, %v: %d", change, code)
		}
	}
	if code, _ := api.Ask("GET", path+"/accounts", ``, otherToken); code != 403 {
		t.Errorf("another project's manager reads: %d", code)
	}
	api.Ask("POST", path+"/close", ``, token)
	for _, change := range [][3]string{{"POST", "/accounts", `{"name":"آخر","type":"bank"}`}, {"PUT", "/accounts/" + bank, `{"name":"آخر"}`},
		{"POST", "/accounts/" + bank + "/disable", ``}} {
		if code, answer := api.Ask(change[0], path+change[1], change[2], token); code != 409 || testapi.Field(answer, "code") != "projectFinished" {
			t.Errorf("a finished project, %v: %d %v", change, code, answer)
		}
	}
	if names, _ := accounts(t, api, path+"/accounts", token); len(names) != 2 {
		t.Errorf("a finished project lists %v", names)
	}
}

// The people to choose among are the active ones in the project, once each, with nothing but a name; everyone in it reads them, nobody else.
func TestTheMembersAreTheActiveOnesOnceEachWithANameAlone(t *testing.T) {
	api := testapi.New(t)
	_, path := api.ApprovedProject()
	_, reader := member(api, path, "ReadProject", "SeeReports")
	member(api, path, fieldWork...)
	inactive, _ := member(api, path, fieldWork...)
	api.Exec(`INSERT INTO inactive_members (id, project_id, user_id) VALUES (?, ?, ?)`, uuid.NewString(), strings.TrimPrefix(path, "/projects/"), inactive)
	code, members := api.Ask("GET", path+"/members", ``, reader)
	if code != 200 || len(members.([]any)) != 3 {
		t.Fatalf("the members: %d %v", code, members)
	}
	for _, person := range members.([]any) {
		if len(person.(map[string]any)) != 2 || testapi.Field(person, "id") == inactive {
			t.Errorf("a member: %v", person)
		}
	}
	otherToken, _ := api.ApprovedProject()
	if code, _ := api.Ask("GET", path+"/members", ``, otherToken); code != 403 {
		t.Errorf("someone outside: %d", code)
	}
}
