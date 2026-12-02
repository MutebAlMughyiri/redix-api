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

// shortBy is what the inbox says the waiting entry id is short of, by its account's balance.
func (a project) shortBy(id string) any {
	a.t.Helper()
	_, inbox := a.Ask("GET", a.path+"/entries/pending", ``, a.token)
	for _, row := range inbox.([]any) {
		if testapi.Field(row, "id") == id {
			return testapi.Field(row, "accountShortBy")
		}
	}
	a.t.Fatalf("%s is not in the inbox", id)
	return nil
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

// R14, R26, D1, AC-23.2, BR-41: a transfer of no amount, of more than two decimals or past what is kept, to the same account, to or from a disabled account or
// another project's, more than the account holds, or with notes past 1000 characters, is refused; so is one by whoever holds no MoveMoney; and
// nothing moves. Exactly what the account holds may move.
func TestR14_R26_D1_ATransferIsRefusedWhereItMayNotMoveAndNothingMoves(t *testing.T) {
	a := approved(t, started)
	treasury := a.funded(5000)
	idle := a.accountNamed("حساب موقوف")
	a.Ask("POST", a.path+"/accounts/"+idle+"/disable", ``, a.token)
	other := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	for _, refused := range []struct {
		from, to string
		amount   any
		notes    string
		code     string
	}{
		{a.account, treasury, 0, "", "invalidAmount"}, {a.account, treasury, -5, "", "invalidAmount"}, {a.account, treasury, 1.234, "", "invalidAmount"},
		{a.account, treasury, 1000000000000000.99, "", "invalidAmount"}, {a.account, a.account, 10, "", "sameAccount"},
		{a.account, idle, 10, "", "accountDisabled"}, {idle, a.account, 10, "", "accountDisabled"}, {a.account, other.account, 10, "", "unknownAccount"},
		{a.account, treasury, 5000.01, "", "insufficientBalance"}, {a.account, treasury, 10, strings.Repeat("م", 1001), "invalidNotes"},
	} {
		if code, answer := a.transfer(refused.from, refused.to, refused.amount, refused.notes, a.token); code != 400 || testapi.Field(answer, "code") != refused.code {
			t.Errorf("%v %v: %d %v, want %s", refused.amount, refused.notes != "", code, answer, refused.code)
		}
	}
	if code, _ := a.transfer(a.account, treasury, 10, "", field); code != 403 {
		t.Errorf("without MoveMoney: %d", code)
	}
	if balances := a.balances(); balances[a.account] != 5000.0 || balances[treasury] != 0.0 {
		t.Errorf("something moved: %v", balances)
	}
	if code, answer := a.transfer(a.account, treasury, 5000, strings.Repeat("م", 1000), a.token); code != 200 {
		t.Errorf("exactly what it holds: %d %v", code, answer)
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

// R2, R4, AC-22.4, BR-40: a balance moves with approved entries by their sign, never with a draft or one waiting; nothing blocks an entry above its account's
// balance, which then goes below zero.
func TestR2_R4_ABalanceMovesOnlyWithApprovedEntriesAndMayGoBelowZero(t *testing.T) {
	a := approved(t, started)
	a.funded(1000)
	a.sent(a.item, a.table, 300)
	a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 70, false, ""), a.token)
	if got := a.balances()[a.account]; got != 1000.0 {
		t.Errorf("with a draft and one waiting: %v", got)
	}
	a.approve(a.sent(a.item, a.table, 1500))
	if got := a.balances()[a.account]; got != -500.0 {
		t.Errorf("after an expense above the balance: %v", got)
	}
}

// R5, R6, D6, AC-22.4, BR-40: the inbox says how much more what waits to leave an entry's account takes than the account holds - the whole gap, on each entry
// waiting on it - and nothing while it fits; money coming in is never short; what waits on another account is not counted; one transfer of the
// whole gap clears every note.
func TestR5_D6_TheInboxSaysByHowMuchWhatWaitsIsShortOfItsAccount(t *testing.T) {
	a := approved(t, started)
	treasury := a.funded(1000)
	sale, table := a.sale()
	toTreasury := uuid.NewString()
	a.Ask("POST", a.path+"/entries", strings.Replace(a.entryBody(toTreasury, sale, table, 500, true, nil), a.account, treasury, 1), a.token)
	a.approve(toTreasury)
	covered := a.sent(a.item, a.table, 400)
	if got := a.shortBy(covered); got != 0.0 {
		t.Errorf("one its account covers: %v", got)
	}
	first, second := a.sent(a.item, a.table, 300), a.sent(a.item, a.table, 600)
	coming := a.sent(sale, table, 9000)
	elsewhere := uuid.NewString()
	a.Ask("POST", a.path+"/entries", strings.Replace(a.purchase(elsewhere, 50, true, ""), a.account, treasury, 1), a.token)
	for id, want := range map[string]float64{covered: 300, first: 300, second: 300, coming: 0, elsewhere: 0} {
		if got := a.shortBy(id); got != want {
			t.Errorf("%s short by %v, want %v", id, got, want)
		}
	}
	if code, answer := a.transfer(treasury, a.account, 300, "", a.token); code != 200 {
		t.Fatalf("the whole gap: %d %v", code, answer)
	}
	for _, id := range []string{covered, first, second} {
		if got := a.shortBy(id); got != 0.0 {
			t.Errorf("%s still short after the gap moved in: %v", id, got)
		}
	}
	a.approve(covered, first, second)
	if balances := a.balances(); balances[a.account] != 0.0 || balances[treasury] != 200.0 {
		t.Errorf("both balances after the approval: %v", balances)
	}
}

// R16: the entries list carries a waiting entry's shortfall on its line, a draft counting itself with what waits, and forgets it once the
// entry is approved.
func TestR16_TheEntriesListCarriesTheShortfallADraftCountsItselfAndApprovalForgetsIt(t *testing.T) {
	a := approved(t, started)
	a.funded(100)
	waiting := a.sent(a.item, a.table, 150)
	draft := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.purchase(draft, 20, false, ""), a.token)
	shortOnTheList := func() map[string]any {
		_, rows := a.Ask("GET", a.path+"/entries", ``, a.token)
		short := map[string]any{}
		for _, row := range rows.([]any) {
			short[testapi.Field(row, "id").(string)] = testapi.Field(row, "accountShortBy")
		}
		return short
	}
	if short := shortOnTheList(); short[waiting] != 50.0 || short[draft] != 70.0 {
		t.Errorf("waiting: %v", short)
	}
	a.approve(waiting)
	if short := shortOnTheList(); short[waiting] != 0.0 || short[draft] != 70.0 {
		t.Errorf("approved: %v", short)
	}
}
