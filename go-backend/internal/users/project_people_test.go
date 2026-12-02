// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/google/uuid"
)

// newPerson is the request adding someone called username, with mobile.
func newPerson(username, mobile string) string {
	return `{"displayName":" B ","username":" ` + username + ` ","mobile":" ` + mobile + ` ","email":" ` + username + `@example.com ","temporaryPassword":"Temporary-1"}`
}

// member is the path of userID in the project's people.
func (a api) member(userID uuid.UUID) string { return a.users() + "/" + userID.String() }

// answers asks for method on path with body as token's holder, and fails the test unless it answers code and, when said is not "", the refusal said.
func (a api) answers(method, path, body, token string, code int, said string) {
	a.t.Helper()
	if got, answer := a.ask(method, path, body, token); got != code || said != "" && field(answer, "code") != said {
		a.t.Errorf("%s %s %s: %d %v, want %d %s", method, path, body, got, answer, code, said)
	}
}

// listed is each of the project's people as its manager reads them, by name, with the projects said of each.
func (a api) listed() []string {
	a.t.Helper()
	_, answer := a.ask("GET", a.users(), ``, a.as(a.manager))
	var said []string
	for _, person := range answer.([]any) {
		said = append(said, fmt.Sprintf("%v/%d", field(person, "displayName"), len(field(person, "projects").([]any))))
	}
	return said
}

