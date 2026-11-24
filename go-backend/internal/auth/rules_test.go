// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
)

// NFR-09: a refresh token lasts the session timeout the config file names, whatever it is, and not a moment longer.
func TestNFR09_ARefreshTokenLastsTheSessionTimeoutTheConfigFileNames(t *testing.T) {
	now := moment.Of(time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC))
	var device store.Device
	renew(&device, now, 30*time.Minute)
	if !canRefresh(device, moment.Of(now.Add(29*time.Minute))) {
		t.Error("refused within the 30 minutes")
	}
	if canRefresh(device, moment.Of(now.Add(30*time.Minute))) {
		t.Error("renewed once the 30 minutes passed")
	}
}

// AC-01.2, #97 D1: an account locks after the wrong passwords the config file names, for as long as it names.
func TestR97_AnAccountLocksAfterTheWrongPasswordsTheConfigFileNamesForAsLongAsItNames(t *testing.T) {
	policy := environment.SignIn{WrongPasswordsBeforeLock: 3, LockDuration: time.Hour}
	now := moment.Of(time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC))
	var user store.User
	for wrong := 1; wrong <= 3; wrong++ {
		if refusal, after := attempt(policy, user, credentials.Wrong, "", now); refusal != invalidCredentials || (wrong < 3) != after.LockedUntil.IsZero() {
			t.Errorf("wrong password %d: %s, locked until %v", wrong, refusal, after.LockedUntil)
		} else {
			user = after
		}
	}
	if !user.LockedUntil.Equal(now.Add(time.Hour)) {
		t.Errorf("locked until %v, want an hour on", user.LockedUntil)
	}
}
