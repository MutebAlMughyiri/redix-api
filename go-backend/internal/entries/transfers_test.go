// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// funded is the project with revenue of amount approved into its bank account, and a second bank account, the treasury: that account's id.
func (a project) funded(amount float64) string {
	a.t.Helper()
	sale, table := a.sale()
	a.approve(a.sent(sale, table, int(amount)))
	return a.accountNamed("الخزنة")
}

// accountNamed adds a bank account called name; its id.
func (a project) accountNamed(name string) string {
	a.t.Helper()
	if code, answer := a.Ask("POST", a.path+"/accounts", `{"name":"`+name+`","type":"bank"}`, a.token); code != 200 {
		a.t.Fatalf("account: %d %v", code, answer)
	}
	var id string
	if err := a.Database.Read.QueryRow("SELECT id FROM accounts WHERE name = ? AND project_id = ?", name, strings.TrimPrefix(a.path, "/projects/")).Scan(&id); err != nil {
		a.t.Fatal(err)
	}
	return id
}

// transfer moves amount from one account to another as token's holder, with notes: the status and the answer.
func (a project) transfer(from, to string, amount any, notes, token string) (int, any) {
	a.t.Helper()
	sent, _ := json.Marshal(map[string]any{"fromAccountId": from, "toAccountId": to, "amount": amount, "date": a.Clock.Now().Format("2006-01-02"), "notes": notes})
	return a.Ask("POST", a.path+"/transfers", string(sent), token)
}

// balances is each account's balance by its id.
func (a project) balances() map[string]any {
	a.t.Helper()
	_, accounts := a.Ask("GET", a.path+"/accounts", ``, a.token)
	balances := map[string]any{}
	for _, account := range accounts.([]any) {
		balances[testapi.Field(account, "id").(string)] = testapi.Field(account, "balance")
	}
	return balances
}

// FR-23, AC-23.2, BR-41: a transfer moves money between two accounts at once and never touches the surplus.
func TestFR23_ATransferMovesMoneyBetweenTwoAccountsAtOnceAndNeverTheSurplus(t *testing.T) {
	a := approved(t, started)
	treasury := a.funded(5000)
	surplus := testapi.Field(a.summary(a.token), "surplus")
	if code, answer := a.AskEachCallFailing("POST", a.path+"/transfers", `{"fromAccountId":"`+a.account+`","toAccountId":"`+treasury+`","amount":100,"date":"2026-11-16","notes":""}`,
		a.token); code != 200 {
		t.Fatalf("transfer: %d %v", code, answer)
	}
	if balances := a.balances(); balances[a.account] != 4900.0 || balances[treasury] != 100.0 {
		t.Errorf("the balances: %v", balances)
	}
	if got := testapi.Field(a.summary(a.token), "surplus"); got != surplus {
		t.Errorf("the surplus moved: %v, was %v", got, surplus)
	}
}

// R15, BR-15, AC-22.3: an account a transfer, a reconciliation's check or a draft names is used and cannot be deleted; one nothing names is deleted, by
// whoever keeps the settings only, its History staying in its project.
func TestR15_BR15_AnAccountIsDeletedOnlyWhenNothingNamesIt(t *testing.T) {
	a := approved(t, started)
	treasury := a.funded(5000)
	a.transfer(a.account, treasury, 100, "", a.token)
	checked := a.accountNamed("حساب مطابق")
	a.Ask("POST", a.path+"/reconciliations", `{"balances":[{"accountId":"`+checked+`","actualBalance":0},{"accountId":"`+a.account+`","actualBalance":4900},{"accountId":"`+treasury+
		`","actualBalance":100}]}`, a.token)
	drafted := a.accountNamed("حساب المسودة")
	a.Ask("POST", a.path+"/entries", strings.Replace(a.purchase(uuid.NewString(), 50, false, ""), a.account, drafted, 1), a.token)
	for _, used := range []string{treasury, checked, drafted} {
		if code, answer := a.Ask("DELETE", a.path+"/accounts/"+used, ``, a.token); code != 409 || testapi.Field(answer, "code") != "accountInUse" {
			t.Errorf("deleting a used account: %d %v", code, answer)
		}
	}
	unused := a.accountNamed("حساب غير مستعمل")
	_, field := a.member("C", fieldPermissions...)
	if code, _ := a.Ask("DELETE", a.path+"/accounts/"+unused, ``, field); code != 403 {
		t.Errorf("without ManageSettings: %d", code)
	}
	if code, answer := a.AskEachCallFailing("DELETE", a.path+"/accounts/"+unused, ``, a.token); code != 200 {
		t.Fatalf("delete: %d %v", code, answer)
	}
	if got := a.Count("SELECT count(*) FROM history WHERE record_id = ? AND project_id = ?", unused, strings.TrimPrefix(a.path, "/projects/")); got < 2 {
		t.Errorf("its History in its project: %d lines", got)
	}
}

// R21: a transfer is a History line with who and its project; adding, disabling and enabling an account are too.
func TestR21_TransfersAndAccountChangesAreInTheHistory(t *testing.T) {
	a := approved(t, started)
	treasury := a.funded(5000)
	project := strings.TrimPrefix(a.path, "/projects/")
	before := a.Count("SELECT count(*) FROM history WHERE table_name = 'Transfers' AND project_id = ?", project)
	a.transfer(a.account, treasury, 100, "", a.token)
	if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'Transfers' AND project_id = ?", project); got != before+1 {
		t.Errorf("the transfer's History lines: %d", got-before)
	}
	a.Ask("POST", a.path+"/accounts/"+treasury+"/disable", ``, a.token)
	a.Ask("POST", a.path+"/accounts/"+treasury+"/enable", ``, a.token)
	custodian, _ := a.member("K", "ReadProject")
	if code, answer := a.AskEachCallFailing("POST", a.path+"/accounts", `{"name":"عهدة الموقع","type":"cashCustody","custodianId":"`+custodian.String()+`"}`, a.token); code != 200 {
		t.Fatalf("a custody: %d %v", code, answer)
	}
	if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'Accounts' AND record_id = ?", treasury); got != 3 {
		t.Errorf("the account's History lines, added, disabled and enabled: %d", got)
	}
}
