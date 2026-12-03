// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"slices"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// capital is رأس المال as token's holder reads it: its total, and each partner's balance and share by name.
func (a project) capital(token string) (any, map[string][2]any) {
	a.t.Helper()
	_, capital := a.Ask("GET", a.path+"/capital", ``, token)
	partners := map[string][2]any{}
	for _, partner := range testapi.Field(capital, "partners").([]any) {
		partners[testapi.Field(partner, "name").(string)] = [2]any{testapi.Field(partner, "balance"), testapi.Field(partner, "sharePercent")}
	}
	return testapi.Field(capital, "total"), partners
}

// movementsOf is each approved movement of partner as token's holder reads them, newest first.
func (a project) movementsOf(partner, token string) []map[string]any {
	a.t.Helper()
	_, listed := a.Ask("GET", a.path+"/partners/"+partner+"/movements", ``, token)
	var movements []map[string]any
	for _, movement := range listed.([]any) {
		movements = append(movements, movement.(map[string]any))
	}
	return movements
}

// R10, BR-30, redix-api #101: a movement waits for approval and counts only once approved; a rejected one never counts.
func TestR10_BR30_AMovementCountsOnlyOnceApprovedAndARejectedOneNever(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	waiting := a.movement(partner, 1000, false, true, a.token)
	if total, partners := a.capital(a.token); total != 0.0 || partners["شريك"] != [2]any{0.0, 0.0} || len(a.movementsOf(partner, a.token)) != 0 {
		t.Errorf("while it waits: %v %v", total, partners)
	}
	a.approve(waiting)
	if code, capital := a.AskEachCallFailing("GET", a.path+"/capital", ``, a.token); code != 200 || testapi.Field(capital, "total") != 1000.0 {
		t.Errorf("once approved: %d %v", code, capital)
	}
	rejected := a.movement(partner, 500, false, true, a.token)
	a.Ask("POST", a.path+"/entries/"+rejected+"/reject", `{"reason":"المبلغ لا يطابق الإيصال"}`, a.token)
	if total, _ := a.capital(a.token); total != 1000.0 {
		t.Errorf("after a rejection: %v", total)
	}
}

// FR-25, FR-27, BR-05, AC-25.2, AC-27.1: each partner's balance is their movements, a withdrawal taking from the capital and the account, and
// the shares, worked out and never typed, add up to 100.
func TestFR25_FR27_BR05_AC25_2_AC27_1_EachBalanceIsItsMovementsAndTheSharesAddUpTo100(t *testing.T) {
	a := approved(t, started)
	first, second, third := a.partnerNamed("الأول", ""), a.partnerNamed("الثاني", ""), a.partnerNamed("الثالث", "")
	a.moved(first, 2000, false)
	a.moved(second, 1000, false)
	a.moved(third, 500, false)
	a.moved(third, 500, true)
	total, partners := a.capital(a.token)
	if total != 3000.0 || partners["الأول"][0] != 2000.0 || partners["الثاني"][0] != 1000.0 || partners["الثالث"] != [2]any{0.0, 0.0} {
		t.Errorf("the capital: %v %v", total, partners)
	}
	if sum := partners["الأول"][1].(float64) + partners["الثاني"][1].(float64); sum < 99.99 || sum > 100.01 {
		t.Errorf("the shares add up to %v", sum)
	}
	if got := a.balances()[a.account]; got != 3000.0 {
		t.Errorf("the account: %v", got)
	}
}

// redix-api #129: «نوع الحركة» decides whether a partner puts money in or takes it out, a movement answers the name of the choice it took, and a
// choice of another list is invalidColumnValue.
func TestR129_TheMovementTypeDecidesInOrOutAndAMovementNamesItsChoice(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	a.moved(partner, 300, false)
	a.moved(partner, 100, true)
	var said []any
	for _, movement := range a.movementsOf(partner, a.token) {
		said = append(said, movement["movementName"], movement["amount"])
	}
	if !slices.Equal(said, []any{"سحب مبلغ", -100.0, "إضافة مبلغ", 300.0}) {
		t.Errorf("the movements: %v", said)
	}
	_, purchase, _ := a.entryType()
	movement := a.movementType()["key"].(string)
	if code, answer := a.Ask("POST", a.path+"/entries", a.movementBody(uuid.NewString(), partner, 100, false, true, map[string]any{"columnValues": map[string]string{
		movement: purchase}}), a.token); code != 400 || testapi.Field(answer, "code") != "invalidColumnValue" || testapi.Field(answer, "columnKey") != movement {
		t.Errorf("a choice of another list: %d %v", code, answer)
	}
}

