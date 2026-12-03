// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// changed asks for method on path with body, each call of the database failing in turn, and wants 200.
func (a project) changed(method, path, body string) {
	a.t.Helper()
	if code, answer := a.AskEachCallFailing(method, a.path+path, body, a.token); code != 200 {
		a.t.Fatalf("%s %s %s: %d %v", method, path, body, code, answer)
	}
}

// refused asks for method on path with body as token's holder, and fails the test unless it answers code and, when said is not "", the refusal said.
func (a project) refused(method, path, body, token string, code int, said string) {
	a.t.Helper()
	got, answer := a.Ask(method, path, body, token)
	if got != code || said != "" && testapi.Field(answer, "code") != said {
		a.t.Errorf("%s %s %s: %d %v, want %d %s", method, path, body, got, answer, code, said)
	}
}

// names is the name of each row of rows.
func names(rows any) []any {
	var named []any
	for _, row := range rows.([]any) {
		named = append(named, testapi.Field(row, "name"))
	}
	return named
}

// tablesOf is item's tables as token's holder reads them, in their order: each its kind, its name and how many approved entries it holds; and their ids.
func (a project) tablesOf(item, token string) (tables, ids []string) {
	a.t.Helper()
	code, answer := a.AskEachCallFailing("GET", a.path+"/items/"+item+"/tables", ``, token)
	if code != 200 {
		a.t.Fatalf("the tables: %d %v", code, answer)
	}
	for _, table := range answer.([]any) {
		tables = append(tables, fmt.Sprint(testapi.Field(table, "kind"), " ", testapi.Field(table, "name"), " ", testapi.Field(table, "count")))
		ids = append(ids, testapi.Field(table, "id").(string))
	}
	return tables, ids
}

// tableNamed adds a table called name to the item, asking the purchases' set; its id.
func (a project) tableNamed(name string) string {
	a.t.Helper()
	code, answer := a.Ask("POST", a.path+"/items/"+a.item+"/tables", `{"name":"`+name+`","setId":"`+a.SetID(a.token, a.path, testapi.PurchasesSet)+`"}`, a.token)
	if code >= 300 {
		a.t.Fatalf("the table %s: %d %v", name, code, answer)
	}
	_, tables := a.Ask("GET", a.path+"/items/"+a.item+"/tables", ``, a.token)
	at := slices.IndexFunc(tables.([]any), func(table any) bool { return testapi.Field(table, "name") == name })
	return testapi.Field(tables.([]any)[at], "id").(string)
}

// order is the request that puts ids in their order.
func order(ids []string) string { return `{"ids":["` + strings.Join(ids, `","`) + `"]}` }

// AC-46.8, UC-012 R10, R7: an item lists its tables, one with no name under the item's (redix-api #193 R30), with what each holds approved, a new one last,
// and one order puts them all; an expense is offered them in that order, a disabled contract left out, and a disabled item or category, or an item with
// no table, not at all.
func TestAC46_8_R10_R7_AnItemsTablesAreOneOrderedListAndAnExpenseIsOfferedTheActiveOnes(t *testing.T) {
	a := approved(t, started)
	contract, group, ended := a.contractOf("مؤسسة الإتقان", 34000), a.tableNamed("مواد"), a.contractOf("شركة النخيل", 5000)
	a.approve(a.sent(a.item, group, 70))
	tables, ids := a.tablesOf(a.item, a.token)
	if !slices.Equal(tables, []string{"table التسليح 0", "contract مؤسسة الإتقان 0", "table مواد 1", "contract شركة النخيل 0"}) {
		t.Errorf("its tables: %q", tables)
	}
	route := "/items/" + a.item + "/tables/reorder"
	for _, wrong := range [][]string{ids[1:], append(slices.Clone(ids), ids[0]), append(slices.Clone(ids[1:]), uuid.NewString())} {
		a.refused("POST", a.path+route, order(wrong), a.token, 400, "invalidOrder")
	}
	a.changed("POST", route, order([]string{ended, group, contract, a.table}))
	if _, ids = a.tablesOf(a.item, a.token); !slices.Equal(ids, []string{ended, group, contract, a.table}) {
		t.Errorf("put in order: %q", ids)
	}
	a.Ask("POST", a.path+"/contracts/"+ended+"/disable", ``, a.token)
	offered := func() []string {
		return slices.DeleteFunc(a.tablesOffered(a.token), func(id string) bool { return !slices.Contains(ids, id) })
	}
	if got := offered(); !slices.Equal(got, []string{group, contract, a.table}) {
		t.Errorf("offered: %q", got)
	}
	_, answer := a.Ask("GET", a.path+"/entry-tables", ``, a.token)
	for _, category := range answer.([]any) {
		if slices.Contains(names(testapi.Field(category, "items")), any("دفعات العظم")) {
			t.Error("an item with no table is offered (redix-api #193 G13)")
		}
	}
	var category string
	if err := a.Database.Read.QueryRow("SELECT category_id FROM item_categories WHERE item_id = ?", a.item).Scan(&category); err != nil {
		t.Fatal(err)
	}
	for _, disabled := range []string{"/items/" + a.item, "/categories/" + category} {
		a.Ask("POST", a.path+disabled+"/disable", ``, a.token)
		if got := offered(); len(got) != 0 {
			t.Errorf("%s disabled: %q", disabled, got)
		}
		a.Ask("POST", a.path+disabled+"/enable", ``, a.token)
	}
	another := a.another()
	a.refused("GET", another.path+"/items/"+a.item+"/tables", ``, a.token, 404, "")
}

