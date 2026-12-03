// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// asked is the body of a table, or of a contract's, as its form asks it: its name, its columns, and what extra adds or changes.
func (a project) asked(name string, extra map[string]any) map[string]any {
	a.t.Helper()
	body := map[string]any{"name": name, "setId": a.set(testapi.PurchasesSet)}
	for field, value := range extra {
		body[field] = value
	}
	return body
}

// contract is the body of a contract's table worth 1000 with the project's supplier, with what extra changes.
func (a project) contract(extra map[string]any) map[string]any {
	a.t.Helper()
	body := a.asked("", map[string]any{"isContract": true, "supplierId": a.supplier, "value": 1000, "setId": a.set(testapi.PaymentsSet)})
	for field, value := range extra {
		body[field] = value
	}
	return body
}

// tables is each table of item as «kind name»; and their ids.
func (a project) tables(item string) (shown, ids []string) {
	a.t.Helper()
	code, tables := a.Ask("GET", a.path+"/items/"+item+"/tables", ``, a.token)
	if code != 200 {
		a.t.Fatalf("the tables: %d %v", code, tables)
	}
	for _, table := range tables.([]any) {
		shown = append(shown, fmt.Sprint(testapi.Field(table, "kind"), " ", testapi.Field(table, "name")))
		ids = append(ids, testapi.Field(table, "id").(string))
	}
	return shown, ids
}

// wants fails the test unless item's tables are want.
func (a project) wants(item string, want ...string) {
	a.t.Helper()
	if got, _ := a.tables(item); !slices.Equal(got, want) {
		a.t.Errorf("the tables: %q, want %q", got, want)
	}
}

// does sends body with method to path as the manager, each call of the database failing in turn, and wants it done.
func (a project) does(method, path string, body map[string]any) {
	a.t.Helper()
	if code, answer := a.AskEachCallFailing(method, a.path+path, sent(body), a.token); code >= 300 {
		a.t.Fatalf("%s %s %v: %d %v", method, path, body, code, answer)
	}
}

func sent(body map[string]any) string {
	text, _ := json.Marshal(body)
	return string(text)
}

// sheet is an item's body, named name, on side, with tables.
func sheet(name, side string, tables ...map[string]any) string {
	return sent(map[string]any{"name": name, "type": side, "tables": tables})
}

// redix-api #193 R21, R24, R30, FR-05, FR-38: an item is added with its tables, any of an expense item's a contract's, in the order typed, a table without
// a name taking the item's; with none it is added too (G13).
func TestR193_R21_R24_R30_AnItemIsAddedWithItsTablesAContractsAmongThemAndATableWithoutANameTakesTheItems(t *testing.T) {
	a := approved(t)
	code, item := a.AskEachCallFailing("POST", a.path+"/items", sheet("دفعات العظم", "expenses", a.asked("", nil), a.contract(nil), a.asked(" مواد ", nil)), a.token)
	if code != 201 {
		t.Fatalf("adding: %d %v", code, item)
	}
	id := testapi.Field(item, "id").(string)
	a.wants(id, "table دفعات العظم", "contract مؤسسة الإتقان", "table مواد")
	if answered := testapi.Field(item, "tables").([]any); len(answered) != 3 || testapi.Field(answered[1], "setId") != a.set(testapi.PaymentsSet) {
		t.Errorf("the answer's tables: %v", answered)
	}
	if contract := a.listed()[0]; testapi.Field(contract, "value") != 1000.0 || testapi.Field(contract, "itemId") != id {
		t.Errorf("the contract: %v", contract)
	}
	code, item = a.Ask("POST", a.path+"/items", sheet("لاحقًا", "revenue"), a.token)
	if code != 201 || len(testapi.Field(item, "tables").([]any)) != 0 {
		t.Errorf("with no table: %d %v", code, item)
	}
}

// redix-api #193 R21: a table that cannot be kept leaves neither the item nor the tables before it, refused as that table is: two of one name, two
// without one, a contract of an unknown contractor or no value, one of a revenue item, and columns the project does not hold.
func TestR193_R21_ATableThatCannotBeKeptLeavesNothingOfItsItem(t *testing.T) {
	a := approved(t)
	for _, refused := range []struct {
		side   string
		tables []map[string]any
		status int
		code   string
	}{
		{"expenses", []map[string]any{a.asked("مواد", nil), a.asked("مواد", nil)}, 409, "tableNameTaken"},
		{"expenses", []map[string]any{a.asked("", nil), a.asked("", nil)}, 409, "tableNameTaken"},
		{"expenses", []map[string]any{a.asked("", nil), a.asked("بند", nil)}, 409, "tableNameTaken"},
		{"expenses", []map[string]any{a.asked("مواد", nil), a.asked(strings.Repeat("ن", 101), nil)}, 400, "invalidName"},
		{"expenses", []map[string]any{a.asked("مواد", nil), a.contract(map[string]any{"supplierId": uuid.NewString()})}, 400, "unknownSupplier"},
		{"expenses", []map[string]any{a.asked("مواد", nil), a.contract(map[string]any{"value": 0})}, 400, "invalidValue"},
		{"revenue", []map[string]any{a.asked("مواد", nil), a.contract(nil)}, 400, "itemNotOffered"},
	} {
		a.refused("POST", "/items", sheet("بند", refused.side, refused.tables...), refused.status, refused.code)
	}
	if code, answer := a.Ask("POST", a.path+"/items", sheet("بند", "expenses", a.asked("", map[string]any{"setId": uuid.NewString()})), a.token); code != 404 {
		t.Errorf("columns of no set: %d %v", code, answer)
	}
	if got := a.Count("SELECT count(*) FROM items WHERE name = 'بند'"); got != 0 {
		t.Errorf("%d items of a refused form", got)
	}
}

