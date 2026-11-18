// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// project is an approved project of the API's own, its starter signed in, holding the accounts the sample file names.
type project struct {
	*testapi.API
	t           *testing.T
	token, path string
	admin       string
}

// person is a user called name, in no project yet, and a token of theirs.
func (a *project) person(name string) (uuid.UUID, string) {
	id := uuid.Must(uuid.NewV7())
	a.Exec(`INSERT INTO users (id, username, display_name, mobile, password_hash, must_change_password, failed_sign_ins, locked_until, created_at, email)
		VALUES (?, ?, ?, '', ?, 0, 0, '1900-01-01T00:00:00.0000000Z', '2026-11-01T10:00:00.0000000Z', '')`, id, id.String(), name, credentials.Hash("Patrol-chosen-2"))
	return id, a.Token(id, false)
}

// another is a new approved project on the same API, started by the same manager, holding the sample file's account.
func (a *project) another(name string) string {
	_, answer := a.Ask("POST", "/projects", `{"name":"`+name+`","startDate":"2026-11-01","units":[]}`, a.token)
	path := "/projects/" + testapi.Field(answer, "id").(string)
	a.Ask("POST", path+"/approve", ``, a.admin)
	a.Ask("POST", path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, a.token)
	return path
}

func approved(t *testing.T) *project {
	a := &project{API: testapi.New(t), t: t}
	a.Clock.Set(time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC))
	_, manageToken := a.person("محمد")
	adminID, adminToken := a.person("admin")
	a.Exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), adminID)
	a.token, a.admin = manageToken, adminToken
	a.path = a.another("غصون 6")
	return a
}

// sent asks path with content as the form's file, as the app sends a project file, and is the status and the answer.
func (a *project) sent(path string, content []byte, token string) (int, map[string]any) {
	a.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "project.json")
	part.Write(content)
	form.Close()
	answered := a.Send("POST", path, body.String(), "Content-Type", form.FormDataContentType(), "Authorization", "Bearer "+token)
	var answer map[string]any
	json.Unmarshal(answered.Body.Bytes(), &answer)
	return answered.Code, answer
}

// exported is the project file of path's project, part project or settings, as token's holder takes it.
func (a *project) exported(path, part, token string) (int, []byte) {
	a.t.Helper()
	answered := a.Send("GET", path+"/project-file/json?part="+part, ``, "Authorization", "Bearer "+token)
	return answered.Code, answered.Body.Bytes()
}

func (a *project) summary(path string) [3]string {
	a.t.Helper()
	_, answer := a.Ask("GET", path+"/summary", ``, a.token)
	return [3]string{fmt.Sprint(testapi.Field(answer, "revenue")), fmt.Sprint(testapi.Field(answer, "expenses")), fmt.Sprint(testapi.Field(answer, "surplus"))}
}

func sample(t *testing.T) []byte {
	content, err := os.ReadFile("testdata/full.json")
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// filed is the file of path's project as a map, to read what it holds.
func filed(t *testing.T, content []byte) map[string]any {
	t.Helper()
	var read map[string]any
	if err := json.Unmarshal(content, &read); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, content)
	}
	return read
}

// tablesOf is every table of the file as category/item/table, and how many rows it holds.
func tablesOf(read map[string]any) map[string]int {
	tables := map[string]int{}
	for _, category := range read["categories"].([]any) {
		c := category.(map[string]any)
		for _, item := range c["items"].([]any) {
			i := item.(map[string]any)
			for _, table := range i["tables"].([]any) {
				t := table.(map[string]any)
				tables[c["name"].(string)+"/"+i["name"].(string)+"/"+t["name"].(string)] = len(t["rows"].([]any))
			}
		}
	}
	return tables
}

// redix-api #130 R1, R2, R10, R12, R13: the whole project is a file of every table and approved entry, with no report and no file in a row, and
// loaded into an empty project with the same accounts it gives the same summary.
func TestR10_AProjectsFileLoadsBackIntoAnEmptyProjectWithTheSameSummary(t *testing.T) {
	a := approved(t)
	if code, answer := a.sent(a.path+"/project-file", sample(t), a.token); code != 200 {
		t.Fatalf("the sample file: %d %v", code, answer)
	}
	code, content := a.exported(a.path, "project", a.token)
	if code != 200 {
		t.Fatalf("export: %d %s", code, content)
	}
	read := filed(t, content)
	if read["format"] != "redix.project" || read["version"] != 1.0 || read["project"] != "غصون 6" || testapi.Field(read["report"], "number") != 0.0 {
		t.Errorf("the file's head: %v %v %v %v", read["format"], read["version"], read["project"], read["report"])
	}
	if strings.Contains(string(content), "فتح المرفق") {
		t.Errorf("a file named in a row")
	}
	empty := a.another("غصون 7")
	if code, answer := a.sent(empty+"/project-file", content, a.token); code != 200 {
		t.Fatalf("the exported file into an empty project: %d %v", code, answer)
	}
	if was, is := a.summary(a.path), a.summary(empty); was != is {
		t.Errorf("summary %v, loaded back %v", was, is)
	}
	_, again := a.exported(empty, "project", a.token)
	before, after := tablesOf(read), tablesOf(filed(t, again))
	for table, rows := range before {
		if after[table] != rows {
			t.Errorf("%s: %d rows, loaded back %d", table, rows, after[table])
		}
	}
}

