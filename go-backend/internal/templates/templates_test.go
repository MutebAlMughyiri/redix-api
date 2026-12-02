// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package templates_test

import (
	"slices"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// world is a manager with an approved project, and an admin who approves projects.
type world struct {
	*testapi.API
	t              *testing.T
	token, project string
	admin          string
}

func newWorld(t *testing.T) world {
	a := testapi.New(t)
	token, project := a.ApprovedProject()
	adminID, admin := a.Person("admin-111")
	a.Exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), adminID)
	return world{API: a, t: t, token: token, project: project, admin: admin}
}

// saved saves the world's project as a template named name, and is the template's id.
func (w world) saved(name string) string {
	w.t.Helper()
	code, answer := w.AskEachCallFailing("POST", w.project+"/save-as-template", `{"name":"`+name+`"}`, w.token)
	if code != 201 {
		w.t.Fatalf("save as template: %d %v", code, answer)
	}
	return testapi.Field(answer, "id").(string)
}

// listed is the ids Templates lists for token's holder, in their order.
func (w world) listed(token string) []string {
	w.t.Helper()
	code, answer := w.AskEachCallFailing("GET", "/templates", ``, token)
	if code != 200 {
		w.t.Fatalf("templates: %d %v", code, answer)
	}
	var ids []string
	for _, row := range answer.([]any) {
		ids = append(ids, testapi.Field(row, "id").(string))
	}
	return ids
}

// projectsOf is the ids of the projects token's holder lists.
func (w world) projectsOf(token string) []string {
	w.t.Helper()
	_, answer := w.Ask("GET", "/projects", ``, token)
	var ids []string
	for _, row := range answer.([]any) {
		ids = append(ids, testapi.Field(row, "id").(string))
	}
	return ids
}

// redix-api #111 R2, R3, R12: a template saved from a project is its maker's alone - another manager, a person of the project's and the admin
// neither list it nor reach it - it never shows as a project, and it is unlinked: a category added to it leaves the project as it was.
func TestR111_R2_R3_R12_ASavedTemplateIsItsMakersAloneAndUnlinked(t *testing.T) {
	w := newWorld(t)
	template := w.saved("قالب A")
	if got := w.listed(w.token); !slices.Equal(got, []string{access.DefaultTemplate.String(), template}) {
		t.Errorf("the maker's templates: %v", got)
	}
	if slices.Contains(w.projectsOf(w.token), template) {
		t.Error("the template shows among the maker's projects")
	}
	_, other := w.Person("other-111")
	for _, token := range []string{other, w.admin} {
		if got := w.listed(token); !slices.Equal(got, []string{access.DefaultTemplate.String()}) {
			t.Errorf("another person's templates: %v", got)
		}
		if code, _ := w.Ask("GET", "/projects/"+template+"/categories", ``, token); code != 403 {
			t.Errorf("another person reads the template: %d", code)
		}
		for _, change := range [][2]string{{"PUT", `{"name":"x"}`}, {"DELETE", ``}} {
			if code, _ := w.Ask(change[0], "/templates/"+template, change[1], token); code != 404 {
				t.Errorf("%s by another person: %d", change[0], code)
			}
		}
	}
	before := w.Count("SELECT count(*) FROM categories WHERE project_id = ?", w.project[len("/projects/"):])
	if code, answer := w.Ask("POST", "/projects/"+template+"/categories", `{"name":"تصنيف القالب"}`, w.token); code != 201 {
		t.Fatalf("the maker shapes the template: %d %v", code, answer)
	}
	if after := w.Count("SELECT count(*) FROM categories WHERE project_id = ?", w.project[len("/projects/"):]); after != before {
		t.Errorf("a category added to the template reached the project: %d, was %d", after, before)
	}
}