// redix-api #193 R22, R23, G16: a table is added last, renamed, given other columns or its own, and removed while nothing is recorded in it, each change in
// the History; a name another of the item's has is refused, its own is not.
func TestR193_R22_R23_G16_ATableIsAddedRenamedGivenOtherColumnsAndRemoved(t *testing.T) {
	a := approved(t)
	route := "/items/" + a.item + "/tables"
	a.does("POST", route, a.asked("مواد", nil))
	a.wants(a.item, "table العظم", "table مواد")
	a.refused("POST", route, sent(a.asked(" مواد ", nil)), 409, "tableNameTaken")
	a.refused("POST", route, sent(a.asked("العظم", nil)), 409, "tableNameTaken")
	_, ids := a.tables(a.item)
	one := route + "/" + ids[1]
	a.does("PUT", one, a.asked("مواد العظم", nil))
	a.does("PUT", one, a.asked("مواد العظم", map[string]any{"setId": a.set(testapi.RevenueSet)}))
	a.refused("PUT", one, sent(a.asked("العظم", nil)), 409, "tableNameTaken")
	if code, answer := a.Ask("PUT", a.path+one, sent(a.asked("مواد", map[string]any{"setId": uuid.NewString()})), a.token); code != 404 {
		t.Errorf("columns of no set: %d %v", code, answer)
	}
	a.wants(a.item, "table العظم", "table مواد العظم")
	if got := a.Count("SELECT count(*) FROM item_tables WHERE id = ? AND set_id = ?", ids[1], a.set(testapi.RevenueSet)); got != 1 {
		t.Error("its columns did not change")
	}
	a.does("POST", one+"/own-columns", nil)
	own := a.set("مواد العظم")
	if got := a.Count("SELECT count(*) FROM item_tables WHERE set_id = ?", own); got != 1 {
		t.Errorf("%d tables of its own columns", got)
	}
	if got, want := a.Count("SELECT count(*) FROM set_columns WHERE set_id = ?", own), a.Count("SELECT count(*) FROM set_columns WHERE set_id = ?", a.set(testapi.RevenueSet)); got != want {
		t.Errorf("%d columns of its own, want the %d it had", got, want)
	}
	a.does("POST", one+"/own-columns", nil)
	a.set("مواد العظم 2")
	a.does("DELETE", one, nil)
	a.wants(a.item, "table العظم")
	if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'ItemTables' AND record_id = ?", ids[1]); got < 4 {
		t.Errorf("%d History lines of its changes", got)
	}
	for _, gone := range [][2]string{{"PUT", one}, {"DELETE", one}, {"POST", one + "/own-columns"}, {"PUT", "/items/" + uuid.NewString() + "/tables/" + ids[0]}} {
		if code, _ := a.Ask(gone[0], a.path+gone[1], sent(a.asked("مواد", nil)), a.token); code != 404 {
			t.Errorf("%s %s: %d, want 404", gone[0], gone[1], code)
		}
	}
}

// redix-api #193 R24, R32, D30: ticked, a table nothing is recorded in becomes a contract, keeping its place and its id, and its name goes; unticked, it is
// a named table again and no contract is left; its contractor and value change in its form, its unit price, quantity and notes staying.
func TestR193_R24_R32_D30_ATableBecomesAContractAndBackWhileNothingIsRecordedInIt(t *testing.T) {
	a := approved(t)
	route := "/items/" + a.item + "/tables"
	a.does("POST", route, a.asked("مواد", nil))
	_, ids := a.tables(a.item)
	one := route + "/" + ids[0]
	a.refused("PUT", one, sent(a.contract(map[string]any{"supplierId": uuid.NewString()})), 400, "unknownSupplier")
	a.refused("PUT", one, sent(a.contract(map[string]any{"value": -1})), 400, "invalidValue")
	a.wants(a.item, "table العظم", "table مواد")
	a.does("PUT", one, a.contract(nil))
	a.wants(a.item, "contract مؤسسة الإتقان", "table مواد")
	if _, now := a.tables(a.item); !slices.Equal(now, ids) {
		t.Errorf("their ids: %q, want %q", now, ids)
	}
	if contract := a.one(ids[0]); contract["value"] != 1000.0 || contract["remaining"] != 1000.0 || contract["hasPayments"] != false {
		t.Errorf("the contract: %v", contract)
	}
	a.Ask("PUT", a.path+"/contracts/"+ids[0], a.terms(map[string]any{"unitPrice": 10, "quantity": 5, "notes": "دفعات"}), a.token)
	second := a.supplierNamed("مؤسسة البناء")
	a.does("PUT", one, a.contract(map[string]any{"supplierId": second, "value": 0, "isOpenValue": true}))
	if contract := a.one(ids[0]); contract["supplierId"] != second || contract["isOpenValue"] != true || contract["unitPrice"] != 10.0 || contract["quantity"] != 5.0 ||
		contract["notes"] != "دفعات" {
		t.Errorf("amended in its table's form: %v", contract)
	}
	a.refused("PUT", one, sent(a.asked("مواد", nil)), 409, "tableNameTaken")
	a.does("PUT", one, a.asked("", nil))
	a.wants(a.item, "table العظم", "table مواد")
	if len(a.listed()) != 0 {
		t.Errorf("contracts left: %v", a.listed())
	}
	a.does("PUT", one, a.contract(nil))
	a.does("DELETE", one, nil)
	a.wants(a.item, "table مواد")
	if len(a.listed()) != 0 {
		t.Errorf("a removed table's contract stays: %v", a.listed())
	}
}

