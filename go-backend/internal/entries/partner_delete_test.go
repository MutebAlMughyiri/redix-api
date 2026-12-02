// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"slices"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// everyday are the permissions the project's people hold in these tests: every one ticked in a project but RemoveApprovedEntries.
var everyday = []string{"ReadProject", "ManageProject", "ManageStructure", "ManageSettings", "AddSupplier", "ChargeAnyAccount", "RecordEntries", "ManageAnyEntry",
	"DeleteEntries", "AttachFiles", "ApproveEntries", "MoveMoney", "SeeReports", "GenerateReports"}

// partnerRow is the partner id as Partners lists it to token's holder; nil when it is not listed.
func (a project) partnerRow(id, token string) map[string]any {
	a.t.Helper()
	code, listed := a.Ask("GET", a.path+"/partners", ``, token)
	if code != 200 {
		a.t.Fatalf("partners: %d %v", code, listed)
	}
	for _, row := range listed.([]any) {
		if testapi.Field(row, "id") == id {
			return row.(map[string]any)
		}
	}
	return nil
}

// names is the name of each row of rows.
func names(rows any) []any {
	var named []any
	for _, row := range rows.([]any) {
		named = append(named, testapi.Field(row, "name"))
	}
	return named
}

// redix-api #100: a partner at zero capital that nothing unapproved names is deleted softly: they leave Partners, the capital and the رأس المال
// item's tables, their movements and their History stay, and their login is free for another partner; deleted, they are found no more.
func TestUC100_APartnerAtZeroCapitalIsDeletedSoftlyTheirMovementsAndHistoryStayAndTheirLoginIsFree(t *testing.T) {
	a := approved(t, started)
	login, _ := a.member("C", "ReadProject")
	partner := a.partnerNamed("C", login.String())
	khalid := a.partnerNamed("خالد", "")
	a.moved(khalid, 300, false)
	a.moved(partner, 100, false)
	a.moved(partner, 100, true)
	if row := a.partnerRow(partner, a.token); row["mayDelete"] != true {
		t.Fatalf("a partner at zero capital: %v", row)
	}
	if code, answer := a.AskEachCallFailing("DELETE", a.path+"/partners/"+partner, ``, a.token); code != 200 {
		t.Fatalf("delete: %d %v", code, answer)
	}
	if row := a.partnerRow(partner, a.token); row != nil {
		t.Errorf("a deleted partner is still listed: %v", row)
	}
	if row := a.partnerRow(khalid, a.token); row["mayDelete"] != false {
		t.Errorf("a partner holding capital may be deleted: %v", row)
	}
	_, capital := a.Ask("GET", a.path+"/capital", ``, a.token)
	if got := names(testapi.Field(capital, "partners")); !slices.Equal(got, []any{"خالد"}) || testapi.Field(capital, "total") != 300.0 {
		t.Errorf("the capital: %v", capital)
	}
	if _, tables := a.Ask("GET", a.path+"/items/"+a.capitalItem()+"/tables", ``, a.token); !slices.Equal(names(tables), []any{"خالد"}) {
		t.Errorf("رأس المال's tables: %v", tables)
	}
	if got := a.Count("SELECT count(*) FROM capital_movement_details WHERE partner_id = ?", partner); got != 2 {
		t.Errorf("the deleted partner's movements kept: %d", got)
	}
	if got := a.Count("SELECT count(*) FROM history WHERE record_id = ?", partner); got == 0 {
		t.Error("the deleted partner's History went")
	}
	if code, _ := a.Ask("DELETE", a.path+"/partners/"+partner, ``, a.token); code != 404 {
		t.Errorf("deleted twice: %d", code)
	}
	if code, _ := a.Ask("PUT", a.path+"/partners/"+partner, `{"name":"C"}`, a.token); code != 404 {
		t.Errorf("a deleted partner renamed: %d", code)
	}
	if code, answer := a.Ask("POST", a.path+"/partners", `{"name":"C الثاني","userId":"`+login.String()+`"}`, a.token); code >= 300 {
		t.Errorf("their login for another partner: %d %v", code, answer)
	}
}

// redix-api #100: a partner holding capital, or named by a movement waiting for approval, is refused partnerNotDeletable; one never named is
// deleted.
func TestUC100_APartnerWithCapitalOrAMovementWaitingIsNotDeletedAndOneNeverUsedIs(t *testing.T) {
	a := approved(t, started)
	holding, waiting, unused := a.partnerNamed("خالد", ""), a.partnerNamed("سعد", ""), a.partnerNamed("نور", "")
	a.moved(holding, 300, false)
	a.movement(waiting, 50, false, true, a.token)
	for _, partner := range []string{holding, waiting} {
		if code, answer := a.AskEachCallFailing("DELETE", a.path+"/partners/"+partner, ``, a.token); code != 409 || testapi.Field(answer, "code") != "partnerNotDeletable" {
			t.Errorf("deleting %s: %d %v", partner, code, answer)
		}
	}
	if code, answer := a.Ask("DELETE", a.path+"/partners/"+unused, ``, a.token); code != 200 {
		t.Errorf("a partner never used: %d %v", code, answer)
	}
}