// redix-api #111 R10: a template holds the project's tables and columns schema - its active categories, items, their tables, their columns and
// the default columns - and never its payment methods or suppliers (the owner, 1 Dec 2026).
func TestR111_R10_ATemplateHoldsTheTablesAndColumnsAlone(t *testing.T) {
	w := newWorld(t)
	project := w.project[len("/projects/"):]
	w.Exec(`INSERT INTO payment_methods (id, project_id, name, sort_order, is_active) VALUES (?, ?, 'نقدي', 0, 1)`, uuid.NewString(), project)
	template := w.saved("قالب A")
	for _, table := range []string{"categories", "default_columns"} {
		if got, want := w.Count("SELECT count(*) FROM "+table+" WHERE project_id = ?", template), w.Count("SELECT count(*) FROM "+table+" WHERE project_id = ?", project); got != want || got == 0 {
			t.Errorf("%s: the template holds %d, the project %d", table, got, want)
		}
	}
	items := "SELECT count(*) FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ?"
	if got, want := w.Count(items, template), w.Count(items, project); got != want || got == 0 {
		t.Errorf("items: the template holds %d, the project %d", got, want)
	}
	for _, table := range []string{"payment_methods", "suppliers"} {
		if got := w.Count("SELECT count(*) FROM "+table+" WHERE project_id = ?", template); got != 0 {
			t.Errorf("the template holds %d %s", got, table)
		}
	}
}

// redix-api #111 D1, R4, G7: a new project starts from the default template or one of its maker's own, and copies its tables alone: an earlier
// project and another maker's template are refused unknownSource, and the approved project holds the template's categories and no payment
// method.
func TestR111_D1_R4_ANewProjectStartsFromTheDefaultOrTheMakersTemplateOnly(t *testing.T) {
	w := newWorld(t)
	template := w.saved("قالب A")
	w.Ask("POST", "/projects/"+template+"/categories", `{"name":"تصنيف القالب"}`, w.token)
	_, other := w.Person("other-111")
	code, answer := w.Ask("POST", "/templates", `{"name":"قالب آخر"}`, other)
	if code != 201 {
		t.Fatalf("another maker's template: %d %v", code, answer)
	}
	theirs := testapi.Field(answer, "id").(string)
	for _, source := range []string{w.project[len("/projects/"):], theirs} {
		code, answer := w.Ask("POST", "/projects", `{"name":"مشروع C","startDate":"2026-12-01","units":[],"structureSourceId":"`+source+`"}`, w.token)
		if code != 400 || testapi.Field(answer, "code") != "unknownSource" {
			t.Errorf("starting from %s: %d %v", source, code, answer)
		}
	}
	code, answer = w.Ask("POST", "/projects", `{"name":"مشروع B","startDate":"2026-12-01","units":[],"structureSourceId":"`+template+`"}`, w.token)
	if code != 201 {
		t.Fatalf("starting from the maker's template: %d %v", code, answer)
	}
	started := testapi.Field(answer, "id").(string)
	if code, _ := w.Ask("POST", "/projects/"+started+"/approve", ``, w.admin); code != 200 {
		t.Fatalf("approve: %d", code)
	}
	if got := w.Count("SELECT count(*) FROM categories WHERE project_id = ? AND name = 'تصنيف القالب'", started); got != 1 {
		t.Errorf("the new project holds the template's category %d times", got)
	}
	if got := w.Count("SELECT count(*) FROM payment_methods WHERE project_id = ?", started); got != 0 {
		t.Errorf("the new project was given %d payment methods", got)
	}
	if got := w.Count("SELECT count(*) FROM project_structure_sources WHERE project_id = ?", started); got != 0 {
		t.Error("an approved project still keeps its choice of template")
	}
	code, answer = w.Ask("POST", "/projects", `{"name":"مشروع د","startDate":"2026-12-01","units":[],"structureSourceId":"`+access.DefaultTemplate.String()+`"}`, w.token)
	if code != 201 {
		t.Errorf("starting from the default template: %d %v", code, answer)
	}
}