// AC-02.1, AC-07.8, UC-007: a new person is kept as typed, their spaces cut off - a mobile starting with a plus, or none -, signs in with the
// temporary password, which they must change, and History keeps who they are and never the password.
func TestAC02_1_AC07_8_ANewPersonIsKeptAsTypedAndSignsInWithATemporaryPasswordTheyMustChange(t *testing.T) {
	a := newAPI(t)
	for username, mobile := range map[string]string{"b": "+966500000000", "c": ""} {
		code, answer := a.AskEachCallFailing("POST", a.users(), newPerson(username, mobile), a.as(a.manager))
		if code != 201 || field(answer, "displayName") != "B" || field(answer, "username") != username || field(answer, "mobile") != mobile ||
			field(answer, "email") != username+"@example.com" {
			t.Errorf("%d %v", code, answer)
		}
		if code, answer := a.ask("POST", "/auth/sign-in", `{"username":"`+username+`","password":"Temporary-1"}`, ``); code != 200 || field(answer, "mustChangePassword") != true {
			t.Errorf("signing in: %d %v", code, answer)
		}
		if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Users' AND action = 'Create' AND user_id = ? AND record_id = ?
			AND after LIKE '%"Username"%' AND after NOT LIKE '%hash%'`, a.manager, field(answer, "id")); got != 1 {
			t.Errorf("History lines of %s, without the password: %d", username, got)
		}
	}
}

// UC-008: an existing user is added by their exact username, seeing the project and nothing more, once however often asked; nobody's username, and
// the admin's, are unknown.
func TestUC008_BR33_AnExistingUserIsAddedByTheirUsernameSeeingTheProjectAndTheAdminNever(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", other, access.ReadProject)
	a.exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), a.person("admin", "Admin", other))
	for range 2 {
		code, answer := a.AskEachCallFailing("POST", a.users()+"/existing", `{"username":" b "}`, a.as(a.manager))
		if code != 200 || fmt.Sprint(a.membership(answer)["permissions"]) != "[readProject]" {
			t.Errorf("%d %v", code, answer)
		}
	}
	if got := a.Count("SELECT count(*) FROM project_permissions WHERE user_id = ? AND project_id = ?", person, project); got != 1 {
		t.Errorf("rows: %d", got)
	}
	for _, username := range []string{"nobody", "admin"} {
		a.answers("POST", a.users()+"/existing", `{"username":"`+username+`"}`, a.as(a.manager), 404, "unknownUser")
	}
}

// UC-008, AC-21.1: a tick gives one permission, once, and an untick takes it, each a History line by the manager; the admin's permission and an
// unknown one are refused, and only someone in the project is ticked.
func TestUC008_AC21_1_ATickGivesOnePermissionOnceAndAnUntickTakesItEachInTheHistory(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, access.ReadProject, access.SeeReports)
	token := a.as(a.manager)
	for _, step := range []struct{ method, held, action string }{
		{"POST", "[readProject approveEntries seeReports]", "AssignProject"},
		{"DELETE", "[readProject seeReports]", "RemoveProject"},
	} {
		for range 2 {
			code, answer := a.AskEachCallFailing(step.method, a.member(person)+"/permissions/approveEntries", ``, token)
			if code != 200 || fmt.Sprint(a.membership(answer)["permissions"]) != step.held {
				t.Errorf("%s: %d %v", step.method, code, answer)
			}
		}
		if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'ProjectPermissions' AND action = ? AND user_id = ?", step.action, a.manager); got != 1 {
			t.Errorf("%s lines: %d", step.action, got)
		}
	}
	for _, name := range []string{"approveProjects", "notAPermission"} {
		a.answers("POST", a.member(person)+"/permissions/"+name, ``, token, 400, "invalidPermission")
	}
	a.answers("POST", a.member(a.person("c", "C", other, access.ReadProject))+"/permissions/approveEntries", ``, token, 404, "")
}

// Findings row 190: a tick, an untick or a role name sent many times at the same moment answers as done for all, keeping one row, or none.
func TestRow190_ATickAnUntickOrARoleNameSentAtTheSameMomentAnswersAsDoneForAll(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, access.ReadProject)
	token := a.as(a.manager)
	for _, change := range []struct {
		method, path, body, count string
		rows                      int
	}{
		{"POST", "/permissions/approveEntries", ``, "SELECT count(*) FROM project_permissions WHERE user_id = ? AND permission = 'ApproveEntries'", 1},
		{"DELETE", "/permissions/approveEntries", ``, "SELECT count(*) FROM project_permissions WHERE user_id = ? AND permission = 'ApproveEntries'", 0},
		{"PUT", "/role-name", `{"roleName":"مشرف مالي"}`, "SELECT count(*) FROM project_role_names WHERE user_id = ?", 1},
	} {
		if got := a.AtOnce(8, change.method, a.member(person)+change.path, change.body, token, 200); got != 8 {
			t.Errorf("%s %s: %d of 8 answered as done", change.method, change.path, got)
		}
		if got := a.Count(change.count, person); got != change.rows {
			t.Errorf("%s %s: %d rows, want %d", change.method, change.path, got, change.rows)
		}
	}
}

// UC-008: a manager types what anyone in the project is called there, themselves too, which is read with the project, and clears it; it is of at
// most 50 letters, of someone in the project.
func TestUC008_AManagerTypesWhatSomeoneIsCalledInTheProjectOfAtMost50LettersAndThatPersonReadsIt(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, access.ReadProject)
	token := a.as(a.manager)
	longest := strings.Repeat("م", 50)
	for _, typed := range []struct {
		userID      uuid.UUID
		name, shown string
	}{{person, "  مشرف مالي  ", "مشرف مالي"}, {a.manager, "مدير المشروع", "مدير المشروع"}, {person, longest, longest}, {person, "", ""}} {
		code, answer := a.AskEachCallFailing("PUT", a.member(typed.userID)+"/role-name", `{"roleName":"`+typed.name+`"}`, token)
		if code != 200 || a.membership(answer)["roleName"] != typed.shown {
			t.Errorf("%q: %d %v", typed.name, code, answer)
		}
		if got := a.projectsOf(typed.userID)[project.String()]["roleName"]; got != typed.shown {
			t.Errorf("with their project: %v, want %s", got, typed.shown)
		}
	}
	a.answers("PUT", a.member(person)+"/role-name", `{"roleName":"`+longest+`م"}`, token, 400, "invalidRoleName")
	a.answers("PUT", a.member(a.person("c", "C", other, access.ReadProject))+"/role-name", `{"roleName":"مشرف"}`, token, 404, "")
}

// BR-33: a manager sees only their project's people, and of each only that project; only whoever manages a project's users does anything to its
// people, and of that project alone.
func TestBR33_OnlyWhoeverManagesAProjectsUsersSeesAndChangesItsPeopleAndNoOtherProjects(t *testing.T) {
	a := newAPI(t)
	shared := a.person("b", "B", project, access.ReadProject)
	a.alsoIn(shared, other)
	a.person("c", "C", other, access.ReadProject)
	if got := a.listed(); strings.Join(got, " ") != "B/1 Manager/1" {
		t.Errorf("the project's people: %v", got)
	}
	var all []access.Permission
	for _, permission := range access.All {
		if permission.InAProject() && permission != access.ManageUsers {
			all = append(all, permission)
		}
	}
	for _, userID := range []uuid.UUID{a.person("reader", "Reader", project, access.ReadProject), a.person("engineer", "Engineer", project, fieldWork...),
		a.person("rest", "Rest", project, all...), a.person("elsewhere", "Elsewhere", other, access.ReadProject, access.ManageUsers)} {
		for _, request := range [][3]string{
			{"GET", a.users(), ``},
			{"POST", a.users(), newPerson("d", "")},
			{"POST", a.users() + "/existing", `{"username":"c"}`},
			{"POST", a.member(shared) + "/permissions/manageUsers", ``},
			{"DELETE", a.member(shared) + "/permissions/readProject", ``},
			{"PUT", a.member(shared) + "/role-name", `{"roleName":"مدير المشروع"}`},
		} {
			a.answers(request[0], request[1], request[2], a.as(userID), 403, "")
		}
	}
}

// BR-33: a login is changed only by someone who manages the users of every project it is in, and never the admin's, whatever it holds; refused, its
// devices stay signed in.
func TestBR33_ALoginIsChangedOnlyByWhoManagesEveryProjectItIsInAndNeverTheAdmins(t *testing.T) {
	a := newAPI(t)
	shared := a.person("b", "B", project, access.ReadProject)
	a.alsoIn(shared, other)
	admin := a.person("admin", "Admin", project, access.ReadProject, access.SeeReports)
	a.exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), admin)
	theirs, token := a.as(shared), a.as(a.manager)
	changes := [][3]string{{"POST", "/reset-password", `{"temporaryPassword":"Temporary-2"}`}, {"PUT", "", `{"displayName":"x","mobile":"","email":"x@example.com"}`}}
	for _, change := range changes {
		for _, userID := range []uuid.UUID{shared, admin} {
			a.answers(change[0], "/users/"+userID.String()+change[1], change[2], token, 403, "otherProject")
		}
	}
	a.answers("PUT", "/users/"+uuid.NewString(), changes[1][2], token, 404, "")
	a.answers("GET", "/projects/"+project.String()+"/members", ``, theirs, 200, "")
	a.alsoIn(a.manager, other)
	a.exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ManageUsers')`, uuid.NewString(), other, a.manager)
	for _, change := range changes {
		if code, answer := a.AskEachCallFailing(change[0], "/users/"+shared.String()+change[1], change[2], token); code != 200 {
			t.Errorf("managing both: %s: %d %v", change[1], code, answer)
		}
	}
}
