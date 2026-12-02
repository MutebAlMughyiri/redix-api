// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// revenue is what a sale, a VAT refund and any other revenue are asked, each column as said writes it.
var revenue = []string{"description الوصف text core optional printed", "date التاريخ date core required printed", "account الحساب list core required hidden",
	"attachment المرفق file core optional hidden", "amount المبلغ amount core required printed"}

// templates is what each type of item is asked (redix-api #129, BR-20), each column as said writes it.
var templates = map[string][]string{
	"purchases": {"description الوصف text core optional printed", "supplier المورد list core optional printed", "date التاريخ date core required printed",
		"unitPrice سعر الحبة amount changeable optional printed", "quantity العدد number changeable optional printed",
		"entryType نوع القيد list core optional printed شراء:plus مرتجع:minus", "account الحساب list core required printed",
		"paymentMethod طريقة الدفع list changeable optional printed", "attachment المرفق file core optional printed", "total التكلفة amount core required printed"},
	"contractorPayments": {"description الوصف text core optional printed", "date التاريخ date core required printed",
		"outsideContract الاتفاق list core optional printed", "account الحساب list core required printed",
		"paymentMethod طريقة الدفع list changeable optional printed", "supplier المورد list core optional hidden", "attachment المرفق file core optional printed",
		"contract العقد list core required hidden", "amount الدفعة amount core required printed"},
	"both": {"description الوصف text core optional printed", "supplier المورد list core optional printed", "date التاريخ date core required printed",
		"outsideContract الاتفاق list core optional printed", "unitPrice سعر الحبة amount changeable optional printed",
		"quantity العدد number changeable optional printed", "entryType نوع القيد list core optional printed شراء:plus مرتجع:minus",
		"account الحساب list core required printed", "paymentMethod طريقة الدفع list changeable optional printed", "attachment المرفق file core optional printed",
		"contract العقد list core optional hidden", "amount الدفعة amount core optional printed", "total التكلفة amount core required printed"},
	"capital": {"movementType نوع الحركة list core optional printed إضافة مبلغ:plus سحب مبلغ:minus", "description الوصف text core optional printed",
		"date التاريخ date core required printed", "account الحساب list core required printed", "attachment المرفق file core optional printed",
		"amount المبلغ amount core required printed"},
	"sale": revenue, "vatRefund": revenue, "otherRevenue": revenue,
}

// said is a column in a line: its key, name and data type, core or changeable, required or optional, printed or hidden, and each choice with its sign.
func said(column any) string {
	var typed struct {
		Key, Name, DataType               string
		IsCore, IsRequired, ShowInReports bool
		Choices                           []struct{ Name, Sign string }
	}
	body, _ := json.Marshal(column)
	if err := json.Unmarshal(body, &typed); err != nil {
		panic(err)
	}
	words := []string{typed.Key, typed.Name, typed.DataType, "changeable", "optional", "hidden"}
	for at, word := range map[int]string{3: "core", 4: "required", 5: "printed"} {
		if []bool{typed.IsCore, typed.IsRequired, typed.ShowInReports}[at-3] {
			words[at] = word
		}
	}
	for _, choice := range typed.Choices {
		words = append(words, choice.Name+":"+choice.Sign)
	}
	return strings.Join(words, " ")
}

// saidOf is each of columns as said writes it.
func saidOf(columns []any) []string {
	var lines []string
	for _, one := range columns {
		lines = append(lines, said(one))
	}
	return lines
}

// columnsOf is the path of itemID's columns.
func columnsOf(itemID string) string { return "/items/" + itemID + "/columns" }

// columnsAt is the columns answered at path, an item's or a template's.
func (a api) columnsAt(path string) []any {
	a.t.Helper()
	return a.ask("GET", path, ``, 200).([]any)
}

// namesAt is the name of each of those columns, and idsAt its id.
func (a api) namesAt(path string) []string { return each(a.columnsAt(path), "name") }

func (a api) idsAt(path string) []string { return each(a.columnsAt(path), "id") }

// each is field of every one of rows, in their order.
func each(rows []any, field string) []string {
	var values []string
	for _, row := range rows {
		values = append(values, testapi.Field(row, field).(string))
	}
	return values
}

// named is the column called name at path, and at is its own path.
func (a api) named(path, name string) map[string]any {
	a.t.Helper()
	for _, column := range a.columnsAt(path) {
		if testapi.Field(column, "name") == name {
			return column.(map[string]any)
		}
	}
	a.t.Fatalf("%s holds no %s", path, name)
	return nil
}

func (a api) at(path, name string) string { return path + "/" + a.named(path, name)["id"].(string) }

