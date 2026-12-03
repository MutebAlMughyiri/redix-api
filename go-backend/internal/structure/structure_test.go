// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

type api struct {
	*testapi.API
	t       *testing.T
	token   string
	project string
}

// approved is an API with one approved project, holding the tests' tables, and its manager's token.
func approved(t *testing.T) api {
	a := api{API: testapi.New(t), t: t}
	a.token, a.project = a.ApprovedProject()
	return a
}

func (a api) ask(method, path, body string, want int) any {
	a.t.Helper()
	code, answer := a.Ask(method, a.project+path, body, a.token)
	if code != want {
		a.t.Fatalf("%s %s: %d %v, want %d", method, path, code, answer, want)
	}
	return answer
}

// changed asks for method on path with body, each call of the database failing in turn, wants want, and is the answer.
func (a api) changed(method, path, body string, want int) any {
	a.t.Helper()
	code, answer := a.AskEachCallFailing(method, a.project+path, body, a.token)
	if code != want {
		a.t.Fatalf("%s %s %s: %d %v, want %d", method, path, body, code, answer, want)
	}
	return answer
}

// refused wants method on path with body, from token's holder, refused with status and, unless it is "", code.
func (a api) refused(method, path, body, token string, status int, code string) {
	a.t.Helper()
	if got, answer := a.Ask(method, a.project+path, body, token); got != status || code != "" && testapi.Field(answer, "code") != code {
		a.t.Errorf("%s %s %s: %d %v, want %d %s", method, path, body, got, answer, status, code)
	}
}

// rows is the rows path lists.
func (a api) rows(path string) []any {
	a.t.Helper()
	return a.ask("GET", path, ``, 200).([]any)
}

// each is field of every one of rows, in their order.
func each(rows []any, field string) []string {
	var values []string
	for _, row := range rows {
		values = append(values, testapi.Field(row, field).(string))
	}
	return values
}

// named is the row called name of those path lists.
func (a api) named(path, name string) map[string]any {
	a.t.Helper()
	for _, row := range a.rows(path) {
		if testapi.Field(row, "name") == name {
			return row.(map[string]any)
		}
	}
	a.t.Fatalf("%s holds no %s", path, name)
	return nil
}

// order is the request putting rows in the order of ids.
func order(ids []string) string {
	body, _ := json.Marshal(map[string]any{"ids": ids})
	return string(body)
}

// request is the body of fields.
func request(fields map[string]any) string {
	body, _ := json.Marshal(fields)
	return string(body)
}

// category adds a main category called name, of revenue or of expenses; its id.
func (a api) category(name string, isRevenue bool) string {
	a.t.Helper()
	return testapi.Field(a.ask("POST", "/categories", request(map[string]any{"name": name, "isRevenue": isRevenue}), 201), "id").(string)
}

// item adds an item called name on side kind to the category called categoryID, or standing alone for ""; its id.
func (a api) item(categoryID, name, kind string) string {
	a.t.Helper()
	code, item := a.NewItem(a.token, a.project, categoryID, name, kind)
	if code != 201 {
		a.t.Fatalf("item %s: %d %v", name, code, item)
	}
	return testapi.Field(item, "id").(string)
}

// itemOf adds an item on side kind in a category of its own; its id.
func (a api) itemOf(kind string) string {
	a.t.Helper()
	name := fmt.Sprintf("بند %d", a.Count("SELECT count(*) FROM items"))
	return a.item(a.category(name, kind != "expenses"), name, kind)
}

// table is the body of a table called name, asking the purchases' set, with what extra changes.
func (a api) table(name string, extra map[string]any) string {
	a.t.Helper()
	body := map[string]any{"name": name, "setId": a.SetID(a.token, a.project, testapi.PurchasesSet)}
	maps.Copy(body, extra)
	return request(body)
}

func (a api) lines(table, action string) int {
	return a.Count("SELECT count(*) FROM history WHERE table_name = ? AND action = ?", table, action)
}

// UC-069: every change to the structure has its line in History, what did not change has none.
func TestUC069_EveryChangeToTheStructureIsInTheHistory(t *testing.T) {
	a := approved(t)
	before := map[string]int{}
	changes := []struct {
		table, action string
		count         int
	}{{"Categories", "Create", 1}, {"Categories", "Update", 1}, {"Items", "Create", 1}, {"Items", "Update", 1}, {"ItemTables", "Create", 2}, {"ItemTables", "Update", 1},
		{"ColumnSets", "Create", 1}, {"SetColumns", "Create", 3}, {"SetColumns", "Update", 1}, {"SetColumns", "Delete", 1}, {"Lists", "Create", 1},
		{"ListChoices", "Create", 1}, {"ListChoices", "Update", 1}}
	for _, one := range changes {
		before[one.table+one.action] = a.lines(one.table, one.action)
	}
	category := a.category("الحديد", false)
	item := a.item(category, "التسليح", "expenses")
	table := testapi.Field(a.ask("POST", "/items/"+item+"/tables", a.table("مواد", nil), 201), "id").(string)
	a.ask("PUT", "/categories/"+category, `{"name":"الحديد والتسليح"}`, 200)
	a.ask("POST", "/items/"+item+"/disable", ``, 200)
	set := testapi.Field(a.ask("POST", "/column-sets", `{"name":"أعمدة الحديد"}`, 201), "id").(string)
	columns := "/column-sets/" + set + "/columns"
	a.ask("POST", columns, column("المقاس", "text", ""), 200)
	a.ask("PUT", columns+"/"+a.named(columns, "المقاس")["id"].(string), `{"name":"القطر","isRequired":false,"showInReports":true}`, 200)
	a.ask("DELETE", columns+"/"+a.named(columns, "القطر")["id"].(string), ``, 200)
	a.ask("PUT", "/items/"+item+"/tables/"+table, a.table("مواد", map[string]any{"setId": set}), 200)
	a.ask("PUT", "/items/"+item+"/tables/"+table, a.table("مواد", map[string]any{"setId": set}), 200)
	list := testapi.Field(a.ask("POST", "/lists", `{"name":"اللون"}`, 201), "id").(string)
	a.ask("POST", "/lists/"+list+"/choices", `{"name":"أحمر"}`, 200)
	a.ask("PUT", "/lists/"+list+"/choices/"+a.choice("اللون", "أحمر")["id"].(string), `{"name":"أزرق","isOffered":true}`, 200)
	for _, want := range changes {
		if got := a.lines(want.table, want.action) - before[want.table+want.action]; got != want.count {
			t.Errorf("%s %s: %d lines, want %d", want.table, want.action, got, want.count)
		}
	}
	a.ask("POST", "/items/"+item+"/disable", ``, 200)
	if got := a.lines("Items", "Update") - before["ItemsUpdate"]; got != 1 {
		t.Errorf("disabling twice wrote %d update lines, want 1: what did not change is not recorded", got)
	}
}
