// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// LoginHistoryKind is what a line of one's own history says happened to one's login (R6).
type LoginHistoryKind int64

// The kinds, in the order the API names them.
const (
	LoginSignIn LoginHistoryKind = iota
	LoginFingerprint
	LoginGoogle
	LoginSignOut
	LoginBiometricsOn
	LoginBiometricsOff
	LoginCreated
	LoginChanged
)

var loginKinds = web.Enum{"signIn", "fingerprint", "google", "signOut", "biometricsOn", "biometricsOff", "created", "changed"}

// MarshalJSON writes the kind by its name.
func (v LoginHistoryKind) MarshalJSON() ([]byte, error) { return loginKinds.Write(int64(v)) }

// Name is the kind by its name, as the API writes it and the web's words key it: "signIn".
func (v LoginHistoryKind) Name() string { return loginKinds[v] }

// loginKind is what a line of a login says happened to it, and the kind of one's history it is filtered under.
type loginKind struct {
	kind LoginHistoryKind
	area HistoryArea
}

var loginKindOf = map[historyaction.Action]loginKind{historyaction.SignIn: {LoginSignIn, AreaSignIn}, historyaction.SignInByFingerprint: {LoginFingerprint, AreaSignIn},
	historyaction.SignInByGoogle: {LoginGoogle, AreaSignIn}, historyaction.SignOut: {LoginSignOut, AreaSignIn},
	historyaction.TurnOnBiometrics: {LoginBiometricsOn, AreaBiometrics}, historyaction.TurnOffBiometrics: {LoginBiometricsOff, AreaBiometrics}, historyaction.Create: {LoginCreated, AreaDetails},
	historyaction.Update: {LoginChanged, AreaDetails}}
