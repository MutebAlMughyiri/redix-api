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

// ready is a project the recorded project file loads into: approved, holding the bank account «حساب المؤسسة» and the supplier «شركة النخيل»;
// its id and its manager's token.
func ready(a *testapi.API) (string, string) {
	id, manager := approvedProject(a)
	a.Ask("POST", "/projects/"+id+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, manager)
	a.Ask("POST", "/projects/"+id+"/suppliers", `{"name":"شركة النخيل","vatNumber":"388107183989343","mobile":""}`, manager)
	return id, manager
}

// recorded is the testdata file called name, the project file the .NET tests uploaded, changed by edit first.
func recorded(t *testing.T, name string, edit func(file map[string]any)) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(content, &file); err != nil {
		t.Fatal(err)
	}
	edit(file)
	edited, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return edited
}

func asRecorded(map[string]any) {}

// row is the row at place of the table called table in file.
func row(file map[string]any, table string, place int) map[string]any {
	for _, category := range file["categories"].([]any) {
		for _, item := range category.(map[string]any)["items"].([]any) {
			for _, candidate := range item.(map[string]any)["tables"].([]any) {
				if candidate.(map[string]any)["name"] == table {
					return candidate.(map[string]any)["rows"].([]any)[place].(map[string]any)
				}
			}
		}
	}
	panic("the file holds no table " + table)
}

// load uploads content to project id's project-file route as token's holder.
func load(a *testapi.API, id string, content []byte, token string) (int, map[string]any) {
	return a.AskWithFile("/projects/"+id+"/project-file", "project.json", content, token, nil)
}

// held is how many rows each table that loading writes holds for project id.
func held(a *testapi.API, id string) map[string]int {
	counts := map[string]int{}
	for _, table := range []string{"entries", "periodic_reports", "reconciliations", "categories", "suppliers", "payment_methods", "partners", "contracts"} {
		counts[table] = a.Count("SELECT count(*) FROM "+table+" WHERE project_id = ?", id)
	}
	return counts
}

// idOf is the id of the row of table whose name is name in project id.
func idOf(t *testing.T, a *testapi.API, table, id, name string) string {
	t.Helper()
	var found string
	query := "SELECT id FROM " + table + " WHERE project_id = ? AND name = ?"
	if table == "items" {
		query = "SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.name = ?"
	}
	if err := a.Database.Read.QueryRow(query, id, name).Scan(&found); err != nil {
		t.Fatalf("%s %s: %v", table, name, err)
	}
	return found
}

