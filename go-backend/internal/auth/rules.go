// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// The refusals a sign-in, a password change or an emailed code answers with.
const (
	invalidCredentials = "invalidCredentials"
	accountLocked      = "accountLocked"
	weakPassword       = "weakPassword"
	sessionExpired     = "sessionExpired"
	codeWrong          = "codeWrong"
	// googleFailed is a sign-in with Google that did not finish: cancelled on Google's page, or a step that failed (redix-api #188); and
	// googleNoAccount an email Google proved that no account holds (R4).
	googleFailed    = "googleFailed"
	googleNoAccount = "googleNoAccount"
)

// attempt is what typing password, whose check against user's hash gave verdict, does to user (User.SignIn): "" when it signs in, or the
// refusal, and the user as the attempt leaves it. A locked account refuses even the right password; the fifth wrong password in a row locks it
// for 15 minutes and still answers invalidCredentials; a right password kept with a weaker hash is hashed again.
func attempt(signIn environment.SignIn, user store.User, verdict credentials.Verdict, password string, now moment.Moment) (string, store.User) {
	if user.LockedUntil.After(now.Time) {
		return accountLocked, user
	}
	switch verdict {
	case credentials.Wrong:
		user.FailedSignIns++
		if user.FailedSignIns >= int64(signIn.WrongPasswordsBeforeLock) {
			user.LockedUntil = moment.Of(now.Add(signIn.LockDuration))
			user.FailedSignIns = 0
		}
		return invalidCredentials, user
	case credentials.RightButWeak:
		user.PasswordHash = credentials.Hash(password)
	case credentials.Right:
	}
	user.FailedSignIns = 0
	return "", user
}

// refusedAction is the History action of a refused attempt: AccountLocked when it locked the account, SignInFailed otherwise.
func refusedAction(before, after store.User) history.Action {
	if !after.LockedUntil.Equal(before.LockedUntil.Time) {
		return history.AccountLocked
	}
	return history.SignInFailed
}

// mayReplace says whether newPassword may replace currentPassword: it keeps the policy and is not the current password (PasswordPolicy.MayReplace).
func mayReplace(newPassword, currentPassword, username string, shortest int) bool {
	return users.KeepsPolicy(newPassword, username, shortest) && newPassword != currentPassword
}

// renew gives device a new refresh token, which it returns, keeping only its hash, valid for idle from now: the session timeout, the config
// file's REDIX_Sessions__IdleTimeout (Device.RenewRefreshToken, NFR-09).
func renew(device *store.Device, now moment.Moment, idle time.Duration) string {
	random := make([]byte, 32)
	_, _ = rand.Read(random)
	token := base64.RawURLEncoding.EncodeToString(random)
	device.RefreshTokenHash = hashOf(token)
	device.RefreshExpiresAt = moment.Of(now.Add(idle))
	device.LastSeenAt = now
	return token
}

// hashOf is how a refresh token is kept: its SHA-256 in upper-case hex (Device.HashOf).
func hashOf(refreshToken string) string {
	sum := sha256.Sum256([]byte(refreshToken))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// canRefresh says whether device's refresh token still renews a session: not revoked, and unused for under the session timeout unless the
// phone uses biometrics (Device.CanRefresh).
func canRefresh(device store.Device, now moment.Moment) bool {
	return !device.IsRevoked && (device.UsesBiometrics || device.RefreshExpiresAt.After(now.Time))
}
