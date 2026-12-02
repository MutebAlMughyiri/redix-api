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

// brs is the structure a project starts with (BRS section 3): each category's items after its name, each with its type.
var brs = []string{
	"تكلفة الأراضي: تكلفة الأرض both",
	"الرسوم والفواتير: المكتب الهندسي both, رسوم الأمانة both, المكتب المشرف both, التأمين both, المحاسب both, أخرى both",
	"العظم: الحفر both, الحديد purchases, الخرسانة purchases, البناء both, دفعات العظم contractorPayments, الكهرباء both, السباكة both, ردود الماء both, أغراض الموقع both",
	"التشطيب: السباكة both, الكهرباء both, أبواب خارجية both, لياسة both, جبس both, بلاط both, بويه both, ألمنيوم both, درابزين both, حجر الواجهة both, " +
		"أبواب داخلية both, العوازل both, معدات تشطيب both, رواتب الحارس both",
	"الإشراف: إشراف مالي both, إشراف ميداني both",
	"رأس المال: رأس المال capital",
	"استرجاع ضرائب: استرجاع الضرائب vatRefund",
	"إيرادات أخرى: إيرادات أخرى otherRevenue",
	"فلوس البيع المودعة بالحساب: البيع sale",
}

// categories is the project's categories as path lists them.
func (a api) categories(path string) []any {
	a.t.Helper()
	code, answer := a.AskEachCallFailing("GET", a.project+path, ``, a.token)
	if code != 200 {
		a.t.Fatalf("%s: %d %v", path, code, answer)
	}
	return answer.([]any)
}

// offered is the names of the items entering kind offers.
func (a api) offered(kind string) []string {
	a.t.Helper()
	var names []string
	for _, category := range a.ask("GET", "/categories/offered?itemType="+kind, ``, 200).([]any) {
		names = append(names, each(testapi.Field(category, "items").([]any), "name")...)
	}
	return names
}

// itemsIn is the items of the category called name.
func (a api) itemsIn(name string) []any {
	a.t.Helper()
	for _, category := range a.ask("GET", "/categories", ``, 200).([]any) {
		if testapi.Field(category, "name") == name {
			return testapi.Field(category, "items").([]any)
		}
	}
	a.t.Fatalf("no category %s", name)
	return nil
}

