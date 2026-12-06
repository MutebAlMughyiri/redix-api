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

// moved records an approved movement of amount in table: put in, or taken out when out (BR-05, BR-06).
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

// movementBody is movement id of amount in table as Add entry sends it, put in, or taken out when out, with extra's fields.
func (a project) movementBody(id, table string, amount int, out, submit bool, extra map[string]any) string {
	body := map[string]any{"id": id, "itemId": a.capitalItem(), "tableId": table, "date": a.Clock.Now().Format("2006-01-02"),
		"movement": map[bool]string{false: "plus", true: "minus"}[out], "amount": amount, "accountId": a.account, "description": "",
		"columnValues": map[string]string{}, "submit": submit}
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