// redix-api #193 D29: a table is for whoever shapes the structure and a contract for whoever keeps the settings, however its table is reached, and a
// person holding neither changes no table.
func TestR193_D29_AContractsTableIsForWhoeverKeepsTheSettings(t *testing.T) {
	a := approved(t)
	contract := a.added(a.terms(nil))
	route := a.path + "/items/" + a.item + "/tables"
	person := func(permissions ...string) string {
		id, token := a.Person("B")
		for _, permission := range append(permissions, "ReadProject") {
			a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(),
				strings.TrimPrefix(a.path, "/projects/"), id, permission)
		}
		return token
	}
	shaper, reader := person("ManageStructure"), person("ManageSettings")
	_, ids := a.tables(a.item)
	own := route + "/" + ids[0]
	for _, refused := range [][3]string{
		{"POST", route, sent(a.contract(nil))}, {"POST", a.path + "/items", sheet("بند", "expenses", a.contract(nil))}, {"PUT", own, sent(a.contract(nil))},
		{"PUT", route + "/" + contract, sent(a.contract(nil))}, {"PUT", route + "/" + contract, sent(a.asked("مواد", nil))}, {"DELETE", route + "/" + contract, ``},
	} {
		if code, answer := a.Ask(refused[0], refused[1], refused[2], shaper); code != 403 {
			t.Errorf("%s %s by whoever shapes the structure alone: %d %v", refused[0], refused[1], code, answer)
		}
	}
	for _, refused := range [][3]string{{"POST", route, sent(a.asked("مواد", nil))}, {"PUT", own, sent(a.asked("مواد", nil))}, {"DELETE", own, ``}, {"POST", own + "/own-columns", ``}} {
		if code, answer := a.Ask(refused[0], refused[1], refused[2], reader); code != 403 {
			t.Errorf("%s %s by whoever keeps the settings alone: %d %v", refused[0], refused[1], code, answer)
		}
	}
	for _, taken := range [][3]string{{"POST", route, sent(a.asked("مواد", nil))}, {"PUT", own, sent(a.asked("أعمال", nil))}, {"DELETE", own, ``}} {
		if code, answer := a.Ask(taken[0], taken[1], taken[2], shaper); code >= 300 {
			t.Errorf("%s %s by whoever shapes the structure: %d %v", taken[0], taken[1], code, answer)
		}
	}
	a.wants(a.item, "contract مؤسسة الإتقان", "table مواد")
}

// redix-api #193 R33, R35, G25: رأس المال is a sheet as any other of the revenue side: its tables are added, renamed, given other columns and removed, two
// sheets may be called so, and none is ticked a contract.
func TestR193_R33_R35_G25_RasAlMalIsASheetAsAnyOtherOfTheRevenueSide(t *testing.T) {
	a := approved(t)
	for range 2 {
		a.does("POST", "/items", map[string]any{"name": "رأس المال", "type": "revenue", "tables": []any{a.asked("سالم", map[string]any{"setId": a.set(testapi.CapitalSet)})}})
	}
	var capital string
	if err := a.Database.Read.QueryRow("SELECT id FROM items WHERE name = 'رأس المال'").Scan(&capital); err != nil {
		t.Fatal(err)
	}
	_, ids := a.tables(capital)
	route := "/items/" + capital + "/tables"
	a.does("POST", route, a.asked("خالد", nil))
	a.refused("POST", route, sent(a.contract(nil)), 400, "itemNotOffered")
	a.refused("PUT", route+"/"+ids[0], sent(a.contract(map[string]any{"name": "سالم"})), 400, "itemNotOffered")
	a.does("PUT", route+"/"+ids[0], a.asked("سالم الأول", nil))
	a.wants(capital, "table سالم الأول", "table خالد")
	a.does("DELETE", route+"/"+ids[0], nil)
	a.wants(capital, "table خالد")
}
