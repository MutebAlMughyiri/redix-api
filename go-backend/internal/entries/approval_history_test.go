// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"slices"
	"strings"
	"testing"
)

// decided is a project whose manager, called المالي, approved a purchase of 1150 and then rejected one of 300 because «فاتورة مكررة».
func decided(t *testing.T) project {
	a := approved(t, started)
	kept := a.sent(a.item, a.table, 1150)
	if code, answer := a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+kept+`"]}`, a.token); code != 200 {
		t.Fatalf("approving: %d %v", code, answer)
	}
	refused := a.sent(a.item, a.table, 300)
	if code, answer := a.Ask("POST", a.path+"/entries/"+refused+"/reject", `{"reason":"فاتورة مكررة"}`, a.token); code != 200 {
		t.Fatalf("rejecting: %d %v", code, answer)
	}
	a.Exec(`UPDATE users SET display_name = 'المالي' WHERE id IN (SELECT user_id FROM history WHERE project_id = ?)`, strings.TrimPrefix(a.path, "/projects/"))
	return a
}

// AC-19.1, redix-api #107 R4: a rejection with no reason is refused reasonRequired, one past 500 characters invalidReason, one word for each
// check, as a registered project's and a permission request's are.
func TestR4_ARejectionsReasonAnswersOneWordForEachCheck(t *testing.T) {
	a := approved(t, started)
	waiting := a.sent(a.item, a.table, 300)
	for reason, want := range map[string]string{"  ": "reasonRequired", strings.Repeat("س", 501): "invalidReason"} {
		if code, answer := a.Ask("POST", a.path+"/entries/"+waiting+"/reject", `{"reason":"`+reason+`"}`, a.token); code != 400 || answer.(map[string]any)["code"] != want {
			t.Errorf("reason %.20q: %d %v, want %s", reason, code, answer, want)
		}
	}
}

// kinds is each line's kind of the approval history at query, newest first.
func (a project) kinds(query string) []string {
	a.t.Helper()
	var kinds []string
	for _, line := range a.lines(a.path+"/approvals/history"+query, a.token) {
		kinds = append(kinds, line["kind"].(string))
	}
	return kinds
}

// The owner, 12 Nov 2026: every approval and rejection is a line, newest first, saying who decided, on which item, for how much, a rejection
// with its reason.
func TestOwner12Nov_EachApprovalAndRejectionIsALineNewestFirst_ARejectionWithItsReason(t *testing.T) {
	a := decided(t)
	lines := a.lines(a.path+"/approvals/history", a.token)
	if len(lines) != 2 || lines[0]["kind"] != "rejected" || lines[1]["kind"] != "approved" {
		t.Fatalf("the lines: %v", lines)
	}
	if lines[0]["amount"] != 300.0 || lines[0]["reason"] != "فاتورة مكررة" || lines[1]["amount"] != 1150.0 || lines[1]["reason"] != "" {
		t.Errorf("the decisions: %v", lines)
	}
	for _, line := range lines {
		if line["by"] != "المالي" || line["item"] == "" {
			t.Errorf("a line says %v by %v on %v", line["kind"], line["by"], line["item"])
		}
	}
}

// The owner, 12 Nov 2026: a kind keeps the decisions on entries of that kind, and anything else keeps every one.
func TestOwner12Nov_AKindKeepsTheDecisionsOnEntriesOfThatKind_AndAnythingElseKeepsEvery(t *testing.T) {
	a := decided(t)
	for query, want := range map[string]int{"?kind=purchase": 2, "?kind=contractorPayment": 0, "?kind=": 2} {
		if got := len(a.kinds(query)); got != want {
			t.Errorf("%q keeps %d lines, want %d", query, got, want)
		}
	}
}

// redix-app #104 R4: what was typed keeps the lines whose reason or amount holds it, whichever way its Arabic is spelled.
func TestR104_WhatWasTypedKeepsTheLinesWhoseReasonOrAmountHoldsIt(t *testing.T) {
	a := decided(t)
	if got := a.kinds("?text=" + "%D9%85%D9%83%D8%B1%D8%B1%D9%87"); !slices.Equal(got, []string{"rejected"}) {
		t.Errorf("مكرره keeps %v", got)
	}
	if got := a.kinds("?text=1150"); !slices.Equal(got, []string{"approved"}) {
		t.Errorf("1150 keeps %v", got)
	}
}

// The owner, 12 Nov 2026: another project's decisions are not in a project's approval history.
func TestOwner12Nov_AnotherProjectsDecisionsAreNotInIt(t *testing.T) {
	decided(t)
	other := approved(t, started)
	if lines := other.lines(other.path+"/approvals/history", other.token); len(lines) != 0 {
		t.Errorf("another project's history holds %d lines", len(lines))
	}
}

// The owner, 12 Nov 2026: whoever does not approve entries cannot read the approval history.
func TestOwner12Nov_WhoeverDoesNotApproveEntriesCannotReadIt(t *testing.T) {
	a := decided(t)
	_, reader := a.member("B", "ReadProject")
	if code, _ := a.Ask("GET", a.path+"/approvals/history", ``, reader); code != 403 {
		t.Errorf("a reader reads the approval history: %d, want 403", code)
	}
}
