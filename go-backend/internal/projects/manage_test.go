// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// holds gives userID permissions in project.
func (a api) holds(userID uuid.UUID, project string, permissions ...string) {
	a.t.Helper()
	for _, permission := range permissions {
		a.Exec("INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)", uuid.NewString(), project, userID, permission)
	}
}

// changed asks for method on path with body, each call of the database failing in turn, wants 200, and is the project answered.
func (a api) changed(method, path, body, token string) any {
	a.t.Helper()
	code, answer := a.AskEachCallFailing(method, path, body, token)
	if code != 200 {
		a.t.Fatalf("%s %s: %d %v", method, path, code, answer)
	}
	return answer
}

// refused wants method on path with body, from token's holder, refused with status and, unless it is "", code.
func (a api) refused(method, path, body, token string, status int, code string) {
	a.t.Helper()
	if got, answer := a.Ask(method, path, body, token); got != status || code != "" && testapi.Field(answer, "code") != code {
		a.t.Errorf("%s %s %.60s: %d %v, want %d %s", method, path, body, got, answer, status, code)
	}
}

// unitsOf is the names of a project's units in their order, and the ids beside them.
func unitsOf(project any) (names, ids []string) {
	for _, unit := range testapi.Field(project, "units").([]any) {
		names, ids = append(names, testapi.Field(unit, "name").(string)), append(ids, testapi.Field(unit, "id").(string))
	}
	return names, ids
}

// listed is each project token's holder is listed, by its id.
func (a api) listed(token string) map[string]any {
	a.t.Helper()
	code, answer := a.AskEachCallFailing("GET", "/projects", ``, token)
	if code != 200 {
		a.t.Fatalf("the projects: %d %v", code, answer)
	}
	projects := map[string]any{}
	for _, project := range answer.([]any) {
		projects[testapi.Field(project, "id").(string)] = project
	}
	return projects
}

// wrote wants one History line of recordID in table by actor, holding before and after.
func (a api) wrote(actor uuid.UUID, table, recordID, action, before, after string) {
	a.t.Helper()
	if got := a.Count(`SELECT count(*) FROM history WHERE user_id = ? AND table_name = ? AND record_id = ? AND action = ? AND before LIKE ? AND after LIKE ?`,
		actor, table, recordID, action, "%"+before+"%", "%"+after+"%"); got != 1 {
		a.t.Errorf("%s of %s from %q to %q: %d History lines", action, table, before, after, got)
	}
}

// BR-38, BR-37: a project and its units are renamed, spaces cut off, a unit added goes last and one is deleted, whatever was recorded, each in the
// History with what it was and became; a unit takes no other's name, compared trimmed, and may keep its own.
func TestBR38_BR37_AProjectAndItsUnitsAreRenamedAddedAndDeletedEachInTheHistory(t *testing.T) {
	a := newAPI(t)
	manager, token := a.person("starter", false)
	id := a.started(token, true)
	path := "/projects/" + id
	a.wrote(manager, "Projects", id, "RegisterProject", "", "مشروع A")
	if got := a.changed("PUT", path, `{"name":"  المشروع السادس  "}`, token); testapi.Field(got, "name") != "المشروع السادس" {
		t.Errorf("renamed: %v", got)
	}
	a.wrote(manager, "Projects", id, "Update", "مشروع A", "المشروع السادس")
	_, ids := unitsOf(a.listed(token)[id])
	first := path + "/units/" + ids[0]
	for _, taken := range []string{"ب", "  ب "} {
		a.refused("PUT", first, `{"name":"`+taken+`"}`, token, 409, "unitNameTaken")
		a.refused("POST", path+"/units", `{"name":"`+taken+`"}`, token, 409, "unitNameTaken")
	}
	a.changed("PUT", first, `{"name":"أ"}`, token)
	if names, _ := unitsOf(a.changed("PUT", first, `{"name":" ج "}`, token)); !slices.Equal(names, []string{"ج", "ب"}) {
		t.Errorf("a unit renamed in its place: %q", names)
	}
	a.wrote(manager, "Units", ids[0], "Update", "أ", "ج")
	if names, _ := unitsOf(a.changed("DELETE", first, ``, token)); !slices.Equal(names, []string{"ب"}) {
		t.Errorf("a unit deleted: %q", names)
	}
	a.wrote(manager, "Units", ids[0], "Delete", "ج", "")
	names, ids := unitsOf(a.changed("POST", path+"/units", `{"name":"أ"}`, token))
	if !slices.Equal(names, []string{"ب", "أ"}) {
		t.Errorf("a unit added after a deletion: %q", names)
	}
	a.wrote(manager, "Units", ids[1], "Create", "", "أ")
	a.refused("DELETE", path+"/units/"+uuid.NewString(), ``, token, 404, "")
}

