// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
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
