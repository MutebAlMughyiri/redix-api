// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// offered is the names of the items entering kind offers.
func (a api) offered(kind string) []string {
	a.t.Helper()
	var names []string
	for _, line := range a.rows("/categories/offered?itemType=" + kind) {
		names = append(names, each(testapi.Field(line, "items").([]any), "name")...)
	}
	return names
}

// line is the line called name.
func (a api) line(name string) map[string]any { return a.named("/categories", name) }

// itemsIn is the items of the line called name.
func (a api) itemsIn(name string) []any { return a.line(name)["items"].([]any) }

// itemOfID is the item itemID.
func (a api) itemOfID(itemID string) any {
	a.t.Helper()
	for _, line := range a.rows("/categories") {
		for _, item := range testapi.Field(line, "items").([]any) {
			if testapi.Field(item, "id") == itemID {
				return item
			}
		}
	}
	a.t.Fatalf("no item %s", itemID)
	return nil
}

func (a api) itemNamed(itemID string) string {
	return testapi.Field(a.itemOfID(itemID), "name").(string)
}

// tablesOf is the tables of the item itemID, in their order.
func (a api) tablesOf(itemID string) []any {
	return testapi.Field(a.itemOfID(itemID), "tables").([]any)
}

// side is the names of the lines of expenses, or of revenue, an item standing alone in brackets.
func (a api) side(isRevenue bool) []string {
	a.t.Helper()
	var names []string
	for _, line := range a.rows("/categories") {
		name := testapi.Field(line, "name").(string)
		if testapi.Field(line, "standsAlone") == true {
			name = "(" + name + ")"
		}
		if testapi.Field(line, "isRevenue") == isRevenue {
			names = append(names, name)
		}
	}
	return names
}

// R20, R34, R43: a new project holds no sheet, no column set and no list. R44: a table typed without columns is refused, by itself, with its sheet and as a contract; a set the
// project adds has the four fixed columns alone, and its first table takes it.
func TestR193_R34_R43_R44_ANewProjectHoldsNothingAndATableNeedsColumns(t *testing.T) {
	a := api{API: testapi.New(t), t: t}
	a.token, a.project = a.NewProject()
	if expenses, revenue := a.side(false), a.side(true); len(expenses) != 0 || len(revenue) != 0 {
		t.Errorf("it holds %q and %q", expenses, revenue)
	}
	if sets, lists := a.rows("/column-sets"), a.rows("/lists"); len(sets) != 0 || len(lists) != 0 {
		t.Errorf("sets %v, lists %v", sets, lists)
	}
	a.refused("POST", "/items", request(map[string]any{"name": "الحديد", "type": "expenses", "tables": []any{map[string]any{"name": "", "setId": uuid.Nil}}}), a.token, 400, "setNeeded")
	if expenses := a.side(false); len(expenses) != 0 {
		t.Errorf("a refused sheet was kept: %q", expenses)
	}
	item := testapi.Field(a.changed("POST", "/items", `{"name":"الحديد","type":"expenses"}`, 201), "id").(string)
	tables := "/items/" + item + "/tables"
	none := request(map[string]any{"name": "مستودع", "setId": uuid.Nil})
	a.refused("POST", tables, none, a.token, 400, "setNeeded")
	set := testapi.Field(a.changed("POST", "/column-sets", `{"name":"أعمدتي"}`, 201), "id").(string)
	if got := each(a.rows("/column-sets/"+set+"/columns"), "holds"); !slices.Equal(got, []string{"entryDate", "movement", "account", "entryAmount"}) {
		t.Errorf("its columns hold %q", got)
	}
	a.ask("POST", tables, request(map[string]any{"name": "مستودع", "setId": set}), 201)
	table := testapi.Field(a.rows(tables)[0], "id").(string)
	a.refused("PUT", tables+"/"+table, none, a.token, 400, "setNeeded")
}

