// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// accountLines is each line of the account history at query as token reads it: its kind, then its account, the other account and the amount
// where it has them.
func (a project) accountLines(query, token string) []string {
	a.t.Helper()
	var said []string
	for _, line := range a.lines(a.path+"/accounts/history"+query, token) {
		words := []string{line["kind"].(string)}
		for _, part := range []string{"account", "otherAccount"} {
			if name := line[part].(string); name != "" {
				words = append(words, name)
			}
		}
		if amount := line["amount"].(float64); amount != 0 {
			words = append(words, strconv.FormatFloat(amount, 'f', -1, 64))
		}
		said = append(said, strings.Join(words, " "))
	}
	return said
}

// accountLineIDs is the id of each line of the account history at query as token reads it.
func (a project) accountLineIDs(query, token string) []float64 {
	a.t.Helper()
	var ids []float64
	for _, line := range a.lines(a.path+"/accounts/history"+query, token) {
		ids = append(ids, line["id"].(float64))
	}
	return ids
}

// moneyMoved gives the project every kind of line of money: revenue of 1000 into its bank account, the treasury added and 400 moved to it, a
// purchase of 300 paid from the bank, and a count of what both held. The treasury's id.
func (a project) moneyMoved() string {
	a.t.Helper()
	treasury := a.funded(1000)
	if code, answer := a.transfer(a.account, treasury, 400, "", a.token); code != 200 {
		a.t.Fatalf("transfer: %d %v", code, answer)
	}
	a.approve(a.sent(a.item, a.table, 300))
	if code, answer := a.AskEachCallFailing("POST", a.path+"/reconciliations", `{"balances":[{"accountId":"`+a.account+`","actualBalance":300},{"accountId":"`+
		treasury+`","actualBalance":400}]}`, a.token); code != 200 {
		a.t.Fatalf("the count: %d %v", code, answer)
	}
	return treasury
}

// everyKind is the account history moneyMoved writes, newest first.
var everyKind = []string{"check 700", "entryOut حساب المؤسسة 300", "transfer حساب المؤسسة الخزنة 400", "accountCreated الخزنة", "entryIn حساب المؤسسة 1000",
	"accountCreated حساب المؤسسة"}

// H1: a member reads every kind of line of the project's accounts, each saying who and when, newest first.
func TestH1_AMemberSeesEveryKindOfLineWithWhoAndWhenNewestFirst(t *testing.T) {
	a := approved(t, started)
	a.moneyMoved()
	_, reader := a.member("R", "ReadProject", "SeeReports")
	if got := a.accountLines("", reader); !slices.Equal(got, everyKind) {
		t.Errorf("the lines: %q", got)
	}
	lines := a.lines(a.path+"/accounts/history", reader)
	for i, line := range lines {
		if line["by"] != "x" || !strings.HasPrefix(line["at"].(string), "2026-11-16T10:00") || i > 0 && line["id"].(float64) >= lines[i-1]["id"].(float64) {
			t.Errorf("line %d: %v", i, line)
		}
	}
}

// H2, H3, H6, H13: every line is written with its own project, so another project's lines never appear, a person in both reads each project's
// lines under it alone, and paging from a line of the other project still lists only this one's.
func TestH2_H3_H6_H13_EachProjectReadsOnlyItsOwnLines(t *testing.T) {
	a := approved(t, started)
	a.moneyMoved()
	written := a.Count("SELECT max(id) FROM history")
	b := a.another()
	b.moneyMoved()
	if got := a.Count("SELECT count(*) FROM history WHERE id > ? AND project_id != ?", written, strings.TrimPrefix(b.path, "/projects/")); got != 0 {
		t.Errorf("lines the second project wrote under another: %d", got)
	}
	both, token := a.member("R", "ReadProject")
	b.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ReadProject')`, both.String()+"-b",
		strings.TrimPrefix(b.path, "/projects/"), both)
	ours, theirs := a.accountLineIDs("", token), b.accountLineIDs("", token)
	for _, id := range theirs {
		if slices.Contains(ours, id) {
			t.Errorf("line %v is in both projects", id)
		}
	}
	if !slices.Equal(a.accountLines("", token), everyKind) || !slices.Equal(b.accountLines("", token), everyKind) {
		t.Errorf("each project's lines: %q, %q", a.accountLines("", token), b.accountLines("", token))
	}
	if got := a.accountLineIDs("?before="+strconv.FormatFloat(theirs[0], 'f', -1, 64), token); !slices.Equal(got, ours) {
		t.Errorf("paged from the other project's line: %v, want %v", got, ours)
	}
}

