// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

type api struct {
	*testapi.API
	t *testing.T
}

func newAPI(t *testing.T) api { return api{API: testapi.New(t), t: t} }

// person adds someone straight in the database, an admin when admin is true, and is them and a token of theirs.
func (a api) person(name string, admin bool) (uuid.UUID, string) {
	id := a.Reader(name, name+"@example.test")
	if admin {
		a.Exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), id)
	}
	return id, a.Token(id)
}

// started is a project the token's person starts, approved straight in the database when approved is true.
func (a api) started(token string, approved bool) string {
	a.t.Helper()
	code, answer := a.Ask("POST", "/projects", `{"name":"مشروع A","startDate":"2026-11-01","units":["أ","ب"],"partners":["شريك"]}`, token)
	if code != 201 {
		a.t.Fatalf("start: %d %v", code, answer)
	}
	id := testapi.Field(answer, "id").(string)
	if approved {
		a.Exec("UPDATE projects SET status = 0 WHERE id = ?", id)
	}
	return id
}

func TestUC004_StartingAProjectMakesItsStarterItsManagerWaitingForTheAdmin(t *testing.T) {
	a := newAPI(t)
	starter, token := a.person("starter", false)
	answered := a.Send("POST", "/projects", `{"name":" مشروع A ","startDate":"2026-11-01","units":[" أ ","ب"],"description":" وصف ","partners":["شريك"]}`,
		"Authorization", "Bearer "+token)
	if answered.Code != 201 || !strings.HasPrefix(answered.Header().Get("Location"), "/projects/") {
		t.Fatalf("%d %s", answered.Code, answered.Body)
	}
	body := answered.Body.String()
	for _, want := range []string{`"name":"مشروع A"`, `"status":"pendingApproval"`, `"description":"وصف"`, `"permissions":[]`, `"name":"أ"`} {
		if !strings.Contains(body, want) {
			t.Errorf("%s not in %s", want, body)
		}
	}
	if got := a.Count("SELECT count(*) FROM project_permissions WHERE user_id = ?", starter); got != 17 {
		t.Errorf("the starter holds %d permissions, want 17, SeeProjectHistory and ManageProjectFiles among them and no capital permission, retired (UC-069 D7, redix-api #130 D8, #184)", got)
	}
	if got := a.Count("SELECT count(*) FROM partners"); got != 1 {
		t.Errorf("partners: %d", got)
	}
}

func TestUC004_AProjectIsRefusedForEachReason(t *testing.T) {
	a := newAPI(t)
	_, token := a.person("starter", false)
	for body, want := range map[string]string{
		`{"name":"` + strings.Repeat("ن", 101) + `","startDate":"2026-11-01","units":[]}`:                          "invalidName",
		`{"name":"","startDate":"2026-11-01","units":[]}`:                                                          "invalidName",
		`{"name":"مشروع A","startDate":"2026-11-01","units":["أ"," أ "]}`:                                          "unitNameTaken",
		`{"name":"مشروع A","startDate":"2026-11-01","units":[""]}`:                                                 "invalidName",
		`{"name":"مشروع A","startDate":"2026-11-01","units":[],"partners":[""]}`:                                   "invalidName",
		`{"name":"مشروع A","startDate":"2026-11-01","units":[],"description":"` + strings.Repeat("و", 2001) + `"}`: "invalidDescription",
	} {
		if code, answer := a.Ask("POST", "/projects", body, token); code != 400 || testapi.Field(answer, "code") != want {
			t.Errorf("%.60s: %d %v, want %s", body, code, answer, want)
		}
	}
	for _, missing := range []string{`{"name":"مشروع A","startDate":"2026-11-01"}`, `{"name":"مشروع A","units":[]}`, `{"startDate":"2026-11-01","units":[]}`,
		`{"name":null,"startDate":"2026-11-01","units":[]}`} {
		if code, answer := a.Ask("POST", "/projects", missing, token); code != 400 {
			t.Errorf("%s: %d %v", missing, code, answer)
		}
	}
	if got := a.Count("SELECT count(*) FROM projects"); got != 0 {
		t.Errorf("%d projects saved", got)
	}
}

// UC-066 AC-52.1, redix-api #190 R15, R19: someone new signs in by a code to their email, which makes their account, and registers a project, which the
// admin sees waiting with whoever asked; with no session nobody registers one.
func TestUC066_R190_R15_ANewcomerSignsInRegistersAProjectAndTheAdminSeesItWaiting(t *testing.T) {
	a := newAPI(t)
	token := testapi.Field(a.SignIn("b@example.test"), "accessToken").(string)
	if code, _ := a.Ask("PUT", "/me", `{"displayName":"B","mobile":"0500000000"}`, token); code != 204 {
		t.Fatalf("their name and mobile: %d", code)
	}
	code, answer := a.AskEachCallFailing("POST", "/projects", `{"name":"مشروع","startDate":"2026-11-05","units":["أ"]}`, token)
	if code != 201 || testapi.Field(answer, "status") != "pendingApproval" {
		t.Fatalf("%d %v", code, answer)
	}
	for path, want := range map[string]int{"/projects": 401, "/projects/register": 405} {
		if code, _ := a.Ask("POST", path, `{"name":"مشروع","startDate":"2026-11-05","units":[]}`, ""); code != want {
			t.Errorf("%s with no session: %d", path, code)
		}
	}
	_, admin := a.person("admin", true)
	_, waiting := a.Ask("GET", "/projects/registered", "", admin)
	listed := waiting.([]any)
	if len(listed) != 1 || testapi.Field(listed[0], "managerName") != "B" ||
		testapi.Field(listed[0], "managerEmail") != "b@example.test" || testapi.Field(listed[0], "managerMobile") != "0500000000" {
		t.Errorf("%v", waiting)
	}
	_, someone := a.person("someone", false)
	if code, _ := a.Ask("GET", "/projects/registered", "", someone); code != 403 {
		t.Errorf("someone not the admin: %d", code)
	}
}