// R18: an item is of expenses or of revenue, and shows on its side at once, in a category or standing alone after the side's lines; a category of the
// other side or of another project takes none, and nothing is of any other side (R21, R27).
func TestR193_R18_ANewItemShowsOnItsSideByItself(t *testing.T) {
	a := approved(t)
	expenses, revenue := a.category("الملاحق", false), a.category("دخل آخر", true)
	body := func(name, side, category string) string {
		fields := map[string]any{"name": name, "type": side}
		if category != "" {
			fields["categoryId"] = category
		}
		return request(fields)
	}
	added := a.changed("POST", "/items", body(" المظلة ", "expenses", expenses), 201)
	if testapi.Field(added, "name") != "المظلة" || testapi.Field(added, "type") != "expenses" {
		t.Errorf("the item added: %v", added)
	}
	a.ask("POST", "/items", body("إيجار", "revenue", revenue), 201)
	a.changed("POST", "/items", body("الحراسة", "expenses", ""), 201)
	a.ask("POST", "/items", body("تعويضات", "revenue", ""), 201)
	if got := a.side(false); !slices.Equal(got[len(got)-2:], []string{"الملاحق", "(الحراسة)"}) {
		t.Errorf("expenses: %q", got)
	}
	if got := a.side(true); !slices.Equal(got[len(got)-2:], []string{"دخل آخر", "(تعويضات)"}) {
		t.Errorf("revenue: %q", got)
	}
	a.refused("POST", "/items", body("x", "expenses", revenue), a.token, 409, "itemOfOtherSide")
	a.refused("POST", "/items", body("x", "revenue", expenses), a.token, 409, "itemOfOtherSide")
	a.refused("POST", "/items", body("x", "expenses", uuid.NewString()), a.token, 404, "")
	for _, gone := range []string{"other", "purchases", "contractorPayments", "both", "sale", "vatRefund", "otherRevenue"} {
		a.refused("POST", "/items", body("x", gone, ""), a.token, 400, "")
	}
}

// R19: a main category is of expenses or of revenue, added last on its side, renamed, stopped and brought back, and deleted while it holds no item.
func TestR193_R19_AMainCategoryIsAddedRenamedAndDeletedWhileItHoldsNoItem(t *testing.T) {
	a := approved(t)
	added := a.changed("POST", "/categories", `{"name":"  الملاحق  ","isRevenue":false}`, 201)
	category := "/categories/" + testapi.Field(added, "id").(string)
	if got := a.side(false); got[len(got)-1] != "الملاحق" || testapi.Field(added, "isRevenue") != false {
		t.Errorf("expenses: %q", got)
	}
	a.ask("POST", "/categories", `{"name":"إيجارات","isRevenue":true}`, 201)
	if got := a.side(true); got[len(got)-1] != "إيجارات" {
		t.Errorf("revenue: %q", got)
	}
	item := a.item(idOf(category), "المظلة", "expenses")
	a.changed("PUT", category, `{"name":"الهيكل"}`, 200)
	a.refused("DELETE", category, ``, a.token, 409, "categoryHasItems")
	a.ask("PUT", "/items/"+item+"/category", `{}`, 200)
	a.changed("DELETE", category, ``, 200)
	if got := a.side(false); slices.Contains(got, "الهيكل") || got[len(got)-1] != "(المظلة)" {
		t.Errorf("after the deletion: %q", got)
	}
	a.refused("DELETE", category, ``, a.token, 404, "")
	a.refused("PUT", category, `{"name":"x"}`, a.token, 404, "")
	a.refused("POST", "/categories", `{"name":"x"}`, a.token, 400, "")
}

// R19: an item moves into a category of its side, between two, and out to stand alone, at any time, and goes last there; the other side's category and
// another project's take none, and where it already is changes nothing.
func TestR193_R19_AnItemMovesIntoAndOutOfACategoryOfItsSideAtAnyTime(t *testing.T) {
	a := approved(t)
	first, second := a.category("الأول", false), a.category("الثاني", false)
	item, other := a.item(first, "المظلة", "expenses"), a.item(second, "السور", "expenses")
	move := "/items/" + item + "/category"
	a.changed("PUT", move, request(map[string]any{"categoryId": second}), 200)
	if got := each(a.itemsIn("الثاني"), "id"); !slices.Equal(got, []string{other, item}) || len(a.itemsIn("الأول")) != 0 {
		t.Errorf("moved: %q", got)
	}
	a.changed("PUT", move, `{}`, 200)
	if got := a.side(false); got[len(got)-1] != "(المظلة)" {
		t.Errorf("moved out: %q", got)
	}
	a.ask("PUT", move, request(map[string]any{"categoryId": first}), 200)
	lines := a.lines("Items", "Update")
	a.ask("PUT", move, request(map[string]any{"categoryId": first}), 200)
	if got := a.lines("Items", "Update"); got != lines {
		t.Error("moved where it already is, it has a History line")
	}
	a.refused("PUT", move, request(map[string]any{"categoryId": a.category("دخل", true)}), a.token, 409, "itemOfOtherSide")
	a.refused("PUT", move, request(map[string]any{"categoryId": uuid.NewString()}), a.token, 404, "")
	a.refused("PUT", "/items/"+uuid.NewString()+"/category", `{}`, a.token, 404, "")
}

