// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users_test

import (
	"context"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/google/uuid"
)

// fieldWork is what a site engineer holds in a project, as the .NET tests gave them.
var fieldWork = []access.Permission{access.ReadProject, access.AddSupplier, access.RecordEntries, access.DeleteEntries, access.AttachFiles, access.SeeReports}

// membership is the one project of a user answer: its permissions and whether they are inactive there.
func (a api) membership(answer any) map[string]any {
	a.t.Helper()
	projects, _ := field(answer, "projects").([]any)
	if len(projects) != 1 {
		a.t.Fatalf("one project: %v", answer)
	}
	return projects[0].(map[string]any)
}

// projectsOf is userID's project list, each by its id.
func (a api) projectsOf(userID uuid.UUID) map[string]map[string]any {
	a.t.Helper()
	_, answer := a.ask("GET", "/projects", ``, a.as(userID))
	listed := map[string]map[string]any{}
	for _, row := range answer.([]any) {
		listed[field(row, "id").(string)] = row.(map[string]any)
	}
	return listed
}

// alsoIn gives userID Read project in projectID too.
func (a api) alsoIn(userID, projectID uuid.UUID) {
	a.exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ReadProject')`, uuid.NewString(), projectID, userID)
}

// #126 R1, D1, R7, R9, AC-21.1: a manager makes someone inactive in the project and active again; they keep every permission they hold, a user
// answer says inactive for the project and nothing for the whole login, and each change is a History line by the manager.
func TestR1_D1_R7_R9_AManagerMakesSomeoneInactiveAndActiveAgainAndTheyKeepWhatTheyHold(t *testing.T) {
	a := newAPI(t)
	path := a.users() + "/" + a.person("b", "B", project, fieldWork...).String()
	for _, step := range []struct {
		action   string
		inactive bool
	}{{"disable", true}, {"enable", false}} {
		code, answer := a.AskEachCallFailing("POST", path+"/"+step.action, ``, a.as(a.manager))
		if held := a.membership(answer); code != 200 || held["isInactive"] != step.inactive || len(held["permissions"].([]any)) != len(fieldWork) ||
			field(answer, "isInactive") != nil {
			t.Errorf("%s: %d %v", step.action, code, answer)
		}
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'InactiveMembers' AND user_id = ? AND action IN ('Disable', 'Enable')`, a.manager); got != 2 {
		t.Errorf("History lines by the manager: %d", got)
	}
}

// #126, findings row 190: making someone inactive or active again however many times answers as saved each time and changes nothing more: one
// row while inactive, none once active, one History line each way; the database itself refuses a second row.
func TestR126_Row190_DoingItAgainChangesNothing(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, fieldWork...)
	for _, step := range []struct {
		action string
		rows   int
	}{{"disable", 1}, {"enable", 0}} {
		for range 4 {
			if code, answer := a.ask("POST", a.users()+"/"+person.String()+"/"+step.action, ``, a.as(a.manager)); code != 200 {
				t.Fatalf("%s: %d %v", step.action, code, answer)
			}
		}
		if got := a.Count("SELECT count(*) FROM inactive_members WHERE user_id = ?", person); got != step.rows {
			t.Errorf("after %s: %d rows", step.action, got)
		}
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'InactiveMembers'`); got != 2 {
		t.Errorf("History lines: %d", got)
	}
	a.exec(`INSERT INTO inactive_members (id, project_id, user_id) VALUES (?, ?, ?)`, uuid.NewString(), project, person)
	if err := a.Database.Exec(context.Background(), `INSERT INTO inactive_members (id, project_id, user_id) VALUES (?, ?, ?)`, uuid.NewString(), project, person); err == nil {
		t.Error("the database kept a second row")
	}
}

