// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"context"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// fieldPermissions are what someone in the field holds: they record entries and add suppliers, and decide nothing.
var fieldPermissions = []string{"ReadProject", "AddSupplier", "RecordEntries", "DeleteEntries", "AttachFiles", "SeeReports", "ChargeAnyAccount"}

// told is each notification token's holder is shown, as its kind and the entry it is about, newest first.
func (a project) told(token string) []map[string]any {
	a.t.Helper()
	code, listed := a.Ask("GET", "/notifications", ``, token)
	if code != 200 {
		a.t.Fatalf("notifications: %d %v", code, listed)
	}
	var notes []map[string]any
	for _, note := range listed.([]any) {
		notes = append(notes, note.(map[string]any))
	}
	return notes
}

// toldOfEntries is what token's holder is told about entries: told without the project's own news, as its approval.
func (a project) toldOfEntries(token string) []map[string]any {
	a.t.Helper()
	var notes []map[string]any
	for _, note := range a.told(token) {
		if note["entryId"] != uuid.Nil.String() {
			notes = append(notes, note)
		}
	}
	return notes
}

// fieldEntry is an expense of 100 the field's token records, sent for approval when submit; its id.
func (a project) fieldEntry(token string, submit bool) string {
	a.t.Helper()
	id := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.purchase(id, 100, submit, ""), token); code != 201 {
		a.t.Fatalf("the field's entry: %d %v", code, answer)
	}
	return id
}

// AC-20.1, FR-20: sending an entry tells whoever decides, naming it, and not who sent it nor someone who only reads.
func TestAC20_1_SendingAnEntryTellsWhoeverDecidesAndNotWhoSentIt(t *testing.T) {
	a := approved(t, started)
	_, reader := a.member("B", "ReadProject", "SeeReports")
	_, field := a.member("C", fieldPermissions...)
	entry := a.fieldEntry(field, true)
	if notes := a.toldOfEntries(a.token); len(notes) != 1 || notes[0]["kind"] != "entrySubmitted" || notes[0]["entryId"] != entry {
		t.Errorf("whoever decides: %v", notes)
	}
	if notes := a.told(field); len(notes) != 0 {
		t.Errorf("who sent it: %v", notes)
	}
	if notes := a.told(reader); len(notes) != 0 {
		t.Errorf("who only reads: %v", notes)
	}
}

// UC-036: a draft tells nobody; sending it later tells whoever decides.
func TestUC036_ADraftTellsNobodyAndSendingItLaterTellsWhoeverDecides(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	draft := a.fieldEntry(field, false)
	if notes := a.toldOfEntries(a.token); len(notes) != 0 {
		t.Errorf("a draft told: %v", notes)
	}
	if code, answer := a.Ask("POST", a.path+"/entries/"+draft+"/submit", ``, field); code != 200 {
		t.Fatalf("submit: %d %v", code, answer)
	}
	if notes := a.toldOfEntries(a.token); len(notes) != 1 || notes[0]["kind"] != "entrySubmitted" {
		t.Errorf("sent later: %v", notes)
	}
}

// AC-20.1, FR-20: a decision tells the entry's author, approving and rejecting alike; nobody is told of their own.
func TestAC20_1_ADecisionTellsTheEntrysAuthorAndNobodyOfTheirOwn(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	approved, rejected := a.fieldEntry(field, true), a.fieldEntry(field, true)
	a.approve(approved)
	if code, answer := a.Ask("POST", a.path+"/entries/"+rejected+"/reject", `{"reason":"ناقص"}`, a.token); code != 200 {
		t.Fatalf("reject: %d %v", code, answer)
	}
	notes := a.told(field)
	if len(notes) != 2 || notes[0]["kind"] != "entryRejected" || notes[0]["entryId"] != rejected || notes[1]["kind"] != "entryApproved" || notes[1]["entryId"] != approved {
		t.Errorf("the author: %v", notes)
	}
	own := a.sent(a.item, a.table, 300)
	a.approve(own)
	for _, note := range a.told(a.token) {
		if note["entryId"] == own && note["kind"] != "entrySubmitted" {
			t.Errorf("told of their own decision: %v", note)
		}
	}
}

// UC-036: only one's own notification can be marked seen.
func TestUC036_MarkingOneReadChangesOnlyYourOwn(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	a.fieldEntry(field, true)
	a.failsAtEveryCall("/notifications")
	note := a.toldOfEntries(a.token)[0]["id"].(string)
	if code, _ := a.Ask("POST", "/notifications/"+note+"/read", ``, field); code != 404 {
		t.Errorf("someone else's: %d", code)
	}
	if a.toldOfEntries(a.token)[0]["isRead"] != false {
		t.Error("marked by someone else")
	}
	if code, answer := a.AskEachCallFailing("POST", "/notifications/"+note+"/read", ``, a.token); code != 200 {
		t.Fatalf("one's own: %d %v", code, answer)
	}
	if a.toldOfEntries(a.token)[0]["isRead"] != true {
		t.Error("not marked")
	}
}

