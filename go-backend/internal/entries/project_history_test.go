// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

var started = time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)

// member adds a person called name to the project, holding permissions, and is their id and a token of theirs.
func (a project) member(name string, permissions ...string) (uuid.UUID, string) {
	id, token := a.Person(name)
	for _, permission := range permissions {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), strings.TrimPrefix(a.path, "/projects/"),
			id, permission)
	}
	return id, token
}

// lines is the page a history at path answers token, newest first.
func (a project) lines(path, token string) []map[string]any {
	a.t.Helper()
	code, answer := a.Ask("GET", path, ``, token)
	if code != 200 {
		a.t.Fatalf("%s answered %d: %v", path, code, answer)
	}
	var lines []map[string]any
	for _, line := range answer.([]any) {
		lines = append(lines, line.(map[string]any))
	}
	return lines
}

// said is each line of the page a history at path answers token, as what was done to what, and its name when it has one: "created unit B3".
func (a project) said(path, token string) []string {
	a.t.Helper()
	var said []string
	for _, line := range a.lines(path, token) {
		words := line["action"].(string) + " " + line["thing"].(string)
		if name := line["name"].(string); name != "" {
			words += " " + name
		}
		said = append(said, words)
	}
	return said
}

// UC-069 R6 (R9, R14), redix-api #190 R8: «سجلي» is every line of one's own login, whoever wrote it - a sign-in by code, one by fingerprint -, and
// never another's or a hash.
func TestR6_MyHistoryIsMyOwnLoginsLinesAlone(t *testing.T) {
	a := approved(t, started)
	saraID, _ := a.member("سارة", "ReadProject")
	a.member("علي", "ReadProject")
	a.Ask("PUT", "/users/"+saraID.String(), `{"displayName":"سارة","mobile":"","email":"sara@example.test"}`, a.token)
	_, session := a.Ask("POST", "/auth/biometrics", `{"on":true}`, testapi.Field(a.SignIn("sara@example.test"), "accessToken").(string))
	a.Exec(`UPDATE devices SET refresh_expires_at = '2026-11-16T09:00:00.0000000Z' WHERE uses_biometrics = 1`)
	a.Ask("POST", "/auth/refresh", `{"refreshToken":"`+testapi.Field(session, "refreshToken").(string)+`"}`, "")
	lines := a.lines("/me/history", a.Token(saraID))
	var kinds []string
	for _, line := range lines {
		kinds = append(kinds, line["kind"].(string)+" by "+line["by"].(string))
	}
	if want := []string{"fingerprint by سارة", "biometricsOn by سارة", "signIn by سارة", "changed by x"}; !slices.Equal(kinds, want) {
		t.Errorf("Sara's own history:\n got %q\nwant %q", kinds, want)
	}
	if signIns := a.lines("/me/history?area=signIn", a.Token(saraID)); len(signIns) != 2 {
		t.Errorf("the sign-ins' lines alone: %v", signIns)
	}
	if typed := a.lines("/me/history?text=x", a.Token(saraID)); len(typed) != 1 || typed[0]["by"] != "x" {
		t.Errorf("what holds the typed word: %v", typed)
	}
	if got := a.said(a.path+"/history", a.token); slices.ContainsFunc(got, func(line string) bool { return strings.Contains(line, "sign") }) {
		t.Errorf("a login's line in the project's history: %q", got)
	}
	if _, answer := a.Ask("GET", "/me/history", ``, a.token); len(answer.([]any)) != 0 {
		t.Errorf("the manager reads Sara's lines as their own: %v", answer)
	}
	sent := a.Send("GET", "/me/history", ``, "Authorization", "Bearer "+a.Token(saraID))
	if strings.Contains(sent.Body.String(), "Hash") || strings.Contains(sent.Body.String(), "$") {
		t.Errorf("a hash in my history: %s", sent.Body.String())
	}
}

// UC-069 R7 (R11, D3): every line keeps the trace id of the request that wrote it, so two requests in the same instant are two lines.
func TestR7_EveryLineKeepsTheTraceIdOfTheRequestThatWroteIt(t *testing.T) {
	a := approved(t, started)
	sent := a.Send("POST", a.path+"/units", `{"name":"B6"}`, "Authorization", "Bearer "+a.token, "traceparent", "00-11111111111111111111111111111111-2222222222222222-01")
	var kept string
	if err := a.Database.Read.QueryRow("SELECT trace_id FROM history WHERE table_name = 'Units' ORDER BY id DESC LIMIT 1").Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if kept != sent.Header().Get("X-Trace-Id") || !strings.HasPrefix(kept, "00-11111111111111111111111111111111-") {
		t.Errorf("the line's trace id %q, the answer's %q", kept, sent.Header().Get("X-Trace-Id"))
	}
	a.Ask("POST", a.path+"/units", `{"name":"B7"}`, a.token)
	a.Ask("POST", a.path+"/units", `{"name":"B8"}`, a.token)
	if got := a.said(a.path+"/history", a.token)[:2]; !slices.Equal(got, []string{"created unit B8", "created unit B7"}) {
		t.Errorf("two requests at one instant: %q", got)
	}
}