// UC-109, AC-25.1 retired: a movement's text is its entry's description, so changing the description changes what the movements and رأس المال's
// report show; a movement takes its receipt when there is one and needs none.
func TestUC109_AMovementsTextIsItsDescriptionAndItShowsItsReceipt(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	plain := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.movementBody(plain, partner, 100, false, true, map[string]any{"description": "زاد رصيده"}), a.token)
	receipt := a.kept("receipt.pdf")
	withReceipt := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.movementBody(withReceipt, partner, 40, true, true, map[string]any{"description": "سحب", "attachmentId": receipt}), a.token)
	a.approve(plain, withReceipt)
	a.Ask("PUT", a.path+"/entries/"+plain+"/description", `{"description":"تحويل من البنك"}`, a.token)
	movements := a.movementsOf(partner, a.token)
	if movements[0]["description"] != "سحب" || movements[0]["attachmentId"] != receipt || movements[0]["fileName"] != "receipt.pdf" ||
		movements[1]["description"] != "تحويل من البنك" || movements[1]["attachmentId"] != "" {
		t.Errorf("the movements: %v", movements)
	}
	_, report := a.Ask("GET", a.path+"/reports/items/"+a.capitalItem(), ``, a.token)
	if values := testapi.Field(testapi.Field(testapi.Field(report, "subgroups").([]any)[0], "rows").([]any)[0], "values").([]any); !slices.Contains(values, any("تحويل من البنك")) {
		t.Errorf("the report's row: %v", values)
	}
}

// BR-15, UC-109: a partner of a disabled رأس المال takes no movement, as an expense's disabled item takes none, yet is still renamed.
func TestBR15_UC109_ADisabledCapitalTakesNoMovementYetItsPartnerIsStillRenamed(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("شريك", "")
	a.Ask("POST", a.path+"/items/"+a.capitalItem()+"/disable", ``, a.token)
	if code, answer := a.Ask("POST", a.path+"/entries", a.movementBody(uuid.NewString(), partner, 100, false, true, nil), a.token); code != 400 ||
		testapi.Field(answer, "code") != "unknownTable" {
		t.Errorf("a movement: %d %v", code, answer)
	}
	if code, answer := a.Ask("PUT", a.path+"/partners/"+partner, `{"name":"شريك أول"}`, a.token); code != 200 {
		t.Errorf("the rename: %d %v", code, answer)
	}
}

// redix-api #101 R16: what waits names a movement's partner and a revenue entry's item, and a movement sent tells whoever approves, not who
// sent it.
func TestR16_WhatWaitsNamesThePartnerAndTheItemAndAMovementTellsWhoeverApproves(t *testing.T) {
	a := approved(t, started)
	_, approver := a.member("D", "ReadProject", "ApproveEntries")
	partner := a.partnerNamed("B", "")
	movement := a.movement(partner, 1000, false, true, a.token)
	item, table := a.itemOf(structure.VatRefund)
	refund := a.revenue(item, table, 140, "")
	_, inbox := a.Ask("GET", a.path+"/entries/pending", ``, a.token)
	for _, row := range inbox.([]any) {
		switch testapi.Field(row, "id") {
		case movement:
			if testapi.Field(row, "partnerName") != "B" {
				t.Errorf("the movement: %v", row)
			}
		case refund:
			if testapi.Field(row, "itemName") == "" {
				t.Errorf("the refund: %v", row)
			}
		}
	}
	if told := a.told(approver); len(told) == 0 || told[len(told)-1]["kind"] != "entrySubmitted" {
		t.Errorf("whoever approves: %v", told)
	}
	if told := a.toldOfEntries(a.token); len(told) != 0 {
		t.Errorf("who sent it: %v", told)
	}
}