// subgroupsOf is the subgroups of the item itemID, in their order.
func (a api) subgroupsOf(itemID string) []any {
	a.t.Helper()
	for _, category := range a.ask("GET", "/categories", ``, 200).([]any) {
		for _, item := range testapi.Field(category, "items").([]any) {
			if testapi.Field(item, "id") == itemID {
				return testapi.Field(item, "subgroups").([]any)
			}
		}
	}
	a.t.Fatalf("no item %s", itemID)
	return nil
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

// FR-38, redix-api #109: an approved project starts with its own rows of the structure of BRS section 3, رأس المال first among the revenue, its item
// alone calculating each table's share, and every item with its general group alone; the land's cost is offered to both kinds of expense.
func TestFR38_R109_AnApprovedProjectStartsWithTheStructureOfTheBrs(t *testing.T) {
	a := approved(t)
	var got []string
	for _, category := range a.categories("/categories") {
		var items []string
		for _, item := range testapi.Field(category, "items").([]any) {
			items = append(items, testapi.Field(item, "name").(string)+" "+testapi.Field(item, "type").(string))
			if groups := testapi.Field(item, "subgroups").([]any); len(groups) != 1 || testapi.Field(groups[0], "name") != "" {
				t.Errorf("%v has the groups %v", testapi.Field(item, "name"), groups)
			}
			if shares := testapi.Field(item, "showsTablePercentages"); shares != (testapi.Field(item, "type") == "capital") {
				t.Errorf("%v shows its tables' shares: %v", testapi.Field(item, "name"), shares)
			}
		}
		got = append(got, testapi.Field(category, "name").(string)+": "+strings.Join(items, ", "))
	}
	if !slices.Equal(got, brs) {
		t.Errorf("%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(brs, "\n"))
	}
	for _, kind := range []string{"purchases", "contractorPayments"} {
		if !slices.Contains(a.offered(kind), "تكلفة الأرض") {
			t.Errorf("%s: the land's cost is not offered", kind)
		}
	}
}

// UC-012: a category and an item are added last, an item with its general group, a group after it, each name without the spaces around it, and renamed
// in their place; the general group is neither renamed nor removed, and a group added after a removal still goes last.
func TestUC012_ACategoryAnItemAndAGroupAreAddedLastAndRenamedInTheirPlace(t *testing.T) {
	a := approved(t)
	category := testapi.Field(a.changed("POST", "/categories", `{"name":"  الملاحق  "}`, 201), "id").(string)
	a.ask("POST", "/categories/"+category+"/items", `{"name":"المظلة","type":"both"}`, 201)
	item := testapi.Field(a.changed("POST", "/categories/"+category+"/items", `{"name":" بند الدرج ","type":"both"}`, 201), "id").(string)
	groups := "/items/" + item + "/subgroups"
	for _, name := range []string{" مواد ", "دفان"} {
		a.changed("POST", groups, `{"name":"`+name+`"}`, 200)
	}
	if all := each(a.ask("GET", "/categories", ``, 200).([]any), "name"); all[len(all)-1] != "الملاحق" {
		t.Errorf("the categories: %q", all)
	}
	if got := each(a.itemsIn("الملاحق"), "name"); !slices.Equal(got, []string{"المظلة", "بند الدرج"}) {
		t.Errorf("its items: %q", got)
	}
	kept := a.subgroupsOf(item)
	if got := each(kept, "name"); !slices.Equal(got, []string{"", "مواد", "دفان"}) {
		t.Errorf("the item's groups: %q", got)
	}
	general, first := groups+"/"+testapi.Field(kept[0], "id").(string), groups+"/"+testapi.Field(kept[1], "id").(string)
	a.refused("PUT", general, `{"name":"عام"}`, a.token, 409, "generalSubgroup")
	a.refused("DELETE", general, ``, a.token, 409, "generalSubgroup")
	a.changed("PUT", "/categories/"+category, `{"name":"الهيكل"}`, 200)
	a.changed("PUT", "/items/"+item, `{"name":"بند الحفر"}`, 200)
	a.changed("PUT", first, `{"name":"أسمنت"}`, 200)
	if got := each(a.itemsIn("الهيكل"), "name"); !slices.Equal(got, []string{"المظلة", "بند الحفر"}) {
		t.Errorf("renamed: %q", got)
	}
	a.changed("DELETE", first, ``, 200)
	a.ask("POST", groups, `{"name":"حديد"}`, 200)
	if got := each(a.subgroupsOf(item), "name"); !slices.Equal(got, []string{"", "دفان", "حديد"}) {
		t.Errorf("added after a removal: %q", got)
	}
}

// UC-012: a category, an item or a group needs a name of 1 to 100 characters, and nothing in the structure but a group can be deleted (BR-15).
func TestUC012_BR15_ANameHasAtMost100CharactersAndNoCategoryOrItemIsDeleted(t *testing.T) {
	a := approved(t)
	item := a.itemOf("both")
	a.ask("POST", "/items/"+item+"/subgroups", `{"name":"مواد"}`, 200)
	group := testapi.Field(a.subgroupsOf(item)[1], "id").(string)
	category := testapi.Field(a.ask("GET", "/categories", ``, 200).([]any)[0], "id").(string)
	for _, name := range []string{"   ", strings.Repeat("ن", 101)} {
		for _, change := range [][2]string{{"POST", "/categories"}, {"PUT", "/categories/" + category}, {"POST", "/categories/" + category + "/items"},
			{"PUT", "/items/" + item}, {"POST", "/items/" + item + "/subgroups"}, {"PUT", "/items/" + item + "/subgroups/" + group}} {
			a.refused(change[0], change[1], `{"name":"`+name+`","type":"both"}`, a.token, 400, "invalidName")
		}
	}
	for _, path := range []string{"/categories/" + category, "/items/" + item} {
		a.refused("DELETE", path, ``, a.token, 405, "")
	}
}

// AC-39.1, AC-46.8: the order set for the categories, a category's items and an item's tables, its general one too, is the order they are listed and
// printed in; an order names every row exactly once.
func TestAC39_1_AC46_8_TheOrderSetIsTheReportsAndNamesEveryRowExactlyOnce(t *testing.T) {
	a := approved(t)
	item := a.itemOf("both")
	for _, name := range []string{"مواد", "دفان"} {
		a.ask("POST", "/items/"+item+"/subgroups", `{"name":"`+name+`"}`, 200)
	}
	fees := a.ask("GET", "/categories", ``, 200).([]any)[1]
	for _, ordered := range []struct {
		path string
		rows func() []any
	}{
		{"/categories/reorder", func() []any { return a.ask("GET", "/categories", ``, 200).([]any) }},
		{"/categories/" + testapi.Field(fees, "id").(string) + "/items/reorder", func() []any { return a.itemsIn(testapi.Field(fees, "name").(string)) }},
		{"/items/" + item + "/tables/reorder", func() []any { return a.subgroupsOf(item) }},
	} {
		ids := each(ordered.rows(), "id")
		for _, wrong := range [][]string{ids[1:], append(slices.Clone(ids), ids[0]), append(slices.Clone(ids[1:]), ids[1]), append(slices.Clone(ids[1:]), uuid.NewString())} {
			a.refused("POST", ordered.path, order(wrong, false), a.token, 400, "invalidOrder")
		}
		moved := append(slices.Clone(ids[1:]), ids[0])
		a.changed("POST", ordered.path, order(moved, false), 200)
		if got := each(ordered.rows(), "id"); !slices.Equal(got, moved) {
			t.Errorf("%s: %q, want %q", ordered.path, got, moved)
		}
	}
}

// AC-05.1, AC-05.3, AC-38.1, BR-15, FR-38: entry offers at once every active item of an active category for what its type allows, revenue every revenue
// item but رأس المال, رأس المال for a partner's money alone, and no category with nothing to offer; what is disabled stays listed and comes back once
// enabled.
func TestAC05_1_AC05_3_AC38_1_EntryOffersTheActiveItemsOfItsTypeAlone(t *testing.T) {
	a := approved(t)
	category := testapi.Field(a.ask("POST", "/categories", `{"name":"الملاحق"}`, 201), "id").(string)
	added := map[string]string{}
	for _, kind := range []string{"purchases", "contractorPayments", "both", "otherRevenue"} {
		added[kind] = testapi.Field(a.ask("POST", "/categories/"+category+"/items", `{"name":"بند `+kind+`","type":"`+kind+`"}`, 201), "id").(string)
	}
	for _, want := range []struct{ kind, offers, hides string }{
		{"purchases", "بند purchases, بند both, الحديد", "بند contractorPayments, بند otherRevenue, دفعات العظم, البيع, رأس المال"},
		{"contractorPayments", "بند contractorPayments, بند both, دفعات العظم", "بند purchases, بند otherRevenue, الحديد, البيع, رأس المال"},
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
	a.ask("POST", "/categories", `{"name":"فارغة"}`, 201)
	if got := each(a.categories("/categories/offered?itemType=both"), "name"); slices.Contains(got, "فارغة") {
		t.Errorf("a category with nothing to offer: %q", got)
	}
	for _, path := range []string{"/items/" + added["both"], "/categories/" + category} {
		a.changed("POST", path+"/disable", ``, 200)
		if slices.Contains(a.offered("purchases"), "بند both") || len(a.itemsIn("الملاحق")) != 4 {
			t.Errorf("%s disabled: offered, or no longer listed", path)
		}
		a.changed("POST", path+"/enable", ``, 200)
		if !slices.Contains(a.offered("purchases"), "بند both") {
			t.Errorf("%s enabled: not offered", path)
		}
	}
}

// UC-012, FR-38: an item's type changes while nothing is kept on it, with one History line of the old and the new, and it is offered as its new type
// is; changed there and back, its columns are its template's once more.
func TestUC012_FR38_AnItemsTypeChangesAndItIsOfferedAsItsNewTypeIs(t *testing.T) {
	a := approved(t)
	item := a.itemOf("purchases")
	name := a.itemNamed(item)
	a.ask("POST", "/default-columns/purchases", column("رقم أمر الشراء", map[string]any{"applyToAllItems": true}), 200)
	before := a.namesAt(columnsOf(item))
	a.changed("PUT", "/items/"+item+"/type", `{"type":"contractorPayments"}`, 200)
	if slices.Contains(a.offered("purchases"), name) || !slices.Contains(a.offered("contractorPayments"), name) {
		t.Error("offered as it was")
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Items' AND record_id = ? AND action = 'Update' AND before = '{"Type":0}' AND after = '{"Type":1}'`, item); got != 1 {
		t.Errorf("%d History lines of the type", got)
	}
	a.ask("PUT", "/items/"+item+"/type", `{"type":"purchases"}`, 200)
	if got := a.namesAt(columnsOf(item)); !slices.Equal(got, before) {
		t.Errorf("changed there and back: %q, want %q", got, before)
	}
	a.changed("PUT", "/items/"+item+"/type", `{"type":"both"}`, 200)
}

// itemNamed is the name of the item itemID.
func (a api) itemNamed(itemID string) string {
	a.t.Helper()
	for _, category := range a.ask("GET", "/categories", ``, 200).([]any) {
		for _, item := range testapi.Field(category, "items").([]any) {
			if testapi.Field(item, "id") == itemID {
				return testapi.Field(item, "name").(string)
			}
		}
	}
	a.t.Fatalf("no item %s", itemID)
	return ""
}

// The owner, 7 Nov 2026, BR-31, redix-api #109: a sub-table holds purchases, so an item of contractor payments, revenue or رأس المال has none; a project
// has one رأس المال, no second added.
func TestOwner7Nov_BR31_R109_AnItemWithNoPurchasesHasNoSubTableAndAProjectHasOneRasAlMal(t *testing.T) {
	a := approved(t)
	capital := testapi.Field(a.itemsIn("رأس المال")[0], "id").(string)
	for _, item := range []string{a.itemOf("contractorPayments"), a.itemOf("otherRevenue"), capital} {
		a.refused("POST", "/items/"+item+"/subgroups", `{"name":"الجلي"}`, a.token, 400, "itemTakesNoPurchases")
	}
	category := testapi.Field(a.ask("GET", "/categories", ``, 200).([]any)[0], "id").(string)
	a.refused("POST", "/categories/"+category+"/items", `{"name":"رأس مال أحمد","type":"capital"}`, a.token, 409, "capitalItemExists")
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

// BR-33, AC-03.1, AC-04.1: everyone in the project reads its structure and only whoever shapes it changes it, its own alone, so another project's rows
// and the default template's are as they were; nothing changes while the project waits or once it is finished.
func TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone(t *testing.T) {
	a := approved(t)
	item := a.itemOf("both")
	a.ask("POST", "/items/"+item+"/subgroups", `{"name":"مواد"}`, 200)
	group := testapi.Field(a.subgroupsOf(item)[1], "id").(string)
	first := a.ask("GET", "/categories", ``, 200).([]any)[1]
	category := "/categories/" + testapi.Field(first, "id").(string)
	every := [][3]string{{"POST", "/categories", `{"name":"x"}`}, {"POST", "/categories/reorder", order(each(a.ask("GET", "/categories", ``, 200).([]any), "id"), false)}}
	ofRows := [][3]string{{"PUT", category, `{"name":"x"}`}, {"POST", category + "/disable", ``}, {"POST", category + "/enable", ``},
		{"POST", category + "/items", `{"name":"x","type":"both"}`}, {"POST", category + "/items/reorder", order(each(testapi.Field(first, "items").([]any), "id"), false)},
		{"PUT", "/items/" + item, `{"name":"x"}`}, {"POST", "/items/" + item + "/disable", ``}, {"POST", "/items/" + item + "/enable", ``},
		{"PUT", "/items/" + item + "/type", `{"type":"purchases"}`}, {"PUT", "/items/" + item + "/table-percentages", `{"isOn":true}`},
		{"POST", "/items/" + item + "/subgroups", `{"name":"x"}`}, {"PUT", "/items/" + item + "/subgroups/" + group, `{"name":"x"}`},
		{"DELETE", "/items/" + item + "/subgroups/" + group, ``}, {"POST", "/items/" + item + "/tables/reorder", order(each(a.subgroupsOf(item), "id"), false)}}
	every = append(every, ofRows...)
	another := a
	another.token, another.project = a.ApprovedProject()
	before := a.Count("SELECT count(*) FROM categories")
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
	a.ask("POST", "/categories", `{"name":"الملاحق"}`, 201)
	if got := a.Count("SELECT count(*) FROM categories"); got != before+1 {
		t.Errorf("%d categories in every project, want one more than %d", got, before)
	}
	_, answer := a.Ask("POST", "/projects", `{"name":"مشروع C","startDate":"2026-11-01","units":[]}`, a.token)
	waiting := a
	waiting.project = "/projects/" + testapi.Field(answer, "id").(string)
	waiting.refused("POST", "/categories", `{"name":"x"}`, a.token, 403, "")
	a.ask("POST", "/close", ``, 200)
	for _, change := range every {
		a.refused(change[0], change[1], change[2], a.token, 409, "projectFinished")
	}
	if got := len(a.ask("GET", "/categories", ``, 200).([]any)); got != len(brs)+2 {
		t.Errorf("%d categories once finished", got)
	}
}