// request is the body of fields with what extra sets over them.
func request(fields, extra map[string]any) string {
	for field, value := range extra {
		fields[field] = value
	}
	body, _ := json.Marshal(fields)
	return string(body)
}

// column is the request adding a column called name, with what extra sets over a number asked of no entry and printed.
func column(name string, extra map[string]any) string {
	return request(map[string]any{"name": name, "dataType": "number", "isRequired": false, "showInReports": true, "choices": []any{}, "applyToAllItems": false}, extra)
}

// list is column of a list with choices, each written name:sign.
func list(name string, choices ...string) string {
	return column(name, map[string]any{"dataType": "list", "choices": choicesOf(choices)})
}

// edit is the request renaming a column and adding choices, each written name:sign, asked of no entry and printed unless extra says otherwise.
func edit(name string, extra map[string]any, added ...string) string {
	return request(map[string]any{"name": name, "isRequired": false, "showInReports": true, "newChoices": choicesOf(added), "applyToAllItems": false}, extra)
}

func choicesOf(written []string) []any {
	choices := []any{}
	for _, one := range written {
		name, sign, _ := strings.Cut(one, ":")
		choices = append(choices, map[string]any{"name": name, "sign": sign})
	}
	return choices
}

// order is the request putting columns in the order of ids, on every item of the type too when applied.
func order(ids []string, applied bool) string {
	return request(map[string]any{"ids": ids, "applyToAllItems": applied}, nil)
}

// reversed is the request putting the columns at path in the opposite order.
func (a api) reversed(path string, applied bool) string {
	ids := a.idsAt(path)
	slices.Reverse(ids)
	return order(ids, applied)
}

// swapped is the request putting the first two columns at path one in the place of the other: the least order that changes, for a request each of
// whose calls fails in turn.
func (a api) swapped(path string, applied bool) string {
	ids := a.idsAt(path)
	ids[0], ids[1] = ids[1], ids[0]
	return order(ids, applied)
}

// changes asks for method on path with body, each call of the database failing in turn, and wants 200.
func (a api) changes(method, path, body string) {
	a.t.Helper()
	if code, answer := a.AskEachCallFailing(method, a.project+path, body, a.token); code != 200 {
		a.t.Fatalf("%s %s %s: %d %v", method, path, body, code, answer)
	}
}

// refused wants method on path with body, from token's holder, refused with status and, unless it is "", code.
func (a api) refused(method, path, body, token string, status int, code string) {
	a.t.Helper()
	if got, answer := a.Ask(method, a.project+path, body, token); got != status || code != "" && testapi.Field(answer, "code") != code {
		a.t.Errorf("%s %s %s: %d %v, want %d %s", method, path, body, got, answer, status, code)
	}
}

