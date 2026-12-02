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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
)

// The refusals asking for a code, typing one or renewing a session answers with (redix-api #190).
const (
	invalidLogin   = "invalidLogin"
	tooManyCodes   = "tooManyCodes"
	codesPaused    = "codesPaused"
	deviceBlocked  = "deviceBlocked"
	codeWrong      = "codeWrong"
	sessionExpired = "sessionExpired"
	// googleFailed is a sign-in with Google whose code is wrong, spent, too late or another app's (redix-api #188 R8).
	googleFailed = "googleFailed"
)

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

// hashOf is how a refresh token or a code is kept: its SHA-256 in upper-case hex (Device.HashOf).
func hashOf(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// canRefresh says whether device's refresh token still renews a session: not revoked, and unused for under the session timeout unless the
// phone uses biometrics (Device.CanRefresh).
func canRefresh(device store.Device, now moment.Moment) bool {
	return !device.IsRevoked && (device.UsesBiometrics || device.RefreshExpiresAt.After(now.Time))
}