// H4, H5, H8: someone not in the project is refused its history, as is someone taken out of it, and narrowing to another project's account is
// unknownAccount.
func TestH4_H5_H8_SomeoneOutsideIsRefusedAndAnotherProjectsAccountIsUnknown(t *testing.T) {
	a := approved(t, started)
	b := a.another()
	_, outsider := a.Person("outsider")
	if code, _ := a.Ask("GET", a.path+"/accounts/history", ``, outsider); code != 403 {
		t.Errorf("someone outside: %d", code)
	}
	if code, answer := a.Ask("GET", a.path+"/accounts/history?account="+b.account, ``, a.token); code != 400 || testapi.Field(answer, "code") != "unknownAccount" {
		t.Errorf("another project's account: %d %v", code, answer)
	}
	removed, token := a.member("R", "ReadProject")
	a.lines(a.path+"/accounts/history", token)
	if code, answer := a.Ask("DELETE", a.path+"/users/"+removed.String()+"/permissions/readProject", ``, a.token); code != 200 {
		t.Fatalf("taking them out: %d %v", code, answer)
	}
	if code, _ := a.Ask("GET", a.path+"/accounts/history", ``, token); code != 403 {
		t.Errorf("someone taken out: %d", code)
	}
}

// H7: a deleted account's lines stay in its project under the name it had, and never in another.
func TestH7_ADeletedAccountsLinesStayInItsProjectWithItsName(t *testing.T) {
	a := approved(t, started)
	b := a.another()
	reserve := a.accountNamed("احتياطي")
	if code, answer := a.AskEachCallFailing("DELETE", a.path+"/accounts/"+reserve, ``, a.token); code != 200 {
		t.Fatalf("delete: %d %v", code, answer)
	}
	if got := a.accountLines("", a.token); !slices.Equal(got, []string{"accountDeleted احتياطي", "accountCreated احتياطي", "accountCreated حساب المؤسسة"}) {
		t.Errorf("its project: %q", got)
	}
	if got := b.accountLines("", b.token); !slices.Equal(got, []string{"accountCreated حساب المؤسسة"}) {
		t.Errorf("another project: %q", got)
	}
}

// H11: an entry is a line once approved, never as a draft, while it waits nor once rejected.
func TestH11_DraftsSendsAndRejectionsAreNotListed(t *testing.T) {
	a := approved(t, started)
	a.draftOf(a.token, 100, nil)
	a.sent(a.item, a.table, 200)
	rejected := a.sent(a.item, a.table, 300)
	if code, answer := a.Ask("POST", a.path+"/entries/"+rejected+"/reject", `{"reason":"المبلغ"}`, a.token); code != 200 {
		t.Fatalf("reject: %d %v", code, answer)
	}
	if got := a.accountLines("", a.token); !slices.Equal(got, []string{"accountCreated حساب المؤسسة"}) {
		t.Errorf("the lines: %q", got)
	}
}

// One account's history keeps its own lines: those about it, the transfers it is in, its entries and the counts that held it.
func TestOneAccountsHistoryKeepsItsOwnLines(t *testing.T) {
	a := approved(t, started)
	treasury := a.moneyMoved()
	if got := a.accountLines("?account="+treasury, a.token); !slices.Equal(got, []string{"check 700", "transfer حساب المؤسسة الخزنة 400", "accountCreated الخزنة"}) {
		t.Errorf("the treasury's lines: %q", got)
	}
}