// Findings row 199: someone else's draft keeps a partner from being deleted, and Partners says whose; once it is gone, the partner is deleted
// with the caller's own drafts.
func TestRow199_SomeoneElsesDraftHoldsThePartnerAndSaysWhoseWhileTheCallersOwnDraftsGoWithThem(t *testing.T) {
	a := approved(t, started)
	_, mine := a.member("A", everyday...)
	_, theirs := a.member("B", everyday...)
	partner := a.partnerNamed("شريك المسودات", "")
	draft := a.movement(partner, 500, false, false, theirs)
	own := a.movement(partner, 300, false, false, mine)
	row := a.partnerRow(partner, mine)
	if row["mayDelete"] != false || !slices.Equal(row["othersDrafts"].([]any), []any{"B"}) || len(row["myDrafts"].([]any)) != 1 ||
		testapi.Field(row["myDrafts"].([]any)[0], "amount") != 300.0 {
		t.Errorf("Partners with another's draft and one's own: %v", row)
	}
	if code, answer := a.Ask("DELETE", a.path+"/partners/"+partner, ``, mine); code != 409 || testapi.Field(answer, "code") != "partnerNotDeletable" {
		t.Errorf("deleted under another's draft: %d %v", code, answer)
	}
	if code, answer := a.Ask("DELETE", a.path+"/entries/"+draft, ``, theirs); code != 200 {
		t.Fatalf("B deletes their draft: %d %v", code, answer)
	}
	if row := a.partnerRow(partner, mine); row["mayDelete"] != true || len(row["othersDrafts"].([]any)) != 0 {
		t.Errorf("Partners once only one's own draft holds it: %v", row)
	}
	if code, answer := a.AskEachCallFailing("DELETE", a.path+"/partners/"+partner, ``, mine); code != 200 {
		t.Fatalf("delete: %d %v", code, answer)
	}
	if got := a.Count("SELECT count(*) FROM entries WHERE id = ?", own); got != 0 {
		t.Error("the caller's own draft stayed")
	}
}

// Findings row 202: a delete that would take the caller's own drafts needs DeleteEntries too; one with no draft of theirs does not.
func TestRow202_ADeleteThatTakesTheCallersOwnDraftsNeedsDeleteEntriesTooWhileOneWithNoDraftOfTheirsDoesNot(t *testing.T) {
	a := approved(t, started)
	withoutDeleting := slices.DeleteFunc(slices.Clone(everyday), func(permission string) bool { return permission == "DeleteEntries" })
	caller, token := a.member("A", withoutDeleting...)
	drafted, clear := a.partnerNamed("شريك مسودتي", ""), a.partnerNamed("شريك بلا مسودة", "")
	a.movement(drafted, 300, false, false, token)
	if code, answer := a.Ask("DELETE", a.path+"/partners/"+drafted, ``, token); code != 409 || testapi.Field(answer, "code") != "partnerNotDeletable" {
		t.Errorf("taking one's drafts without DeleteEntries: %d %v", code, answer)
	}
	if code, answer := a.Ask("DELETE", a.path+"/partners/"+clear, ``, token); code != 200 {
		t.Errorf("a partner no draft names: %d %v", code, answer)
	}
	a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'DeleteEntries')`, uuid.NewString(),
		a.path[len("/projects/"):], caller)
	if row := a.partnerRow(drafted, token); row["mayDelete"] != true {
		t.Errorf("with DeleteEntries: %v", row)
	}
	if code, answer := a.Ask("DELETE", a.path+"/partners/"+drafted, ``, token); code != 200 {
		t.Errorf("taking one's drafts with DeleteEntries: %d %v", code, answer)
	}
}

// Findings row 203, BR-42: whose draft names a partner is told only to whoever holds ManageSettings, who may delete partners.
func TestRow203_WhoseDraftNamesAPartnerIsToldOnlyToWhoeverMayDeletePartners(t *testing.T) {
	a := approved(t, started)
	_, settler := a.member("A", everyday...)
	_, drafter := a.member("B", everyday...)
	_, reader := a.member("C", "ReadProject")
	partner := a.partnerNamed("شريك المسودة", "")
	a.movement(partner, 500, false, false, drafter)
	if row := a.partnerRow(partner, settler); !slices.Equal(row["othersDrafts"].([]any), []any{"B"}) {
		t.Errorf("whoever holds ManageSettings: %v", row)
	}
	if row := a.partnerRow(partner, reader); row["mayDelete"] != false || len(row["othersDrafts"].([]any)) != 0 {
		t.Errorf("whoever only reads the project: %v", row)
	}
}