func TestUC004_TheListHoldsWhatTheyMayReadAndWhatTheyStarted(t *testing.T) {
	a := newAPI(t)
	_, token := a.person("starter", false)
	pending := a.started(token, false)
	approved := a.started(token, true)
	_, answer := a.Ask("GET", "/projects", "", token)
	listed := answer.([]any)
	if len(listed) != 2 || testapi.Field(listed[0], "id") != approved || testapi.Field(listed[1], "id") != pending {
		t.Fatalf("the active first: %v", answer)
	}
	if permissions := testapi.Field(listed[0], "permissions").([]any); len(permissions) != 17 {
		t.Errorf("in the approved project: %v", permissions)
	}
	_, other := a.person("other", false)
	if _, answer := a.Ask("GET", "/projects", "", other); len(answer.([]any)) != 0 {
		t.Errorf("someone in neither: %v", answer)
	}
}

// structureOf counts what project holds of each part of a structure, and its general cash supplier.
func (a api) structureOf(project string) map[string]int {
	items, sets := "SELECT id FROM items WHERE project_id = ?", "SELECT id FROM column_sets WHERE project_id = ?"
	return map[string]int{
		"categories":      a.Count("SELECT count(*) FROM categories WHERE project_id = ?", project),
		"items":           a.Count("SELECT count(*) FROM ("+items+")", project),
		"subgroups":       a.Count("SELECT count(*) FROM subgroups WHERE item_id IN ("+items+")", project),
		"column sets":     a.Count("SELECT count(*) FROM ("+sets+")", project),
		"columns":         a.Count("SELECT count(*) FROM set_columns WHERE set_id IN ("+sets+")", project),
		"lists":           a.Count("SELECT count(*) FROM lists WHERE project_id = ?", project),
		"payment methods": a.Count("SELECT count(*) FROM payment_methods WHERE project_id = ?", project),
		"general cash":    a.Count("SELECT count(*) FROM suppliers WHERE project_id = ? AND is_general_cash = 1 AND name = 'مورد نقدي عام'", project),
	}
}

// startsWith is what a new project holds (redix-api #193 R12): its capital item, with the column set and the list it asks a movement with, and its
// general cash supplier.
var startsWith = map[string]int{"categories": 0, "items": 1, "subgroups": 1, "column sets": 1, "columns": 6, "lists": 1, "payment methods": 0, "general cash": 1}

func TestBR34_ApprovingAddsTheGeneralCashSupplierTellsTheManagerAndOpensThePermissions(t *testing.T) {
	a := newAPI(t)
	starter, token := a.person("starter", false)
	adminID, admin := a.person("admin", true)
	project := a.started(token, false)
	_, someone := a.person("someone", false)
	if code, _ := a.Ask("POST", "/projects/"+project+"/approve", ``, someone); code != 403 {
		t.Errorf("someone not the admin: %d", code)
	}
	if code, _ := a.Ask("POST", "/projects/"+uuid.NewString()+"/approve", ``, admin); code != 404 {
		t.Errorf("no such project: %d", code)
	}
	answered := a.Send("POST", "/projects/"+project+"/approve", ``, "Authorization", "Bearer "+admin)
	if answered.Code != 200 || answered.Body.Len() != 0 {
		t.Fatalf("approve: %d %s", answered.Code, answered.Body)
	}
	if got := a.structureOf(project); fmt.Sprint(got) != fmt.Sprint(startsWith) {
		t.Errorf("approved, it holds %v, want %v", got, startsWith)
	}
	if got := a.Count("SELECT count(*) FROM suppliers WHERE project_id = ? AND created_by_user_id = ?", project, adminID); got != 1 {
		t.Errorf("the general cash supplier is not in the admin's name")
	}
	if got := a.Count("SELECT count(*) FROM notifications WHERE user_id = ? AND project_id = ? AND kind = 3 AND is_read = 0", starter, project); got != 1 {
		t.Errorf("the manager was told %d times", got)
	}
	_, listed := a.Ask("GET", "/projects", "", token)
	if testapi.Field(listed.([]any)[0], "status") != "active" || len(testapi.Field(listed.([]any)[0], "permissions").([]any)) != 17 {
		t.Errorf("after approval: %v", listed)
	}
	if code, answer := a.Ask("POST", "/projects/"+project+"/approve", ``, admin); code != 409 || testapi.Field(answer, "code") != "notPending" {
		t.Errorf("approved twice: %d %v", code, answer)
	}
}