// redix-api #115 R3, R5, D7: the settings are the structure, the default columns, the methods and the suppliers, and no row, account, contract,
// partner or account name.
func TestR5_TheSettingsHoldTheStructureAndNoBooks(t *testing.T) {
	a := approved(t)
	a.sent(a.path+"/project-file", sample(t), a.token)
	a.Ask("POST", a.path+"/default-columns/purchases", `{"name":"المقاس","dataType":"text","isRequired":false,"showInReports":true,"choices":[],"applyToAllItems":false}`, a.token)
	code, content := a.exported(a.path, "settings", a.token)
	if code != 200 {
		t.Fatalf("export: %d %s", code, content)
	}
	read := filed(t, content)
	for table, rows := range tablesOf(read) {
		if rows > 0 || strings.Contains(table, "دفعات ") || strings.Contains(table, "شريك") {
			t.Errorf("a settings table with its books: %s, %d rows", table, rows)
		}
	}
	if len(read["accounts"].([]any)) != 0 || strings.Contains(string(content), "حساب المؤسسة") {
		t.Errorf("an account in the settings")
	}
	if !strings.Contains(string(content), "شركة النخيل") || !strings.Contains(string(content), "شبكة") {
		t.Errorf("the suppliers and the methods are missing")
	}
	if !strings.Contains(string(content), `"defaultColumns"`) || !strings.Contains(string(content), "المقاس") {
		t.Errorf("the default columns are missing")
	}
}

// redix-api #114 R4, R6, R15, R16: a settings file loads into a project holding entries, adding only what it lacks, a person's column under the
// file's key and the default columns among them; what is there is listed and left; loaded again it adds nothing. A whole file still needs a
// project with no entry.
func TestR6_ASettingsFileAddsOnlyWhatAProjectWithEntriesLacks(t *testing.T) {
	a := approved(t)
	a.sent(a.path+"/project-file", sample(t), a.token)
	itemID := ""
	if err := a.Database.Read.QueryRow("SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.name = 'بند الاختبار'",
		strings.TrimPrefix(a.path, "/projects/")).Scan(&itemID); err != nil {
		t.Fatal(err)
	}
	a.Ask("POST", a.path+"/items/"+itemID+"/columns", `{"name":"اللون","dataType":"list","isRequired":false,"showInReports":true,"choices":[{"name":"أحمر"},{"name":"أزرق"}]}`, a.token)
	a.Ask("POST", a.path+"/default-columns/purchases", `{"name":"المقاس","dataType":"text","isRequired":false,"showInReports":true,"choices":[],"applyToAllItems":false}`, a.token)
	_, settings := a.exported(a.path, "settings", a.token)
	_, whole := a.exported(a.path, "project", a.token)

	other := a.another("برج الياسمين")
	a.sent(other+"/project-file", sample(t), a.token)
	if code, answer := a.sent(other+"/project-file", whole, a.token); code != 409 || answer["code"] != "projectHasEntries" {
		t.Errorf("a whole file into a project with entries: %d %v", code, answer)
	}
	code, answer := a.sent(other+"/project-file", settings, a.token)
	if code != 200 {
		t.Fatalf("settings into a project with entries: %d %v", code, answer)
	}
	adds := answer["adds"].(map[string]any)
	if adds["columns"] != 1.0 || adds["defaultColumns"] != 1.0 || adds["entries"] != 0.0 || adds["categories"] != 0.0 {
		t.Errorf("what it added: %v", adds)
	}
	if !slices.ContainsFunc(answer["skips"].([]any), func(one any) bool { return testapi.Field(one, "name") == "التشطيب" }) {
		t.Errorf("a category there already is not listed: %v", answer["skips"])
	}
	var key string
	if err := a.Database.Read.QueryRow("SELECT key FROM item_columns WHERE name = 'اللون' AND item_id IN (SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ?)",
		strings.TrimPrefix(other, "/projects/")).Scan(&key); err != nil || !strings.HasPrefix(key, "custom.") || !strings.Contains(string(settings), key) {
		t.Errorf("the column's key %q, the file's: %v", key, err)
	}
	_, again := a.sent(other+"/project-file", settings, a.token)
	for part, added := range again["adds"].(map[string]any) {
		if added != 0.0 {
			t.Errorf("loaded again it adds %v %s", added, part)
		}
	}
}