// BR-37, BR-33: projects may repeat a name, and each its units' names.
func TestBR37_BR33_ProjectsMayRepeatANameAndEachTheirUnitsNames(t *testing.T) {
	a := newAPI(t)
	_, token := a.person("starter", false)
	a.started(token, true)
	a.started(token, true)
	if got := a.Count("SELECT count(*) FROM units WHERE name = 'أ'"); got != 2 {
		t.Errorf("%d units of the one name, want one in each project", got)
	}
}

// UC-006: a project and a unit are renamed only to a name of 1 to 100 characters.
func TestUC006_AProjectOrAUnitIsRenamedOnlyToANameOfAtMost100Characters(t *testing.T) {
	a := newAPI(t)
	_, token := a.person("starter", false)
	id := a.started(token, true)
	_, ids := unitsOf(a.listed(token)[id])
	path := "/projects/" + id
	for _, name := range []string{"   ", strings.Repeat("ن", 101)} {
		for _, change := range [][2]string{{"PUT", path}, {"POST", path + "/units"}, {"PUT", path + "/units/" + ids[0]}} {
			a.refused(change[0], change[1], `{"name":"`+name+`"}`, token, 400, "invalidName")
		}
	}
	a.changed("PUT", path, `{"name":"`+strings.Repeat("ن", 100)+`"}`, token)
}

// redix-api #93: a description of at most 2,000 characters is kept for everyone in the project, trimmed, with its History line, and an empty one
// clears it.
func TestUC006_ADescriptionOfAtMost2000CharactersIsKeptForEveryoneInTheProjectUntilCleared(t *testing.T) {
	a := newAPI(t)
	manager, token := a.person("starter", false)
	id := a.started(token, true)
	reader, readers := a.person("reader", false)
	a.holds(reader, id, "ReadProject")
	path := "/projects/" + id + "/description"
	longest := strings.Repeat("و", 2000)
	for typed, kept := range map[string]string{`  فيلتان.\nالتسليم ديسمبر.  `: "فيلتان.\nالتسليم ديسمبر.", longest: longest, "   ": ""} {
		a.changed("PUT", path, `{"description":"`+typed+`"}`, token)
		if got := testapi.Field(a.listed(readers)[id], "description"); got != kept {
			t.Errorf("%.20q is read %.20q", typed, got)
		}
	}
	if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'Projects' AND record_id = ? AND action = 'Update' AND user_id = ? AND before || after LIKE '%فيلتان%'", id,
		manager); got == 0 {
		t.Error("no History line of the description")
	}
	a.refused("PUT", path, `{"description":"`+longest+`و"}`, token, 400, "invalidDescription")
}

// AC-04.1, BR-38: a finished project refuses every change of itself and stays listed, its status and its description as they were, the closing in the
// History with its status old and new.
func TestAC04_1_BR38_AFinishedProjectRefusesEveryChangeAndStaysListed(t *testing.T) {
	a := newAPI(t)
	manager, token := a.person("starter", false)
	id := a.started(token, true)
	_, ids := unitsOf(a.listed(token)[id])
	path := "/projects/" + id
	a.changed("PUT", path+"/description", `{"description":"فيلتان"}`, token)
	if got := a.changed("POST", path+"/close", ``, token); testapi.Field(got, "status") != "finished" {
		t.Errorf("closed: %v", got)
	}
	a.wrote(manager, "Projects", id, "CloseProject", `"Status":0`, `"Status":1`)
	for _, change := range [][3]string{{"PUT", path, `{"name":"x"}`}, {"PUT", path + "/description", `{"description":"x"}`}, {"POST", path + "/units", `{"name":"x"}`},
		{"PUT", path + "/units/" + ids[0], `{"name":"x"}`}, {"DELETE", path + "/units/" + ids[0], ``}, {"POST", path + "/close", ``}} {
		a.refused(change[0], change[1], change[2], token, 409, "projectFinished")
	}
	kept := a.listed(token)[id]
	if testapi.Field(kept, "status") != "finished" || testapi.Field(kept, "description") != "فيلتان" || len(testapi.Field(kept, "units").([]any)) != 2 {
		t.Errorf("the finished project: %v", kept)
	}
}