// redix-api #87 R8: the project history is read a batch at a time, and its pages still hold every line the person may see, once each, newest
// first: a request of 701 lines spanning the end of a batch is one line, as its account's line stands for its custody lines; a page that begins
// inside a request leaves that request's custody lines hidden as the whole request does.
func TestR87_8_APagedHistoryShowsEveryLineOnceAcrossBatches(t *testing.T) {
	a := approved(t, started)
	base := len(a.everyPage(a.path + "/history"))
	a.longHistory()

	all := a.everyPage(a.path + "/history")
	for _, line := range all {
		if line["thing"] == "custody" {
			t.Errorf("a custody line shows although its request's account line stands for it: %v", line["id"])
		}
	}
	if want := base + 300 + 1 + 450 + 1 + 450; len(all) != want {
		t.Errorf("%d lines across the pages, want %d", len(all), want)
	}
	var mid int64
	if err := a.Database.Read.QueryRow(`SELECT max(id) FROM history WHERE trace_id = 'mid'`).Scan(&mid); err != nil {
		t.Fatal(err)
	}
	for _, line := range a.lines(a.path+"/history?before="+strconv.FormatInt(mid, 10), a.token) {
		if line["thing"] == "custody" {
			t.Errorf("a page beginning inside a request shows its custody line %v", line["id"])
		}
	}
}

// everyPage is every line of the history at from, page after page, each page after the last line of the one before; it fails the test when a
// line repeats or comes out of order (#87 R8).
func (a project) everyPage(from string) []map[string]any {
	a.t.Helper()
	var all []map[string]any
	for path := from; ; {
		page := a.lines(path, a.token)
		for _, line := range page {
			if len(all) > 0 && line["id"].(float64) >= all[len(all)-1]["id"].(float64) {
				a.t.Fatalf("line %v repeats or breaks the order after %v", line["id"], all[len(all)-1]["id"])
			}
			all = append(all, line)
		}
		if len(page) < 50 {
			return all
		}
		path = from + "?before=" + strconv.FormatInt(int64(page[len(page)-1]["id"].(float64)), 10)
	}
}

// longHistory writes 1,932 lines into the project's History, more than three batches: single requests around a request of 701 lines (an account's
// line and 700 custody lines) spanning a batch's end, and a request of 31 a page can begin inside, its account's line written last.
func (a project) longHistory() {
	a.t.Helper()
	project := strings.TrimPrefix(a.path, "/projects/")
	var manager string
	if err := a.Database.Read.QueryRow(`SELECT user_id FROM history WHERE project_id = ? LIMIT 1`, project).Scan(&manager); err != nil {
		a.t.Fatal(err)
	}
	write := func(count int, table, trace string) {
		a.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
			INSERT INTO history (at, project_id, user_id, action, table_name, record_id, before, after, trace_id)
			SELECT '2026-11-16T10:00:00.0000000Z', ?, ?, 'Update', ?, ?, '{}', '{"Name":"حساب المؤسسة","UserId":"`+manager+`"}',
				CASE WHEN ? = '' THEN 'single-' || hex(randomblob(8)) ELSE ? END FROM n`, count, project, manager, table, a.account, trace, trace)
	}
	write(300, "Accounts", "")
	write(1, "Accounts", "big")
	write(700, "AccountCustodians", "big")
	write(450, "Accounts", "")
	write(30, "AccountCustodians", "mid")
	write(1, "Accounts", "mid")
	write(450, "Accounts", "")
}

// redix-api #141 D1, #87: each history screen read a batch at a time answers 500 when the database fails at any of its calls - a batch, the rest
// of a request, what History knows of a record - and writes no History line.
func TestR87_AFailingDatabaseAtAnyCallOfAHistoryScreenAnswers500(t *testing.T) {
	a := approved(t, started)
	a.longHistory()
	a.failsAtEveryCall(a.path+"/history", a.path+"/history?before=1500", a.path+"/accounts/history",
		a.path+"/approvals/history", "/me/history")
}

// failsAtEveryCall fails the test unless each of paths answers 500 and writes no History line when the database fails at any of its calls
// (#141 D1, #87).
func (a project) failsAtEveryCall(paths ...string) {
	a.t.Helper()
	for _, path := range paths {
		a.EachCallFails("GET", path, ``, "Authorization", "Bearer "+a.token)
	}
}