// UC-012: an item is renamed in its place, without the spaces around the name, its table without a name taking the new one (R30), and a table added after
// a removal still goes last.
func TestUC012_R193_R30_AnItemAndItsTablesAreAddedLastAndRenamedInTheirPlace(t *testing.T) {
	a := approved(t)
	category := a.category("الملاحق", false)
	a.item(category, "المظلة", "expenses")
	item := a.item(category, "بند الدرج", "expenses")
	tables := "/items/" + item + "/tables"
	for _, name := range []string{" مواد ", "دفان"} {
		a.changed("POST", tables, a.table(name, nil), 201)
	}
	kept := a.tablesOf(item)
	if got := each(kept, "name"); !slices.Equal(got, []string{"بند الدرج", "مواد", "دفان"}) {
		t.Errorf("the item's tables: %q", got)
	}
	first := tables + "/" + testapi.Field(kept[1], "id").(string)
	a.changed("PUT", "/items/"+item, `{"name":"بند الحفر"}`, 200)
	a.changed("PUT", first, a.table("أسمنت", nil), 200)
	if got := each(a.itemsIn("الملاحق"), "name"); !slices.Equal(got, []string{"المظلة", "بند الحفر"}) {
		t.Errorf("renamed: %q", got)
	}
	a.changed("DELETE", first, ``, 200)
	a.ask("POST", tables, a.table("حديد", nil), 201)
	if got := each(a.tablesOf(item), "name"); !slices.Equal(got, []string{"بند الحفر", "دفان", "حديد"}) {
		t.Errorf("added after a removal: %q", got)
	}
}

// UC-012: a category or an item needs a name of 1 to 100 characters, a table's has at most 100, and no item is deleted (BR-15).
func TestUC012_BR15_ANameHasAtMost100CharactersAndNoItemIsDeleted(t *testing.T) {
	a := approved(t)
	item, category := a.itemOf("expenses"), a.category("الملاحق", false)
	for _, name := range []string{"   ", strings.Repeat("ن", 101)} {
		for _, change := range [][2]string{{"POST", "/categories"}, {"PUT", "/categories/" + category}, {"POST", "/items"}, {"PUT", "/items/" + item}} {
			a.refused(change[0], change[1], `{"name":"`+name+`","type":"expenses","isRevenue":false}`, a.token, 400, "invalidName")
		}
	}
	tables := "/items/" + item + "/tables"
	for _, change := range [][2]string{{"POST", tables}, {"PUT", tables + "/" + testapi.Field(a.tablesOf(item)[0], "id").(string)}} {
		a.refused(change[0], change[1], a.table(strings.Repeat("ن", 101), nil), a.token, 400, "invalidName")
	}
	a.refused("DELETE", "/items/"+item, ``, a.token, 405, "")
}

// AC-39.1, AC-46.8: the order set for a side's lines - its categories and the items standing alone -, a category's items and an item's tables
// is the order they are listed and printed in; an order names every row exactly once, and a side's order none of the other's.
func TestAC39_1_AC46_8_TheOrderSetIsTheReportsAndNamesEveryRowExactlyOnce(t *testing.T) {
	a := approved(t)
	item := a.item("", "الحراسة", "expenses")
	for _, name := range []string{"مواد", "دفان"} {
		a.ask("POST", "/items/"+item+"/tables", a.table(name, nil), 201)
	}
	ofSide := func(isRevenue bool) []any {
		return slices.DeleteFunc(a.rows("/categories"), func(line any) bool { return testapi.Field(line, "isRevenue") != isRevenue })
	}
	fees := a.line("الرسوم والفواتير")["id"].(string)
	for _, ordered := range []struct {
		path string
		rows func() []any
	}{
		{"/categories/reorder", func() []any { return ofSide(false) }},
		{"/categories/reorder", func() []any { return ofSide(true) }},
		{"/categories/" + fees + "/items/reorder", func() []any { return a.itemsIn("الرسوم والفواتير") }},
		{"/items/" + item + "/tables/reorder", func() []any { return a.tablesOf(item) }},
	} {
		ids := each(ordered.rows(), "id")
		for _, wrong := range [][]string{{}, ids[1:], append(slices.Clone(ids), ids[0]), append(slices.Clone(ids[1:]), ids[1]), append(slices.Clone(ids[1:]), uuid.NewString())} {
			a.refused("POST", ordered.path, order(wrong), a.token, 400, "invalidOrder")
		}
		moved := append(slices.Clone(ids[1:]), ids[0])
		a.changed("POST", ordered.path, order(moved), 200)
		if got := each(ordered.rows(), "id"); !slices.Equal(got, moved) {
			t.Errorf("%s: %q, want %q", ordered.path, got, moved)
		}
	}
	a.refused("POST", "/categories/reorder", order(each(a.rows("/categories"), "id")), a.token, 400, "invalidOrder")
	a.refused("POST", "/categories/"+uuid.NewString()+"/items/reorder", order([]string{}), a.token, 404, "")
}