// BR-33, AC-03.1, AC-36.1, AC-36.2, AC-N08: whoever started a project changes it with nothing more ticked; anyone else does what is ticked for them in
// each project, so one who only reads, records or approves in it changes nothing, nor does one of another project; a project nobody has answers as one
// they may not enter, a unit of another is not found, and nobody enters with no session or with a temporary password.
func TestBR33_AC03_1_AC36_1_AC36_2_AProjectIsChangedOnlyByWhoeverManagesItAndListedToWhoeverIsInIt(t *testing.T) {
	a := newAPI(t)
	managerID, token := a.person("starter", false)
	id := a.started(token, true)
	_, ids := unitsOf(a.listed(token)[id])
	path := "/projects/" + id
	_, other := a.person("other", false)
	theirs := a.started(other, true)
	var readers []string
	for at, permissions := range [][]string{{"ReadProject"}, {"ReadProject", "RecordEntries", "AddSupplier"}, {"ReadProject", "ApproveEntries", "ManageUsers", "SeeReports"}} {
		person, held := a.person(fmt.Sprintf("person %d", at), false)
		a.holds(person, id, permissions...)
		a.holds(person, theirs, "ReadProject", "ManageProject")
		readers = append(readers, held)
		if got := testapi.Field(a.listed(held)[id], "permissions").([]any); len(got) != len(permissions) {
			t.Errorf("held in the project: %v, want %v", got, permissions)
		}
		a.changed("PUT", "/projects/"+theirs, `{"name":"مشروع B"}`, held)
	}
	for _, change := range [][3]string{{"PUT", path, `{"name":"x"}`}, {"PUT", path + "/description", `{"description":"x"}`}, {"POST", path + "/units", `{"name":"x"}`},
		{"PUT", path + "/units/" + ids[0], `{"name":"x"}`}, {"DELETE", path + "/units/" + ids[0], ``}, {"POST", path + "/close", ``}} {
		for _, reader := range append(readers, other, a.Token(managerID, true)) {
			a.refused(change[0], change[1], change[2], reader, 403, "")
		}
		a.refused(change[0], change[1], change[2], "", 401, "")
		a.refused(change[0], strings.Replace(change[1], id, uuid.NewString(), 1), change[2], token, 403, "")
	}
	for _, method := range []string{"PUT", "DELETE"} {
		a.refused(method, "/projects/"+theirs+"/units/"+ids[0], `{"name":"x"}`, other, 404, "")
	}
	a.refused("GET", "/projects", ``, "", 401, "")
	if got := a.listed(other); len(got) != 1 || got[theirs] == nil {
		t.Errorf("the other's projects: %v", got)
	}
	_, nobody := a.person("nobody", false)
	if got := a.listed(nobody); len(got) != 0 {
		t.Errorf("a new person's projects: %v", got)
	}
	a.changed("POST", path+"/units", `{"name":"ج"}`, token)
}

// opens is the project signing in opens username straight into, "" for the list.
func (a api) opens(username string) any {
	a.t.Helper()
	code, answer := a.Ask("POST", "/auth/sign-in", `{"username":"`+username+`","password":"Patrol-chosen-2"}`, "")
	if code != 200 {
		a.t.Fatalf("signing in: %d %v", code, answer)
	}
	return testapi.Field(answer, "defaultProjectId")
}

// AC-37.1, AC-37.2, BR-33, findings row 216: a person's default project, a finished one too, is one row keyed by them, which a new one changes, and
// opens at sign-in until they take it away or lose the project; another's is their own, and a project they are not in, or that waits, cannot be it.
func TestAC37_1_AC37_2_BR33_R216_APersonsDefaultProjectOpensAtSignInWhileTheyAreInIt(t *testing.T) {
	a := newAPI(t)
	personID, token := a.person("starter", false)
	otherID, other := a.person("other", false)
	first, second, waiting := a.started(token, true), a.started(token, true), a.started(token, false)
	a.holds(otherID, first, "ReadProject")
	if got := a.opens("starter"); got != "" {
		t.Errorf("at first it opens %v", got)
	}
	a.changed("POST", "/projects/"+first+"/default", ``, other)
	a.changed("POST", "/projects/"+second+"/close", ``, token)
	for _, chosen := range []string{first, second, first} {
		if got := a.changed("POST", "/projects/"+chosen+"/default", ``, token); testapi.Field(got, "defaultProjectId") != chosen || a.opens("starter") != chosen {
			t.Errorf("set to %s: %v", chosen, got)
		}
	}
	if got := a.Count("SELECT count(*) FROM user_default_projects WHERE user_id = ?", personID); got != 1 {
		t.Errorf("%d rows of one person", got)
	}
	if err := a.Database.Exec(context.Background(), "INSERT INTO user_default_projects (user_id, project_id) VALUES (?, ?)", personID, second); err == nil {
		t.Error("the database took a second default project of one person")
	}
	a.refused("POST", "/projects/"+waiting+"/default", ``, token, 403, "")
	a.refused("POST", "/projects/"+second+"/default", ``, other, 403, "")
	if got := a.changed("DELETE", "/projects/default", ``, token); testapi.Field(got, "defaultProjectId") != "" || a.opens("starter") != "" {
		t.Errorf("taken away: %v", got)
	}
	if got := a.opens("other"); got != first {
		t.Errorf("another's opens %v, want their own", got)
	}
	a.changed("DELETE", "/projects/"+first+"/users/"+otherID.String()+"/permissions/readProject", ``, token)
	if got := a.opens("other"); got != "" {
		t.Errorf("after they lost the project it opens %v", got)
	}
}
