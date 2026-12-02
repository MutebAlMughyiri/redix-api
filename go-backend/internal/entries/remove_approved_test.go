// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// remover is someone who reads the project and removes approved entries, and nothing else: their id and token.
func (a project) remover() (uuid.UUID, string) {
	return a.member("R", "ReadProject", "SeeReports", "RemoveApprovedEntries")
}

// approvedExpense is an expense of amount, sent and approved; its id.
func (a project) approvedExpense(amount float64) string {
	a.t.Helper()
	id := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.purchase(id, amount, true, ""), a.token); code != 201 {
		a.t.Fatalf("expense: %d %v", code, answer)
	}
	a.approve(id)
	return id
}

// removed removes the approved entry id as token's holder, wanting 200.
func (a project) removed(id, token string) {
	a.t.Helper()
	if code, answer := a.AskEachCallFailing("DELETE", a.path+"/entries/"+id, ``, token); code != 200 {
		a.t.Fatalf("remove: %d %v", code, answer)
	}
}

// entryIDs is the id of each entry the list at query answers token.
func (a project) entryIDs(query, token string) []any {
	a.t.Helper()
	_, rows := a.Ask("GET", a.path+query, ``, token)
	var ids []any
	for _, row := range rows.([]any) {
		ids = append(ids, testapi.Field(row, "id"))
	}
	return ids
}

// AC-50.1, FR-50: whoever holds the removal removes an approved entry softly: the row stays, removed, and the History table says who and when.
func TestAC50_1_WhoeverHoldsTheRemovalRemovesAnApprovedEntrySoftlyAndTheHistorySaysWhoAndWhen(t *testing.T) {
	a := approved(t, started)
	remover, removing := a.remover()
	id := a.approvedExpense(200)
	a.removed(id, removing)
	if got := a.Count("SELECT count(*) FROM entries WHERE id = ?", id); got != 1 {
		t.Errorf("the removed entry's row: %d", got)
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Entries' AND record_id = ? AND action = 'Delete' AND user_id = ? AND at = ?`, id, remover,
		"2026-11-16T10:00:00.0000000Z"); got != 1 {
		t.Errorf("History lines saying who removed it and when: %d", got)
	}
}

// AC-50.1, D1: without the removal an approved entry stays, whatever else one holds, the manager's every other permission included; nobody holds
// the removal until it is ticked.
func TestAC50_1_D1_WithoutTheRemovalAnApprovedEntryStaysAndNobodyHoldsItUntilTicked(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	id := a.approvedExpense(200)
	for who, token := range map[string]string{"the field": field, "the manager": a.token} {
		if code, _ := a.Ask("DELETE", a.path+"/entries/"+id, ``, token); code != 403 {
			t.Errorf("%s removes it: %d", who, code)
		}
	}
	if got := a.Count("SELECT count(*) FROM project_permissions WHERE permission = 'RemoveApprovedEntries'"); got != 0 {
		t.Errorf("holders of the removal nobody ticked: %d", got)
	}
}

// D1: the removal alone deletes nothing that is not approved.
func TestD1_TheRemovalAloneDeletesNothingThatIsNotApproved(t *testing.T) {
	a := approved(t, started)
	_, removing := a.remover()
	draft := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.purchase(draft, 100, false, ""), a.token)
	if code, _ := a.Ask("DELETE", a.path+"/entries/"+draft, ``, removing); code != 403 {
		t.Errorf("a draft by the removal alone: %d", code)
	}
}

// D1: a removed entry leaves every list and is not found by its id; it is not removed, changed, described or sent again.
func TestD1_ARemovedEntryLeavesEveryListAndIsChangedNoMore(t *testing.T) {
	a := approved(t, started)
	_, removing := a.remover()
	kept, id := a.approvedExpense(100), a.approvedExpense(200)
	a.removed(id, removing)
	for _, list := range []string{"/entries", "/entries/mine"} {
		if listed := a.entryIDs(list, a.token); slices.Contains(listed, any(id)) || !slices.Contains(listed, any(kept)) {
			t.Errorf("%s: %v", list, listed)
		}
	}
	for _, ask := range [][3]string{{"GET", "/entries/" + id, ``}, {"GET", "/entries/" + id + "/row", ``}, {"PUT", "/entries/" + id, a.purchase(id, 300, false, "")},
		{"PUT", "/entries/" + id + "/description", `{"description":"x"}`}, {"POST", "/entries/" + id + "/submit", ``}} {
		if code, _ := a.Ask(ask[0], a.path+ask[1], ask[2], a.token); code != 404 {
			t.Errorf("%s %s: %d", ask[0], ask[1], code)
		}
	}
	if code, _ := a.Ask("DELETE", a.path+"/entries/"+id, ``, removing); code != 404 {
		t.Errorf("removed again: %d", code)
	}
}

