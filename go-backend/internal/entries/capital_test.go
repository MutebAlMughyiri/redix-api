// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// capitalTable adds a table called name to رأس المال, a revenue sheet that asks the capital's columns and calculates its tables' percentages, made with
// its first table; the table's id.
func (a project) capitalTable(name string) string {
	a.t.Helper()
	table := `{"name":"` + name + `","setId":"` + a.SetID(a.token, a.path, testapi.CapitalSet) + `"}`
	path, body := a.path+"/items", `{"name":"رأس المال","type":"revenue","tables":[`+table+`]}`
	if capital := a.capitalItem(); capital != "" {
		path, body = path+"/"+capital+"/tables", table
	}
	if code, answer := a.Ask("POST", path, body, a.token); code >= 300 {
		a.t.Fatalf("the table %s: %d %v", name, code, answer)
	}
	a.Ask("PUT", a.path+"/items/"+a.capitalItem()+"/table-percentages", `{"isOn":true}`, a.token)
	_, tables := a.Ask("GET", a.path+"/items/"+a.capitalItem()+"/tables", ``, a.token)
	return testapi.Field(tables.([]any)[len(tables.([]any))-1], "id").(string)
}

// capitalItem is the project's رأس المال sheet; "" while it holds none.
func (a project) capitalItem() string {
	a.t.Helper()
	var item string
	if err := a.Database.Read.QueryRow(`SELECT COALESCE((SELECT id FROM items WHERE project_id = ? AND name = 'رأس المال'), '')`,
		strings.TrimPrefix(a.path, "/projects/")).Scan(&item); err != nil {
		a.t.Fatal(err)
	}
	return item
}

// moved records an approved movement of amount in table: put in, or taken out when out, by the choice of its movement type that says minus (BR-05,
// BR-06).
func (a project) moved(table string, amount int, out bool) {
	a.t.Helper()
	a.approve(a.movement(table, amount, out, true, a.token))
}

// movement records a movement of amount in table as token's holder, put in or taken out when out, sent for approval when submit and kept a draft
// otherwise, and is its id.
func (a project) movement(table string, amount int, out, submit bool, token string) string {
	a.t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	if code, answer := a.Ask("POST", a.path+"/entries", a.movementBody(id, table, amount, out, submit, nil), token); code != 201 {
		a.t.Fatalf("the movement of %d: %d %v", amount, code, answer)
	}
	return id
}

// movementType is «نوع الحركة», the column of the capital's set that says whether money goes in or comes out.
func (a project) movementType() map[string]any {
	a.t.Helper()
	return a.Column(a.token, a.path, testapi.CapitalSet, "نوع الحركة")
}

// movementBody is movement id of amount in table as Add entry sends it, put in, or taken out when out, by the choice of its movement type whose sign
// says so, with extra's fields.
func (a project) movementBody(id, table string, amount int, out, submit bool, extra map[string]any) string {
	a.t.Helper()
	movement := a.movementType()
	sign := map[bool]string{false: "plus", true: "minus"}[out]
	values := map[string]string{}
	for _, choice := range movement["choices"].([]any) {
		if testapi.Field(choice, "sign") == sign {
			values[movement["key"].(string)] = testapi.Field(choice, "id").(string)
		}
	}
	body := map[string]any{"id": id, "itemId": a.capitalItem(), "tableId": table, "date": a.Clock.Now().Format("2006-01-02"), "amount": amount, "accountId": a.account,
		"description": "", "columnValues": values, "submit": submit}
	maps.Copy(body, extra)
	sent, _ := json.Marshal(body)
	return string(sent)
}

// unticked unticks tables for person, who sees them no more.
func (a project) unticked(person uuid.UUID, tables ...string) {
	a.t.Helper()
	body, _ := json.Marshal(map[string]any{"seen": false, "tableIds": tables})
	if code, answer := a.Ask("POST", a.path+"/users/"+person.String()+"/tables", string(body), a.token); code != 200 {
		a.t.Fatalf("unticking %v: %d %v", tables, code, answer)
	}
}

// capital is رأس المال's report as token's holder reads it: its total, and each of its tables' by name.
func (a project) capital(token string) (any, map[string]any) {
	a.t.Helper()
	_, report := a.Ask("GET", a.path+"/reports/items/"+a.capitalItem(), ``, token)
	tables := map[string]any{}
	for _, table := range testapi.Field(report, "tables").([]any) {
		tables[testapi.Field(table, "name").(string)] = testapi.Field(table, "total")
	}
	return testapi.Field(report, "total"), tables
}