// UC-012, redix-api #193 FR-38, G16, D30: an item with an entry, or holding a contract, keeps its side, and a table an entry is in is neither removed nor
// turned into a contract.
func TestUC012_R193_FR38_G16_D30_WhatIsKeptInAnItemsTablesHoldsItsSideAndItsTables(t *testing.T) {
	a := approved(t, started)
	table := a.tableNamed("مواد")
	a.sent(a.item, table, 70)
	route := a.path + "/items/" + a.item
	a.refused("PUT", route+"/side", `{"type":"revenue"}`, a.token, 409, "itemHasEntries")
	a.refused("DELETE", route+"/tables/"+table, ``, a.token, 409, "tableHasEntries")
	supplier, set := a.suppliedBy("مؤسسة الإتقان", a.token), a.SetID(a.token, a.path, testapi.PaymentsSet)
	a.refused("PUT", route+"/tables/"+table, `{"setId":"`+set+`","isContract":true,"supplierId":"`+supplier+`","value":1000}`, a.token, 409, "tableHasEntries")
	revenue := a
	revenue.item = a.itemIn("", "إيجار المعدات", "expenses")
	revenue.changed("PUT", "/items/"+revenue.item+"/side", `{"type":"revenue"}`)
	rent := revenue.tableNamed("إيجار")
	a.revenue(revenue.item, rent, 70, "")
	a.refused("DELETE", a.path+"/items/"+revenue.item+"/tables/"+rent, ``, a.token, 409, "tableHasEntries")
	a.refused("PUT", a.path+"/items/"+revenue.item+"/side", `{"type":"expenses"}`, a.token, 409, "itemHasEntries")
	paid := a
	paid.item = a.itemIn("", "دفعات", "expenses")
	contract := paid.contractOf("شركة النخيل", 34000)
	a.refused("PUT", a.path+"/items/"+paid.item+"/side", `{"type":"revenue"}`, a.token, 409, "itemHasContract")
	a.sent(paid.item, contract, 70)
	a.refused("DELETE", a.path+"/items/"+paid.item+"/tables/"+contract, ``, a.token, 409, "tableHasEntries")
	a.refused("PUT", a.path+"/items/"+paid.item+"/tables/"+contract, `{"name":"مواد","setId":"`+set+`"}`, a.token, 409, "tableHasEntries")
}

// redix-api #193 R33, #101 R3, R5, R13, #184: رأس المال is a sheet as any other: its tables are put in order as any item's and offered in it to whoever
// moves money, and shown to each reader as they are ticked.
func TestR193_R33_R101_R184_TheTablesOfRasAlMalAreInTheirOrderForWhoeverTheyAreTickedFor(t *testing.T) {
	a := approved(t, started)
	first, second := a.capitalTable("B"), a.capitalTable("ريم")
	capital := a.capitalItem()
	if tables, ids := a.tablesOf(capital, a.token); !slices.Equal(tables, []string{"table B 0", "table ريم 0"}) || !slices.Equal(ids, []string{first, second}) {
		t.Errorf("its tables: %q", tables)
	}
	a.changed("POST", "/items/"+capital+"/tables/reorder", order([]string{second, first}))
	offered := slices.DeleteFunc(a.tablesOffered(a.token), func(id string) bool { return id != first && id != second })
	if !slices.Equal(offered, []string{second, first}) {
		t.Errorf("offered: %q", offered)
	}
	if _, sale := a.itemOf(structure.Revenue); !slices.Contains(a.tablesOffered(a.token), sale) {
		t.Error("revenue goes into every revenue item")
	}
	readerID, reader := a.member("C", "ReadProject", "SeeReports")
	a.unticked(readerID, first)
	if _, ids := a.tablesOf(capital, reader); !slices.Equal(ids, []string{second}) {
		t.Errorf("a reader ticked for the second alone: %q", ids)
	}
}
