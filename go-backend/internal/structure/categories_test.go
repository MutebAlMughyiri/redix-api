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

// subgroupsOf is the subgroups of the item itemID, in their order.
func (a api) subgroupsOf(itemID string) []any {
	return testapi.Field(a.itemOfID(itemID), "subgroups").([]any)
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

// R12, R20, D17: a new project holds رأس المال alone, standing alone on the revenue side, its sheet calculating each table's share, and the set its
// movements are asked with: the date, the amount and what the project may change - a list of its own among them, which gives the amount its sign.
func TestR193_R12_R20_ANewProjectHoldsItsCapitalAloneWithAListAndASetOfItsOwn(t *testing.T) {
	a := api{API: testapi.New(t), t: t}
	a.token, a.project = a.NewProject()
	if expenses, revenue := a.side(false), a.side(true); len(expenses) != 0 || !slices.Equal(revenue, []string{"(رأس المال)"}) {
		t.Errorf("it holds %q and %q", expenses, revenue)
	}
	capital := a.itemsIn("رأس المال")[0]
	sets, lists := a.rows("/column-sets"), a.rows("/lists")
	if len(sets) != 1 || len(lists) != 1 || testapi.Field(capital, "setId") != testapi.Field(sets[0], "id") || testapi.Field(capital, "type") != "capital" ||
		testapi.Field(capital, "showsTablePercentages") != true {
		t.Errorf("the capital item: %v; sets %v, lists %v", capital, sets, lists)
	}
	if got := a.chosen("نوع الحركة"); !slices.Equal(got, []string{"إضافة مبلغ:plus", "سحب مبلغ:minus"}) {
		t.Errorf("its list: %q", got)
	}
	columns := "/column-sets/" + testapi.Field(sets[0], "id").(string) + "/columns"
	if got := each(a.rows(columns), "holds"); !slices.Equal(got, []string{"list", "description", "entryDate", "account", "file", "entryAmount"}) {
		t.Errorf("its columns hold %q", got)
	}
	for _, removed := range []string{"نوع الحركة", "الوصف", "الحساب", "المرفق"} {
		a.ask("DELETE", a.at(columns, removed), ``, 200)
	}
	a.ask("DELETE", "/lists/"+testapi.Field(lists[0], "id").(string), ``, 200)
}

// R18: an item is of expenses or of revenue by its type, and shows on its side at once, in a category or standing alone after the side's lines, with
// its general group; a category of the other side, of another project, or a set not the project's takes none.
func TestR193_R18_ANewItemShowsOnItsSideByItself(t *testing.T) {
	a := approved(t)
	expenses, revenue := a.category("الملاحق", false), a.category("دخل آخر", true)
	set := a.SetID(a.token, a.project, testapi.PurchasesSet)
	body := func(name, kind, category string) string {
		fields := map[string]any{"name": name, "type": kind, "setId": set, "contractsSetId": set}
		if category != "" {
			fields["categoryId"] = category
		}
		return request(fields)
	}
	added := a.changed("POST", "/items", body(" المظلة ", "both", expenses), 201)
	if groups := testapi.Field(added, "subgroups").([]any); len(groups) != 1 || testapi.Field(groups[0], "name") != "" || testapi.Field(added, "name") != "المظلة" {
		t.Errorf("the item added: %v", added)
	}
	a.ask("POST", "/items", body("إيجار", "otherRevenue", revenue), 201)
	a.changed("POST", "/items", body("الحراسة", "purchases", ""), 201)
	a.ask("POST", "/items", body("تعويضات", "otherRevenue", ""), 201)
	if got := a.side(false); !slices.Equal(got[len(got)-2:], []string{"الملاحق", "(الحراسة)"}) {
		t.Errorf("expenses: %q", got)
	}
	if got := a.side(true); !slices.Equal(got[len(got)-2:], []string{"دخل آخر", "(تعويضات)"}) {
		t.Errorf("revenue: %q", got)
	}
	a.refused("POST", "/items", body("x", "both", revenue), a.token, 409, "itemOfOtherSide")
	a.refused("POST", "/items", body("x", "sale", expenses), a.token, 409, "itemOfOtherSide")
	a.refused("POST", "/items", body("x", "both", uuid.NewString()), a.token, 404, "")
	set = uuid.NewString()
	a.refused("POST", "/items", body("x", "purchases", ""), a.token, 404, "")
	a.refused("POST", "/items", body("x", "contractorPayments", ""), a.token, 404, "")
	a.refused("POST", "/items", request(map[string]any{"name": "x", "type": "other"}), a.token, 400, "")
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
	item := a.item(idOf(category), "المظلة", "both")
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
	item, other := a.item(first, "المظلة", "both"), a.item(second, "السور", "both")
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

// UC-012: an item and a group are renamed in their place, without the spaces around the name; the general group is neither renamed nor removed, and a
// group added after a removal still goes last.
func TestUC012_AnItemAndAGroupAreAddedLastAndRenamedInTheirPlace(t *testing.T) {
	a := approved(t)
	category := a.category("الملاحق", false)
	a.item(category, "المظلة", "both")
	item := a.item(category, "بند الدرج", "both")
	groups := "/items/" + item + "/subgroups"
	for _, name := range []string{" مواد ", "دفان"} {
		a.changed("POST", groups, `{"name":"`+name+`"}`, 200)
	}
	kept := a.subgroupsOf(item)
	if got := each(kept, "name"); !slices.Equal(got, []string{"", "مواد", "دفان"}) {
		t.Errorf("the item's groups: %q", got)
	}
	general, first := groups+"/"+testapi.Field(kept[0], "id").(string), groups+"/"+testapi.Field(kept[1], "id").(string)
	a.refused("PUT", general, `{"name":"عام"}`, a.token, 409, "generalSubgroup")
	a.refused("DELETE", general, ``, a.token, 409, "generalSubgroup")
	a.changed("PUT", "/items/"+item, `{"name":"بند الحفر"}`, 200)
	a.changed("PUT", first, `{"name":"أسمنت"}`, 200)
	if got := each(a.itemsIn("الملاحق"), "name"); !slices.Equal(got, []string{"المظلة", "بند الحفر"}) {
		t.Errorf("renamed: %q", got)
	}
	a.changed("DELETE", first, ``, 200)
	a.ask("POST", groups, `{"name":"حديد"}`, 200)
	if got := each(a.subgroupsOf(item), "name"); !slices.Equal(got, []string{"", "دفان", "حديد"}) {
		t.Errorf("added after a removal: %q", got)
	}
}

// UC-012: a category, an item or a group needs a name of 1 to 100 characters, and no item is deleted (BR-15).
func TestUC012_BR15_ANameHasAtMost100CharactersAndNoItemIsDeleted(t *testing.T) {
	a := approved(t)
	item := a.itemOf("both")
	a.ask("POST", "/items/"+item+"/subgroups", `{"name":"مواد"}`, 200)
	group := testapi.Field(a.subgroupsOf(item)[1], "id").(string)
	category := a.category("الملاحق", false)
	for _, name := range []string{"   ", strings.Repeat("ن", 101)} {
		for _, change := range [][2]string{{"POST", "/categories"}, {"PUT", "/categories/" + category}, {"POST", "/items"}, {"PUT", "/items/" + item},
			{"POST", "/items/" + item + "/subgroups"}, {"PUT", "/items/" + item + "/subgroups/" + group}} {
			a.refused(change[0], change[1], `{"name":"`+name+`","type":"both","isRevenue":false}`, a.token, 400, "invalidName")
		}
	}
	a.refused("DELETE", "/items/"+item, ``, a.token, 405, "")
}

// AC-39.1, AC-46.8: the order set for a side's lines - its categories and the items standing alone -, a category's items and an item's tables, its
// general one too, is the order they are listed and printed in; an order names every row exactly once, and a side's order none of the other's.
func TestAC39_1_AC46_8_TheOrderSetIsTheReportsAndNamesEveryRowExactlyOnce(t *testing.T) {
	a := approved(t)
	item := a.item("", "الحراسة", "both")
	for _, name := range []string{"مواد", "دفان"} {
		a.ask("POST", "/items/"+item+"/subgroups", `{"name":"`+name+`"}`, 200)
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
		{"/items/" + item + "/tables/reorder", func() []any { return a.subgroupsOf(item) }},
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

// AC-05.1, AC-05.3, AC-38.1, BR-15, FR-38: entry offers at once every active item of an active line for what its type allows, revenue every revenue
// item but رأس المال, رأس المال for a partner's money alone, and no line with nothing to offer; what is disabled stays listed and comes back once
// enabled.
func TestAC05_1_AC05_3_AC38_1_EntryOffersTheActiveItemsOfItsTypeAlone(t *testing.T) {
	a := approved(t)
	category, revenue := a.category("الملاحق", false), a.category("دخل آخر", true)
	added := map[string]string{"otherRevenue": a.item(revenue, "بند otherRevenue", "otherRevenue")}
	for _, kind := range []string{"purchases", "contractorPayments", "both"} {
		added[kind] = a.item(category, "بند "+kind, kind)
	}
	alone := a.item("", "بند الحراسة", "purchases")
	for _, want := range []struct{ kind, offers, hides string }{
		{"purchases", "بند purchases, بند both, بند الحراسة, الحديد", "بند contractorPayments, بند otherRevenue, دفعات العظم, البيع, رأس المال"},
		{"contractorPayments", "بند contractorPayments, بند both, دفعات العظم", "بند purchases, بند الحراسة, بند otherRevenue, الحديد, البيع, رأس المال"},
		{"otherRevenue", "بند otherRevenue, البيع, استرجاع الضرائب, إيرادات أخرى", "بند purchases, بند both, رأس المال"},
		{"sale", "بند otherRevenue, البيع, استرجاع الضرائب, إيرادات أخرى", "بند purchases, بند both, رأس المال"},
		{"capital", "رأس المال", "بند otherRevenue, البيع, بند both"},
	} {
		offered := a.offered(want.kind)
		for _, name := range strings.Split(want.offers, ", ") {
			if !slices.Contains(offered, name) {
				t.Errorf("%s does not offer %s: %q", want.kind, name, offered)
			}
		}
		for _, name := range strings.Split(want.hides, ", ") {
			if slices.Contains(offered, name) {
				t.Errorf("%s offers %s", want.kind, name)
			}
		}
	}
	a.refused("GET", "/categories/offered?itemType=أخرى", ``, a.token, 400, "")
	a.category("فارغة", false)
	if got := each(a.changed("GET", "/categories/offered?itemType=both", ``, 200).([]any), "name"); slices.Contains(got, "فارغة") {
		t.Errorf("a category with nothing to offer: %q", got)
	}
	for path, hidden := range map[string]string{"/items/" + added["both"]: "بند both", "/categories/" + category: "بند both", "/items/" + alone: "بند الحراسة"} {
		a.changed("POST", path+"/disable", ``, 200)
		if slices.Contains(a.offered("purchases"), hidden) || len(a.itemsIn("الملاحق")) != 3 || len(a.itemsIn("بند الحراسة")) != 1 {
			t.Errorf("%s disabled: offered, or no longer listed", path)
		}
		a.changed("POST", path+"/enable", ``, 200)
		if !slices.Contains(a.offered("purchases"), hidden) {
			t.Errorf("%s enabled: not offered", path)
		}
	}
	a.changed("GET", "/categories", ``, 200)
}

// UC-012, FR-38, T13: an item's type changes while nothing is kept on it, with one History line of the old and the new, and it is offered as its new
// type is; it keeps the set it points at and takes one for what its new type needs, and never goes to the other side while in a category.
func TestUC012_FR38_AnItemsTypeChangesAndItIsOfferedAsItsNewTypeIs(t *testing.T) {
	a := approved(t)
	item := a.itemOf("purchases")
	name := a.itemNamed(item)
	purchases, payments := a.SetID(a.token, a.project, testapi.PurchasesSet), a.SetID(a.token, a.project, testapi.PaymentsSet)
	a.refused("PUT", "/items/"+item+"/type", `{"type":"contractorPayments"}`, a.token, 404, "")
	a.changed("PUT", "/items/"+item+"/type", request(map[string]any{"type": "contractorPayments", "contractsSetId": payments}), 200)
	if slices.Contains(a.offered("purchases"), name) || !slices.Contains(a.offered("contractorPayments"), name) {
		t.Error("offered as it was")
	}
	if got := a.itemOfID(item).(map[string]any); got["contractsSetId"] != payments || got["setId"] != nil {
		t.Errorf("its sets: %v", got)
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Items' AND record_id = ? AND action = 'Update' AND before LIKE '%"Type":0%'
		AND after LIKE '%"Type":1%'`, item); got != 1 {
		t.Errorf("%d History lines of the type", got)
	}
	a.ask("PUT", "/items/"+item+"/type", request(map[string]any{"type": "both", "setId": purchases}), 200)
	if got := a.itemOfID(item).(map[string]any); got["contractsSetId"] != payments || got["setId"] != purchases {
		t.Errorf("both: %v", got)
	}
	a.refused("PUT", "/items/"+item+"/type", request(map[string]any{"type": "sale", "setId": purchases}), a.token, 409, "itemOfOtherSide")
	a.ask("PUT", "/items/"+item+"/category", `{}`, 200)
	a.changed("PUT", "/items/"+item+"/type", `{"type":"sale"}`, 200)
	if got := a.side(true); got[len(got)-1] != "("+name+")" {
		t.Errorf("on the revenue side: %q", got)
	}
	a.ask("PUT", "/items/"+item+"/type", `{"type":"sale"}`, 200)
	a.refused("PUT", "/items/"+item+"/type", `{"type":"capital"}`, a.token, 409, "capitalItemExists")
	a.refused("PUT", "/items/"+uuid.NewString()+"/type", `{"type":"both"}`, a.token, 404, "")
}

// The owner, 7 Nov 2026, BR-31, redix-api #109: a sub-table holds purchases, so an item of contractor payments, revenue or رأس المال has none; a project
// has one رأس المال, no second added.
func TestOwner7Nov_BR31_R109_AnItemWithNoPurchasesHasNoSubTableAndAProjectHasOneRasAlMal(t *testing.T) {
	a := approved(t)
	capital := testapi.Field(a.itemsIn("رأس المال")[0], "id").(string)
	for _, item := range []string{a.itemOf("contractorPayments"), a.itemOf("otherRevenue"), capital} {
		a.refused("POST", "/items/"+item+"/subgroups", `{"name":"الجلي"}`, a.token, 400, "itemTakesNoPurchases")
	}
	if code, answer := a.NewItem(a.token, a.project, "", "رأس مال أحمد", "capital"); code != 409 || testapi.Field(answer, "code") != "capitalItemExists" {
		t.Errorf("a second capital item: %d %v", code, answer)
	}
}

// AC-46.9: an item's choice to calculate each table's share of its total is kept, with its History line, and taken back.
func TestAC46_9_AnItemsChoiceOfItsTablesSharesIsKeptWithItsHistoryLine(t *testing.T) {
	a := approved(t)
	item := a.itemOf("both")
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
	item := a.itemOf("both")
	a.ask("POST", "/items/"+item+"/subgroups", `{"name":"مواد"}`, 200)
	group := testapi.Field(a.subgroupsOf(item)[1], "id").(string)
	first := a.line("الرسوم والفواتير")
	category, set := "/categories/"+first["id"].(string), a.SetID(a.token, a.project, testapi.PurchasesSet)
	every := [][3]string{{"POST", "/categories", `{"name":"x","isRevenue":false}`}, {"POST", "/categories/reorder", order(each(a.rows("/categories"), "id"))},
		{"POST", "/items", request(map[string]any{"name": "x", "type": "purchases", "setId": set})}}
	ofRows := [][3]string{{"PUT", category, `{"name":"x"}`}, {"POST", category + "/disable", ``}, {"POST", category + "/enable", ``}, {"DELETE", category, ``},
		{"POST", category + "/items/reorder", order(each(first["items"].([]any), "id"))}, {"PUT", "/items/" + item, `{"name":"x"}`},
		{"POST", "/items/" + item + "/disable", ``}, {"POST", "/items/" + item + "/enable", ``}, {"PUT", "/items/" + item + "/type", `{"type":"both"}`},
		{"PUT", "/items/" + item + "/category", `{}`}, {"PUT", "/items/" + item + "/column-sets", request(map[string]any{"setId": set, "contractsSetId": set})},
		{"POST", "/items/" + item + "/own-columns", `{}`}, {"PUT", "/items/" + item + "/table-percentages", `{"isOn":true}`},
		{"POST", "/items/" + item + "/subgroups", `{"name":"x"}`}, {"PUT", "/items/" + item + "/subgroups/" + group, `{"name":"x"}`},
		{"DELETE", "/items/" + item + "/subgroups/" + group, ``}, {"POST", "/items/" + item + "/tables/reorder", order(each(a.subgroupsOf(item), "id"))}}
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
