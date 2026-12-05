// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package archive_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/archive"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// project is an approved project holding the sample project file's books and one document, its manager signed in.
type project struct {
	*testapi.API
	t                *testing.T
	token, admin, id string
}

func (a *project) path() string { return "/projects/" + a.id }

// started is a new approved project called name, by the same manager, holding the account and the supplier the sample file names.
func (a *project) started(name string) string {
	a.t.Helper()
	_, answer := a.Ask("POST", "/projects", `{"name":"`+name+`","startDate":"2026-11-01","units":[]}`, a.token)
	id := testapi.Field(answer, "id").(string)
	a.Ask("POST", "/projects/"+id+"/approve", ``, a.admin)
	a.Ask("POST", "/projects/"+id+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, a.token)
	a.Ask("POST", "/projects/"+id+"/suppliers", `{"name":"شركة النخيل","vatNumber":"388107183989343","mobile":""}`, a.token)
	return id
}

// loaded is a project holding the sample file's categories, tables, entries, balances and report, loaded through UC-071, and one document.
func loaded(t *testing.T) *project {
	a := &project{API: testapi.New(t), t: t}
	a.Clock.Set(time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC))
	_, a.token = a.Person("محمد")
	adminID, admin := a.Person("admin")
	a.Exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), adminID)
	a.admin = admin
	a.id = a.started("مشروع الاختبار")
	sample, err := os.ReadFile("../projectfile/testdata/project.json")
	if err != nil {
		t.Fatal(err)
	}
	if code, answer := a.AskWithFile(a.path()+"/project-file", "project.json", sample, a.token, nil); code != 200 {
		t.Fatalf("loading the sample: %d %v", code, answer)
	}
	a.keep("العقد")
	return a
}

// keep adds a document called name to the project.
func (a *project) keep(name string) {
	a.t.Helper()
	if code, answer := a.AskWithFile(a.path()+"/documents", name+".pdf", []byte("%PDF-1.4 "+name), a.token, map[string]string{"name": name}); code >= 300 {
		a.t.Fatalf("keeping %s: %d %v", name, code, answer)
	}
}

// formOf is a form holding content as its file called name, and fields beside it, as the app sends a file, and its content type.

// sent asks path with content as the form's file called name and fields beside it, as the app sends a file: the status and the answer.

// archived is the archive of the project id names, as token's holder takes it.
func (a *project) archived(id, token string) (int, []byte) {
	a.t.Helper()
	answered := a.Send("GET", "/projects/"+id+"/archive/json", ``, "Authorization", "Bearer "+token)
	return answered.Code, answered.Body.Bytes()
}

// taken is the project's archive, taken by its manager.
func (a *project) taken() []byte {
	a.t.Helper()
	code, archived := a.archived(a.id, a.token)
	if code != 200 {
		a.t.Fatalf("archive: %d %s", code, archived)
	}
	return archived
}

// retrieved sends archived to the project's retrieve, a preview when preview is true, as token's holder.
func (a *project) retrieved(archived []byte, preview bool, token string) (int, map[string]any) {
	a.t.Helper()
	path := a.path() + "/retrieve"
	if preview {
		path += "?preview=true"
	}
	return a.AskWithFile(path, "archive.json", archived, token, nil)
}

// lines is how many History lines the project has.
func (a *project) lines() int {
	return a.Count("SELECT count(*) FROM history WHERE project_id = ?", a.id)
}

// textOf is a row as the text of its values by column, one string a row's equal has too.
func textOf(columns []string, values []any) string {
	text := map[string]string{}
	for i, column := range columns {
		text[column] = fmt.Sprint(values[i])
	}
	written, _ := json.Marshal(text)
	return string(written)
}

// rowsNow is every row the project holds of each table a retrieve replaces, each as its text, sorted.
// unchanged fails t when a table's rows or History's lines differ from rows and lines, read before (AC-58.2, R12).
func (a *project) unchanged(t *testing.T, rows map[string][]string, lines int) {
	t.Helper()
	for _, table := range archive.Retrieved() {
		if !slices.Equal(a.rowsNow()[table[0]], rows[table[0]]) {
			t.Errorf("%s changed", table[0])
		}
	}
	if a.lines() != lines {
		t.Errorf("History: %d lines, %d before", a.lines(), lines)
	}
}

