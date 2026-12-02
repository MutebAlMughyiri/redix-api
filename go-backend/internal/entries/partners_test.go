// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// partnerBody is a partner's request: name, with login as their own login unless it is "".
func partnerBody(name, login string) string {
	if login == "" {
		return `{"name":"` + name + `"}`
	}
	return `{"name":"` + name + `","userId":"` + login + `"}`
}

// refused asks for method on path with body as token's holder, and fails the test unless it answers code and, when said is not "", the refusal said.
func (a project) refused(method, path, body, token string, code int, said string) {
	a.t.Helper()
	got, answer := a.Ask(method, path, body, token)
	if got != code || said != "" && testapi.Field(answer, "code") != said {
		a.t.Errorf("%s %s %s: %d %v, want %d %s", method, path, body, got, answer, code, said)
	}
}

// partnersListed is each of the project's partners as token's holder reads them: the name, with their login's name when they have one.
func (a project) partnersListed(token string) []string {
	a.t.Helper()
	code, partners := a.Ask("GET", a.path+"/partners", ``, token)
	if code != 200 {
		a.t.Fatalf("partners: %d %v", code, partners)
	}
	var said []string
	for _, partner := range partners.([]any) {
		said = append(said, strings.TrimSuffix(fmt.Sprintf("%v/%v", testapi.Field(partner, "name"), testapi.Field(partner, "userName")), "/"))
	}
	return said
}

// UC-016, redix-api #106: Finance adds partners by name, with no login, to the project's one capital item, and whoever their tables are ticked for
// reads them in the order added; one nothing names may be deleted.
func TestUC016_FinanceAddsPartnersByNameWithNoLoginAndTheyShowInTheOrderAdded(t *testing.T) {
	a := approved(t, started)
	_, reader := a.member("B", "ReadProject")
	if code, answer := a.AskEachCallFailing("POST", a.path+"/partners", partnerBody(" خالد ", ""), a.token); code != 200 {
		t.Fatalf("adding: %d %v", code, answer)
	}
	a.partnerNamed("سعد", "")
	a.partnerNamed("أحمد", "")
	for _, token := range []string{a.token, reader} {
		if got := a.partnersListed(token); !slices.Equal(got, []string{"خالد", "سعد", "أحمد"}) {
			t.Errorf("the partners: %q", got)
		}
	}
	if got := a.Count("SELECT count(*) FROM partner_users"); got != 0 {
		t.Errorf("%d logins for partners added with none", got)
	}
	_, partners := a.AskEachCallFailing("GET", a.path+"/partners", ``, a.token)
	if first := partners.([]any)[0]; testapi.Field(first, "mayDelete") != true || testapi.Field(first, "userId") != "" {
		t.Errorf("a partner nothing names: %v", first)
	}
}

// BR-31, findings row 214: a partner's login is a row of its own, which an edit sets, changes and takes away, renaming the partner too.
func TestUC016_BR31_R214_AnEditRenamesAPartnerAndSetsChangesAndTakesTheirLogin(t *testing.T) {
	a := approved(t, started)
	first, _ := a.member("B", "ReadProject")
	second, _ := a.member("C", "ReadProject")
	partner := a.partnerNamed("خالد", "")
	for _, edit := range []struct {
		name, login, shown string
		rows               int
	}{{"خالد بن محمد", first.String(), "خالد بن محمد/B", 1}, {"سعد", second.String(), "سعد/C", 1}, {"سعد", "", "سعد", 0}} {
		if code, answer := a.AskEachCallFailing("PUT", a.path+"/partners/"+partner, partnerBody(edit.name, edit.login), a.token); code != 200 {
			t.Fatalf("editing: %d %v", code, answer)
		}
		if got := a.partnersListed(a.token); !slices.Equal(got, []string{edit.shown}) {
			t.Errorf("the partners: %q, want %s", got, edit.shown)
		}
		if got := a.Count("SELECT count(*) FROM partner_users WHERE partner_id = ?", partner); got != edit.rows {
			t.Errorf("%d rows of the partner's login, want %d", got, edit.rows)
		}
	}
}

// BR-33: a login is someone in the project and one partner's in it, and may be a partner's in another project; a partner keeps their own login when
// renamed. The database refuses a second partner with the login and a login naming nobody (findings row 214), and takes any number with none.
func TestUC016_BR33_R214_ALoginIsSomeoneInTheProjectAndOnePartnersInItButMayBeAnothersInAnotherProject(t *testing.T) {
	a := approved(t, started)
	member, _ := a.member("B", "ReadProject")
	owner := a.partnerNamed("خالد", member.String())
	other := a.partnerNamed("سعد", "")
	a.partnerNamed("أحمد", "")
	outsider := uuid.NewString()
	for login, said := range map[string]string{outsider: "unknownUser", member.String(): "userTaken"} {
		a.refused("POST", a.path+"/partners", partnerBody("نور", login), a.token, 400, said)
		a.refused("PUT", a.path+"/partners/"+other, partnerBody("سعد", login), a.token, 400, said)
	}
	if code, answer := a.Ask("PUT", a.path+"/partners/"+owner, partnerBody("خالد بن محمد", member.String()), a.token); code != 200 {
		t.Errorf("renaming, keeping the login: %d %v", code, answer)
	}
	projectID := strings.TrimPrefix(a.path, "/projects/")
	for login, why := range map[string]string{member.String(): "UNIQUE", outsider: "FOREIGN KEY"} {
		err := a.Database.Exec(context.Background(), "INSERT INTO partner_users (partner_id, project_id, user_id) VALUES (?, ?, ?)", other, projectID, login)
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("a second row of %s: %v, want the database to refuse it by %s", login, err, why)
		}
	}
	another := a.another()
	another.Exec("INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ReadProject')", uuid.NewString(),
		strings.TrimPrefix(another.path, "/projects/"), member)
	another.partnerNamed("خالد", member.String())
	if got := a.partnersListed(a.token); !slices.Equal(got, []string{"خالد بن محمد/B", "سعد", "أحمد"}) {
		t.Errorf("the partners: %q", got)
	}
}