// D1: a removed entry leaves the summary, its account and its item.
func TestD1_ARemovedEntryLeavesTheSummaryItsAccountAndItsItem(t *testing.T) {
	a := approved(t, started)
	_, removing := a.remover()
	a.approvedExpense(100)
	id := a.approvedExpense(200)
	if got := testapi.Field(a.summary(a.token), "expenses"); got != 300.0 {
		t.Fatalf("before: %v", got)
	}
	a.removed(id, removing)
	if got := testapi.Field(a.summary(a.token), "expenses"); got != 100.0 {
		t.Errorf("the summary's expenses: %v", got)
	}
	if _, accounts := a.Ask("GET", a.path+"/accounts", ``, a.token); testapi.Field(accounts.([]any)[0], "balance") != -100.0 {
		t.Errorf("the account: %v", accounts)
	}
	if _, report := a.Ask("GET", a.path+"/reports/items/"+a.item, ``, a.token); testapi.Field(report, "total") != 100.0 {
		t.Errorf("the item: %v", testapi.Field(report, "total"))
	}
}

// D1: a removed payment leaves what its contract paid.
func TestD1_ARemovedPaymentLeavesWhatItsContractPaid(t *testing.T) {
	a := approved(t, started)
	_, removing := a.remover()
	_, supplier := a.Ask("POST", a.path+"/suppliers", `{"name":"شركة النخيل"}`, a.token)
	a.Ask("PUT", a.path+"/items/"+a.item+"/type", `{"type":"both"}`, a.token)
	a.Ask("POST", a.path+"/contracts", `{"supplierId":"`+testapi.Field(supplier, "id").(string)+`","itemId":"`+a.item+`","value":34000,"isOpenValue":false}`, a.token)
	var contract string
	if err := a.Database.Read.QueryRow("SELECT id FROM contracts").Scan(&contract); err != nil {
		t.Fatal(err)
	}
	payment := a.sent(a.item, contract, 3000)
	a.approve(payment)
	paid := func() any {
		_, contracts := a.Ask("GET", a.path+"/contracts", ``, a.token)
		return testapi.Field(contracts.([]any)[0], "paid")
	}
	if got := paid(); got != 3000.0 {
		t.Fatalf("paid before: %v", got)
	}
	a.removed(payment, removing)
	if got := paid(); got != 0.0 {
		t.Errorf("paid after the removal: %v", got)
	}
}

// D1: a removed movement leaves its partner's capital and no longer holds the partner, who may then be deleted.
func TestD1_ARemovedMovementLeavesItsPartnersCapitalAndNoLongerHoldsThePartner(t *testing.T) {
	a := approved(t, started)
	_, removing := a.remover()
	partner := a.partnerNamed("خالد", "")
	movement := a.movement(partner, 300, false, true, a.token)
	a.approve(movement)
	if _, capital := a.Ask("GET", a.path+"/capital", ``, a.token); testapi.Field(capital, "total") != 300.0 {
		t.Fatalf("capital before: %v", capital)
	}
	a.removed(movement, removing)
	if _, capital := a.Ask("GET", a.path+"/capital", ``, a.token); testapi.Field(capital, "total") != 0.0 {
		t.Errorf("capital after: %v", capital)
	}
	if code, answer := a.Ask("DELETE", a.path+"/partners/"+partner, ``, a.token); code != 200 {
		t.Errorf("the partner, held no more: %d %v", code, answer)
	}
}

// D1: the approvals' and the accounts' histories leave the removed entry's approval.
func TestD1_TheHistoriesLeaveTheRemovedEntrysApproval(t *testing.T) {
	a := approved(t, started)
	_, removing := a.remover()
	id := a.approvedExpense(200)
	count := func(path string) int {
		_, lines := a.Ask("GET", a.path+path, ``, a.token)
		counted := 0
		for _, line := range lines.([]any) {
			if testapi.Field(line, "amount") == 200.0 {
				counted++
			}
		}
		return counted
	}
	if count("/approvals/history") != 1 || count("/accounts/history") == 0 {
		t.Fatalf("before: approvals %d, accounts %d", count("/approvals/history"), count("/accounts/history"))
	}
	a.removed(id, removing)
	if count("/approvals/history") != 0 || count("/accounts/history") != 0 {
		t.Errorf("after: approvals %d, accounts %d", count("/approvals/history"), count("/accounts/history"))
	}
}

