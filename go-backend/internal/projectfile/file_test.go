// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// ready is a project the test file comes into: approved, holding what every new one does, the bank account «حساب المؤسسة» and the supplier
// «شركة النخيل»; its id and its manager's token.
func ready(a *testapi.API) (string, string) {
	manager, path := a.NewProject()
	a.Ask("POST", path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, manager)
	a.Ask("POST", path+"/suppliers", `{"name":"شركة النخيل","vatNumber":"388107183989343","mobile":""}`, manager)
	return strings.TrimPrefix(path, "/projects/"), manager
}

// content is the test file, a project that lived elsewhere, changed by each edit first.
func content(t *testing.T, edits ...func(file map[string]any)) []byte {
	t.Helper()
	written, err := os.ReadFile(filepath.Join("testdata", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(written, &file); err != nil {
		t.Fatal(err)
	}
	for _, edit := range edits {
		edit(file)
	}
	edited, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return edited
}

// tablesAlone leaves the file its tables: no row, contract, partner, balance or report.
func tablesAlone(file map[string]any) {
	delete(file, "report")
	for _, category := range file["categories"].([]any) {
		for _, item := range list(category, "items") {
			tables := []any{}
			for _, table := range list(item, "tables") {
				if kind := testapi.Field(table, "kind"); kind != "contractorPayments" && kind != "capital" {
					tables = append(tables, map[string]any{"name": testapi.Field(table, "name")})
				}
			}
			item.(map[string]any)["tables"] = tables
		}
	}
	for _, account := range list(file, "accounts") {
		delete(account.(map[string]any), "actualBalance")
	}
}

// list is the rows of what under the name key.
func list(what any, key string) []any { return what.(map[string]any)[key].([]any) }

// named is the row of rows called name.
func named(rows []any, name string) map[string]any {
	for _, row := range rows {
		if testapi.Field(row, "name") == name {
			return row.(map[string]any)
		}
	}
	panic("no row is called " + name)
}

// items is every item of file.
func items(file map[string]any) []any {
	var found []any
	for _, category := range list(file, "categories") {
		found = append(found, list(category, "items")...)
	}
	return found
}

// row is the row at place of the table called table in file.
func row(file map[string]any, table string, place int) map[string]any {
	for _, item := range items(file) {
		for _, candidate := range list(item, "tables") {
			if testapi.Field(candidate, "name") == table {
				return list(candidate, "rows")[place].(map[string]any)
			}
		}
	}
	panic("the file holds no table " + table)
}

// load uploads content to project id's project-file route as token's holder.
func load(a *testapi.API, id string, content []byte, token string) (int, map[string]any) {
	return a.AskWithFile("/projects/"+id+"/project-file", "project.json", content, token, nil)
}

// export is project id's file, as token's holder exports it.
func export(t *testing.T, a *testapi.API, id, token string) []byte {
	t.Helper()
	answered := a.EachCallFails("GET", "/projects/"+id+"/project-file/json", ``, "Authorization", "Bearer "+token)
	if answered.Code != 200 || answered.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("export: %d %s", answered.Code, answered.Body)
	}
	return answered.Body.Bytes()
}

// adds is what answer says an import added, each part with its count.
func adds(answer map[string]any) []string {
	var parts []string
	for _, part := range answer["adds"].([]any) {
		parts = append(parts, fmt.Sprint(testapi.Field(part, "part"), " ", testapi.Field(part, "count")))
	}
	return parts
}

// held is how many rows each table that importing writes holds for project id.
func held(a *testapi.API, id string) map[string]int {
	counts := map[string]int{}
	for _, table := range []string{"entries", "periodic_reports", "reconciliations", "categories", "items", "lists", "column_sets", "suppliers", "payment_methods",
		"accounts", "partners", "contracts"} {
		counts[table] = a.Count("SELECT count(*) FROM "+table+" WHERE project_id = ?", id)
	}
	counts["set_columns"] = a.Count("SELECT count(*) FROM set_columns JOIN column_sets ON column_sets.id = set_columns.set_id WHERE column_sets.project_id = ?", id)
	counts["list_choices"] = a.Count("SELECT count(*) FROM list_choices JOIN lists ON lists.id = list_choices.list_id WHERE lists.project_id = ?", id)
	return counts
}

// idOf is the id of the row of table whose name is name in project id.
func idOf(t *testing.T, a *testapi.API, table, id, name string) string {
	t.Helper()
	var found string
	if err := a.Database.Read.QueryRow("SELECT id FROM "+table+" WHERE project_id = ? AND name = ?", id, name).Scan(&found); err != nil {
		t.Fatalf("%s %s: %v", table, name, err)
	}
	return found
}

// allowed is a person of project id holding permissions, their id and their token.
func allowed(a *testapi.API, id, name string, permissions ...string) (uuid.UUID, string) {
	person, token := a.Person(name)
	for _, permission := range permissions {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), id, person, permission)
	}
	return person, token
}