func (a *project) rowsNow() map[string][]string {
	a.t.Helper()
	kept := map[string][]string{}
	for _, t := range archive.Retrieved() {
		found, err := a.Database.Read.Query("SELECT * FROM "+t[0]+" WHERE "+t[1], sql.Named("project", a.id))
		if err != nil {
			a.t.Fatal(err)
		}
		columns, _ := found.Columns()
		kept[t[0]] = []string{}
		for found.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := found.Scan(pointers...); err != nil {
				a.t.Fatal(err)
			}
			kept[t[0]] = append(kept[t[0]], textOf(columns, values))
		}
		_ = found.Close()
		slices.Sort(kept[t[0]])
	}
	return kept
}

// rowsIn is the same of an archive's rows.
func rowsIn(described map[string]any) map[string][]string {
	tables := described["tables"].(map[string]any)
	kept := map[string][]string{}
	for _, t := range archive.Retrieved() {
		kept[t[0]] = []string{}
		for _, listed := range tables[t[0]].([]any) {
			var columns []string
			var values []any
			for column, value := range listed.(map[string]any) {
				columns, values = append(columns, column), append(values, value)
			}
			kept[t[0]] = append(kept[t[0]], textOf(columns, values))
		}
		slices.Sort(kept[t[0]])
	}
	return kept
}

// describedIn is the archive, its numbers kept as written.
func describedIn(t *testing.T, archived []byte) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(archived))
	decoder.UseNumber()
	var described map[string]any
	if err := decoder.Decode(&described); err != nil {
		t.Fatal(err)
	}
	return described
}

// redescribed is the archive as change makes it.
func redescribed(t *testing.T, archived []byte, change func(map[string]any)) []byte {
	t.Helper()
	described := describedIn(t, archived)
	change(described)
	written, _ := json.Marshal(described)
	return written
}

// rowsOfTable is the archive's rows of table.
func rowsOfTable(described map[string]any, table string) []any {
	return described["tables"].(map[string]any)[table].([]any)
}