// #126 R2, D2: the project list keeps a project someone is inactive in, saying so and holding nothing, beside one they work in; taken out of it,
// they no longer see it.
func TestR2_D2_TheProjectListKeepsAProjectSomeoneIsInactiveInHoldingNothingUntilTheyAreTakenOut(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, fieldWork...)
	a.alsoIn(person, other)
	a.ask("POST", a.users()+"/"+person.String()+"/disable", ``, a.as(a.manager))
	listed := a.projectsOf(person)
	if got := listed[project.String()]; got["isInactive"] != true || len(got["permissions"].([]any)) != 0 || got["holdsEntries"] != false {
		t.Errorf("the project they are inactive in: %v", got)
	}
	if got := listed[other.String()]; got["isInactive"] != false || len(got["permissions"].([]any)) != 1 {
		t.Errorf("the project they work in: %v", got)
	}
	a.ask("DELETE", a.users()+"/"+person.String()+"/permissions/readProject", ``, a.as(a.manager))
	if listed := a.projectsOf(person); len(listed) != 1 || listed[project.String()] != nil {
		t.Errorf("taken out: %v", listed)
	}
}

// #126 R5: every route of a project someone is inactive in refuses them as for a project they are not in; their other project works with the
// same session, and its pickers keep them.
func TestR5_EveryRouteOfAProjectSomeoneIsInactiveInRefusesThemAndTheirOtherProjectWorks(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, fieldWork...)
	a.alsoIn(person, other)
	token := a.as(person)
	reads := [][2]string{{"GET", "/members"}, {"GET", "/accounts"}, {"GET", "/partners"}, {"GET", "/entries"}}
	for _, route := range reads {
		if code, _ := a.ask(route[0], "/projects/"+project.String()+route[1], ``, token); code != 200 {
			t.Errorf("active, %v: %d", route, code)
		}
	}
	a.ask("POST", a.users()+"/"+person.String()+"/disable", ``, a.as(a.manager))
	for _, route := range append(reads, [2]string{"POST", "/default"}) {
		if code, _ := a.ask(route[0], "/projects/"+project.String()+route[1], ``, token); code != 403 {
			t.Errorf("inactive, %v: %d", route, code)
		}
	}
	code, members := a.ask("GET", "/projects/"+other.String()+"/members", ``, token)
	if code != 200 || len(members.([]any)) != 1 || field(members.([]any)[0], "id") != person.String() {
		t.Errorf("their other project's pickers: %d %v", code, members)
	}
}

// #126: only whoever manages the project's users makes someone inactive or active, and only someone in the project.
func TestR126_OnlyWhoeverManagesItsUsersMakesSomeoneInactiveAndOnlySomeoneInIt(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, fieldWork...)
	colleague := a.person("c", "C", project, fieldWork...)
	outsider := a.person("d", "D", other, access.ReadProject)
	for _, action := range []string{"disable", "enable"} {
		if code, _ := a.ask("POST", a.users()+"/"+person.String()+"/"+action, ``, a.as(colleague)); code != 403 {
			t.Errorf("%s by someone who does not manage the users: %d", action, code)
		}
		for _, someone := range []uuid.UUID{outsider, uuid.New()} {
			if code, _ := a.ask("POST", a.users()+"/"+someone.String()+"/"+action, ``, a.as(a.manager)); code != 404 {
				t.Errorf("%s someone not in the project: %d", action, code)
			}
		}
	}
}

// AC-37.2, #126: a default project someone is inactive in is skipped at sign-in, not cleared, and opens again once they are active.
func TestAC37_2_ADefaultProjectSomeoneIsInactiveInIsSkippedNotClearedAndComesBack(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, fieldWork...)
	a.ask("POST", "/projects/"+project.String()+"/default", ``, a.as(person))
	for _, step := range []struct{ action, opens string }{{"disable", ""}, {"enable", project.String()}} {
		a.ask("POST", a.users()+"/"+person.String()+"/"+step.action, ``, a.as(a.manager))
		if code, answer := a.ask("POST", "/auth/sign-in", `{"username":"b","password":"Patrol-chosen-2"}`, ``); code != 200 || field(answer, "defaultProjectId") != step.opens {
			t.Errorf("after %s: %d %v", step.action, code, answer)
		}
		if got := a.Count("SELECT count(*) FROM user_default_projects WHERE user_id = ?", person); got != 1 {
			t.Errorf("after %s, the default kept: %d", step.action, got)
		}
	}
}