// AC-57.1, D5, D6, D7, D13, BR-43, D12, G7: a file loads its missing categories, items, tables, partners, suppliers and payment methods, and
// every row is recorded and approved in the manager's name, telling no decider, while Add entry tells them; no loaded entry shows as new, while
// one approved after the load does.
func TestAC57_1_D7_D12_AFileLoadsItsMissingStructureAndEveryRowApprovedInTheManagersNameTellingNoDecider(t *testing.T) {
	a := testapi.New(t)
	id, manager := ready(a)
	deciderID, decider := a.Person("D")
	for _, permission := range []string{"ReadProject", "ApproveEntries"} {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), id, deciderID, permission)
	}
	body, contentType := a.Form("project.json", recorded(t, "project.json", asRecorded), nil)
	answered := a.EachCallFails("POST", "/projects/"+id+"/project-file", body, "Content-Type", contentType, "Authorization", "Bearer "+manager)
	if answered.Code != 200 || strings.TrimSpace(answered.Body.String()) != `{"entries":8,"tables":6,"report":7}` {
		t.Fatalf("load: %d %s", answered.Code, answered.Body)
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
	if code, answer := load(a, id, recorded(t, "project.json", asRecorded), manager); code != 200 {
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
	content := recorded(t, "project.json", func(file map[string]any) {
		row(file, "بلاط", 0)["date"] = "2026-11-05"
		row(file, "بلاط", 1)["date"] = "2026-11-03"
		row(file, "شريك الاختبار", 0)["date"] = "2026-11-03"
	})
	if code, answer := load(a, id, content, manager); code != 200 {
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
	code, answer := load(a, id, recorded(t, "project.json", func(file map[string]any) { file["report"].(map[string]any)["number"] = 1 }), manager)
	rows, _ := answer["rows"].([]any)
	if code != 400 || answer["code"] != "rowsRefused" || len(rows) != 1 || testapi.Field(rows[0], "code") != "reportAlreadyIssued" || testapi.Field(rows[0], "value") != "1" {
		t.Errorf("report 1 again: %d %v", code, answer)
	}
	if after := held(a, id); !maps.Equal(before, after) {
		t.Errorf("saved after the refusal: %v, was %v", after, before)
	}
	if code, answer := load(a, id, recorded(t, "project.json", asRecorded), manager); code != 200 {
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

// AC-57.2, AC-57.9, AC-57.3, D15: without ManageProjectFiles the route answers 403; a file that is not a project file is notAProjectFile and one
// of a newer version newerVersion; a project holding an entry says so and refuses the file with projectHasEntries; nothing is saved by any.
func TestAC57_2_AC57_3_AC57_9_D15_TheRouteRefusesAndNothingIsSaved(t *testing.T) {
	a := testapi.New(t)
	id, manager := ready(a)
	fieldID, field := a.Person("F")
	for _, permission := range []string{"ReadProject", "AddSupplier", "RecordEntries", "DeleteEntries", "AttachFiles", "SeeReports"} {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), id, fieldID, permission)
	}
	before := held(a, id)
	for _, refused := range []struct {
		content []byte
		token   string
		code    int
		named   any
	}{
		{recorded(t, "project.json", asRecorded), field, 403, "forbidden"},
		{[]byte(`{ "format": "another.app", "version": 1 }`), manager, 400, "notAProjectFile"},
		{[]byte(`{ "format": "redix.project", "version": 2 }`), manager, 400, "newerVersion"},
	} {
		if code, answer := load(a, id, refused.content, refused.token); code != refused.code || answer["code"] != refused.named {
			t.Errorf("%s: %d %v", refused.content[:min(40, len(refused.content))], code, answer)
		}
	}
	if after := held(a, id); !maps.Equal(before, after) {
		t.Errorf("saved after the refusals: %v, was %v", after, before)
	}
	var sale, table string
	if err := a.Database.Read.QueryRow(`SELECT items.id, subgroups.id FROM items JOIN categories ON categories.id = items.category_id JOIN subgroups ON subgroups.item_id = items.id
		WHERE categories.project_id = ? AND items.type = 3 LIMIT 1`, id).Scan(&sale, &table); err != nil {
		t.Fatal(err)
	}
	draft, _ := json.Marshal(map[string]any{"id": uuid.NewString(), "itemId": sale, "tableId": table, "date": a.Clock.Now().Format("2006-01-02"), "amount": 10,
		"accountId": idOf(t, a, "accounts", id, "حساب المؤسسة"), "description": "", "columnValues": map[string]string{}})
	if code, answer := a.Ask("POST", "/projects/"+id+"/entries", string(draft), manager); code != 201 {
		t.Fatalf("a draft: %d %v", code, answer)
	}
	_, projects := a.Ask("GET", "/projects", ``, manager)
	if testapi.Field(projects.([]any)[0], "holdsEntries") != true {
		t.Errorf("the project does not say it holds an entry: %v", projects)
	}
	if code, answer := load(a, id, recorded(t, "project.json", asRecorded), manager); code != 409 || answer["code"] != "projectHasEntries" {
		t.Errorf("a project holding an entry: %d %v", code, answer)
	}
}

// D2, D9: a file with no report, no accounts and no rows loads its structure alone and issues nothing.
func TestD2_D9_AFileWithNoReportNoAccountsAndNoRowsLoadsItsStructureAlone(t *testing.T) {
	a := testapi.New(t)
	id, manager := ready(a)
	before := held(a, id)
	if code, answer := load(a, id, recorded(t, "structure.json", asRecorded), manager); code != 200 || answer["entries"] != 0.0 || answer["tables"] != 0.0 ||
		answer["report"] != 0.0 {
		t.Fatalf("load: %d %v", code, answer)
	}
	after := held(a, id)
	if after["categories"] <= before["categories"] || after["entries"] != 0 || after["periodic_reports"] != 0 || after["reconciliations"] != 0 {
		t.Errorf("after %v, before %v", after, before)
	}
}

// AC-57.4, AC-57.5, AC-57.8, D6, D14, G3, G4: every row the file or its owner refuses is listed with its table, its place and its owner's code,
// and nothing is saved: a choice the file's lists do not hold, a row Add entry refuses, an account the project lacks, a file named in a row,
// and a part its owner refuses.
func TestAC57_4_AC57_5_AC57_8_D14_G3_G4_EveryRefusedRowIsListedAndNothingIsSaved(t *testing.T) {
	for _, refused := range []struct {
		name string
		edit func(file map[string]any)
		rows []string
	}{
		{"G4", func(file map[string]any) {
			row(file, "بلاط", 0)["entryType"] = "entryType-9"
			row(file, "شريك الاختبار", 1)["movementType"] = "movementType-3"
		}, []string{"بلاط 1 file unknownChoice entryType entryType-9", "شريك الاختبار 2 file unknownChoice movementType إضافة"}},
		{"AC-57.4, AC-57.5, G3", func(file map[string]any) {
			row(file, "بلاط", 1)["date"] = "2026-11-18"
			row(file, "بند الاختبار", 0)["account"] = "account-2"
			row(file, "شريك الاختبار", 0)["attachment"] = "فتح المرفق"
		}, []string{"بلاط 2 entry invalidDate  ", "بند الاختبار 1 file accountNotInProject account حساب غير موجود",
			"شريك الاختبار 1 file attachmentNotInFile attachment فتح المرفق"}},
		{"AC-57.8, D6", func(file map[string]any) {
			file["accounts"] = []any{map[string]any{"name": "حساب المؤسسة", "actualBalance": 300}, map[string]any{"name": "حساب غير موجود", "actualBalance": 45.25}}
		}, []string{" 0 file accountNotInProject  حساب غير موجود"}},
		{"D14", func(file map[string]any) {
			file["categories"] = append(file["categories"].([]any), map[string]any{"name": "رأس المال", "items": []any{map[string]any{"name": "رأس مال آخر", "type": "capital",
				"tables": []any{}}}})
		}, []string{" 0 structure capitalItemExists  "}},
	} {
		t.Run(refused.name, func(t *testing.T) {
			a := testapi.New(t)
			id, manager := ready(a)
			before := held(a, id)
			code, answer := load(a, id, recorded(t, "project.json", refused.edit), manager)
			var listed []string
			rows, _ := answer["rows"].([]any)
			for _, line := range rows {
				listed = append(listed, fmt.Sprint(testapi.Field(line, "table"), " ", testapi.Field(line, "row"), " ", testapi.Field(line, "owner"), " ",
					testapi.Field(line, "code"), " ", testapi.Field(line, "columnKey"), " ", testapi.Field(line, "value")))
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