// D2, FR-29, BR-09: a periodic report issued before keeps the removed entry, and the next shows the difference.
func TestD2_AReportIssuedBeforeKeepsTheRemovedEntryAndTheNextShowsTheDifference(t *testing.T) {
	a := approved(t, started)
	_, removing := a.remover()
	a.approvedExpense(100)
	id := a.approvedExpense(40)
	code, first := a.Ask("POST", a.path+"/periodic-reports", ``, a.token)
	if code != 200 || testapi.Field(first, "number") != 1.0 || testapi.Field(first, "expenses") != 140.0 {
		t.Fatalf("the first report: %d %v", code, first)
	}
	a.removed(id, removing)
	a.Clock.Advance(60e9)
	if code, next := a.Ask("POST", a.path+"/periodic-reports", ``, a.token); code != 200 || testapi.Field(next, "number") != 2.0 || testapi.Field(next, "expenses") != 100.0 {
		t.Errorf("the next report: %d %v", code, next)
	}
}

// D3: nothing is reversed any more: no route reverses an entry.
func TestD3_NothingIsReversedAnyMore(t *testing.T) {
	a := approved(t, started)
	id := a.approvedExpense(200)
	if code, _ := a.Ask("POST", a.path+"/entries/"+id+"/reverse", ``, a.token); code != 404 {
		t.Errorf("reverse: %d", code)
	}
}

// D5: an entry reversed before reads as an ordinary approved entry: its line in the account history, and its money back in the account.
func TestD5_AnEntryReversedBeforeReadsAsAnOrdinaryApprovedEntry(t *testing.T) {
	a := approved(t, started)
	a.approvedExpense(200)
	reversal, project := uuid.NewString(), strings.TrimPrefix(a.path, "/projects/")
	if code, answer := a.Ask("POST", a.path+"/entries", a.typed(reversal, -200, "", false, map[string]any{"description": "x"}), a.token); code != 201 {
		t.Fatalf("the draft: %d %v", code, answer)
	}
	a.Exec(`UPDATE entries SET status = 2 WHERE id = ?`, reversal)
	a.Exec(`INSERT INTO history (at, project_id, user_id, action, table_name, record_id, before, after)
		SELECT created_at, ?, id, 'Reverse', 'Entries', ?, '{}', '{}' FROM users LIMIT 1`, project, reversal)
	if got := a.accountLines("", a.token); len(got) < 2 || got[0] != "entryIn حساب المؤسسة 200" || got[1] != "entryOut حساب المؤسسة 200" {
		t.Errorf("the account history: %q", got)
	}
	if got := a.balances()[a.account]; got != 0.0 {
		t.Errorf("the balance: %v", got)
	}
}

// Undo: only a removed entry comes back, and only for whoever holds the removal.
func TestUndo_OnlyARemovedEntryComesBackAndOnlyForWhoeverHoldsTheRemoval(t *testing.T) {
	a := approved(t, started)
	_, removing := a.remover()
	id := a.approvedExpense(200)
	if code, _ := a.Ask("POST", a.path+"/entries/"+id+"/restore", ``, removing); code != 404 {
		t.Errorf("restoring one not removed: %d", code)
	}
	a.removed(id, removing)
	if code, _ := a.Ask("POST", a.path+"/entries/"+id+"/restore", ``, a.token); code != 403 {
		t.Errorf("restoring without the removal: %d", code)
	}
}

// Undo: a removed entry comes back with every figure, and the History table says who.
func TestUndo_ARemovedEntryComesBackWithEveryFigureAndTheHistorySaysWho(t *testing.T) {
	a := approved(t, started)
	remover, removing := a.remover()
	id := a.approvedExpense(200)
	a.removed(id, removing)
	if code, answer := a.AskEachCallFailing("POST", a.path+"/entries/"+id+"/restore", ``, removing); code != 200 {
		t.Fatalf("restore: %d %v", code, answer)
	}
	if got := testapi.Field(a.summary(a.token), "expenses"); got != 200.0 {
		t.Errorf("the summary: %v", got)
	}
	if listed := a.entryIDs("/entries", a.token); !slices.Contains(listed, any(id)) {
		t.Errorf("the list: %v", listed)
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Entries' AND record_id = ? AND action = 'Restore' AND user_id = ?`, id, remover); got != 1 {
		t.Errorf("History lines saying who restored it: %d", got)
	}
}