// UC-036: deleting an entry takes what was told about it, from everyone.
func TestUC036_DeletingAnEntryTakesWhatWasToldAboutIt(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("C", fieldPermissions...)
	entry := a.fieldEntry(field, true)
	if code, answer := a.Ask("POST", a.path+"/entries/"+entry+"/reject", `{"reason":"ناقص"}`, a.token); code != 200 {
		t.Fatalf("reject: %d %v", code, answer)
	}
	if code, answer := a.Ask("DELETE", a.path+"/entries/"+entry, ``, field); code != 200 {
		t.Fatalf("delete: %d %v", code, answer)
	}
	if notes, theirs := a.toldOfEntries(a.token), a.toldOfEntries(field); len(notes) != 0 || len(theirs) != 0 {
		t.Errorf("left after the delete: %v, %v", notes, theirs)
	}
}

// BR-33: someone who left a project is no longer shown what they were told of it.
func TestBR33_SomeoneWhoLeftAProjectIsNoLongerToldOfIt(t *testing.T) {
	a := approved(t, started)
	decider, deciding := a.member("B", "ReadProject", "ApproveEntries")
	_, field := a.member("C", fieldPermissions...)
	a.fieldEntry(field, true)
	if notes := a.told(deciding); len(notes) != 1 {
		t.Fatalf("before leaving: %v", notes)
	}
	a.Exec("DELETE FROM project_permissions WHERE user_id = ?", decider)
	if notes := a.told(deciding); len(notes) != 0 {
		t.Errorf("after leaving: %v", notes)
	}
}

// UC-036: nobody reads notifications without signing in.
func TestUC036_NobodyReadsThemWithoutSigningIn(t *testing.T) {
	a := approved(t, started)
	if code, _ := a.Ask("GET", "/notifications", ``, ""); code != 401 {
		t.Errorf("unsigned: %d", code)
	}
}

// UC-036, findings row 214: the admin's decision tells the project's manager, in a notification naming no entry; one about an entry names it
// in a row of its own.
func TestR214_TheAdminsDecisionTellsTheManagerAndNamesNoEntryWhileOneAboutAnEntryNamesIt(t *testing.T) {
	a := approved(t, started)
	adminID, admin := a.Person("admin")
	a.Exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), adminID)
	decided := map[string]string{}
	for _, decision := range []string{"approve", "reject"} {
		_, manager := a.Person("manager-" + decision)
		_, started := a.Ask("POST", "/projects", `{"name":"مشروع `+decision+`","startDate":"2026-11-01","units":[]}`, manager)
		path := "/projects/" + testapi.Field(started, "id").(string)
		if code, answer := a.Ask("POST", path+"/"+decision, `{"reason":"ناقص"}`, admin); code != 200 {
			t.Fatalf("%s: %d %v", decision, code, answer)
		}
		decided[decision] = manager
	}
	for decision, kind := range map[string]string{"approve": "projectApproved", "reject": "projectRejected"} {
		notes := a.told(decided[decision])
		if len(notes) != 1 || notes[0]["kind"] != kind || notes[0]["entryId"] != uuid.Nil.String() {
			t.Errorf("the %s's manager: %v", decision, notes)
		}
		if got := a.Count("SELECT count(*) FROM notification_entries WHERE notification_id = ?", notes[0]["id"]); got != 0 {
			t.Errorf("the %s's notification names an entry: %d", decision, got)
		}
	}
	_, field := a.member("C", fieldPermissions...)
	entry := a.fieldEntry(field, true)
	note := a.toldOfEntries(a.token)[0]
	if got := a.Count("SELECT count(*) FROM notification_entries WHERE notification_id = ? AND entry_id = ?", note["id"], entry); got != 1 {
		t.Errorf("the entry's notification names it in %d rows", got)
	}
}

// Findings rows 213, 214: the database keeps a notification naming its project, and refuses one naming no project or an entry that is not.
func TestR213_R214_TheDatabaseKeepsANotificationNamingItsProjectAndRefusesWhatIsNot(t *testing.T) {
	a := approved(t, started)
	user, _ := a.Person("someone")
	project := strings.TrimPrefix(a.path, "/projects/")
	insert := `INSERT INTO notifications (id, user_id, project_id, kind, at, is_read) VALUES (?, ?, ?, 3, '2026-11-16T10:00:00.0000000Z', 0)`
	kept := uuid.NewString()
	if err := a.Database.Exec(context.Background(), insert, kept, user, project); err != nil {
		t.Fatalf("a notification naming its project: %v", err)
	}
	if err := a.Database.Exec(context.Background(), insert, uuid.NewString(), user, uuid.NewString()); err == nil {
		t.Error("a notification naming no project was kept")
	}
	if err := a.Database.Exec(context.Background(), `INSERT INTO notification_entries (notification_id, entry_id) VALUES (?, ?)`, kept, uuid.NewString()); err == nil {
		t.Error("a notification naming an entry that is not was kept")
	}
}
