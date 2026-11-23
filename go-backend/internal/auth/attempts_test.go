// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// Findings row 339, AC-01.2: wrong passwords typed at once each count, so five at once lock the account, and the right one is refused after.
func TestRow339_WrongPasswordsTypedAtOnceEachCountAndLockTheAccount(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("Someone")
	var typing sync.WaitGroup
	for range 5 {
		typing.Go(func() {
			api.Send("POST", "/auth/sign-in", `{"username":"`+id.String()+`","password":"Wrong-passw0rd-9"}`)
		})
	}
	typing.Wait()
	if answered := api.Send("POST", "/auth/sign-in", `{"username":"`+id.String()+`","password":"`+password+`"}`); !strings.Contains(answered.Body.String(), "accountLocked") {
		t.Errorf("the right password after five wrong ones at once: %d %s", answered.Code, answered.Body)
	}
}
