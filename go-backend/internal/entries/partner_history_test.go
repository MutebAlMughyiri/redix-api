// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// partnerNamed adds a partner called name, their own login when login is not empty, and is their id.
func (a project) partnerNamed(name, login string) string {
	a.t.Helper()
	body := `{"name":"` + name + `"}`
	if login != "" {
		body = `{"name":"` + name + `","userId":"` + login + `"}`
	}
	if code, answer := a.Ask("POST", a.path+"/partners", body, a.token); code >= 300 {
		a.t.Fatalf("adding %s: %d %v", name, code, answer)
	}
	_, listed := a.Ask("GET", a.path+"/partners", ``, a.token)
	for _, partner := range listed.([]any) {
		if testapi.Field(partner, "name") == name {
			return testapi.Field(partner, "id").(string)
		}
	}
	a.t.Fatalf("%s is not listed", name)
	return ""
}

// moved records an approved capital movement of amount for partner: put in, or taken out when out, by the choice of its movement type that says
// minus (BR-05, BR-06).
func (a project) moved(partner string, amount int, out bool) {
	a.t.Helper()
	id := a.movement(partner, amount, out, true, a.token)
	if code, answer := a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+id+`"]}`, a.token); code != 200 {
		a.t.Fatalf("approving the movement: %d %v", code, answer)
	}
}

// capitalItem is the project's رأس المال item.
func (a project) capitalItem() string {
	a.t.Helper()
	var item string
	if err := a.Database.Read.QueryRow(`SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.type = 6`,
		strings.TrimPrefix(a.path, "/projects/")).Scan(&item); err != nil {
		a.t.Fatal(err)
	}
	return item
}

// movement records a capital movement of amount for partner as token's holder, put in or taken out when out, sent for approval when submit and
// kept a draft otherwise, and is its id.
func (a project) movement(partner string, amount int, out, submit bool, token string) string {
	a.t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	if code, answer := a.Ask("POST", a.path+"/entries", a.movementBody(id, partner, amount, out, submit, nil), token); code != 201 {
		a.t.Fatalf("the movement of %d: %d %v", amount, code, answer)
	}
	return id
}

// movementBody is capital movement id of amount for partner as Add entry sends it, put in, or taken out when out, by the choice of its
// movement type whose sign says so, with extra's fields.
func (a project) movementBody(id, partner string, amount int, out, submit bool, extra map[string]any) string {
	a.t.Helper()
	item := a.capitalItem()
	var key, choices string
	if err := a.Database.Read.QueryRow(`SELECT key, choices FROM item_columns WHERE item_id = ? AND choices LIKE '%sign%'`, item).Scan(&key, &choices); err != nil {
		a.t.Fatal(err)
	}
	var listed []struct {
		ID   string `json:"id"`
		Sign any    `json:"sign"`
	}
	if err := json.Unmarshal([]byte(choices), &listed); err != nil {
		a.t.Fatal(err)
	}
	sign := map[bool][2]any{false: {"plus", 1.0}, true: {"minus", 2.0}}[out]
	values := map[string]string{}
	for _, choice := range listed {
		if choice.Sign == sign[0] || choice.Sign == sign[1] {
			values[key] = choice.ID
		}
	}
	body := map[string]any{"id": id, "itemId": item, "tableId": partner, "date": a.Clock.Now().Format("2006-01-02"), "amount": amount, "accountId": a.account,
		"description": "", "columnValues": values, "submit": submit}
	maps.Copy(body, extra)
	sent, _ := json.Marshal(body)
	return string(sent)
}

// partnerLines is each line of the partner history at query as token reads it: its kind and its partner.
func (a project) partnerLines(query, token string) []string {
	a.t.Helper()
	var lines []string
	for _, line := range a.lines(a.path+"/partners/history"+query, token) {
		lines = append(lines, line["kind"].(string)+" "+line["partner"].(string))
	}
	return lines
}

// redix-app #101: each partner action and each approved capital movement is a line, newest first: who the partner is, the name they had, the
// login they were given, the amount and the account.
func TestUC101_EachPartnerActionAndApprovedCapitalMovementIsALineNewestFirst(t *testing.T) {
	a := approved(t, started)
	member, _ := a.member("B", "ReadProject")
	first := a.partnerNamed("خالد م", "")
	if code, _ := a.Ask("PUT", a.path+"/partners/"+first, `{"name":"خالد"}`, a.token); code != 200 {
		t.Fatalf("renaming: %d", code)
	}
	if code, _ := a.Ask("PUT", a.path+"/partners/"+first, `{"name":"خالد","userId":"`+member.String()+`"}`, a.token); code != 200 {
		t.Fatalf("giving a login: %d", code)
	}
	a.moved(first, 1000, false)
	a.moved(first, 200, true)
	second := a.partnerNamed("نور", "")
	if code, _ := a.Ask("DELETE", a.path+"/partners/"+second, ``, a.token); code != 200 {
		t.Fatalf("deleting: %d", code)
	}
	lines := a.lines(a.path+"/partners/history", a.token)
	var kinds []string
	for _, line := range lines {
		kinds = append(kinds, line["kind"].(string))
	}
	if want := []string{"partnerDeleted", "partnerCreated", "capitalOut", "capitalIn", "partnerAccount", "partnerChanged", "partnerCreated"}; !slices.Equal(kinds, want) {
		t.Fatalf("the lines: %v, want %v", kinds, want)
	}
	if lines[0]["partner"] != "نور" || lines[len(lines)-1]["partner"] != "خالد" {
		t.Errorf("the first line is %v's, the last %v's", lines[0]["partner"], lines[len(lines)-1]["partner"])
	}
	if lines[5]["nameWas"] != "خالد م" || lines[4]["login"] != "B" {
		t.Errorf("the name was %v, the login %v", lines[5]["nameWas"], lines[4]["login"])
	}
	if lines[3]["amount"] != 1000.0 || lines[3]["partner"] != "خالد" || lines[3]["account"] == "" {
		t.Errorf("the capital in: %v", lines[3])
	}
}