// movements are the rows of the first table of رأس المال's report, oldest first: each its values and its amount.
func (a project) movements() []map[string]any {
	a.t.Helper()
	_, report := a.Ask("GET", a.path+"/reports/items/"+a.capitalItem(), ``, a.token)
	var rows []map[string]any
	for _, row := range testapi.Field(testapi.Field(report, "tables").([]any)[0], "rows").([]any) {
		rows = append(rows, row.(map[string]any))
	}
	return rows
}

// R10, BR-30, redix-api #101: a movement waits for approval and counts only once approved; a rejected one never counts.
func TestR10_BR30_AMovementCountsOnlyOnceApprovedAndARejectedOneNever(t *testing.T) {
	a := approved(t, started)
	table := a.capitalTable("شريك")
	waiting := a.movement(table, 1000, false, true, a.token)
	if total, tables := a.capital(a.token); total != 0.0 || len(tables) != 0 {
		t.Errorf("while it waits: %v %v", total, tables)
	}
	a.approve(waiting)
	if total, _ := a.capital(a.token); total != 1000.0 {
		t.Errorf("once approved: %v", total)
	}
	rejected := a.movement(table, 500, false, true, a.token)
	a.Ask("POST", a.path+"/entries/"+rejected+"/reject", `{"reason":"المبلغ لا يطابق الإيصال"}`, a.token)
	if total, _ := a.capital(a.token); total != 1000.0 {
		t.Errorf("after a rejection: %v", total)
	}
}

// FR-25, BR-05, redix-api #193 R33, R36, G23: a table of رأس المال adds what went in and takes away what came out, by the sign of «نوع الحركة» alone, and so
// do the revenue and the account; what came out may be more than went in.
func TestFR25_BR05_R193_R36_G23_AChoiceMarkedMinusTakesMoneyOutOfTheTableTheRevenueAndTheAccount(t *testing.T) {
	a := approved(t, started)
	first, second, third := a.capitalTable("الأول"), a.capitalTable("الثاني"), a.capitalTable("الثالث")
	a.moved(first, 2000, false)
	a.moved(second, 1000, false)
	a.moved(third, 500, false)
	a.moved(third, 700, true)
	total, tables := a.capital(a.token)
	if total != 2800.0 || !maps.Equal(tables, map[string]any{"الأول": 2000.0, "الثاني": 1000.0, "الثالث": -200.0}) {
		t.Errorf("the capital: %v %v", total, tables)
	}
	if got := testapi.Field(a.summary(a.token), "revenue"); got != 2800.0 {
		t.Errorf("the revenue: %v", got)
	}
	if got := a.balances()[a.account]; got != 2800.0 {
		t.Errorf("the account: %v", got)
	}
}

// redix-api #193 R36: a table of any revenue sheet whose columns hold a list with a sign takes money out by it, whatever the sheet is called.
func TestR193_R36_ATableOfAnyRevenueSheetTakesMoneyOutByItsSign(t *testing.T) {
	a := approved(t, started)
	sale, _ := a.sale()
	if code, answer := a.Ask("POST", a.path+"/items/"+sale+"/tables", `{"name":"عربون","setId":"`+a.SetID(a.token, a.path, testapi.CapitalSet)+`"}`, a.token); code >= 300 {
		t.Fatalf("the table: %d %v", code, answer)
	}
	var deposits string
	if err := a.Database.Read.QueryRow("SELECT id FROM item_tables WHERE name = 'عربون'").Scan(&deposits); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{a.movementBody(uuid.NewString(), deposits, 900, false, true, map[string]any{"itemId": sale}),
		a.movementBody(uuid.NewString(), deposits, 400, true, true, map[string]any{"itemId": sale})} {
		code, answer := a.Ask("POST", a.path+"/entries", body, a.token)
		if code != 201 {
			t.Fatalf("%s: %d %v", body, code, answer)
		}
		a.approve(testapi.Field(answer, "id").(string))
	}
	if got := testapi.Field(a.summary(a.token), "revenue"); got != 500.0 {
		t.Errorf("the revenue: %v", got)
	}
	if got := a.balances()[a.account]; got != 500.0 {
		t.Errorf("the account: %v", got)
	}
}