// UC-073 AC-58.7: every table of the database is the project's own, kept, or shared with its reason, so none is left out of an archive unseen.
func TestAC58_7_EveryTableOfTheDatabaseIsTheProjectsKeptOrShared(t *testing.T) {
	a := testapi.New(t)
	found, err := a.Database.Read.Query("SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = found.Close() }()
	seen := 0
	for found.Next() {
		var name string
		if err := found.Scan(&name); err != nil {
			t.Fatal(err)
		}
		seen++
		if !strings.HasPrefix(name, "lk_") && !archive.Placed(name) {
			t.Errorf("%s is neither the project's own, kept, nor shared", name)
		}
	}
	if seen < 60 {
		t.Errorf("read %d tables", seen)
	}
}

// UC-073 AC-58.1, R15: the archive is one JSON file holding every row of the project's tables as stored; a bill or a PDF is its attachment's
// row, its file staying in the storage; taking it is a History line in the taker's name.
func TestAC58_1_AnArchiveHoldsEveryRowOfTheProjectAndNamesItsFilesAndWhoTookIt(t *testing.T) {
	a := loaded(t)
	answered := a.Send("GET", a.path()+"/archive/json", ``, "Authorization", "Bearer "+a.token)
	if answered.Code != 200 || answered.Header().Get("Content-Type") != "application/json" ||
		!strings.Contains(answered.Header().Get("Content-Disposition"), ".json") {
		t.Fatalf("archive: %d %v", answered.Code, answered.Header())
	}
	archived := answered.Body.Bytes()
	described := describedIn(t, archived)
	project, by := described["project"].(map[string]any), described["archivedBy"].(map[string]any)
	release, _ := a.Database.Release(context.Background())
	if described["format"] != "redix.archive" || described["version"] != json.Number("1") || described["release"] != json.Number(fmt.Sprint(release)) ||
		project["id"] != a.id || project["name"] != "مشروع الاختبار" || by["name"] != "محمد" || described["archivedAt"] != "2026-11-18T10:00:00Z" {
		t.Errorf("the archive: %v", described)
	}
	if tables := described["tables"].(map[string]any); len(tables) != archive.Archived() || len(tables) < 40 {
		t.Errorf("%d tables", len(tables))
	}
	if !slices.Equal(rowsIn(described)["entries"], a.rowsNow()["entries"]) || len(rowsIn(described)["entries"]) == 0 {
		t.Errorf("entries: %d in the archive", len(rowsIn(described)["entries"]))
	}
	if rows := rowsOfTable(described, "history"); len(rows) != a.lines()-1 {
		t.Errorf("History: %d lines archived of %d", len(rows), a.lines())
	}
	attachment := rowsOfTable(described, "attachments")[0].(map[string]any)
	if attachment["file_name"] != "العقد.pdf" || !strings.HasPrefix(attachment["storage_path"].(string), a.id+"/") || bytes.Contains(archived, []byte("%PDF-1.4")) {
		t.Errorf("the document: %v, its file inside the archive: %v", attachment, bytes.Contains(archived, []byte("%PDF-1.4")))
	}
	if got := a.Count("SELECT count(*) FROM history WHERE project_id = ? AND action = 'Archive' AND table_name = 'Projects'", a.id); got != 1 {
		t.Errorf("%d Archive lines", got)
	}
}

// UC-073 AC-58.9, AC-58.3, AC-58.4: archived, changed, retrieved, the project's own rows are the archive's again, while History, the issued
// report, the entry counter and the members stay as they are, and «سجل المشروع» says it was retrieved.
func TestAC58_9_RetrievedTheProjectIsItsArchiveAgainWhileHistoryReportsAndMembersStay(t *testing.T) {
	a := loaded(t)
	archived := a.taken()
	taken := a.rowsNow()
	counter := a.Count("SELECT last_entry_number FROM projects WHERE id = ?", a.id)
	reports := a.Count("SELECT count(*) FROM periodic_reports WHERE project_id = ?", a.id)
	if !slices.Equal(rowsIn(describedIn(t, archived))["entries"], taken["entries"]) {
		t.Fatal("the archive does not hold the project's entries")
	}

	a.Ask("POST", a.path()+"/categories", `{"name":"الحديد","isRevenue":false}`, a.token)
	_, listed := a.Ask("GET", a.path()+"/documents", ``, a.token)
	document := testapi.Field(listed.([]any)[0], "id").(string)
	a.Ask("DELETE", a.path()+"/documents/"+document, ``, a.token)
	a.keep("المخطط")
	member, _ := a.Person("أحمد")
	a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ReadProject')`, uuid.NewString(), a.id, member)
	if changed := a.rowsNow(); slices.Equal(changed["categories"], taken["categories"]) || slices.Equal(changed["documents"], taken["documents"]) {
		t.Fatal("the project did not change")
	}
	lines := a.lines()

	code, answer := a.retrieved(archived, false, a.token)
	if code != 200 {
		t.Fatalf("retrieve: %d %v", code, answer)
	}
	now := a.rowsNow()
	for _, table := range archive.Retrieved() {
		if !slices.Equal(now[table[0]], taken[table[0]]) {
			t.Errorf("%s: %d rows, the archive's %d", table[0], len(now[table[0]]), len(taken[table[0]]))
		}
	}
	after := answer["after"].(map[string]any)
	if answer["archivedAt"] != "2026-11-18T10:00:00Z" || after["entries"] != float64(len(taken["entries"])) || answer["now"] != nil {
		t.Errorf("the answer: %v", answer)
	}
	if a.lines() != lines+1 || a.Count("SELECT count(*) FROM history WHERE project_id = ? AND action = 'Retrieve'", a.id) != 1 {
		t.Errorf("History: %d lines, %d before", a.lines(), lines)
	}
	if a.Count("SELECT count(*) FROM project_permissions WHERE user_id = ?", member) != 1 {
		t.Error("the member added since the archive lost their access (R9)")
	}
	if a.Count("SELECT last_entry_number FROM projects WHERE id = ?", a.id) != counter || a.Count("SELECT count(*) FROM periodic_reports WHERE project_id = ?", a.id) != reports {
		t.Error("the entry counter or the issued report moved (R10, R11)")
	}
	_, history := a.Ask("GET", a.path()+"/history", ``, a.token)
	newest := history.([]any)[0]
	if testapi.Field(newest, "action") != "retrieved" || testapi.Field(newest, "about") != "2026-11-18T10:00:00Z" || testapi.Field(newest, "by") != "محمد" {
		t.Errorf("«سجل المشروع»'s newest line: %v", newest)
	}
	if code, _ := a.archived(a.id, a.token); code != 200 {
		t.Errorf("archived again: %d", code)
	}
}

// UC-073 AC-58.2: a preview says when and by whom the archive was taken and seven counts now and after, and changes nothing.
func TestAC58_2_APreviewCountsNowAndAfterAndChangesNothing(t *testing.T) {
	a := loaded(t)
	archived := a.taken()
	a.keep("المخطط")
	rows, lines := a.rowsNow(), a.lines()

	code, answer := a.retrieved(archived, true, a.token)
	now, after := answer["now"].(map[string]any), answer["after"].(map[string]any)
	if code != 200 || answer["archivedBy"] != "محمد" || answer["archivedAt"] != "2026-11-18T10:00:00Z" || len(now) != 6 || len(after) != 6 ||
		now["attachments"] != float64(2) || after["attachments"] != float64(1) || now["entries"] != after["entries"] || after["entries"] == float64(0) {
		t.Fatalf("preview: %d %v", code, answer)
	}
	a.unchanged(t, rows, lines)
}

// UC-073 AC-58.6, redix-api #193 D16: an archive taken before the release whose columns became the project's own is refused, since nothing of it is
// converted; one of that release is brought to the server's by its own migrations, and retrieves: its named tables and contracts, its sheets
// and every entry where it was (R28, R29).
func TestAC58_6_R193_D16_AnArchiveOfAReleaseBeforeColumnSetsIsRefusedAndOneSinceIsBroughtUpWithEveryTableAsItWas(t *testing.T) {
	a := loaded(t)
	ofRelease := func(release int) []byte {
		return redescribed(t, a.taken(), func(described map[string]any) { described["release"] = release })
	}
	taken := a.rowsNow()
	older, since := ofRelease(40), redescribed(t, a.taken(), beforeSheetTables)
	a.Ask("POST", a.path()+"/categories", `{"name":"الحديد","isRevenue":false}`, a.token)
	if code, answer := a.retrieved(older, false, a.token); code != 409 || answer["code"] != "archiveDoesNotFit" {
		t.Errorf("an archive of release 40: %d %v", code, answer)
	}
	if slices.Equal(a.rowsNow()["categories"], taken["categories"]) {
		t.Error("the refused archive replaced the categories")
	}
	if code, answer := a.retrieved(since, false, a.token); code != 200 {
		t.Fatalf("an archive of release 41: %d %v", code, answer)
	}
	brought := a.rowsNow()
	for table, rows := range taken {
		if !slices.Equal(brought[table], rows) {
			t.Errorf("%s: %q, want %q", table, brought[table], rows)
		}
	}
}

// beforeSheetTables makes described an archive of release 41, whose items had seven types and whose named tables and contracts were two lists,
// each item's column sets its own (redix-api #193 R21 to R23), and whose movement type was a list of the project's (R47).
func beforeSheetTables(described map[string]any) {
	tables := described["tables"].(map[string]any)
	described["release"] = 41
	kept := map[string]map[string]any{}
	was := func(table string) []any { rows, _ := tables[table].([]any); return rows }
	for _, table := range []string{"item_tables", "contracts"} {
		for _, kind := range was(table) {
			kept[table+testapi.Field(kind, "id").(string)] = kind.(map[string]any)
		}
	}
	added := map[string][]any{}
	add := func(table string, row map[string]any) { added[table] = append(added[table], row) }
	sets := map[string]bool{}
	setOf := func(table map[string]any, isContracts int) {
		if key := fmt.Sprint(table["item_id"], isContracts); !sets[key] {
			sets[key] = true
			add("item_column_sets", map[string]any{"item_id": table["item_id"], "is_contracts": isContracts, "set_id": table["set_id"]})
		}
	}
	for _, row := range was("item_tables") {
		table := row.(map[string]any)
		id := table["id"].(string)
		if contract, is := kept["contracts"+id]; is {
			contract["item_id"], contract["sort_order"] = table["item_id"], table["sort_order"]
			setOf(table, 1)
		} else {
			add("subgroups", map[string]any{"id": id, "item_id": table["item_id"], "name": table["name"], "sort_order": table["sort_order"]})
			setOf(table, 0)
		}
	}
	types := map[string]int{"0": 2, "1": 5}
	isRevenue := map[any]bool{}
	for _, row := range was("items") {
		item := row.(map[string]any)
		side := fmt.Sprint(item["type"])
		isRevenue[item["id"]], item["type"] = side == "1", types[side]
	}
	for _, row := range was("entry_tables") {
		entry, id := testapi.Field(row, "entry_id"), testapi.Field(row, "table_id").(string)
		if _, is := kept["contracts"+id]; is {
			add("contractor_payment_details", map[string]any{"entry_id": entry, "contract_id": id, "is_outside_contract": testapi.Field(row, "is_outside_contract")})
		} else if item := kept["item_tables"+id]["item_id"]; isRevenue[item] {
			add("revenue_details", map[string]any{"entry_id": entry, "item_id": item, "subgroup_id": id})
		} else {
			add("expense_details", map[string]any{"entry_id": entry, "item_id": item, "subgroup_id": id})
		}
	}
	list := map[string]any{"id": uuid.NewString(), "name": "نوع الحركة", "sort_order": 9}
	for _, row := range was("lists") {
		list["project_id"] = testapi.Field(row, "project_id")
	}
	tables["lists"] = append(was("lists"), list)
	for _, choice := range was("list_choices") {
		choice.(map[string]any)["sign"] = 0
	}
	for _, row := range was("set_columns") {
		if column := row.(map[string]any); fmt.Sprint(column["holds"]) == "13" {
			column["holds"] = 4
			added["column_lists"] = append(added["column_lists"], map[string]any{"column_id": column["id"], "list_id": list["id"]})
		}
	}
	added["column_lists"] = append(added["column_lists"], was("column_lists")...)
	for _, gone := range []string{"item_tables", "entry_tables", "unticked_tables"} {
		delete(tables, gone)
	}
	for table, rows := range added {
		tables[table] = rows
	}
}

// UC-073 AC-58.5, R12, R14: a file that is no archive, an archive of a newer release, or one naming what this server lacks is refused, and the
// project is as it was.
func TestAC58_5_AnArchiveThatCannotRetrieveIsRefusedAndNothingIsSaved(t *testing.T) {
	a := loaded(t)
	archived := a.taken()
	firstEntry := func(change func(map[string]any)) []byte {
		return redescribed(t, archived, func(d map[string]any) { change(rowsOfTable(d, "entries")[0].(map[string]any)) })
	}
	cases := []struct {
		name    string
		content []byte
		status  int
		code    string
	}{
		{"a file that is no JSON", []byte("not an archive"), 400, "notAnArchive"},
		{"JSON that is no archive", []byte(`{"name": "not an archive"}`), 400, "notAnArchive"},
		{"another format", redescribed(t, archived, func(d map[string]any) { d["format"] = "redix.project" }), 400, "notAnArchive"},
		{"a table no release holds", redescribed(t, archived, func(d map[string]any) { d["tables"].(map[string]any)["nonsense"] = []any{} }), 400, "notAnArchive"},
		{"a table every project shares", redescribed(t, archived, func(d map[string]any) { d["tables"].(map[string]any)["config_values"] = []any{} }), 400, "notAnArchive"},
		{"a column no release holds", firstEntry(func(entry map[string]any) { entry["nonsense"] = 1 }), 400, "notAnArchive"},
		{"text where a whole number goes", firstEntry(func(entry map[string]any) { entry["amount"] = "much" }), 400, "notAnArchive"},
		{"a fraction where a whole number goes", firstEntry(func(entry map[string]any) { entry["amount"] = 1.5 }), 400, "notAnArchive"},
		{"a number where text goes", firstEntry(func(entry map[string]any) { entry["description"] = 5 }), 400, "notAnArchive"},
		{"a value neither text nor a number", firstEntry(func(entry map[string]any) { entry["description"] = true }), 400, "notAnArchive"},
		{"text its column's check refuses", firstEntry(func(entry map[string]any) { entry["description"] = strings.Repeat("ط", 2001) }), 400, "notAnArchive"},
		{"a row of nothing", redescribed(t, archived, func(d map[string]any) {
			tables := d["tables"].(map[string]any)
			tables["units"] = append(tables["units"].([]any), map[string]any{})
		}), 400, "notAnArchive"},
		{"a newer release", redescribed(t, archived, func(d map[string]any) { d["release"] = 99 }), 400, "newerArchive"},
		{"a person the server lacks", firstEntry(func(entry map[string]any) { entry["created_by_user_id"] = uuid.NewString() }), 409, "archiveDoesNotFit"},
	}
	rows, lines := a.rowsNow(), a.lines()
	if answered := a.Send("POST", a.path()+"/retrieve", `{}`, "Authorization", "Bearer "+a.token); answered.Code != 400 {
		t.Errorf("no file: %d", answered.Code)
	}
	for _, c := range cases {
		code, answer := a.retrieved(c.content, false, a.token)
		if code != c.status || answer["code"] != c.code {
			t.Errorf("%s: %d %v, want %d %s", c.name, code, answer, c.status, c.code)
		}
	}
	a.unchanged(t, rows, lines)
}

// UC-073 R12: another project's archive is refused, naming that project.
func TestAC58_5_AnotherProjectsArchiveIsRefusedNamingIt(t *testing.T) {
	a := loaded(t)
	other := a.started("مشروع آخر")
	_, archived := a.archived(other, a.token)
	if code, answer := a.retrieved(archived, true, a.token); code != 409 || answer["code"] != "archiveOfAnotherProject" || answer["project"] != "مشروع آخر" {
		t.Errorf("another project's archive: %d %v", code, answer)
	}
}

// UC-073 R17: a finished project is archived, and its retrieve answers projectFinished.
func TestAC58_5_AFinishedProjectIsArchivedNeverRetrieved(t *testing.T) {
	a := loaded(t)
	if code, answer := a.Ask("POST", a.path()+"/close", ``, a.token); code != 200 {
		t.Fatalf("close: %d %v", code, answer)
	}
	archived := a.taken()
	if code, answer := a.retrieved(archived, true, a.token); code != 409 || answer["code"] != "projectFinished" {
		t.Errorf("retrieve in a finished project: %d %v", code, answer)
	}
}

// UC-073 AC-58.8: without «ملفات المشروع» neither the archive, the retrieve nor UC-071's load answers.
func TestAC58_8_WithoutManageProjectFilesNoRouteOfTheProjectsFilesAnswers(t *testing.T) {
	a := loaded(t)
	archived := a.taken()
	member, token := a.Person("أحمد")
	a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ReadProject'), (?, ?, ?, 'ManageProject')`,
		uuid.NewString(), a.id, member, uuid.NewString(), a.id, member)
	if code, _ := a.archived(a.id, token); code != 403 {
		t.Errorf("archive: %d", code)
	}
	if code, _ := a.retrieved(archived, true, token); code != 403 {
		t.Errorf("retrieve: %d", code)
	}
	if code, _ := a.AskWithFile(a.path()+"/project-file", "project.json", []byte(`{}`), token, nil); code != 403 {
		t.Errorf("load: %d", code)
	}
}