// UC-012, redix-api #193 R12, R14: a project holds its capital item alone from its registration, whatever other projects hold - a registration names
// no project to copy -; only its approval adds its general cash supplier.
func TestUC012_R193_R12_R14_AProjectHoldsItsCapitalItemAloneFromItsRegistration(t *testing.T) {
	a := newAPI(t)
	_, token := a.person("starter", false)
	_, admin := a.person("admin", true)
	waits := maps.Clone(startsWith)
	waits["general cash"] = 0
	rejected := a.started(token, false)
	if got := a.structureOf(rejected); fmt.Sprint(got) != fmt.Sprint(waits) {
		t.Errorf("waiting: %v", got)
	}
	if code, answer := a.Ask("POST", "/projects/"+rejected+"/reject", `{"reason":"مكرر"}`, admin); code != 200 || fmt.Sprint(a.structureOf(rejected)) != fmt.Sprint(waits) {
		t.Errorf("rejected: %d %v, %v", code, answer, a.structureOf(rejected))
	}
	source := a.started(token, true)
	a.ImportTables(token, "/projects/"+source)
	code, answer := a.Ask("POST", "/projects", `{"name":"مشروع B","startDate":"2026-11-10","units":[],"structureSourceId":"`+source+`"}`, token)
	if code != 201 {
		t.Fatalf("register: %d %v", code, answer)
	}
	second := testapi.Field(answer, "id").(string)
	if code, answer := a.Ask("POST", "/projects/"+second+"/approve", ``, admin); code != 200 || fmt.Sprint(a.structureOf(second)) != fmt.Sprint(startsWith) {
		t.Errorf("approved: %d %v, %v", code, answer, a.structureOf(second))
	}
}

func TestAC52_2_TheAdminRejectsAProjectSayingWhy(t *testing.T) {
	a := newAPI(t)
	starter, token := a.person("starter", false)
	_, admin := a.person("admin", true)
	project := a.started(token, false)
	for reason, want := range map[string]string{`"  "`: "reasonRequired", `"` + strings.Repeat("س", 501) + `"`: "invalidReason"} {
		if code, answer := a.Ask("POST", "/projects/"+project+"/reject", `{"reason":`+reason+`}`, admin); code != 400 || testapi.Field(answer, "code") != want {
			t.Errorf("redix-api #107 R4, reason %.20s: %d %v, want %s", reason, code, answer, want)
		}
	}
	if code, _ := a.Ask("POST", "/projects/"+project+"/reject", `{}`, admin); code != 400 {
		t.Errorf("no reason: %d", code)
	}
	if code, _ := a.Ask("POST", "/projects/"+project+"/reject", `{"reason":" ليس مشروعا عقاريا "}`, admin); code != 200 {
		t.Fatalf("reject: %d", code)
	}
	_, listed := a.Ask("GET", "/projects", "", token)
	if testapi.Field(listed.([]any)[0], "status") != "rejected" || testapi.Field(listed.([]any)[0], "rejectionReason") != "ليس مشروعا عقاريا" {
		t.Errorf("after rejection: %v", listed)
	}
	if got := a.Count("SELECT count(*) FROM notifications WHERE user_id = ? AND kind = 4", starter); got != 1 {
		t.Errorf("the manager was told %d times", got)
	}
	if got := a.structureOf(project)["general cash"]; got != 0 {
		t.Errorf("a rejected project got %d general cash suppliers", got)
	}
	if code, answer := a.Ask("POST", "/projects/"+project+"/reject", `{"reason":"مرة ثانية"}`, admin); code != 409 || testapi.Field(answer, "code") != "notPending" {
		t.Errorf("rejected twice: %d %v", code, answer)
	}
}

// Findings row 294: the partners a new project declares are added with their Create line, as partners.Add records one, so the partner history
// shows when every partner was added; the registration's request stays one line of the project history.
func TestUC066_D294_ARegisteredProjectsPartnersEachHaveTheirCreateLine(t *testing.T) {
	a := newAPI(t)
	_, token := a.person("starter", false)
	code, answer := a.Ask("POST", "/projects", `{"name":"مشروع","startDate":"2026-11-05","units":["أ"],"partners":["شريك أ","شريك ب"]}`, token)
	if code != 201 {
		t.Fatalf("%d %v", code, answer)
	}
	project := testapi.Field(answer, "id").(string)
	if got := a.Count("SELECT count(*) FROM history WHERE project_id = ? AND table_name = 'Partners' AND action = 'Create'", project); got != 2 {
		t.Errorf("the declared partners have %d Create lines, want 2", got)
	}
	if got := a.Count("SELECT count(DISTINCT trace_id) FROM history WHERE project_id = ?", project); got != 1 {
		t.Errorf("the registration wrote %d requests' lines, want one", got)
	}
}