// Adding a partner with their own login writes History for the partner and the login alone.
func TestUC101_AddingAPartnerRecordsThePartnerAndTheirLoginAlone(t *testing.T) {
	a := approved(t, started)
	member, _ := a.member("B", "ReadProject")
	before := a.Count(`SELECT count(*) FROM history`)
	partner := a.partnerNamed("خالد", member.String())
	rows, err := a.Database.Read.Query(`SELECT table_name FROM history WHERE record_id = ? ORDER BY table_name`, partner)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, table)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tables, []string{"PartnerUsers", "Partners"}) {
		t.Errorf("the partner's History: %v", tables)
	}
	if added := a.Count(`SELECT count(*) FROM history`) - before; added != 2 {
		t.Errorf("adding the partner wrote %d History rows, want 2", added)
	}
}

// Findings row 214: a partner added with a login is one line, and taking the login away is a line with none.
func TestR214_APartnerAddedWithALoginIsOneLineAndTakingTheLoginAwayIsALineWithNone(t *testing.T) {
	a := approved(t, started)
	member, _ := a.member("B", "ReadProject")
	partner := a.partnerNamed("خالد", member.String())
	if code, _ := a.Ask("PUT", a.path+"/partners/"+partner, `{"name":"خالد"}`, a.token); code != 200 {
		t.Fatalf("taking the login: %d", code)
	}
	var said []string
	for _, line := range a.lines(a.path+"/partners/history", a.token) {
		said = append(said, line["kind"].(string)+" "+line["login"].(string))
	}
	if want := []string{"partnerAccount ", "partnerCreated "}; !slices.Equal(said, want) {
		t.Errorf("the lines: %q, want %q", said, want)
	}
}

// redix-app #104 R4: what was typed keeps the lines whose partner or amount holds it, whichever way its Arabic is spelled.
func TestR104_WhatWasTypedKeepsTheLinesWhosePartnerOrAmountHoldItWhicheverWayArabicIsSpelled(t *testing.T) {
	a := approved(t, started)
	first, second := a.partnerNamed("خالد", ""), a.partnerNamed("نور", "")
	a.moved(first, 1500, false)
	a.moved(second, 700, false)
	if got := a.partnerLines("?text="+url.QueryEscape("نُور"), a.token); !slices.Equal(got, []string{"capitalIn نور", "partnerCreated نور"}) {
		t.Errorf("نُور keeps %v", got)
	}
	if got := a.partnerLines("?text=1,500", a.token); !slices.Equal(got, []string{"capitalIn خالد"}) {
		t.Errorf("1,500 keeps %v", got)
	}
}

// redix-app #101: one partner's lines are kept alone. TestR5_AHistoryIsFilteredByKindAndPersonAndSearched proves the person's.
func TestUC101_OnePartnersLinesAreKeptAlone(t *testing.T) {
	a := approved(t, started)
	first, second := a.partnerNamed("خالد", ""), a.partnerNamed("سعد", "")
	a.moved(second, 500, false)
	for _, line := range a.partnerLines("?partner="+first, a.token) {
		if !strings.HasSuffix(line, " خالد") {
			t.Errorf("one partner's lines hold %q", line)
		}
	}
}

// BR-31: someone shown chosen partners sees only their lines, someone shown none sees none, and asking for a partner not shown is refused.
// UC-101, BR-31, #184: someone a partner's table is unticked for reads none of that partner's lines, and is refused it by name; someone it is
// ticked for reads them.
func TestUC101_BR31_SomeoneReadsTheLinesOfThePartnersTickedForThemAndNoneOfTheOthers(t *testing.T) {
	a := approved(t, started)
	narrowed, narrowedToken := a.member("B", "ReadProject")
	_, otherToken := a.member("C", "ReadProject")
	a.partnerNamed("خالد", "")
	second := a.partnerNamed("سعد", "")
	a.moved(second, 500, false)
	if code, answer := a.Ask("POST", a.path+"/users/"+narrowed.String()+"/tables", `{"seen":false,"tableIds":["`+second+`"]}`, a.token); code != 200 {
		t.Fatalf("unticking سعد: %d %v", code, answer)
	}
	for _, line := range a.partnerLines("", narrowedToken) {
		if !strings.HasSuffix(line, " خالد") {
			t.Errorf("someone who sees خالد alone reads %q", line)
		}
	}
	if lines := a.partnerLines("", otherToken); len(lines) == 0 {
		t.Error("someone who sees every partner reads none")
	}
	if code, answer := a.Ask("GET", a.path+"/partners/history?partner="+second, ``, narrowedToken); code != 400 || testapi.Field(answer, "code") != "unknownPartner" {
		t.Errorf("asking for a partner not seen: %d %v", code, answer)
	}
}