// AC-57.1, R13, D5, D6, D7, D13, BR-43, D12, G7: a file of a project that lived elsewhere adds what the project lacks, and every row is recorded and
// approved in the manager's name, telling no decider, while Add entry tells them; no entry of the file shows as new, while one approved after does.
func TestAC57_1_R193_R13_AFileBringsItsMissingPartsAndEveryRowApprovedInTheManagersNameTellingNoDecider(t *testing.T) {
	a := testapi.New(t)
	id, manager := ready(a)
	_, decider := allowed(a, id, "D", "ReadProject", "ApproveEntries")
	body, contentType := a.Form("project.json", content(t), nil)
	answered := a.EachCallFails("POST", "/projects/"+id+"/project-file", body, "Content-Type", contentType, "Authorization", "Bearer "+manager)
	want := `{"adds":[{"part":"categories","count":3},{"part":"items","count":3},{"part":"tables","count":3},{"part":"columnSets","count":3},` +
		`{"part":"columns","count":22},{"part":"lists","count":1},{"part":"choices","count":2},{"part":"paymentMethods","count":2},{"part":"suppliers","count":2},{"part":"actualBalances","count":1}],` +
		`"entries":8,"tables":6,"report":7}`
	if answered.Code != 200 || strings.TrimSpace(answered.Body.String()) != want {
		t.Fatalf("load: %d %s\nwant %s", answered.Code, answered.Body, want)
	}
	for _, missing := range [][2]string{{"categories", "فئة الاختبار"}, {"items", "بند الاختبار"}, {"suppliers", "مورد الاختبار"}, {"payment_methods", "طريقة الاختبار"},
		{"partners", "شريك الاختبار"}} {
		idOf(t, a, missing[0], id, missing[1])
	}
	if got := a.Count("SELECT count(DISTINCT created_by_user_id) FROM entries WHERE project_id = ?", id); got != 1 {
		t.Errorf("the entries' authors: %d", got)
	}
	_, entries := a.Ask("GET", "/projects/"+id+"/entries", ``, manager)
	for _, entry := range entries.([]any) {
		if testapi.Field(entry, "status") != "approved" {
			t.Errorf("a loaded entry: %v", entry)
		}
	}
	if _, told := a.Ask("GET", "/notifications", ``, decider); len(told.([]any)) != 0 {
		t.Errorf("the decider was told: %v", told)
	}
	tiles := idOf(t, a, "items", id, "بلاط")
	var table string
	if err := a.Database.Read.QueryRow("SELECT id FROM subgroups WHERE item_id = ? AND name = ''", tiles).Scan(&table); err != nil {
		t.Fatal(err)
	}
	added := uuid.NewString()
	sent, _ := json.Marshal(map[string]any{"id": added, "itemId": tiles, "tableId": table, "date": a.Clock.Now().Format("2006-01-02"), "amount": 75,
		"accountId": idOf(t, a, "accounts", id, "حساب المؤسسة"), "paymentMethodId": idOf(t, a, "payment_methods", id, "شبكة"), "description": "", "columnValues": map[string]string{},
		"submit": true})
	if code, answer := a.Ask("POST", "/projects/"+id+"/entries", string(sent), manager); code != 201 {
		t.Fatalf("Add entry: %d %v", code, answer)
	}
	if _, told := a.Ask("GET", "/notifications", ``, decider); len(told.([]any)) == 0 {
		t.Error("Add entry told the decider nothing")
	}
	a.Ask("POST", "/projects/"+id+"/entries/approve", `{"entryIds":["`+added+`"]}`, manager)
	_, report := a.Ask("GET", "/projects/"+id+"/reports/items/"+tiles, ``, manager)
	for _, subgroup := range testapi.Field(report, "subgroups").([]any) {
		for _, line := range testapi.Field(subgroup, "rows").([]any) {
			if isNew := testapi.Field(line, "entryId") == added; testapi.Field(line, "isNew") != isNew {
				t.Errorf("a row new %v: %v", isNew, line)
			}
		}
	}
}