// redix-api #114 R7, R14, D6: the preview answers what the load would add and saves nothing.
func TestR14_APreviewSavesNothing(t *testing.T) {
	a := approved(t)
	a.sent(a.path+"/project-file", sample(t), a.token)
	_, settings := a.exported(a.path, "settings", a.token)
	other := a.another("برج الياسمين")
	countOf := func() int {
		return a.Count("SELECT (SELECT count(*) FROM categories) + (SELECT count(*) FROM items) + (SELECT count(*) FROM subgroups) + (SELECT count(*) FROM suppliers) + (SELECT count(*) FROM history)")
	}
	before := countOf()
	code, answer := a.sent(other+"/project-file?preview=true", settings, a.token)
	if code != 200 || answer["adds"].(map[string]any)["categories"] == 0.0 {
		t.Errorf("the preview: %d %v", code, answer)
	}
	if after := countOf(); after != before {
		t.Errorf("the preview saved: %d rows before, %d after", before, after)
	}
	refused, err := os.ReadFile("testdata/rows-refused.json")
	if err != nil {
		t.Fatal(err)
	}
	empty := a.another("غصون 8")
	before = countOf()
	if code, answer := a.sent(empty+"/project-file?preview=true", refused, a.token); code != 400 || answer["code"] != "rowsRefused" {
		t.Errorf("a preview the load refuses: %d %v", code, answer)
	}
	if after := countOf(); after != before {
		t.Errorf("a refused preview saved: %d rows before, %d after", before, after)
	}
}

// redix-api #130 R9, D2: the file needs ManageProjectFiles, to take it and to load it; a part that is neither is invalidPart.
func TestR9_AProjectsFileNeedsManageProjectFiles(t *testing.T) {
	a := approved(t)
	reader, readerToken := a.person("قارئ")
	a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ReadProject'), (?, ?, ?, 'ManageProject')`,
		uuid.NewString(), strings.TrimPrefix(a.path, "/projects/"), reader, uuid.NewString(), strings.TrimPrefix(a.path, "/projects/"), reader)
	if code, _ := a.exported(a.path, "project", readerToken); code != 403 {
		t.Errorf("export without the permission: %d", code)
	}
	if code, _ := a.sent(a.path+"/project-file", sample(t), readerToken); code != 403 {
		t.Errorf("load without the permission: %d", code)
	}
	if code, content := a.exported(a.path, "everything", a.token); code != 400 || !strings.Contains(string(content), "invalidPart") {
		t.Errorf("another part: %d %s", code, content)
	}
}

// redix-api #130 R11: the capital shows only the partners the exporter sees (BR-31).
func TestR11_AFilesCapitalHoldsOnlyThePartnersItsExporterSees(t *testing.T) {
	a := approved(t)
	a.sent(a.path+"/project-file", sample(t), a.token)
	a.Ask("POST", a.path+"/partners", `{"name":"زيد"}`, a.token)
	var chosen string
	if err := a.Database.Read.QueryRow("SELECT id FROM partners WHERE name = 'زيد'").Scan(&chosen); err != nil {
		t.Fatal(err)
	}
	viewer, viewerToken := a.person("سارة")
	projectID := strings.TrimPrefix(a.path, "/projects/")
	for _, permission := range []string{"ReadProject", "SeeChosenCapital", "ManageProjectFiles"} {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), projectID, viewer, permission)
	}
	a.Exec(`INSERT INTO chosen_partners (id, project_id, user_id, partner_id) VALUES (?, ?, ?, ?)`, uuid.NewString(), projectID, viewer, chosen)
	code, content := a.exported(a.path, "project", viewerToken)
	if code != 200 {
		t.Fatalf("export: %d %s", code, content)
	}
	tables := tablesOf(filed(t, content))
	if _, sees := tables["رأس المال/رأس المال/زيد"]; !sees {
		t.Errorf("the partner in sight is missing: %v", tables)
	}
	if _, leaks := tables["رأس المال/رأس المال/شريك الاختبار"]; leaks {
		t.Errorf("a partner out of sight is in the file")
	}
}