// FR-38, BR-20, redix-api #129 D1: each template holds the approved workbook's columns under its words, in its order, none of them a person's own:
// the description everywhere, the notes and the product nowhere, «نوع القيد» and «نوع الحركة» deciding the sign; a new item, and each item the
// project was copied, is asked the template of its type.
func TestFR38_BR20_R129_D1_EachTypeIsAskedTheApprovedWorkbooksColumnsInItsOrder(t *testing.T) {
	a := approved(t)
	items := map[string][]string{}
	for _, category := range a.ask("GET", "/categories", ``, 200).([]any) {
		for _, item := range testapi.Field(category, "items").([]any) {
			kind := testapi.Field(item, "type").(string)
			items[kind] = append(items[kind], testapi.Field(item, "id").(string))
		}
	}
	if len(items["purchases"]) == 0 || len(items["contractorPayments"]) == 0 || len(items["capital"]) == 0 {
		t.Errorf("the items copied: %v", items)
	}
	for kind, want := range templates {
		template := a.columnsAt("/default-columns/" + kind)
		if got := saidOf(template); !slices.Equal(got, want) {
			t.Errorf("%s:\n%s\nwant:\n%s", kind, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if slices.ContainsFunc(template, func(one any) bool { return testapi.Field(one, "isCustom") != false }) {
			t.Errorf("%s holds a person's own column", kind)
		}
		if kind != "capital" {
			items[kind] = append(items[kind], a.itemOf(kind))
		}
		for _, item := range items[kind] {
			if got := saidOf(a.columnsAt(columnsOf(item))); !slices.Equal(got, want) {
				t.Errorf("an item of %s: %q", kind, got)
			}
		}
	}
	a.refused("GET", "/default-columns/rent", ``, a.token, 400, "")
}

// AC-41.1, FR-38: a column added to one item is asked in that item only, last and as a person's own; a revenue item takes none.
func TestAC41_1_AColumnAddedToOneItemIsAskedThereOnlyAndARevenueItemTakesNone(t *testing.T) {
	a := approved(t)
	item, other := a.itemOf("both"), a.itemOf("both")
	a.changes("POST", columnsOf(item), column(" المساحة م² ", map[string]any{"isRequired": true}))
	columns := a.columnsAt(columnsOf(item))
	last := columns[len(columns)-1]
	if got := said(last); !strings.HasSuffix(got, " المساحة م² number changeable required printed") || testapi.Field(last, "isCustom") != true {
		t.Errorf("the column added: %v", last)
	}
	for _, path := range []string{columnsOf(other), "/default-columns/both"} {
		if slices.Contains(a.namesAt(path), "المساحة م²") {
			t.Errorf("asked at %s too", path)
		}
	}
	a.refused("POST", columnsOf(a.itemOf("sale")), column("المساحة م²", nil), a.token, 400, "revenueTakesNoColumns")
}

// UC-013: a column is refused without a name of 1 to 100 characters, as a file, which a person cannot add, or as a list without a choice of 1 to 100;
// an edit is refused the same, and choices anywhere but on a list a person added.
func TestUC013_AColumnIsRefusedForItsNameItsTypeOrItsChoices(t *testing.T) {
	a := approved(t)
	path := columnsOf(a.itemOf("both"))
	long := strings.Repeat("ع", 101)
	a.ask("POST", path, list("الجهة", "شرق:none"), 200)
	a.ask("POST", path, column("المساحة م²", nil), 200)
	for _, name := range []string{"   ", long} {
		a.refused("POST", path, column(name, nil), a.token, 400, "invalidName")
		a.refused("PUT", a.at(path, "طريقة الدفع"), edit(name, nil), a.token, 400, "invalidName")
		a.refused("POST", "/default-columns/both", column(name, nil), a.token, 400, "invalidName")
	}
	a.refused("POST", path, column("ملف", map[string]any{"dataType": "file"}), a.token, 400, "invalidDataType")
	for _, choices := range [][]string{nil, {"  :none"}, {long + ":none"}} {
		a.refused("POST", path, list("اللون", choices...), a.token, 400, "invalidOptions")
	}
	a.refused("PUT", a.at(path, "الجهة"), edit("الجهة", nil, long+":none"), a.token, 400, "invalidOptions")
	for _, name := range []string{"المساحة م²", "طريقة الدفع"} {
		a.refused("PUT", a.at(path, name), edit(name, nil, "شمال:none"), a.token, 400, "invalidOptions")
	}
}

// redix-api #129, BR-21: a list keeps each choice typed once, with an id and a sign of its own, and gains choices after those it has, which stay as
// they are; another type of column keeps none.
func TestR129_BR21_AListKeepsEachChoiceOnceWithItsOwnIdAndSignAndGainsMoreAfterThem(t *testing.T) {
	a := approved(t)
	path := columnsOf(a.itemOf("contractorPayments"))
	a.ask("POST", path, list("نوع الدفعة", " دفعة :plus", ":none", "خصم:minus", "دفعة:minus", "ملاحظة:none"), 200)
	a.ask("POST", path, column("المساحة م²", map[string]any{"choices": choicesOf([]string{"لا يخصه:none"})}), 200)
	if got := a.named(path, "المساحة م²")["choices"].([]any); len(got) != 0 {
		t.Errorf("a number's choices: %v", got)
	}
	before := a.named(path, "نوع الدفعة")
	if got := said(before); !strings.HasSuffix(got, " دفعة:plus خصم:minus ملاحظة:none") {
		t.Errorf("the choices kept: %s", got)
	}
	a.changes("PUT", a.at(path, "نوع الدفعة"), edit("نوع السداد", nil))
	if got := a.named(path, "نوع السداد")["choices"]; fmt.Sprint(got) != fmt.Sprint(before["choices"]) {
		t.Errorf("renamed, its choices: %v", got)
	}
	a.ask("PUT", a.at(path, "نوع السداد"), edit("نوع السداد", nil, " ضمان :none", ":none", "دفعة:none", "ضمان:none"), 200)
	gained := a.named(path, "نوع السداد")["choices"].([]any)
	ids := each(gained, "id")
	slices.Sort(ids)
	if len(slices.Compact(ids)) != 4 || fmt.Sprint(gained[:3]) != fmt.Sprint(before["choices"]) || testapi.Field(gained[3], "name") != "ضمان" {
		t.Errorf("the choices gained: %v", gained)
	}
}

// BR-20, AC-41.2: a core column is renamed, its spaces cut off, and reordered, and nothing else of it changes; it is never deleted, of an item or a
// template.
func TestBR20_AC41_2_ACoreColumnIsRenamedAndReorderedAndNeitherChangedOtherwiseNorDeleted(t *testing.T) {
	a := approved(t)
	path := columnsOf(a.itemOf("both"))
	names := a.namesAt(path)
	a.changes("PUT", a.at(path, "التاريخ"), edit(" تاريخ الفاتورة ", map[string]any{"isRequired": true}))
	a.changes("POST", path+"/reorder", a.swapped(path, false))
	a.ask("POST", path+"/reorder", a.swapped(path, false), 200)
	a.ask("POST", path+"/reorder", a.reversed(path, false), 200)
	names[2] = "تاريخ الفاتورة"
	slices.Reverse(names)
	for _, change := range []map[string]any{{"isRequired": false}, {"isRequired": true, "showInReports": false}} {
		a.refused("PUT", a.at(path, "تاريخ الفاتورة"), edit("التاريخ", change), a.token, 409, "coreColumn")
	}
	for _, held := range []string{path, "/default-columns/both"} {
		for _, one := range a.columnsAt(held) {
			if testapi.Field(one, "isCore") == true {
				a.refused("DELETE", held+"/"+testapi.Field(one, "id").(string)+"?applyToAllItems=true", ``, a.token, 409, "coreColumn")
			}
		}
	}
	if got := a.namesAt(path); !slices.Equal(got, names) {
		t.Errorf("the columns: %q, want %q", got, names)
	}
}

// AC-41.3, BR-21: any other column changes its name, what entry asks and what prints, its type never, and may be deleted of an item, after which it is
// found no more.
func TestAC41_3_BR21_AnyOtherColumnChangesWhatEntryAsksAndPrintsItsTypeNeverAndMayBeDeleted(t *testing.T) {
	a := approved(t)
	path := columnsOf(a.itemOf("both"))
	one := a.at(path, "طريقة الدفع")
	a.ask("PUT", one, edit("وسيلة الدفع", map[string]any{"isRequired": true, "showInReports": false, "dataType": "text"}), 200)
	if got := said(a.named(path, "وسيلة الدفع")); got != "paymentMethod وسيلة الدفع list changeable required hidden" {
		t.Errorf("changed: %s", got)
	}
	a.ask("DELETE", one, ``, 200)
	if slices.Contains(a.namesAt(path), "وسيلة الدفع") {
		t.Error("the deleted column is asked")
	}
	a.refused("DELETE", one, ``, a.token, 404, "")
	a.refused("PUT", one, edit("وسيلة الدفع", nil), a.token, 404, "")
}

// UC-013: an order names every column of the item, or of the template, exactly once.
func TestUC013_AnOrderNamesEveryColumnExactlyOnce(t *testing.T) {
	a := approved(t)
	for _, path := range []string{columnsOf(a.itemOf("both")), "/default-columns/both"} {
		ids := a.idsAt(path)
		for _, wrong := range [][]string{ids[1:], append(slices.Clone(ids), ids[0]), append(slices.Clone(ids[1:]), ids[1]), append(slices.Clone(ids[1:]), uuid.NewString())} {
			a.refused("POST", path+"/reorder", order(wrong, true), a.token, 400, "invalidOrder")
		}
		if got := a.idsAt(path); !slices.Equal(got, ids) {
			t.Errorf("%s: the order changed", path)
		}
	}
}

// AC-41.3: every new item starts from the template as it is then, and a change of the template leaves the existing ones as they are.
func TestAC41_3_ATemplateChangeNotAppliedReachesNewItemsAlone(t *testing.T) {
	a := approved(t)
	path, template := columnsOf(a.itemOf("both")), "/default-columns/both"
	before := saidOf(a.columnsAt(path))
	a.ask("POST", template, list("الجهة", "شرق:none"), 200)
	a.ask("PUT", a.at(template, "الجهة"), edit("الجهة", nil, "شمال:none"), 200)
	a.ask("PUT", a.at(template, "طريقة الدفع"), edit("وسيلة الدفع", map[string]any{"isRequired": true}), 200)
	a.ask("DELETE", a.at(template, "العدد")+"?applyToAllItems=false", ``, 200)
	a.ask("POST", template+"/reorder", a.reversed(template, false), 200)
	if got := saidOf(a.columnsAt(path)); !slices.Equal(got, before) {
		t.Errorf("an existing item: %q, want %q", got, before)
	}
	if got, want := saidOf(a.columnsAt(columnsOf(a.itemOf("both")))), saidOf(a.columnsAt(template)); !slices.Equal(got, want) || !strings.HasSuffix(want[0], " شرق:none شمال:none") {
		t.Errorf("a new item: %q, want the template's %q", got, want)
	}
}

// AC-41.3: a change of the template applied to all reaches each item of its type, a disabled one too, and none of another, an order keeping what only
// one item has after the rest.
func TestAC41_3_ATemplateChangeAppliedReachesEveryItemOfItsTypeADisabledOneTooAndNoOther(t *testing.T) {
	a := approved(t)
	item, disabled, other, template := a.itemOf("purchases"), a.itemOf("purchases"), columnsOf(a.itemOf("both")), "/default-columns/purchases"
	a.ask("POST", columnsOf(item), column("المساحة م²", nil), 200)
	a.ask("POST", "/items/"+disabled+"/disable", ``, 200)
	untouched := saidOf(a.columnsAt(other))
	applied := map[string]any{"applyToAllItems": true}
	a.changes("POST", template, column("الجهة", map[string]any{"dataType": "list", "choices": choicesOf([]string{"شرق:none"}), "applyToAllItems": true}))
	a.changes("PUT", a.at(template, "الجهة"), edit("الجهة", applied, "شمال:none"))
	a.ask("PUT", a.at(template, "طريقة الدفع"), edit("وسيلة الدفع", map[string]any{"isRequired": true, "applyToAllItems": true}), 200)
	a.ask("DELETE", a.at(template, "العدد")+"?applyToAllItems=true", ``, 200)
	a.changes("POST", template+"/reorder", a.swapped(template, true))
	a.ask("POST", template+"/reorder", a.reversed(template, true), 200)
	want := saidOf(a.columnsAt(template))
	if got := saidOf(a.columnsAt(columnsOf(disabled))); !slices.Equal(got, want) || !strings.HasSuffix(want[0], " شرق:none شمال:none") {
		t.Errorf("a disabled item: %q, want the template's %q", got, want)
	}
	if got := a.namesAt(columnsOf(item)); len(got) != len(want)+1 || got[len(want)] != "المساحة م²" {
		t.Errorf("what only one item has comes last: %q", got)
	}
	if got := saidOf(a.columnsAt(other)); !slices.Equal(got, untouched) {
		t.Errorf("an item of another type: %q", got)
	}
}

// BR-33, AC-04.1: everyone in the project reads columns and only whoever shapes its structure changes them, its own alone, and none once it is
// finished.
func TestBR33_AC04_1_WhoReadsAndChangesColumnsOfTheirProjectAloneWhileItIsNotFinished(t *testing.T) {
	a := approved(t)
	item, template := columnsOf(a.itemOf("both")), "/default-columns/both"
	someone, reader := a.Person("B")
	for _, permission := range []string{"ReadProject", "RecordEntries", "ApproveEntries", "SeeReports"} {
		a.Exec("INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)", uuid.NewString(), strings.TrimPrefix(a.project, "/projects/"),
			someone, permission)
	}
	another := a
	another.token, another.project = a.ApprovedProject()
	foreign := another.idsAt(template)
	ofItem, ofTemplate := a.at(item, "طريقة الدفع"), a.at(template, "طريقة الدفع")
	ofAnItem := [][3]string{{"POST", item, column("المساحة م²", nil)}, {"POST", item + "/reorder", a.reversed(item, false)}, {"PUT", ofItem, edit("x", nil)},
		{"DELETE", ofItem, ``}, {"PUT", ofTemplate, edit("x", nil)}, {"DELETE", ofTemplate + "?applyToAllItems=true", ``}}
	every := append(slices.Clone(ofAnItem), [3]string{"POST", template, column("المساحة م²", nil)}, [3]string{"POST", template + "/reorder", a.reversed(template, true)})
	for _, path := range []string{item, template} {
		if code, _ := a.Ask("GET", a.project+path, ``, reader); code != 200 {
			t.Errorf("reading %s: %d", path, code)
		}
		a.refused("GET", path, ``, another.token, 403, "")
	}
	another.refused("GET", item, ``, another.token, 404, "")
	for _, change := range every {
		a.refused(change[0], change[1], change[2], reader, 403, "")
	}
	for _, change := range ofAnItem {
		another.refused(change[0], change[1], change[2], another.token, 404, "")
	}
	a.ask("POST", template, column("رقم أمر الشراء", map[string]any{"applyToAllItems": true}), 200)
	if got := another.idsAt(template); !slices.Equal(got, foreign) {
		t.Error("another project's template changed")
	}
	a.ask("POST", "/close", ``, 200)
	for _, change := range every {
		a.refused(change[0], change[1], change[2], a.token, 409, "projectFinished")
	}
	a.columnsAt(item)
}