// UC-069 D6: by narrows the history to one person's lines.
func TestD6_ByNarrowsTheAccountHistoryToOnePersonsLines(t *testing.T) {
	a := approved(t, started)
	treasury := a.funded(1000)
	mover, token := a.member("M", "ReadProject", "MoveMoney")
	if code, answer := a.transfer(a.account, treasury, 100, "", token); code != 200 {
		t.Fatalf("their transfer: %d %v", code, answer)
	}
	if got := a.accountLines("?by="+mover.String(), a.token); !slices.Equal(got, []string{"transfer حساب المؤسسة الخزنة 100"}) {
		t.Errorf("their lines: %q", got)
	}
}

// R22, redix-app #104: a page holds fifty lines and the next starts after its last, a searched history too; what was typed keeps the lines
// whose accounts or amount hold it, whichever way Arabic is spelled.
func TestR22_R104_APageHoldsFiftyLinesAndASearchReadsArabicAlike(t *testing.T) {
	a := approved(t, started)
	for i := range 30 {
		for _, action := range []string{"disable", "enable"} {
			ask := a.Ask
			if i == 0 {
				ask = a.AskEachCallFailing
			}
			if code, answer := ask("POST", a.path+"/accounts/"+a.account+"/"+action, ``, a.token); code != 200 {
				t.Fatalf("%s: %d %v", action, code, answer)
			}
		}
	}
	for _, text := range []string{"", "المؤسسه"} {
		first := a.accountLineIDs("?text="+url.QueryEscape(text), a.token)
		next := a.accountLineIDs("?text="+url.QueryEscape(text)+"&before="+strconv.FormatFloat(first[len(first)-1], 'f', -1, 64), a.token)
		if len(first) != 50 || len(next) != 11 || next[0] >= first[49] {
			t.Errorf("%q: pages of %d and %d", text, len(first), len(next))
		}
	}
	treasury := a.funded(1000)
	if code, answer := a.Ask("PUT", a.path+"/accounts/"+treasury, `{"name":"كاش مع مدير المشروع"}`, a.token); code != 200 {
		t.Fatalf("rename: %d %v", code, answer)
	}
	if got := a.accountLines("?text="+url.QueryEscape("مُدير"), a.token); len(got) == 0 || !strings.Contains(got[0], "كاش مع مدير المشروع") {
		t.Errorf("searched with its vowel mark: %q", got)
	}
	if got := a.accountLines("?text="+url.QueryEscape("1,000"), a.token); !slices.Equal(got, []string{"entryIn حساب المؤسسة 1000"}) {
		t.Errorf("searched by its amount: %q", got)
	}
}

// BR-31, #184: a partner's money is a line only for whoever sees that partner.
func TestBR31_APartnersMoneyIsALineOnlyForWhoeverSeesThePartner(t *testing.T) {
	a := approved(t, started)
	partner := a.partnerNamed("خالد", "")
	a.moved(partner, 5000, false)
	narrowed, narrowedToken := a.member("B", "ReadProject")
	_, seeing := a.member("C", "ReadProject")
	if code, answer := a.Ask("POST", a.path+"/users/"+narrowed.String()+"/tables", `{"seen":false,"tableIds":["`+partner+`"]}`, a.token); code != 200 {
		t.Fatalf("unticking خالد: %d %v", code, answer)
	}
	if got := a.accountLines("", narrowedToken); slices.Contains(got, "entryIn حساب المؤسسة 5000") {
		t.Errorf("someone who does not see خالد: %q", got)
	}
	if got := a.accountLines("", seeing); !slices.Contains(got, "entryIn حساب المؤسسة 5000") {
		t.Errorf("someone who sees خالد: %q", got)
	}
}
