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

// A project's column sets, their columns and its lists (UC-013, FR-41, redix-api #193).

// column is the request adding a column called name that holds what - a list by its id in listID -, asked of no entry and printed.
func column(name, holds, listID string) string {
	fields := map[string]any{"name": name, "holds": holds, "isRequired": false, "showInReports": true}
	if listID != "" {
		fields["listId"] = listID
	}
	return request(fields)
}

// edited is the request naming a column name, asked of every entry when required.
func edited(name string, required, inReports bool) string {
	return request(map[string]any{"name": name, "isRequired": required, "showInReports": inReports})
}

// set is the path of the column set called name.
func (a api) set(name string) string {
	return "/column-sets/" + a.named("/column-sets", name)["id"].(string)
}

// newSet adds a column set called name; its path.
func (a api) newSet(name string) string {
	a.t.Helper()
	return "/column-sets/" + testapi.Field(a.ask("POST", "/column-sets", request(map[string]any{"name": name}), 201), "id").(string)
}

// at is the path of the column called name of those at columns.
func (a api) at(columns, name string) string {
	return columns + "/" + a.named(columns, name)["id"].(string)
}

// newList adds a list called name with choices; its path.
func (a api) newList(name string, choices ...string) string {
	a.t.Helper()
	return "/lists/" + testapi.Field(a.ask("POST", "/lists", request(map[string]any{"name": name, "choices": choices}), 201), "id").(string)
}

func idOf(path string) string { return path[strings.LastIndex(path, "/")+1:] }

// choice is the choice called name of the list called list.
func (a api) choice(list, name string) map[string]any {
	a.t.Helper()
	for _, choice := range a.named("/lists", list)["choices"].([]any) {
		if testapi.Field(choice, "name") == name {
			return choice.(map[string]any)
		}
	}
	a.t.Fatalf("%s holds no %s", list, name)
	return nil
}