// redix-api #111 R5, G6: a template is made from the default, renamed and deleted by its maker alone, a name refused invalidName or, when
// another of theirs has it, templateNameTaken; deleted, it is erased, its tables, columns, permissions and hidden project gone, and only its
// History lines stay: made, renamed and deleted (the owner, 2 Dec 2026).
func TestR111_R5_G6_ATemplateIsMadeRenamedAndDeletedByItsMaker(t *testing.T) {
	w := newWorld(t)
	code, answer := w.AskEachCallFailing("POST", "/templates", `{"name":"قالب B"}`, w.token)
	if code != 201 || testapi.Field(answer, "categories") == 0.0 {
		t.Fatalf("new template: %d %v", code, answer)
	}
	template := testapi.Field(answer, "id").(string)
	w.saved("قالب A")
	for _, refused := range []struct{ method, path, body, code string }{
		{"POST", "/templates", `{"name":"قالب B"}`, "templateNameTaken"},
		{"POST", "/templates", `{"name":" "}`, "invalidName"},
		{"PUT", "/templates/" + template, `{"name":"قالب A"}`, "templateNameTaken"},
	} {
		if _, answer := w.Ask(refused.method, refused.path, refused.body, w.token); testapi.Field(answer, "code") != refused.code {
			t.Errorf("%s %s %s: %v", refused.method, refused.path, refused.body, answer)
		}
	}
	if code, _ := w.AskEachCallFailing("PUT", "/templates/"+template, `{"name":"قالب الفلل"}`, w.token); code != 200 {
		t.Fatalf("rename: %d", code)
	}
	if got := w.Count("SELECT count(*) FROM projects WHERE id = ? AND name = 'قالب الفلل'", template); got != 1 {
		t.Error("the template kept its old name")
	}
	if code, _ := w.AskEachCallFailing("DELETE", "/templates/"+template, ``, w.token); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if slices.Contains(w.listed(w.token), template) {
		t.Error("a deleted template is still listed")
	}
	if code, _ := w.Ask("GET", "/projects/"+template+"/categories", ``, w.token); code != 403 {
		t.Errorf("its maker still reaches a deleted template: %d", code)
	}
	if code, _ := w.Ask("DELETE", "/templates/"+template, ``, w.token); code != 404 {
		t.Errorf("deleted twice: %d", code)
	}
	for _, table := range []string{"projects WHERE id", "templates WHERE project_id", "project_permissions WHERE project_id", "categories WHERE project_id",
		"default_columns WHERE project_id"} {
		if got := w.Count("SELECT count(*) FROM "+table+" = ?", template); got != 0 {
			t.Errorf("%s: %d rows left", table, got)
		}
	}
	if got := w.Count("SELECT count(*) FROM history WHERE project_id = ? AND table_name = 'Templates'", template); got != 3 {
		t.Errorf("the template's History lines: %d, want made, renamed and deleted", got)
	}
}

// redix-api #111 Q5, D6: the default template is everyone's to read and the admin's alone to shape, and no one's project list shows it.
func TestR111_Q5_D6_TheDefaultIsEveryonesToReadAndTheAdminsToShape(t *testing.T) {
	w := newWorld(t)
	_, person := w.Person("someone-111")
	defaultPath := "/projects/" + access.DefaultTemplate.String()
	if code, _ := w.Ask("GET", defaultPath+"/categories", ``, person); code != 200 {
		t.Errorf("someone reads the default: %d", code)
	}
	if code, _ := w.Ask("POST", defaultPath+"/categories", `{"name":"تصنيف"}`, person); code != 403 {
		t.Errorf("someone shapes the default: %d", code)
	}
	if code, answer := w.Ask("POST", defaultPath+"/categories", `{"name":"تصنيف المدير"}`, w.admin); code != 201 {
		t.Errorf("the admin shapes the default: %d %v", code, answer)
	}
	for _, token := range []string{person, w.admin, w.token} {
		if slices.Contains(w.projectsOf(token), access.DefaultTemplate.String()) {
			t.Error("the default template shows as a project")
		}
	}
}

// redix-api #111 D5: a template a registration waiting for the admin starts from is refused deletion, templateInUse; decided, the registration's
// choice is spent, and the template is deleted while the approved project keeps its tables.
func TestR111_D5_ATemplateAWaitingRegistrationStartsFromIsKept(t *testing.T) {
	w := newWorld(t)
	template := w.saved("قالب A")
	code, answer := w.AskEachCallFailing("POST", "/projects", `{"name":"مشروع B","startDate":"2026-12-01","units":[],"structureSourceId":"`+template+`"}`, w.token)
	if code != 201 {
		t.Fatalf("start: %d %v", code, answer)
	}
	started := testapi.Field(answer, "id").(string)
	if code, answer := w.AskEachCallFailing("DELETE", "/templates/"+template, ``, w.token); code != 409 || testapi.Field(answer, "code") != "templateInUse" {
		t.Errorf("deleted while waiting: %d %v", code, answer)
	}
	if code, _ := w.AskEachCallFailing("POST", "/projects/"+started+"/reject", `{"reason":"ناقص"}`, w.admin); code != 200 {
		t.Fatalf("reject: %d", code)
	}
	if code, answer := w.Ask("DELETE", "/templates/"+template, ``, w.token); code != 200 {
		t.Errorf("deleted once its registration was rejected: %d %v", code, answer)
	}
}
