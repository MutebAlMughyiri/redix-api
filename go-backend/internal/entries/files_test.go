// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

// kept uploads a PDF of its own called name as the project's file; it is the file's id.
func (a project) kept(name string) string {
	a.t.Helper()
	code, answer := a.AskWithFile(a.path+"/attachments", name, []byte("%PDF-1.4 "+name), a.token, nil)
	if code >= 300 {
		a.t.Fatalf("keeping %s: %d %v", name, code, answer)
	}
	return answer["id"].(string)
}

// Findings row 345: an edit that sends back a file the entry already holds beside its own - one shared onto it later - replaces the entry's
// own file and keeps the shared one once, never breaking the files' key.
func TestRow345_AnEditSendingBackAFileTheEntryHoldsKeepsItOnce(t *testing.T) {
	a := approved(t, started)
	own, shared := a.kept("own.pdf"), a.kept("shared.pdf")
	id := uuid.Must(uuid.NewV7()).String()
	entry := func(file string) string {
		body, _ := json.Marshal(map[string]any{"id": id, "itemId": a.item, "tableId": a.table, "date": "2026-11-16", "movement": "plus", "amount": 100, "accountId": a.account,
			"paymentMethodId": a.method, "description": "", "columnValues": map[string]string{}, "attachmentId": file})
		return string(body)
	}
	if code, answer := a.Ask("POST", a.path+"/entries", entry(own), a.token); code != 201 {
		t.Fatalf("recording: %d %v", code, answer)
	}
	a.Clock.Advance(1)
	if code, answer := a.Ask("POST", a.path+"/entries/"+id+"/invoice", `{"attachmentId":"`+shared+`"}`, a.token); code != 200 {
		t.Fatalf("sharing a file onto it: %d %v", code, answer)
	}
	if code, answer := a.Ask("PUT", a.path+"/entries/"+id, entry(shared), a.token); code != 200 {
		t.Fatalf("the edit sending back the shared file: %d %v", code, answer)
	}
	if held := a.Count(`SELECT count(*) FROM entry_attachments WHERE entry_id = ?`, id); held != 1 {
		t.Errorf("the entry holds %d files, want the shared one alone", held)
	}
}

// Findings row 350: an item's tables each count the approved entries they hold, counted in the database; a draft or one waiting is not counted.
func TestRow350_EachTableCountsItsApprovedEntries(t *testing.T) {
	a := approved(t, started)
	var ids []string
	for _, amount := range []int{100, 200, 300} {
		id := uuid.Must(uuid.NewV7()).String()
		body, _ := json.Marshal(map[string]any{"id": id, "itemId": a.item, "tableId": a.table, "date": "2026-11-16", "movement": "plus", "amount": amount, "accountId": a.account,
			"paymentMethodId": a.method, "description": "", "columnValues": map[string]string{}, "submit": amount != 300})
		if code, answer := a.Ask("POST", a.path+"/entries", string(body), a.token); code != 201 {
			t.Fatalf("recording %d: %d %v", amount, code, answer)
		}
		ids = append(ids, id)
	}
	if code, answer := a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+ids[0]+`","`+ids[1]+`"]}`, a.token); code != 200 {
		t.Fatalf("approving: %d %v", code, answer)
	}
	_, tables := a.Ask("GET", a.path+"/items/"+a.item+"/tables", ``, a.token)
	counted := map[any]any{}
	for _, table := range tables.([]any) {
		counted[table.(map[string]any)["id"]] = table.(map[string]any)["count"]
	}
	if counted[a.table] != 2.0 {
		t.Errorf("the table counts %v, want the two approved: %v", counted[a.table], counted)
	}
}
