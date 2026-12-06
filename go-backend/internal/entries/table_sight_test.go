// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// sighted is a project whose item has two groups, its general one and «الأعمدة», with an approved entry of 100 in the first and one of 200 in the
// second, and Sara, who records, approves and sees reports there.
type sighted struct {
	project
	group, seenEntry, unseenEntry string
	sara                          uuid.UUID
	saraToken                     string
}

func newSighted(t *testing.T) sighted {
	a := sighted{project: approved(t, started)}
	a.group = a.tableNamed("الأعمدة")
	a.sara, a.saraToken = a.member("سارة", "RecordEntries", "ApproveEntries", "SeeReports", "ReadProject")
	a.seenEntry, a.unseenEntry = a.sent(a.table, 100, a.token), a.sent(a.group, 200, a.token)
	if code, answer := a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+a.seenEntry+`","`+a.unseenEntry+`"]}`, a.saraToken); code != 200 {
		t.Fatalf("approve: %d %v", code, answer)
	}
	return a
}

// sent records an entry of amount into table and sends it for approval, as token; it is the entry's id.
func (a sighted) sent(table string, amount int, token string) string {
	a.t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	if code, answer := a.Ask("POST", a.path+"/entries", a.typed(id, table, amount), token); code != 201 {
		a.t.Fatalf("recording into %s: %d %v", table, code, answer)
	}
	return id
}

func (a sighted) typed(id, table string, amount int) string {
	typed, _ := json.Marshal(map[string]any{"id": id, "itemId": a.item, "tableId": table, "date": "2026-11-10", "movement": "plus", "amount": amount, "accountId": a.account,
		"paymentMethodId": a.method, "description": "", "columnValues": map[string]string{}, "submit": true})
	return string(typed)
}

// tick ticks tables for Sara when seen and unticks them otherwise, in one request, as the manager; it is the status answered.
func (a sighted) tick(seen bool, tables ...string) int {
	code, _ := a.Ask("POST", a.path+"/users/"+a.sara.String()+"/tables", `{"seen":`+strconv.FormatBool(seen)+`,"tableIds":["`+strings.Join(tables, `","`)+`"]}`, a.token)
	return code
}

// redix-api #106: every route the sight reaches answers 500 wherever the database fails, and the changes among them write nothing.
func TestR106_EveryRouteTheSightReachesAnswersAFailingDatabase(t *testing.T) {
	a := newSighted(t)
	a.tick(false, a.group)
	sara, manager := "Bearer "+a.saraToken, "Bearer "+a.token
	person := `{"displayName":"B","mobile":"","email":"b@example.com","permissions":["RecordEntries"],
		"unseenTableIds":["` + a.group + `"]}`
	steps := []struct{ method, path, body, token string }{
		{"GET", a.path + "/tables", ``, sara},
		{"GET", a.path + "/entries", ``, sara},
		{"GET", a.path + "/entries/" + a.seenEntry, ``, sara},
		{"GET", a.path + "/entries/pending", ``, sara},
		{"GET", a.path + "/approvals/history", ``, sara},
		{"GET", a.path + "/summary", ``, sara},
		{"GET", a.path + "/accounts", ``, sara},
		{"GET", a.path + "/reports/items/" + a.item, ``, sara},
		{"GET", a.path + "/items/" + a.item + "/tables", ``, sara},
		{"GET", "/projects", ``, sara},
		{"PUT", a.path + "/entries/" + a.seenEntry + "/description", `{"description":"x"}`, sara},
		{"POST", a.path + "/entries", a.typed(uuid.Must(uuid.NewV7()).String(), a.table, 10), manager},
		{"POST", a.path + "/users", person, manager},
		{"POST", a.path + "/users/" + a.sara.String() + "/tables", `{"seen":true,"tableIds":["` + a.group + `","` + a.table + `"]}`, manager},
		{"POST", a.path + "/users/" + a.sara.String() + "/tables", `{"seen":false,"tableIds":["` + a.group + `","` + a.table + `"]}`, manager},
		{"POST", a.path + "/users/" + a.sara.String() + "/tables", `{"seen":false,"tableIds":["` + uuid.NewString() + `"]}`, manager},
	}
	for _, step := range steps {
		a.EachCallFails(step.method, step.path, step.body, "Authorization", step.token)
	}
}