// redix-api #129: «نوع الحركة» decides whether money goes in or comes out, a movement answers the name of the choice it took, and a choice of another list is
// invalidColumnValue.
func TestR129_TheMovementTypeDecidesInOrOutAndAMovementNamesItsChoice(t *testing.T) {
	a := approved(t, started)
	table := a.capitalTable("شريك")
	a.moved(table, 300, false)
	a.moved(table, 100, true)
	for at, want := range []struct {
		choice string
		amount float64
	}{{"إضافة مبلغ", 300}, {"سحب مبلغ", -100}} {
		if row := a.movements()[at]; !slices.Contains(row["values"].([]any), any(want.choice)) || row["amount"] != want.amount {
			t.Errorf("movement %d: %v", at+1, row)
		}
	}
	_, purchase, _ := a.entryType()
	movement := a.movementType()["key"].(string)
	if code, answer := a.Ask("POST", a.path+"/entries", a.movementBody(uuid.NewString(), table, 100, false, true, map[string]any{"columnValues": map[string]string{
		movement: purchase}}), a.token); code != 400 || testapi.Field(answer, "code") != "invalidColumnValue" || testapi.Field(answer, "columnKey") != movement {
		t.Errorf("a choice of another list: %d %v", code, answer)
	}
}

// UC-109: a movement's text is its entry's description, so changing the description changes what رأس المال's report shows; a movement takes its receipt
// when there is one and needs none.
func TestUC109_AMovementsTextIsItsDescriptionAndItTakesAReceiptOrNone(t *testing.T) {
	a := approved(t, started)
	table := a.capitalTable("شريك")
	plain := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.movementBody(plain, table, 100, false, true, map[string]any{"description": "زاد رصيده"}), a.token)
	receipt := a.kept("receipt.pdf")
	withReceipt := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.movementBody(withReceipt, table, 40, true, true, map[string]any{"description": "سحب", "attachmentId": receipt}), a.token)
	a.approve(plain, withReceipt)
	a.Ask("PUT", a.path+"/entries/"+plain+"/description", `{"description":"تحويل من البنك"}`, a.token)
	if rows := a.movements(); len(rows) != 2 || !slices.Contains(rows[0]["values"].([]any), any("تحويل من البنك")) ||
		!slices.Contains(rows[1]["values"].([]any), any("سحب")) {
		t.Errorf("the movements: %v", rows)
	}
	if none, files := a.filesOf(plain), a.filesOf(withReceipt); len(none) != 0 || len(files) != 1 || files[0]["fileName"] != "receipt.pdf" {
		t.Errorf("the files: %v %v", none, files)
	}
}

// BR-15, UC-109: a disabled رأس المال takes no movement, as an expense's disabled item takes none, yet its tables are still renamed.
func TestBR15_UC109_ADisabledCapitalTakesNoMovementYetItsTableIsStillRenamed(t *testing.T) {
	a := approved(t, started)
	table := a.capitalTable("شريك")
	a.Ask("POST", a.path+"/items/"+a.capitalItem()+"/disable", ``, a.token)
	a.refused("POST", a.path+"/entries", a.movementBody(uuid.NewString(), table, 100, false, true, nil), a.token, 400, "unknownTable")
	if code, answer := a.Ask("PUT", a.path+"/items/"+a.capitalItem()+"/tables/"+table,
		`{"name":"شريك أول","setId":"`+a.SetID(a.token, a.path, testapi.CapitalSet)+`"}`, a.token); code != 200 {
		t.Errorf("the rename: %d %v", code, answer)
	}
}

