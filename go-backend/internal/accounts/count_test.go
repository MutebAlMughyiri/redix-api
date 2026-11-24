// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts_test

import (
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// FR-24, redix-api #107 D1 (the owner, 24 Nov 2026: the all-accounts check dropped, an empty count refused): a count of the actual balances may
// leave accounts out, each shown unchecked, but not every one, and takes no account of another project.
func TestFR24_ACountMayLeaveAccountsOutButNotEveryOneAndNoneOfAnotherProject(t *testing.T) {
	api := testapi.New(t)
	token, path := api.ApprovedProject()
	counted := accountNamed(t, api, token, path, "حساب المؤسسة")
	accountNamed(t, api, token, path, "حساب احتياطي")
	otherToken, otherPath := api.ApprovedProject()
	foreign := accountNamed(t, api, otherToken, otherPath, "حساب آخر")
	count := func(accounts ...string) (int, any) {
		body := `{"balances":[`
		for i, account := range accounts {
			if i > 0 {
				body += ","
			}
			body += `{"accountId":"` + account + `","actualBalance":120}`
		}
		code, answer := api.Ask("POST", path+"/reconciliations", body+`]}`, token)
		return code, testapi.Field(answer, "code")
	}
	if code, refused := count(); code != 400 || refused != "nothingCounted" {
		t.Errorf("an empty count: %d %v", code, refused)
	}
	if code, refused := count(counted, foreign); code != 400 || refused != "unknownAccount" {
		t.Errorf("another project's account: %d %v", code, refused)
	}
	if code, answer := count(counted); code >= 300 {
		t.Fatalf("a count leaving an account out: %d %v", code, answer)
	}
	_, latest := api.Ask("GET", path+"/reconciliations/latest", ``, token)
	for _, balance := range testapi.Field(latest, "balances").([]any) {
		if checked := testapi.Field(balance, "wasChecked") == true; checked != (testapi.Field(balance, "accountId") == counted) {
			t.Errorf("%v checked %v", testapi.Field(balance, "accountId"), checked)
		}
	}
}