// AC-05.1, AC-05.3, AC-38.1, BR-15, FR-38: each side offers at once every active item of it in an active line, and
// no line with nothing to offer; what is disabled stays listed and comes back once enabled.
func TestAC05_1_AC05_3_AC38_1_EachSideOffersItsActiveItemsAlone(t *testing.T) {
	a := approved(t)
	category, revenue := a.category("الملاحق", false), a.category("دخل آخر", true)
	expense := a.item(category, "بند الدرج", "expenses")
	a.item(revenue, "بند الإيجار", "revenue")
	alone := a.item("", "بند الحراسة", "expenses")
	for _, want := range []struct{ side, offers, hides string }{
		{"expenses", "بند الدرج, بند الحراسة, الحديد, دفعات العظم", "بند الإيجار, البيع"},
		{"revenue", "بند الإيجار, البيع, استرجاع الضرائب, إيرادات أخرى", "بند الدرج, بند الحراسة"},
	} {
		offered := a.offered(want.side)
		for _, name := range strings.Split(want.offers, ", ") {
			if !slices.Contains(offered, name) {
				t.Errorf("%s does not offer %s: %q", want.side, name, offered)
			}
		}
		for _, name := range strings.Split(want.hides, ", ") {
			if slices.Contains(offered, name) {
				t.Errorf("%s offers %s", want.side, name)
			}
		}
	}
	a.refused("GET", "/categories/offered?itemType=purchases", ``, a.token, 400, "")
	a.category("فارغة", false)
	if got := each(a.changed("GET", "/categories/offered?itemType=expenses", ``, 200).([]any), "name"); slices.Contains(got, "فارغة") {
		t.Errorf("a category with nothing to offer: %q", got)
	}
	for path, hidden := range map[string]string{"/items/" + expense: "بند الدرج", "/categories/" + category: "بند الدرج", "/items/" + alone: "بند الحراسة"} {
		a.changed("POST", path+"/disable", ``, 200)
		if slices.Contains(a.offered("expenses"), hidden) || len(a.itemsIn("الملاحق")) != 1 || len(a.itemsIn("بند الحراسة")) != 1 {
			t.Errorf("%s disabled: offered, or no longer listed", path)
		}
		a.changed("POST", path+"/enable", ``, 200)
		if !slices.Contains(a.offered("expenses"), hidden) {
			t.Errorf("%s enabled: not offered", path)
		}
	}
	a.changed("GET", "/categories", ``, 200)
}