// AC-57.6, AC-57.7, AC-57.8, D9: after the load the summary's revenue, expenses and surplus are the file's; its report is issued with its
// number and time and the next follows it; its actual balances are the latest count.
func TestAC57_6_AC57_7_AC57_8_D9_TheLoadedProjectReportsWhatTheFileSays(t *testing.T) {
	a := testapi.New(t)
	id, manager := ready(a)
	if code, answer := load(a, id, content(t), manager); code != 200 {
		t.Fatalf("load: %d %v", code, answer)
	}
	if _, summary := a.Ask("GET", "/projects/"+id+"/summary", ``, manager); testapi.Field(summary, "revenue") != 815.0 || testapi.Field(summary, "expenses") != 469.75 ||
		testapi.Field(summary, "surplus") != 345.25 {
		t.Errorf("the summary: %v", summary)
	}
	_, reports := a.Ask("GET", "/projects/"+id+"/periodic-reports", ``, manager)
	if issued := reports.([]any); len(issued) != 1 || testapi.Field(issued[0], "number") != 7.0 || testapi.Field(issued[0], "issuedAt") != "2026-11-10T06:30:00Z" ||
		testapi.Field(issued[0], "expenses") != 469.75 {
		t.Errorf("the file's report: %v", reports)
	}
	if code, next := a.Ask("POST", "/projects/"+id+"/periodic-reports", ``, manager); code != 200 || testapi.Field(next, "number") != 8.0 {
		t.Errorf("the next report: %d %v", code, next)
	}
	_, latest := a.Ask("GET", "/projects/"+id+"/reconciliations/latest", ``, manager)
	if testapi.Field(latest, "actualTotal") != 345.25 || testapi.Field(latest, "difference") != 0.0 {
		t.Errorf("the latest count: %v", latest)
	}
}