// lean is a project put straight into the database, holding one category and its manager's «ملفات المشروع» alone, so failing each call of its
// archive and its retrieve stays quick.
func lean(t *testing.T) *project {
	a := &project{API: testapi.New(t), t: t}
	manager, token := a.Person("محمد")
	a.token, a.id = token, uuid.Must(uuid.NewV7()).String()
	a.Exec(`INSERT INTO projects (id, name, start_date, status, rejection_reason, description, last_entry_number)
		VALUES (?, 'مشروع صغير', '2026-11-01', 0, '', '', 0)`, a.id)
	a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ManageProjectFiles')`, uuid.NewString(), a.id, manager)
	a.Exec(`INSERT INTO categories (id, project_id, name, sort_order, is_active) VALUES (?, ?, 'الأرض', 0, 1)`, uuid.NewString(), a.id)
	return a
}

// redix-api #141 D1: the database failing at any call of the archive, the preview or the retrieve answers 500, keeps no History line and leaves
// the project as it was.
func TestAFailingDatabaseAtAnyCallOfTheArchiveOrTheRetrieveAnswers500AndChangesNothing(t *testing.T) {
	a := lean(t)
	body, contentType := a.Form("archive.json", a.taken(), nil)
	rows := a.rowsNow()
	for _, ask := range [][2]string{{"GET", a.path() + "/archive/json"}, {"POST", a.path() + "/retrieve?preview=true"}, {"POST", a.path() + "/retrieve"}} {
		a.EachCallFails(ask[0], ask[1], body, "Content-Type", contentType, "Authorization", "Bearer "+a.token)
	}
	for _, table := range archive.Retrieved() {
		if !slices.Equal(a.rowsNow()[table[0]], rows[table[0]]) {
			t.Errorf("%s changed", table[0])
		}
	}
}