// UC-012, FR-38, R21: an item's side changes while nothing is kept on it, with one History line of the old and the new, and it is offered on its new side;
// its tables stay as they are, and it never goes to the other side while in a category; there is no other side.
func TestUC012_FR38_R193_R21_AnItemsSideChangesAndItIsOfferedOnItsNewSide(t *testing.T) {
	a := approved(t)
	item := a.itemOf("expenses")
	name, side := a.itemNamed(item), "/items/"+item+"/side"
	tables := a.tablesOf(item)
	a.refused("PUT", side, `{"type":"revenue"}`, a.token, 409, "itemOfOtherSide")
	a.ask("PUT", "/items/"+item+"/category", `{}`, 200)
	a.changed("PUT", side, `{"type":"revenue"}`, 200)
	if slices.Contains(a.offered("expenses"), name) || !slices.Contains(a.offered("revenue"), name) {
		t.Error("offered as it was")
	}
	if got := a.side(true); got[len(got)-1] != "("+name+")" {
		t.Errorf("on the revenue side: %q", got)
	}
	if got := a.tablesOf(item); !slices.Equal(each(got, "id"), each(tables, "id")) || !slices.Equal(each(got, "setId"), each(tables, "setId")) {
		t.Errorf("its tables: %v, want %v", got, tables)
	}
	a.ask("PUT", side, `{"type":"revenue"}`, 200)
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Items' AND record_id = ? AND action = 'Update' AND before LIKE '%"Type":0%'
		AND after LIKE '%"Type":1%'`, item); got != 1 {
		t.Errorf("%d History lines of the side", got)
	}
	a.refused("PUT", side, `{"type":"capital"}`, a.token, 400, "")
	a.refused("PUT", "/items/"+uuid.NewString()+"/side", `{"type":"revenue"}`, a.token, 404, "")
	if code, _ := a.NewItem(a.token, a.project, "", "رأس مال أحمد", "capital"); code != 400 {
		t.Errorf("an item of no side: %d", code)
	}
}

// AC-46.9: an item's choice to calculate each table's share of its total is kept, with its History line, and taken back.
func TestAC46_9_AnItemsChoiceOfItsTablesSharesIsKeptWithItsHistoryLine(t *testing.T) {
	a := approved(t)
	item := a.itemOf("expenses")
	for at, on := range []string{"true", "false"} {
		a.changed("PUT", "/items/"+item+"/table-percentages", `{"isOn":`+on+`}`, 200)
		if got := a.Count("SELECT count(*) FROM items WHERE id = ? AND shows_table_percentages = ?", item, at == 0); got != 1 {
			t.Errorf("%s is not kept", on)
		}
		if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'Items' AND record_id = ? AND after LIKE '%ShowsTablePercentages%'", item); got != at+2 {
			t.Errorf("%d History lines of the choice", got)
		}
	}
}

// BR-33, AC-03.1, AC-04.1: everyone in the project reads its structure and only whoever shapes it changes it, its own alone; nothing changes while the
// project waits or once it is finished.
func TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone(t *testing.T) {
	a := approved(t)
	item := a.itemOf("expenses")
	tables := "/items/" + item + "/tables"
	table := tables + "/" + testapi.Field(a.tablesOf(item)[0], "id").(string)
	first := a.line("الرسوم والفواتير")
	category := "/categories/" + first["id"].(string)
	every := [][3]string{{"POST", "/categories", `{"name":"x","isRevenue":false}`}, {"POST", "/categories/reorder", order(each(a.rows("/categories"), "id"))},
		{"POST", "/items", request(map[string]any{"name": "x", "type": "expenses"})}}
	ofRows := [][3]string{{"PUT", category, `{"name":"x"}`}, {"POST", category + "/disable", ``}, {"POST", category + "/enable", ``}, {"DELETE", category, ``},
		{"POST", category + "/items/reorder", order(each(first["items"].([]any), "id"))}, {"PUT", "/items/" + item, `{"name":"x"}`},
		{"POST", "/items/" + item + "/disable", ``}, {"POST", "/items/" + item + "/enable", ``}, {"PUT", "/items/" + item + "/side", `{"type":"expenses"}`},
		{"PUT", "/items/" + item + "/category", `{}`}, {"PUT", "/items/" + item + "/table-percentages", `{"isOn":true}`},
		{"POST", tables, a.table("x", nil)}, {"PUT", table, a.table("x", nil)}, {"POST", table + "/own-columns", ``}, {"DELETE", table, ``},
		{"POST", tables + "/reorder", order(each(a.tablesOf(item), "id"))}}
	every = append(every, ofRows...)
	another := a
	another.token, another.project = a.ApprovedProject()
	someone, reader := a.Person("B")
	for _, permission := range []string{"ReadProject", "RecordEntries", "ApproveEntries", "ManageUsers", "SeeReports"} {
		a.Exec("INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)", uuid.NewString(), strings.TrimPrefix(a.project, "/projects/"),
			someone, permission)
	}
	if code, _ := a.Ask("GET", a.project+"/categories", ``, reader); code != 200 {
		t.Errorf("someone in the project reads its structure: %d", code)
	}
	a.refused("GET", "/categories", ``, another.token, 403, "")
	for _, change := range every {
		a.refused(change[0], change[1], change[2], reader, 403, "")
	}
	for _, change := range ofRows {
		another.refused(change[0], change[1], change[2], another.token, 404, "")
	}
	_, answer := a.Ask("POST", "/projects", `{"name":"مشروع C","startDate":"2026-11-01","units":[]}`, a.token)
	waiting := a
	waiting.project = "/projects/" + testapi.Field(answer, "id").(string)
	waiting.refused("POST", "/categories", `{"name":"x","isRevenue":false}`, a.token, 403, "")
	before := len(a.rows("/categories"))
	a.ask("POST", "/close", ``, 200)
	for _, change := range every {
		a.refused(change[0], change[1], change[2], a.token, 409, "projectFinished")
	}
	if got := len(a.rows("/categories")); got != before {
		t.Errorf("%d lines once finished, want %d", got, before)
	}
}