// redix-api #128 D6: a loaded file's rows are numbered by their date, then the file's order, not the order of its tables.
func TestR128_D6_ALoadedFilesRowsAreNumberedByTheirDateThenTheFilesOrder(t *testing.T) {
	a := testapi.New(t)
	id, manager := ready(a)
	dated := content(t, func(file map[string]any) {
		row(file, "بلاط", 0)["التاريخ"] = "2026-11-05"
		row(file, "بلاط", 1)["التاريخ"] = "2026-11-03"
		row(file, "شريك الاختبار", 0)["التاريخ"] = "2026-11-03"
	})
	if code, answer := load(a, id, dated, manager); code != 200 {
		t.Fatalf("load: %d %v", code, answer)
	}
	rows, err := a.Database.Read.Query("SELECT description FROM entries WHERE project_id = ? ORDER BY number", id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var numbered []string
	for rows.Next() {
		var description string
		if err := rows.Scan(&description); err != nil {
			t.Fatal(err)
		}
		numbered = append(numbered, description)
	}
	if want := []string{"مواد", "دفعة أولى", "صنف", "سحب", "استرجاع", "بلاط مرتجع", "إيداع", "بلاط أرضي"}; !slices.Equal(numbered, want) {
		t.Errorf("numbered %q, want %q", numbered, want)
	}
}

// AC-29.3: a file whose report number the project has not issued loads beside the reports before it; one whose number it already issued is
// reportAlreadyIssued, listed before anything is saved.
func TestAC29_3_AFilesReportLoadsBesideTheIssuedOnesUnlessItsNumberIsIssued(t *testing.T) {
	a := testapi.New(t)
	id, manager := ready(a)
	a.Ask("POST", "/projects/"+id+"/periodic-reports", ``, manager)
	before := held(a, id)
	code, answer := load(a, id, content(t, func(file map[string]any) { file["report"].(map[string]any)["number"] = 1 }), manager)
	rows, _ := answer["rows"].([]any)
	if code != 400 || answer["code"] != "rowsRefused" || len(rows) != 1 || testapi.Field(rows[0], "code") != "reportAlreadyIssued" || testapi.Field(rows[0], "value") != "1" {
		t.Errorf("report 1 again: %d %v", code, answer)
	}
	if after := held(a, id); !maps.Equal(before, after) {
		t.Errorf("saved after the refusal: %v, was %v", after, before)
	}
	if code, answer := load(a, id, content(t), manager); code != 200 {
		t.Fatalf("report 7: %d %v", code, answer)
	}
	_, reports := a.Ask("GET", "/projects/"+id+"/periodic-reports", ``, manager)
	var numbers []any
	for _, report := range reports.([]any) {
		numbers = append(numbers, testapi.Field(report, "number"))
	}
	if !slices.Equal(numbers, []any{7.0, 1.0}) {
		t.Errorf("the reports: %v", numbers)
	}
}

// AC-57.2, AC-57.9, AC-57.3, D14: without ManageProjectFiles the route answers 403, for an import and an export; a file that is not a project file, an
// older one among them, or is not laid out as one is notAProjectFile and one of a newer version newerVersion; a project holding an entry refuses a
// file of rows with projectHasEntries; nothing is saved by any.
func TestAC57_2_AC57_3_AC57_9_R193_D14_TheRouteRefusesAndNothingIsSaved(t *testing.T) {
	a := testapi.New(t)
	id, manager := ready(a)
	_, field := allowed(a, id, "F", "ReadProject", "AddSupplier", "RecordEntries", "DeleteEntries", "AttachFiles", "SeeReports")
	before := held(a, id)
	for _, refused := range []struct {
		content []byte
		token   string
		code    int
		named   any
	}{
		{content(t), field, 403, "forbidden"},
		{[]byte(`not a file`), manager, 400, "notAProjectFile"},
		{[]byte(`{"format":"another.app","version":2}`), manager, 400, "notAProjectFile"},
		{[]byte(`{"format":"redix.project","version":1}`), manager, 400, "notAProjectFile"},
		{[]byte(`{"format":"redix.project","version":2,"lists":5}`), manager, 400, "notAProjectFile"},
		{[]byte(`{"format":"redix.project","version":2,"report":{"number":7,"date":"2026-11-10","time":"9"}}`), manager, 400, "notAProjectFile"},
		{[]byte(`{"format":"redix.project","version":3}`), manager, 400, "newerVersion"},
	} {
		if code, answer := load(a, id, refused.content, refused.token); code != refused.code || answer["code"] != refused.named {
			t.Errorf("%s: %d %v", refused.content[:min(60, len(refused.content))], code, answer)
		}
	}
	if code, _ := a.Ask("GET", "/projects/"+id+"/project-file/json", ``, field); code != 403 {
		t.Errorf("an export without the permission: %d", code)
	}
	if after := held(a, id); !maps.Equal(before, after) {
		t.Errorf("saved after the refusals: %v, was %v", after, before)
	}
	a.ImportTables(manager, "/projects/"+id)
	var sale, table string
	if err := a.Database.Read.QueryRow(`SELECT items.id, subgroups.id FROM items JOIN subgroups ON subgroups.item_id = items.id
		WHERE items.project_id = ?
		AND items.type = 3 LIMIT 1`, id).Scan(&sale, &table); err != nil {
		t.Fatal(err)
	}
	draft, _ := json.Marshal(map[string]any{"id": uuid.NewString(), "itemId": sale, "tableId": table, "date": a.Clock.Now().Format("2006-01-02"), "amount": 10,
		"accountId": idOf(t, a, "accounts", id, "حساب المؤسسة"), "description": "", "columnValues": map[string]string{}})
	if code, answer := a.Ask("POST", "/projects/"+id+"/entries", string(draft), manager); code != 201 {
		t.Fatalf("a draft: %d %v", code, answer)
	}
	if code, answer := load(a, id, content(t), manager); code != 409 || answer["code"] != "projectHasEntries" {
		t.Errorf("rows into a project holding an entry: %d %v", code, answer)
	}
	if code, answer := load(a, id, content(t, tablesAlone), manager); code != 200 {
		t.Errorf("tables into a project holding an entry: %d %v", code, answer)
	}
}

// R13, R16, G6, G8, T19: a project's tables exported and imported into another leave it with the same: lists, sets, lines, items, sub-tables, accounts,
// methods and suppliers, the disabled ones too, each linked to the others; a preview says so and changes nothing; imported again, the file adds
// nothing. It carries no entry, partner, contract, person or custody, and no supplier nobody approved.
func TestR193_R13_R16_ExportedTablesImportedElsewhereAreTheSameAndAddNothingTheSecondTime(t *testing.T) {
	a := testapi.New(t)
	from, manager := ready(a)
	path := "/projects/" + from
	if code, answer := load(a, from, content(t), manager); code != 200 {
		t.Fatalf("the first project: %d %v", code, answer)
	}
	asked := func(method, at, body string) any {
		t.Helper()
		code, answer := a.Ask(method, path+at, body, manager)
		if code != 200 && code != 201 {
			t.Fatalf("%s %s: %d %v", method, at, code, answer)
		}
		return answer
	}
	if code, item := a.NewItem(manager, path, "", "الحراسة", "purchases"); code != 201 {
		t.Fatalf("an item standing alone: %d %v", code, item)
	}
	asked("POST", "/items/"+idOf(t, a, "items", from, "الحراسة")+"/disable", ``)
	asked("PUT", "/items/"+idOf(t, a, "items", from, "بند الاختبار")+"/table-percentages", `{"isOn":true}`)
	asked("POST", "/categories/"+idOf(t, a, "categories", from, "فئة الاختبار")+"/disable", ``)
	lists := asked("GET", "/lists", ``).([]any)
	returned := named(list(named(lists, "نوع القيد"), "choices"), "مرتجع")
	asked("PUT", "/lists/"+named(lists, "نوع القيد")["id"].(string)+"/choices/"+returned["id"].(string), `{"name":"مرتجع","sign":"minus","isOffered":false}`)
	account := idOf(t, a, "accounts", from, "حساب المؤسسة")
	asked("POST", "/payment-methods", `{"name":"تحويل","accountIds":["`+account+`"]}`)
	asked("POST", "/payment-methods/"+idOf(t, a, "payment_methods", from, "شبكة")+"/disable", ``)
	asked("POST", "/accounts", `{"name":"حساب قديم","type":"bank"}`)
	asked("POST", "/accounts/"+idOf(t, a, "accounts", from, "حساب قديم")+"/disable", ``)
	holder, _ := allowed(a, from, "H", "ReadProject")
	asked("POST", "/accounts", `{"name":"عهدة","type":"cashCustody","custodianId":"`+holder.String()+`"}`)
	asked("POST", "/suppliers", `{"name":"مورد البلاط","vatNumber":"","mobile":"","defaultItemId":"`+idOf(t, a, "items", from, "بلاط")+`"}`)
	asked("POST", "/suppliers/"+idOf(t, a, "suppliers", from, "مورد الاختبار")+"/disable", ``)
	_, field := allowed(a, from, "F", "ReadProject", "AddSupplier")
	if code, answer := a.Ask("POST", path+"/suppliers", `{"name":"مورد ينتظر","vatNumber":"","mobile":""}`, field); code != 201 {
		t.Fatalf("a supplier nobody approved: %d %v", code, answer)
	}
	exported := export(t, a, from, manager)
	for _, left := range []string{"شريك الاختبار", "contractorPayments\"", "عهدة", "مورد ينتظر", "2026-11-02", "345.25", `"report"`, `"rows"`} {
		if strings.Contains(string(exported), left) {
			t.Errorf("the file carries %s", left)
		}
	}
	into, other := ready(a)
	before := held(a, into)
	previewed, previewAnswer := a.AskWithFile("/projects/"+into+"/project-file?preview=true", "project.json", exported, other, nil)
	if after := held(a, into); previewed != 200 || !maps.Equal(before, after) {
		t.Fatalf("a preview: %d %v, held %v, was %v", previewed, previewAnswer, after, before)
	}
	body, contentType := a.Form("project.json", exported, nil)
	answered := a.EachCallFails("POST", "/projects/"+into+"/project-file", body, "Content-Type", contentType, "Authorization", "Bearer "+other)
	var answer map[string]any
	if err := json.Unmarshal(answered.Body.Bytes(), &answer); err != nil || answered.Code != 200 {
		t.Fatalf("import: %d %s", answered.Code, answered.Body)
	}
	if got, want := adds(answer), adds(previewAnswer); !slices.Equal(got, want) || len(got) != 10 {
		t.Errorf("it added %q, the preview said %q", got, want)
	}
	if answer["entries"] != 0.0 || answer["tables"] != 0.0 || answer["report"] != 0.0 {
		t.Errorf("imported: %v", answer)
	}
	if got := export(t, a, into, other); string(got) != string(exported) {
		t.Errorf("exported again:\n%s\nwant:\n%s", got, exported)
	}
	if code, again := load(a, into, exported, other); code != 200 || len(adds(again)) != 0 {
		t.Errorf("imported again: %d %v", code, again)
	}
}

// R16: an import renames and removes nothing: a set the project holds keeps its columns, their order and their marks and gains the columns it lacks at
// the end, a list the same with its choices, and a category the same with its items.
func TestR193_R16_AnImportOnlyAddsToWhatTheProjectHolds(t *testing.T) {
	a := testapi.New(t)
	manager, path := a.ApprovedProject()
	id := strings.TrimPrefix(path, "/projects/")
	before := export(t, a, id, manager)
	added := []byte(`{"format":"redix.project","version":2,"project":"x",
		"lists":[{"name":"نوع القيد","choices":[{"name":"شراء","sign":"minus"},{"name":"تسوية"}]}],
		"columnSets":[{"name":" أعمدة المشتريات ","columns":[{"name":"التكلفة الكلية","holds":"entryAmount","isRequired":true,"showInReports":true},
			{"name":"المورد","holds":"supplier","isRequired":true,"showInReports":false},{"name":"الوزن","holds":"number","isRequired":true,"showInReports":true}]}],
		"categories":[{"name":"العظم","isRevenue":false,"isDisabled":true,"items":[{"name":"الحديد","type":"both","isDisabled":true,"tables":[{"name":"مستودع"}]},
			{"name":"الأسقف","type":"purchases","columnSet":"أعمدة المشتريات","tables":[]}]}]}`)
	code, answer := load(a, id, added, manager)
	if code != 200 || !slices.Equal(adds(answer), []string{"items 1", "tables 1", "columns 1", "choices 1"}) {
		t.Fatalf("import: %d %v", code, answer)
	}
	var was, is map[string]any
	if json.Unmarshal(before, &was) != nil || json.Unmarshal(export(t, a, id, manager), &is) != nil {
		t.Fatal("an export is not JSON")
	}
	columns := list(named(list(was, "columnSets"), testapi.PurchasesSet), "columns")
	named(list(was, "columnSets"), testapi.PurchasesSet)["columns"] = append(columns, map[string]any{"name": "الوزن", "holds": "number", "isRequired": true, "showInReports": true})
	kinds := named(list(was, "lists"), "نوع القيد")
	kinds["choices"] = append(list(kinds, "choices"), map[string]any{"name": "تسوية"})
	frame := named(list(was, "categories"), "العظم")
	named(list(frame, "items"), "الحديد")["tables"] = []any{map[string]any{"name": "مستودع"}}
	frame["items"] = append(list(frame, "items"), map[string]any{"name": "الأسقف", "type": "purchases", "columnSet": testapi.PurchasesSet, "tables": []any{}})
	if want, got := marshalled(t, was), marshalled(t, is); got != want {
		t.Errorf("after the import:\n%s\nwant:\n%s", got, want)
	}
}

func marshalled(t *testing.T, value any) string {
	t.Helper()
	written, err := json.MarshalIndent(value, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(written)
}

// D10, findings row 342: a file of tables alone needs «ملفات المشروع» and nothing more, whatever the project holds.
func TestR193_D10_AFileOfTablesAloneNeedsTheFilesPermissionAlone(t *testing.T) {
	a := testapi.New(t)
	id, _ := ready(a)
	_, loader := allowed(a, id, "L", "ReadProject", "ManageProjectFiles")
	if code, answer := load(a, id, content(t, tablesAlone), loader); code != 200 {
		t.Errorf("a file of tables: %d %v", code, answer)
	}
	another, _ := ready(a)
	_, stranger := allowed(a, another, "S", "ReadProject", "ManageProjectFiles")
	if code, answer := load(a, another, content(t), stranger); code != 403 || answer["code"] != "needsWhatLoadingDoes" {
		t.Errorf("a file of rows: %d %v", code, answer)
	}
}

// AC-57.4, AC-57.5, AC-57.8, R13, R16, D6, D14, G3, G4, G7: every row and every part the file or its owner refuses is listed with its place, its
// owner's code and what the code names, and nothing is saved.
func TestAC57_4_AC57_5_AC57_8_R193_R16_EveryRefusalIsListedAndNothingIsSaved(t *testing.T) {
	column := func(file map[string]any, set string, columns ...any) {
		found := named(list(file, "columnSets"), set)
		found["columns"] = append(list(found, "columns"), columns...)
	}
	for _, refused := range []struct {
		name string
		edit func(file map[string]any)
		rows []string
	}{
		{"G4: a choice, a supplier, a method and an agreement nobody has", func(file map[string]any) {
			row(file, "بلاط", 0)["نوع القيد"] = "تبادل"
			row(file, "بلاط", 1)["المورد"] = "مورد غائب"
			row(file, "بند الاختبار", 0)["طريقة الدفع"] = "شيك"
			row(file, "دفعات مقاول الاختبار", 0)["الاتفاق"] = "ربما"
			row(file, "شريك الاختبار", 1)["نوع الحركة"] = "إضافة"
		}, []string{"التشطيب/بلاط/بلاط 1 file unknownChoice نوع القيد تبادل", "التشطيب/بلاط/بلاط 2 file unknownChoice المورد مورد غائب",
			"التشطيب/بلاط/دفعات مقاول الاختبار 1 file unknownChoice الاتفاق ربما", "فئة الاختبار/بند الاختبار/بند الاختبار 1 file unknownChoice طريقة الدفع شيك",
			"/رأس المال/شريك الاختبار 2 file unknownChoice نوع الحركة إضافة"}},
		{"AC-57.4, AC-57.5, G3", func(file map[string]any) {
			row(file, "بلاط", 1)["التاريخ"] = "2026-11-18"
			row(file, "بند الاختبار", 0)["الحساب"] = "حساب غير موجود"
			row(file, "شريك الاختبار", 0)["المرفق"] = "فتح المرفق"
		}, []string{"التشطيب/بلاط/بلاط 2 entry invalidDate  ", "فئة الاختبار/بند الاختبار/بند الاختبار 1 file accountNotInProject الحساب حساب غير موجود",
			"/رأس المال/شريك الاختبار 1 file attachmentNotInFile المرفق فتح المرفق"}},
		{"R17, D3: no amount, a wrong one, a column nobody has, a number that is not one", func(file map[string]any) {
			delete(row(file, "بلاط", 0), "التكلفة")
			row(file, "بلاط", 1)["التكلفة"] = "كثير"
			row(file, "مواد الاختبار", 0)["العدد"] = "كثير"
			row(file, "بند الاختبار", 0)["اللون"] = "أحمر"
		}, []string{"التشطيب/بلاط/بلاط 1 entry invalidAmount  ", "التشطيب/بلاط/بلاط 2 entry invalidAmount  ", "التشطيب/بلاط/مواد الاختبار 1 entry invalidColumnValue العدد ",
			"فئة الاختبار/بند الاختبار/بند الاختبار 1 entry unknownColumn اللون "}},
		{"AC-57.8, D12: an account the project lacks, a custody of nobody", func(file map[string]any) {
			file["accounts"] = []any{map[string]any{"name": "حساب المؤسسة", "type": "bank", "actualBalance": 300},
				map[string]any{"name": "عهدة غائبة", "type": "cashCustody", "actualBalance": 45.25}}
		}, []string{"// 0 file accountNotInProject  عهدة غائبة"}},
		{"BR-31: a second capital item in the file", func(file map[string]any) {
			file["categories"] = append(list(file, "categories"), map[string]any{"name": "رأس المال", "isRevenue": true,
				"items": []any{map[string]any{"name": "رأس مال آخر", "type": "capital", "tables": []any{}}}})
		}, []string{"رأس المال/رأس مال آخر/ 0 structure capitalItemExists  "}},
		{"R18, R19, G7: an item of the other side, and of a set nobody has; names that name nothing", func(file map[string]any) {
			file["categories"] = append(list(file, "categories"),
				map[string]any{"name": "مختلط", "isRevenue": true, "items": []any{map[string]any{"name": "حديد", "type": "purchases", "columnSet": testapi.PurchasesSet, "tables": []any{}},
					map[string]any{"name": "بيع", "type": "sale", "columnSet": "أعمدة غائبة", "tables": []any{}},
					map[string]any{"name": "", "type": "sale", "columnSet": testapi.RevenueSet, "tables": []any{}}}},
				map[string]any{"name": strings.Repeat("ن", 101), "isRevenue": false, "items": []any{}})
		}, []string{"مختلط/حديد/ 0 structure itemOfOtherSide  ", "مختلط/بيع/ 0 file unknownSet  ", "مختلط// 0 structure invalidName  ",
			strings.Repeat("ن", 101) + "// 0 structure invalidName  "}},
		{"G7, G4: a column the set holds as something else, one a set holds already, a list nobody has, two lists with a sign", func(file map[string]any) {
			column(file, testapi.PurchasesSet, map[string]any{"name": "العدد", "holds": "text"}, map[string]any{"name": "مورد ثان", "holds": "supplier"},
				map[string]any{"name": "اللون", "holds": "list", "list": "الألوان"}, map[string]any{"name": " ", "holds": "text"})
			file["lists"] = append(list(file, "lists"), map[string]any{"name": "اتجاه", "choices": []any{map[string]any{"name": "له", "sign": "plus"}, map[string]any{"name": ""}}},
				map[string]any{"name": "", "choices": []any{}})
			column(file, testapi.PurchasesSet, map[string]any{"name": "اتجاه", "holds": "list", "list": "اتجاه"})
			file["columnSets"] = append(list(file, "columnSets"), map[string]any{"name": "", "columns": []any{}})
		}, []string{"//اتجاه 0 list invalidName  ", "// 0 list invalidName  ", "//أعمدة المشتريات 0 file columnHoldsOther العدد العدد",
			"//أعمدة المشتريات 0 column holdsTaken مورد ثان ", "//أعمدة المشتريات 0 column invalidHolds اللون ", "//أعمدة المشتريات 0 column invalidName   ",
			"//أعمدة المشتريات 0 column signedListExists اتجاه ", "// 0 column invalidName  "}},
		{"an account, a method, a supplier and tables their owners refuse", func(file map[string]any) {
			file["accounts"] = append(list(file, "accounts"), map[string]any{"name": "", "type": "bank"})
			file["paymentMethods"] = append(list(file, "paymentMethods"), map[string]any{"name": "", "paysFrom": []any{}})
			file["suppliers"] = append(list(file, "suppliers"), map[string]any{"name": "مورد", "vatNumber": "12A"})
			tiles, capital := named(items(file), "بلاط"), named(items(file), "رأس المال")
			tiles["tables"] = append(list(tiles, "tables"), map[string]any{"name": " "})
			refund := named(items(file), "استرجاع الضرائب")
			refund["tables"] = append(list(refund, "tables"), map[string]any{"name": "فرعي"})
			capital["tables"] = append(list(capital, "tables"), map[string]any{"name": "مقاول", "kind": "contractorPayments"})
		}, []string{"// 0 account invalidName  ", "// 0 paymentMethod invalidName  ", "// 0 supplier invalidVatNumber  مورد", "التشطيب/بلاط/  0 structure invalidName  ",
			"/رأس المال/مقاول 0 contract itemNotOffered  ", "استرجاع ضرائب/استرجاع الضرائب/فرعي 0 structure itemTakesNoPurchases  "}},
	} {
		t.Run(refused.name, func(t *testing.T) {
			a := testapi.New(t)
			id, manager := ready(a)
			before := held(a, id)
			code, answer := load(a, id, content(t, refused.edit), manager)
			var listed []string
			rows, _ := answer["rows"].([]any)
			for _, line := range rows {
				listed = append(listed, fmt.Sprintf("%s/%s/%s %v %s %s %s %s", testapi.Field(line, "category"), testapi.Field(line, "item"), testapi.Field(line, "table"),
					testapi.Field(line, "row"), testapi.Field(line, "owner"), testapi.Field(line, "code"), testapi.Field(line, "column"), testapi.Field(line, "value")))
			}
			if code != 400 || answer["code"] != "rowsRefused" || !slices.Equal(listed, refused.rows) {
				t.Errorf("%d %v\nlisted %q\nwant   %q", code, answer["code"], listed, refused.rows)
			}
			if after := held(a, id); !maps.Equal(before, after) {
				t.Errorf("saved after the refusal: %v, was %v", after, before)
			}
		})
	}
}