// chosen is each choice of the list called name, a stopped one in brackets.
func (a api) chosen(name string) []string {
	var lines []string
	for _, choice := range a.named("/lists", name)["choices"].([]any) {
		line := testapi.Field(choice, "name").(string)
		if testapi.Field(choice, "isOffered") == false {
			line = "(" + line + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

// R7, R11, R47, R60: a new set holds the date, the movement type, the account and the amount, required and printed; a set is renamed and, while no table uses it, deleted with its columns.
func TestR193_R7_R11_R47_R60_ANewSetHoldsTheFourFixedColumnsAndIsRenamedAndDeletedWhileNoTableUsesIt(t *testing.T) {
	a := approved(t)
	set := "/column-sets/" + testapi.Field(a.changed("POST", "/column-sets", `{"name":" أعمدة الحديد "}`, 201), "id").(string)
	for at, want := range []string{"entryDate", "movement", "account", "entryAmount"} {
		column := a.rows(set + "/columns")[at]
		if testapi.Field(column, "holds") != want || testapi.Field(column, "isRequired") != true || testapi.Field(column, "showInReports") != true {
			t.Errorf("column %d: %v", at, column)
		}
	}
	if got := a.named("/column-sets", "أعمدة الحديد"); got["columns"] != 4.0 || got["tables"] != 0.0 {
		t.Errorf("the set: %v", got)
	}
	a.changed("PUT", set, `{"name":"أعمدة التسليح"}`, 200)
	a.named("/column-sets", "أعمدة التسليح")
	a.changed("DELETE", set, ``, 200)
	if slices.Contains(each(a.rows("/column-sets"), "name"), "أعمدة التسليح") || a.Count("SELECT count(*) FROM set_columns WHERE set_id = ?", idOf(set)) != 0 {
		t.Error("the set is still there, or its columns are")
	}
	for _, name := range []string{"   ", strings.Repeat("ن", 101)} {
		a.refused("POST", "/column-sets", request(map[string]any{"name": name}), a.token, 400, "invalidName")
		a.refused("PUT", a.set(testapi.PurchasesSet), request(map[string]any{"name": name}), a.token, 400, "invalidName")
	}
	a.refused("POST", "/column-sets", request(map[string]any{"name": testapi.PurchasesSet}), a.token, 409, "setNameTaken")
	a.refused("PUT", a.set(testapi.RevenueSet), request(map[string]any{"name": testapi.PurchasesSet}), a.token, 409, "setNameTaken")
	a.refused("DELETE", a.set(testapi.PurchasesSet), ``, a.token, 409, "setInUse")
	a.refused("DELETE", set, ``, a.token, 404, "")
	a.refused("PUT", set, `{"name":"x"}`, a.token, 404, "")
}

// R11, R23, R54, G11, D25, AC-41.1: a column added to a set goes before its amount, the last, and is asked in every table using it and in none of
// another set's; the set says where a new table is
// offered it first: on the side whose last table was given it, or for a contract when the last contract was.
func TestR193_R11_R23_AChangeToASetReachesEveryTableUsingItAndNoOther(t *testing.T) {
	a := approved(t)
	steel := "/items/" + a.itemOf("expenses") + "/tables"
	set := a.newSet("أعمدة الحديد")
	columns := set + "/columns"
	before := len(a.rows(a.set(testapi.PurchasesSet) + "/columns"))
	a.changed("POST", steel, a.table("حديد", map[string]any{"setId": idOf(set)}), 201)
	a.changed("POST", columns, column(" الوزن ", "number", ""), 200)
	if got := each(a.rows(columns), "name"); !slices.Equal(got, []string{"التاريخ", "نوع الحركة", "الحساب", "الوزن", "المبلغ"}) {
		t.Errorf("the set's columns: %q", got)
	}
	if got := len(a.rows(a.set(testapi.PurchasesSet) + "/columns")); got != before {
		t.Errorf("another set has %d columns, want %d", got, before)
	}
	if got := a.named("/column-sets", "أعمدة الحديد"); got["tables"] != 1.0 || !slices.Equal(got["forTables"].([]any), []any{"expenses"}) || got["forContracts"] != false {
		t.Errorf("the set: %v", got)
	}
	_, supplier := a.Ask("POST", a.project+"/suppliers", `{"name":"مؤسسة الإتقان"}`, a.token)
	a.ask("POST", steel, a.table("", map[string]any{"setId": idOf(set), "isContract": true, "supplierId": testapi.Field(supplier, "id"), "isOpenValue": true}), 201)
	a.ask("POST", steel, a.table("مواد", nil), 201)
	if got := a.named("/column-sets", "أعمدة الحديد"); got["tables"] != 2.0 || len(got["forTables"].([]any)) != 0 || got["forContracts"] != true {
		t.Errorf("the set, its contract the last one: %v", got)
	}
	a.refused("DELETE", set, ``, a.token, 409, "setInUse")
}

// AC-41.3, R23: a table given its own columns points at a copy of its set under its own name, which changes alone.
func TestAC41_3_R193_R23_ATableGivenItsOwnColumnsChangesAlone(t *testing.T) {
	a := approved(t)
	item, other := a.itemOf("expenses"), a.itemOf("expenses")
	name := a.itemNamed(item)
	own := "/items/" + item + "/tables/" + testapi.Field(a.tablesOf(item)[0], "id").(string) + "/own-columns"
	a.changed("POST", own, ``, 200)
	if got, want := each(a.rows(a.set(name)+"/columns"), "name"), each(a.rows(a.set(testapi.PurchasesSet)+"/columns"), "name"); !slices.Equal(got, want) {
		t.Errorf("its own columns: %q, want %q", got, want)
	}
	a.ask("POST", a.set(name)+"/columns", column("الوزن", "number", ""), 200)
	if slices.Contains(each(a.rows(a.set(testapi.PurchasesSet)+"/columns"), "name"), "الوزن") || a.named("/column-sets", name)["tables"] != 1.0 {
		t.Error("the column added to its own set is in the others' too")
	}
	if got := a.Count("SELECT count(DISTINCT set_id) FROM item_tables WHERE item_id IN (?, ?)", item, other); got != 2 {
		t.Errorf("the two tables point at %d sets, want each its own", got)
	}
	a.refused("POST", "/items/"+other+"/tables/"+uuid.NewString()+"/own-columns", ``, a.token, 404, "")
}

// R7, R8, R47, R60, BR-20: every column is removed - the supplier's, the method's, the description's, the file's too - but the date, the movement type,
// the account and the amount, which are renamed and moved and nothing else.
func TestR193_R7_R8_R47_R60_BR20_EveryColumnIsRemovedButTheFourFixedOnes(t *testing.T) {
	a := approved(t)
	columns := a.set(testapi.PurchasesSet) + "/columns"
	fixedNames := []string{"التاريخ", "نوع الحركة", "الحساب", "التكلفة"}
	for _, fixed := range fixedNames {
		a.refused("DELETE", a.at(columns, fixed), ``, a.token, 409, "fixedColumn")
		a.refused("PUT", a.at(columns, fixed), edited(fixed, false, true), a.token, 409, "fixedColumn")
		a.refused("PUT", a.at(columns, fixed), edited(fixed, true, false), a.token, 409, "fixedColumn")
		a.changed("PUT", a.at(columns, fixed), edited(" "+fixed+" ٢ ", true, true), 200)
	}
	for _, one := range a.rows(columns) {
		if name := testapi.Field(one, "name").(string); !strings.HasSuffix(name, " ٢") {
			a.changed("DELETE", columns+"/"+testapi.Field(one, "id").(string), ``, 200)
		}
	}
	if got := each(a.rows(columns), "name"); !slices.Equal(got, []string{"التاريخ ٢", "نوع الحركة ٢", "الحساب ٢", "التكلفة ٢"}) {
		t.Errorf("left: %q", got)
	}
	a.refused("DELETE", columns+"/"+uuid.NewString(), ``, a.token, 404, "")
	a.refused("PUT", columns+"/"+uuid.NewString(), edited("x", false, false), a.token, 404, "")
	a.refused("DELETE", "/column-sets/"+uuid.NewString()+"/columns/"+uuid.NewString(), ``, a.token, 404, "")
}

// R7, AC-41.3, D2: before a column goes, the owner is told how many tables ask it and how many entries hold it; a column no entry holds says none.
func TestR193_R7_AColumnSaysHowManyTablesAskItAndHowManyEntriesHoldIt(t *testing.T) {
	a := approved(t)
	set := a.newSet("أعمدة الحديد")
	a.ask("POST", set+"/columns", column("الوزن", "number", ""), 200)
	a.ask("POST", "/items/"+a.itemOf("expenses")+"/tables", a.table("حديد", map[string]any{"setId": idOf(set)}), 201)
	if got := a.changed("GET", a.at(set+"/columns", "الوزن")+"/use", ``, 200); testapi.Field(got, "tables") != 1.0 || testapi.Field(got, "entries") != 0.0 {
		t.Errorf("its use: %v", got)
	}
	a.refused("GET", set+"/columns/"+uuid.NewString()+"/use", ``, a.token, 404, "")
}

// R8, R10, G2: a set takes as many columns of values and of the project's own lists as it needs, and one of each part of the entry.
func TestR193_R8_R10_ASetTakesOneColumnOfEachFactOfTheEntryAndAnyNumberOfValues(t *testing.T) {
	a := approved(t)
	columns := a.newSet("أعمدة الحديد") + "/columns"
	list := a.newList("اللون", "أحمر", "أزرق")
	for _, holds := range []string{"text", "number", "money", "date"} {
		a.ask("POST", columns, column(holds+" 1", holds, ""), 200)
		a.ask("POST", columns, column(holds+" 2", holds, ""), 200)
	}
	a.changed("POST", columns, column("اللون", "list", idOf(list)), 200)
	a.ask("POST", columns, column("لون ثان", "list", idOf(list)), 200)
	for _, holds := range []string{"description", "supplier", "paymentMethod", "agreement", "file"} {
		a.changed("POST", columns, column(holds, holds, ""), 200)
		a.refused("POST", columns, column(holds+" 2", holds, ""), a.token, 409, "holdsTaken")
	}
	for _, fixed := range []string{"entryDate", "movement", "account", "entryAmount"} {
		a.refused("POST", columns, column("x", fixed, ""), a.token, 409, "holdsTaken")
	}
	if choices := a.named(columns, "اللون")["choices"].([]any); len(choices) != 2 || a.named(columns, "اللون")["listId"] != idOf(list) {
		t.Errorf("the list's column offers %v", choices)
	}
}

// UC-013: a column is refused without a name of 1 to 100 characters, with another's name, as a list not the project's or no list at all, or as what no
// column holds; an edit is refused the same, and never changes what the column holds (BR-21).
func TestUC013_R193_AColumnIsRefusedForItsNameOrWhatItHolds(t *testing.T) {
	a := approved(t)
	columns := a.newSet("أعمدة الحديد") + "/columns"
	list := a.newList("اللون", "أحمر")
	a.ask("POST", columns, column("الوزن", "number", ""), 200)
	for _, name := range []string{"   ", strings.Repeat("ن", 101)} {
		a.refused("POST", columns, column(name, "number", ""), a.token, 400, "invalidName")
		a.refused("PUT", a.at(columns, "الوزن"), edited(name, false, false), a.token, 400, "invalidName")
	}
	a.refused("POST", columns, column("المبلغ", "number", ""), a.token, 409, "columnNameTaken")
	a.refused("PUT", a.at(columns, "الوزن"), edited("المبلغ", false, false), a.token, 409, "columnNameTaken")
	a.refused("POST", columns, column("x", "list", ""), a.token, 400, "invalidHolds")
	a.refused("POST", columns, column("x", "list", uuid.NewString()), a.token, 400, "invalidHolds")
	a.refused("POST", columns, column("x", "text", idOf(list)), a.token, 400, "invalidHolds")
	a.refused("POST", columns, column("x", "color", ""), a.token, 400, "")
	a.refused("POST", "/column-sets/"+uuid.NewString()+"/columns", column("x", "text", ""), a.token, 404, "")
	a.refused("GET", "/column-sets/"+uuid.NewString()+"/columns", ``, a.token, 404, "")
	a.changed("PUT", a.at(columns, "الوزن"), edited("الوزن الصافي", true, false), 200)
	if got := a.named(columns, "الوزن الصافي"); got["holds"] != "number" || got["isRequired"] != true || got["showInReports"] != false {
		t.Errorf("edited: %v", got)
	}
}

// BR-20, AC-41.2: a set's columns are put in any order, the date and the amount too, which names every one exactly once.
func TestBR20_AC41_2_AnOrderNamesEveryColumnOfTheSetExactlyOnce(t *testing.T) {
	a := approved(t)
	columns := a.set(testapi.PurchasesSet) + "/columns"
	ids := each(a.rows(columns), "id")
	for _, wrong := range [][]string{ids[1:], append(slices.Clone(ids), ids[0]), append(slices.Clone(ids[1:]), uuid.NewString())} {
		a.refused("POST", columns+"/reorder", order(wrong), a.token, 400, "invalidOrder")
	}
	a.refused("POST", "/column-sets/"+uuid.NewString()+"/columns/reorder", order(ids), a.token, 404, "")
	moved := append(slices.Clone(ids[1:]), ids[0])
	a.changed("POST", columns+"/reorder", order(moved), 200)
	if got := each(a.rows(columns), "id"); !slices.Equal(got, moved) {
		t.Errorf("ordered: %q, want %q", got, moved)
	}
}

// R9, R49, R53, D4: a project's list is added, with the choices it starts with or none, renamed and, while no column offers it, deleted; a choice is added
// last, offered, renamed, ordered, and stopped rather than deleted. A list whose choices are refused is not added.
func TestR193_R9_R49_R53_AProjectsListAndItsChoicesAreTheProjects(t *testing.T) {
	a := approved(t)
	list := "/lists/" + testapi.Field(a.changed("POST", "/lists", `{"name":" الحركة ","choices":[" إيداع ","سحب"]}`, 201), "id").(string)
	a.changed("POST", list+"/choices", `{"name":" تسوية "}`, 200)
	if got := a.chosen("الحركة"); !slices.Equal(got, []string{"إيداع", "سحب", "تسوية"}) {
		t.Errorf("the choices: %q", got)
	}
	a.changed("PUT", list, `{"name":"نوع السحب"}`, 200)
	a.changed("PUT", list+"/choices/"+a.choice("نوع السحب", "تسوية")["id"].(string), `{"name":"خصم","isOffered":false}`, 200)
	ids := each(a.named("/lists", "نوع السحب")["choices"].([]any), "id")
	for _, wrong := range [][]string{ids[1:], append(slices.Clone(ids[1:]), uuid.NewString())} {
		a.refused("POST", list+"/choices/reorder", order(wrong), a.token, 400, "invalidOrder")
	}
	slices.Reverse(ids)
	a.changed("POST", list+"/choices/reorder", order(ids), 200)
	if got := a.chosen("نوع السحب"); !slices.Equal(got, []string{"(خصم)", "سحب", "إيداع"}) {
		t.Errorf("edited and ordered: %q", got)
	}
	for _, name := range []string{"   ", strings.Repeat("ن", 101)} {
		a.refused("POST", "/lists", request(map[string]any{"name": name}), a.token, 400, "invalidName")
		a.refused("PUT", list, request(map[string]any{"name": name}), a.token, 400, "invalidName")
		a.refused("POST", list+"/choices", request(map[string]any{"name": name}), a.token, 400, "invalidName")
	}
	kept := len(a.rows("/lists"))
	a.refused("POST", "/lists", `{"name":"ناقصة","choices":["أول","  "]}`, a.token, 400, "invalidName")
	a.refused("POST", "/lists", `{"name":"مكررة","choices":["أول","أول"]}`, a.token, 409, "choiceNameTaken")
	if got := len(a.rows("/lists")); got != kept {
		t.Errorf("a list refused over its choices: %d lists, want %d", got, kept)
	}
	a.refused("POST", "/lists", `{"name":"نوع السحب"}`, a.token, 409, "listNameTaken")
	a.newList("أخرى")
	a.refused("PUT", list, `{"name":"أخرى"}`, a.token, 409, "listNameTaken")
	a.refused("POST", list+"/choices", `{"name":"سحب"}`, a.token, 409, "choiceNameTaken")
	a.refused("PUT", list+"/choices/"+ids[0], `{"name":"سحب","isOffered":true}`, a.token, 409, "choiceNameTaken")
	a.refused("DELETE", list+"/choices/"+ids[0], ``, a.token, 405, "")
	missing := "/lists/" + uuid.NewString()
	for _, change := range [][3]string{{"PUT", missing, `{"name":"x"}`}, {"DELETE", missing, ``}, {"POST", missing + "/choices", `{"name":"x"}`},
		{"POST", missing + "/choices/reorder", order(ids)}, {"PUT", list + "/choices/" + uuid.NewString(), `{"name":"x","isOffered":true}`},
		{"PUT", missing + "/choices/" + ids[0], `{"name":"x","isOffered":true}`}} {
		a.refused(change[0], change[1], change[2], a.token, 404, "")
	}
	a.changed("DELETE", list, ``, 200)
	if slices.Contains(each(a.rows("/lists"), "name"), "نوع السحب") || a.Count("SELECT count(*) FROM list_choices WHERE list_id = ?", idOf(list)) != 0 {
		t.Error("the list is still there, or its choices are")
	}
	a.refused("DELETE", "/lists/"+a.named("/lists", "نوع القيد")["id"].(string), ``, a.token, 409, "listInUse")
}

// redix-api #193 R53: a list is made with its choices where its column is added, the column named as it, or nothing of them is kept.
func TestR193_R53_AListIsMadeWithItsChoicesWhereItsColumnIsAddedOrNothingIs(t *testing.T) {
	a := approved(t)
	columns := a.newSet("أعمدة الحديد") + "/columns"
	a.changed("POST", columns+"/list", `{"name":" اللون ","choices":["أحمر","أزرق"]}`, 200)

	if got := a.chosen("اللون"); !slices.Equal(got, []string{"أحمر", "أزرق"}) {
		t.Errorf("the choices: %q", got)
	}
	if got := a.named(columns, "اللون"); got["holds"] != "list" || got["listId"] != a.named("/lists", "اللون")["id"] || got["isRequired"] != false || got["showInReports"] != true {
		t.Errorf("its column: %v", got)
	}
	kept, lists := len(a.rows(columns)), len(a.rows("/lists"))
	a.refused("POST", columns+"/list", `{"name":"  ","choices":["أول"]}`, a.token, 400, "invalidName")
	a.refused("POST", columns+"/list", `{"name":"المقاس","choices":["أول","أول"]}`, a.token, 409, "choiceNameTaken")
	a.refused("POST", columns+"/list", `{"name":"اللون","choices":["أول"]}`, a.token, 409, "listNameTaken")
	a.refused("POST", columns+"/list", `{"name":"التاريخ","choices":["أول"]}`, a.token, 409, "columnNameTaken")
	a.refused("POST", "/column-sets/"+uuid.NewString()+"/columns/list", `{"name":"المقاس"}`, a.token, 404, "")
	if len(a.rows(columns)) != kept || len(a.rows("/lists")) != lists {
		t.Error("a refused list or its column was kept")
	}
}

// BR-33, AC-04.1: everyone in the project reads its sets, columns and lists and only whoever shapes its structure changes them, its own alone, and none
// once it is finished.
func TestBR33_AC04_1_WhoReadsAndChangesSetsAndListsOfTheirProjectAloneWhileItIsNotFinished(t *testing.T) {
	a := approved(t)
	set, list := a.newSet("أعمدة الحديد"), a.newList("اللون", "أحمر")
	columns := set + "/columns"
	a.ask("POST", columns, column("الوزن", "number", ""), 200)
	weight, choice := a.at(columns, "الوزن"), list+"/choices/"+a.choice("اللون", "أحمر")["id"].(string)
	ofRows := [][3]string{{"PUT", set, `{"name":"x"}`}, {"POST", columns, column("x", "text", "")}, {"POST", columns + "/list", `{"name":"x"}`}, {"POST", columns + "/reorder", order(each(a.rows(columns), "id"))},
		{"PUT", weight, edited("x", false, false)}, {"DELETE", weight, ``}, {"DELETE", set, ``}, {"PUT", list, `{"name":"x"}`}, {"POST", list + "/choices", `{"name":"x"}`},
		{"POST", list + "/choices/reorder", order([]string{idOf(choice)})}, {"PUT", choice, `{"name":"x","isOffered":true}`}, {"DELETE", list, ``}}
	every := append([][3]string{{"POST", "/column-sets", `{"name":"x"}`}, {"POST", "/lists", `{"name":"x"}`}}, ofRows...)
	reads := []string{"/column-sets", columns, "/lists"}
	someone, reader := a.Person("B")
	a.Exec("INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ReadProject')", uuid.NewString(),
		strings.TrimPrefix(a.project, "/projects/"), someone)
	another := a
	another.token, another.project = a.ApprovedProject()
	for _, path := range reads {
		if code, _ := a.Ask("GET", a.project+path, ``, reader); code != 200 {
			t.Errorf("someone in the project reads %s: %d", path, code)
		}
		a.refused("GET", path, ``, another.token, 403, "")
		a.changed("GET", path, ``, 200)
	}
	for _, change := range every {
		a.refused(change[0], change[1], change[2], reader, 403, "")
	}
	for _, change := range ofRows {
		another.refused(change[0], change[1], change[2], another.token, 404, "")
	}
	a.ask("POST", "/close", ``, 200)
	for _, change := range every {
		a.refused(change[0], change[1], change[2], a.token, 409, "projectFinished")
	}
}