// redix-api #101 R16, #193 R38: what waits and the entries list name each entry by its table with its sheet in brackets, one name when they are called the
// same; a movement sent tells whoever approves, not who sent it.
func TestR16_R193_R38_WhatWaitsNamesEachEntrysTableAndAMovementTellsWhoeverApproves(t *testing.T) {
	a := approved(t, started)
	_, approver := a.member("D", "ReadProject", "ApproveEntries")
	named, nameless := a.movement(a.capitalTable("B"), 1000, false, true, a.token), a.movement(a.capitalTable(""), 1000, false, true, a.token)
	item, table := a.itemOf(structure.Revenue)
	refund := a.revenue(item, table, 140, "")
	want := map[any]any{named: "B (رأس المال)", nameless: "رأس المال", refund: "استرجاع الضرائب"}
	for _, path := range []string{"/entries/pending", "/entries"} {
		_, rows := a.Ask("GET", a.path+path, ``, a.token)
		for _, row := range rows.([]any) {
			if got := testapi.Field(row, "tableName"); got != want[testapi.Field(row, "id")] {
				t.Errorf("%s: %v, want %v", path, got, want[testapi.Field(row, "id")])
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

// R4, R6, redix-api #110, #193 R35: money in and out is an entry and the old routes are gone, the partners' among them, and a table added makes no account.
func TestR4_R6_R193_R35_MoneyInAndOutIsAnEntryAndTheOldRoutesAreGone(t *testing.T) {
	a := approved(t, started)
	accounts := a.Count("SELECT count(*) FROM accounts")
	table := a.capitalTable("شريك")
	if got := a.Count("SELECT count(*) FROM accounts"); got != accounts {
		t.Errorf("accounts after a table: %d, was %d", got, accounts)
	}
	for _, route := range []string{"/capital-movements", "/capital-movements/carry", "/revenue", "/expenses", "/contractor-payments", "/partners"} {
		if code, _ := a.Ask("POST", a.path+route, `{"type":"contribution","amount":100}`, a.token); code != 404 {
			t.Errorf("%s: %d", route, code)
		}
	}
	for _, route := range []string{"/partners", "/capital", "/partners/history", "/partners/" + table + "/movements"} {
		if code, _ := a.Ask("GET", a.path+route, ``, a.token); code != 404 {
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
	a.moved(a.capitalTable("شريك"), 1000, false)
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

// BR-31, #184 D1, D5, redix-api #193 R39: someone reads the tables of رأس المال ticked for them alone, its total counting only those; whoever manages the
// users sees every one whatever is ticked.
func TestBR31_R193_R39_SomeoneReadsTheTablesOfRasAlMalTickedForThemAlone(t *testing.T) {
	a := approved(t, started)
	seen, unseen := a.capitalTable("القارئ"), a.capitalTable("غيره")
	a.moved(seen, 100, false)
	a.moved(unseen, 300, false)
	narrowed, token := a.member("R", "ReadProject", "SeeReports")
	manager, managing := a.member("M", "ReadProject", "SeeReports", "ManageUsers")
	a.unticked(narrowed, unseen)
	a.Exec(`INSERT INTO unticked_tables (id, project_id, user_id, table_id) VALUES (?, ?, ?, ?)`, uuid.NewString(), strings.TrimPrefix(a.path, "/projects/"),
		manager.String(), unseen)
	if total, tables := a.capital(token); total != 100.0 || !maps.Equal(tables, map[string]any{"القارئ": 100.0}) {
		t.Errorf("the capital someone reads: %v %v", total, tables)
	}
	if total, tables := a.capital(managing); total != 400.0 || len(tables) != 2 {
		t.Errorf("the capital a manager of the users reads: %v %v", total, tables)
	}
}

// redix-api #193 D33: a partner's lines, kept in History from when partners were no tables, show as a table's for whoever sees the table it became under its
// id, and nobody else; a line about a partner's account is not shown.
func TestR193_D33_APartnersOldLinesShowAsATablesForWhoeverSeesIt(t *testing.T) {
	a := approved(t, started)
	table := a.capitalTable("زيد")
	project := strings.TrimPrefix(a.path, "/projects/")
	for _, line := range [][2]string{{"Partners", `{"Id":"` + table + `","Name":"زيد القديم"}`}, {"PartnerUsers", `{"PartnerId":"` + table + `"}`}} {
		a.Exec(`INSERT INTO history (at, project_id, user_id, action, table_name, record_id, before, after, trace_id)
			SELECT '2026-11-16T10:00:00.0000000Z', project_id, user_id, 'Create', ?, ?, '{}', ?, hex(randomblob(8)) FROM history WHERE project_id = ? LIMIT 1`,
			line[0], table, line[1], project)
	}
	narrowed, token := a.member("R", "ReadProject", "SeeProjectHistory")
	_, seeing := a.member("S", "ReadProject", "SeeProjectHistory")
	a.unticked(narrowed, table)
	path := a.path + "/history?text=" + url.QueryEscape("زيد القديم")
	for reader, want := range map[string][]string{a.token: {"created table زيد القديم"}, seeing: {"created table زيد القديم"}, token: nil} {
		if got := a.said(path, reader); !slices.Equal(got, want) {
			t.Errorf("the lines: %q, want %q", got, want)
		}
	}
}