// UC-016: a partner's name is of 1 to 100 characters, when added and when edited.
func TestUC016_APartnerNeedsANameOfAtMost100Characters(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("خالد", "")
	for _, name := range []string{"   ", strings.Repeat("ن", 101)} {
		a.refused("POST", a.path+"/partners", partnerBody(name, ""), a.token, 400, "invalidName")
		a.refused("PUT", a.path+"/partners/"+partner, partnerBody(name, ""), a.token, 400, "invalidName")
	}
	if code, answer := a.Ask("PUT", a.path+"/partners/"+partner, partnerBody(strings.Repeat("ن", 100), ""), a.token); code != 200 {
		t.Errorf("a name of 100 letters: %d %v", code, answer)
	}
}

// UC-016, BR-33, AC-04.1: only Finance changes partners, one project's are never another's, and a finished project refuses every change and stays
// readable.
func TestUC016_BR33_AC04_1_OnlyFinanceChangesTheProjectsOwnPartnersWhileItIsNotFinished(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("خالد", "")
	another := a.another()
	_, member := a.member("B", "ReadProject", "ManageStructure", "RecordEntries", "ApproveEntries", "MoveMoney", "SeeReports")
	changes := [][2]string{{"POST", "/partners"}, {"PUT", "/partners/" + partner}, {"DELETE", "/partners/" + partner}}
	for _, change := range changes {
		a.refused(change[0], a.path+change[1], partnerBody("سعد", ""), member, 403, "")
	}
	a.refused("GET", another.path+"/partners", ``, member, 403, "")
	for _, change := range changes[1:] {
		a.refused(change[0], another.path+change[1], partnerBody("سعد", ""), a.token, 404, "")
	}
	if got := another.partnersListed(a.token); got != nil {
		t.Errorf("the other project's partners: %q", got)
	}
	if code, answer := a.Ask("POST", a.path+"/close", ``, a.token); code != 200 {
		t.Fatalf("finishing: %d %v", code, answer)
	}
	for _, change := range changes {
		a.refused(change[0], a.path+change[1], partnerBody("سعد", ""), a.token, 409, "projectFinished")
	}
	if got := a.partnersListed(a.token); !slices.Equal(got, []string{"خالد"}) {
		t.Errorf("the finished project's partners: %q", got)
	}
}

// redix-api #106: nobody chooses the capital item a partner is added to, and none is added while it is disabled.
func TestUC106_NoPartnerIsAddedWhileTheProjectsCapitalItemIsDisabled(t *testing.T) {
	a := approved(t, started)
	if code, answer := a.Ask("POST", a.path+"/items/"+a.capitalItem()+"/disable", ``, a.token); code != 200 {
		t.Fatalf("disabling رأس المال: %d %v", code, answer)
	}
	a.refused("POST", a.path+"/partners", partnerBody("خالد", ""), a.token, 400, "itemNotOffered")
}

// redix-api #109: the partners declared with a new project are tables of its رأس المال once it is approved, in the order typed.
func TestUC109_PartnersDeclaredWithANewProjectBecomeTablesOfItsRasAlMalInTheirOrderOnceApproved(t *testing.T) {
	a := approved(t, started)
	_, answer := a.Ask("POST", "/projects", `{"name":"مشروع B","startDate":"2026-11-01","units":[],"partners":["سعد","أحمد"]}`, a.token)
	a.path = "/projects/" + testapi.Field(answer, "id").(string)
	if code, answer := a.Ask("POST", a.path+"/approve", ``, a.admin); code != 200 {
		t.Fatalf("approving: %d %v", code, answer)
	}
	if got := a.partnersListed(a.token); !slices.Equal(got, []string{"سعد", "أحمد"}) {
		t.Errorf("the partners: %q", got)
	}
	a.Ask("POST", a.path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, a.token)
	if err := a.Database.Read.QueryRow("SELECT id FROM accounts WHERE project_id = ?", strings.TrimPrefix(a.path, "/projects/")).Scan(&a.account); err != nil {
		t.Fatal(err)
	}
	_, partners := a.Ask("GET", a.path+"/partners", ``, a.token)
	for _, partner := range slices.Backward(partners.([]any)) {
		a.moved(testapi.Field(partner, "id").(string), 100, false)
	}
	_, report := a.Ask("GET", a.path+"/reports/items/"+a.capitalItem(), ``, a.token)
	if got := names(testapi.Field(report, "subgroups")); !slices.Equal(got, []any{"سعد", "أحمد"}) {
		t.Errorf("رأس المال's tables: %v", got)
	}
}