// R4, R6, redix-api #110, #99: a partner's money is an entry, the old routes are gone, and a partner added makes no account.
func TestR4_R6_R99_APartnersMoneyIsAnEntryTheOldRoutesAreGoneAndAPartnerMakesNoAccount(t *testing.T) {
	a := approved(t, started)
	accounts := a.Count("SELECT count(*) FROM accounts")
	a.partnerNamed("شريك", "")
	if got := a.Count("SELECT count(*) FROM accounts"); got != accounts {
		t.Errorf("accounts after a partner: %d, was %d", got, accounts)
	}
	for _, route := range []string{"/capital-movements", "/capital-movements/carry", "/revenue", "/expenses", "/contractor-payments"} {
		if code, _ := a.Ask("POST", a.path+route, `{"type":"contribution","amount":100}`, a.token); code != 404 {
			t.Errorf("%s: %d", route, code)
		}
	}
}

// AC-24.1, BR-08, findings row 215: each account's actual balance is a row of reconciliation_balances, named in the plural; before any count the
// accounts show with nothing entered, the difference is the actual balances less the surplus, and an account added after the latest count says
// the count did not hold it.
func TestAC24_1_BR08_R215_TheDifferenceIsTheActualBalancesLessTheSurplus(t *testing.T) {
	a := approved(t, started)
	if code, latest := a.AskEachCallFailing("GET", a.path+"/reconciliations/latest", ``, a.token); code != 200 ||
		testapi.Field(testapi.Field(latest, "balances").([]any)[0], "wasChecked") != false {
		t.Errorf("before any count: %d %v", code, latest)
	}
	a.moved(a.partnerNamed("شريك", ""), 1000, false)
	cash := a.accountNamed("كاش")
	code, counted := a.Ask("POST", a.path+"/reconciliations", `{"balances":[{"accountId":"`+a.account+`","actualBalance":700.25},{"accountId":"`+cash+`","actualBalance":200.50}]}`,
		a.token)
	if code != 200 || testapi.Field(counted, "surplus") != 1000.0 || testapi.Field(counted, "actualTotal") != 900.75 || testapi.Field(counted, "difference") != -99.25 {
		t.Errorf("the count: %d %v", code, counted)
	}
	if got := a.Count("SELECT count(*) FROM reconciliation_balances"); got != 2 {
		t.Errorf("rows of reconciliation_balances: %d", got)
	}
	if got := a.Count("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'reconciliation_balance'"); got != 0 {
		t.Error("a table named in the singular")
	}
	later := a.accountNamed("احتياطي")
	_, latest := a.Ask("GET", a.path+"/reconciliations/latest", ``, a.token)
	for _, balance := range testapi.Field(latest, "balances").([]any) {
		if checked := testapi.Field(balance, "accountId") != later; testapi.Field(balance, "wasChecked") != checked {
			t.Errorf("checked %v: %v", checked, balance)
		}
	}
}

// BR-31, #184 D1, D3, D5: someone reads the capital lines and movements of the partners ticked for them alone, the total counting only those,
// each line keeping its share of the whole capital, and رأس المال's report is a table per partner they see.
func TestBR31_SomeoneReadsTheCapitalOfThePartnersTickedForThemAlone(t *testing.T) {
	a := approved(t, started)
	seen, unseen := a.partnerNamed("القارئ", ""), a.partnerNamed("غيره", "")
	a.moved(seen, 100, false)
	a.moved(unseen, 300, false)
	narrowed, token := a.member("R", "ReadProject", "SeeReports")
	a.Ask("POST", a.path+"/users/"+narrowed.String()+"/tables", `{"seen":false,"tableIds":["`+unseen+`"]}`, a.token)
	total, partners := a.capital(token)
	if total != 100.0 || len(partners) != 1 || partners["القارئ"] != [2]any{100.0, 25.0} {
		t.Errorf("the capital: %v %v", total, partners)
	}
	if code, _ := a.Ask("GET", a.path+"/partners/"+unseen+"/movements", ``, token); code != 404 {
		t.Errorf("an unseen partner's movements: %d", code)
	}
	if movements := a.movementsOf(seen, token); len(movements) != 1 {
		t.Errorf("a seen partner's movements: %v", movements)
	}
	_, report := a.Ask("GET", a.path+"/reports/items/"+a.capitalItem(), ``, token)
	if tables := testapi.Field(report, "subgroups").([]any); len(tables) != 1 || testapi.Field(tables[0], "name") != "القارئ" {
		t.Errorf("the report's tables: %v", tables)
	}
}
