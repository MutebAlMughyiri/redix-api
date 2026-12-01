// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

// Sessions opens, renews, secures and ends sessions (AuthEndpoints) for both doors, the app's API and the web's pages (redix-api #161 S1):
// sign-in (UC-002), renewal with a device's refresh token, changing the password (UC-003), sign-out (UC-062), and a phone that uses biometrics
// (UC-011).
type Sessions struct {
	database db.DB
	tokens   credentials.Tokens
	book     *access.Book
	clock    clock.Clock
	// policy is how signing in holds on this instance: the session timeout, the lock, the shortest password (NFR-09, AC-01.2, #97 D1).
	policy environment.SignIn
}

// NewSessions is the sessions of database, its access tokens signed by tokens and its holdings kept by book, held as signIn says (NFR-09): an
// access token lasts at most half the session timeout, so a session in use renews before its refresh token ends - every few minutes on the
// web's 10, every 15 on the phone's 12 hours (the owner, 25 Nov 2026).
func NewSessions(database db.DB, tokens credentials.Tokens, book *access.Book, clock clock.Clock, signIn environment.SignIn) Sessions {
	return Sessions{database: database, tokens: tokens.Lasting(min(credentials.Lifetime, signIn.SessionIdle/2)), book: book, clock: clock, policy: signIn}
}

// Opened is a session a sign-in, a renewal or a password change opened: the user as it left them, their device, and the device's new refresh token.
type Opened struct {
	User         store.User
	Device       store.Device
	RefreshToken string
}

// MapSessions routes POST /auth/sign-in and /auth/refresh, open without a session; /auth/change-password and /auth/sign-out, open to any session;
// and /auth/biometrics, open to a working one.
func MapSessions(router *web.Router, gate *access.Gate, s Sessions) {
	router.Handle("POST", "/auth/sign-in", s.signIn)
	router.Handle("POST", "/auth/refresh", s.refresh)
	router.Handle("POST", "/auth/change-password", gate.SignedIn(s.changePassword))
	router.Handle("POST", "/auth/sign-out", gate.SignedIn(s.signOut))
	router.Handle("POST", "/auth/biometrics", gate.Working(s.setBiometrics))
}

// session is an open session, as every one of these endpoints answers it (Session).
type session struct {
	AccessToken          string              `json:"accessToken"`
	AccessTokenExpiresAt moment.Moment       `json:"accessTokenExpiresAt"`
	RefreshToken         string              `json:"refreshToken"`
	MustChangePassword   bool                `json:"mustChangePassword"`
	Permissions          []access.Permission `json:"permissions"`
	DefaultProjectID     string              `json:"defaultProjectId"`
	UsesBiometrics       bool                `json:"usesBiometrics"`
	UserID               uuid.UUID           `json:"userId"`
	Username             string              `json:"username"`
	DisplayName          string              `json:"displayName"`
	Email                string              `json:"email"`
}

// signInRequest is the body POST /auth/sign-in (UC-002) reads.
type signInRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// SignIn opens a session for the person login names, by username or by email (redix-api #91 R1, accountOf), with password on a new device:
// the rule signIn answers the app with, which the web's sign-in shares (redix-api #161 S1). An unknown email answers as an unknown username
// does, invalidCredentials, so no answer tells which addresses have an account (#91 R5). It is the session, or the refusal signIn describes; the error is the database's.
func (s Sessions) SignIn(ctx context.Context, login, password string) (Opened, string, error) {
	now := moment.Of(s.clock.Now())
	user, found, err := accountOf(ctx, s.database.Queries(), login)
	if err != nil {
		return Opened{}, "", err
	}
	if !found {
		return Opened{}, invalidCredentials, nil
	}
	checked := credentials.Check(user.PasswordHash, password)
	return s.open(ctx, user.ID, password, now, func(current store.User) credentials.Verdict { return again(checked, user, current, password) })
}

// SignInByGoogle opens a session for the person with userID, whose account Google proved holds their verified email (redix-api #188 R4): no
// password is asked, and the lock holds as for one (R6). It is the session, or accountLocked; the error is the database's.
func (s Sessions) SignInByGoogle(ctx context.Context, userID uuid.UUID) (Opened, string, error) {
	return s.open(ctx, userID, "", moment.Of(s.clock.Now()), func(store.User) credentials.Verdict { return credentials.Right })
}

// GoogleAccount is the account holding email, the one Google proved, in any case of its letters: an email only, never a username (redix-api
// #188 R4). No account answers googleNoAccount, and none is made.
func (s Sessions) GoogleAccount(ctx context.Context, email string) (store.User, string, error) {
	user, err := s.database.Queries().UserWithEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, sql.ErrNoRows) {
		return store.User{}, googleNoAccount, nil
	}
	return user, "", err
}

// open is one attempt to sign in as the person with userID at now, the person as the change reads them, inside it, so attempts at once each
// count: verdict is what the proof they gave says of them, password the one they typed, or "". A refusal is kept, with its History line; a
// session opens a new device and writes SignIn.
func (s Sessions) open(ctx context.Context, userID uuid.UUID, password string, now moment.Moment, verdict func(current store.User) credentials.Verdict) (Opened, string, error) {
	var opened Opened
	refusal := ""
	err := s.database.InTx(ctx, func(q *store.Queries) error {
		current, err := q.UserWithID(ctx, userID)
		if err != nil {
			return err
		}
		var left store.User
		refusal, left = attempt(s.policy, current, verdict(current), password, now)
		if refusal != "" {
			return saveAttempt(ctx, q, current, left, refusedAction(current, left), now)
		}
		opened = Opened{User: left, Device: store.Device{ID: uuid.Must(uuid.NewV7()), UserID: userID}}
		opened.RefreshToken = renew(&opened.Device, now, s.policy.SessionIdle)
		err = q.AddDevice(ctx, store.AddDeviceParams{ID: opened.Device.ID, UserID: userID, RefreshTokenHash: opened.Device.RefreshTokenHash,
			RefreshExpiresAt: opened.Device.RefreshExpiresAt, LastSeenAt: now})
		if err != nil {
			return err
		}
		return saveAttempt(ctx, q, current, left, history.SignIn, now)
	})
	if refusal != "" {
		return Opened{}, refusal, err
	}
	return opened, "", err
}

// again is the check of password against current's hash: checked, made against before's outside the change since hashing is slow, unless the
// password changed in between (findings row 339). The attempt itself is worked out inside the change, from the user as it reads them, so wrong
// passwords typed at once each count and none writes back a hash replaced meanwhile.
func again(checked credentials.Verdict, before, current store.User, password string) credentials.Verdict {
	if current.PasswordHash != before.PasswordHash {
		return credentials.Check(current.PasswordHash, password)
	}
	return checked
}

// signIn opens a session on a new device (FR-01, AC-01.1) and records it in History. A wrong username and a wrong password both answer
// invalidCredentials; a locked account answers accountLocked (AC-01.2), and a refusal is recorded against the user whose name was typed.
func (s Sessions) signIn(w http.ResponseWriter, r *http.Request) {
	var request signInRequest
	if !web.Read(w, r, &request) {
		return
	}
	opened, refusal, err := s.SignIn(r.Context(), request.Username, request.Password)
	s.reply(w, r, opened, refusal, err, http.StatusUnauthorized)
}

// refreshRequest is the body POST /auth/refresh (UC-002) reads.
type refreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

// Renew renews a session from its device's refresh token: the rule refresh answers the app with, which the web's pages renew their cookie with
// (redix-api #161 S1). It is the session, or sessionExpired; the error is the database's.
func (s Sessions) Renew(ctx context.Context, refreshToken string) (Opened, string, error) {
	now := moment.Of(s.clock.Now())
	read := s.database.Queries()
	device, err := read.DeviceWithRefreshToken(ctx, hashOf(refreshToken))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !canRefresh(device, now)) {
		return Opened{}, sessionExpired, nil
	}
	if err != nil {
		return Opened{}, "", err
	}
	user, err := read.UserWithID(ctx, device.UserID)
	if err != nil {
		return Opened{}, "", err
	}
	opened := Opened{User: user, Device: device}
	opened.RefreshToken = renew(&opened.Device, now, s.policy.SessionIdle)
	return opened, "", s.database.InTx(ctx, func(q *store.Queries) error { return renewDevice(ctx, q, opened.Device) })
}

// refresh renews a session with its device's refresh token, which it replaces (#126 R6). An unknown, revoked or expired one answers sessionExpired.
func (s Sessions) refresh(w http.ResponseWriter, r *http.Request) {
	var request refreshRequest
	if !web.Read(w, r, &request) {
		return
	}
	opened, refusal, err := s.Renew(r.Context(), request.RefreshToken)
	s.reply(w, r, opened, refusal, err, http.StatusUnauthorized)
}

// changePasswordRequest is the body POST /auth/change-password (UC-003) reads.
type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

// ReplacePassword replaces the password of session's user: the rule changePassword answers the app with, which the web's change-password form
// shares (redix-api #161 S1). It is the renewed session, or the refusal changePassword describes; the error is the database's.
func (s Sessions) ReplacePassword(ctx context.Context, session credentials.Session, currentPassword, newPassword string) (Opened, string, error) {
	now := moment.Of(s.clock.Now())
	user, device, err := s.signedIn(ctx, session)
	if err != nil {
		return Opened{}, "", err
	}
	checked := credentials.Check(user.PasswordHash, currentPassword)
	if refusal, _ := attempt(s.policy, user, checked, currentPassword, now); refusal == "" && !mayReplace(newPassword, currentPassword, user.Username, s.policy.PasswordMinimumLength) {
		return Opened{}, weakPassword, nil
	}
	replaced := credentials.Hash(newPassword)
	var opened Opened
	refusal := ""
	err = s.database.InTx(ctx, func(q *store.Queries) error {
		current, err := q.UserWithID(ctx, user.ID)
		if err != nil {
			return err
		}
		var left store.User
		refusal, left = attempt(s.policy, current, again(checked, user, current, currentPassword), currentPassword, now)
		if refusal != "" {
			return saveAttempt(ctx, q, current, left, refusedAction(current, left), now)
		}
		left.PasswordHash, left.MustChangePassword = replaced, false
		opened = Opened{User: left, Device: device}
		opened.RefreshToken = renew(&opened.Device, now, s.policy.SessionIdle)
		if err := q.RevokeOtherDevices(ctx, store.RevokeOtherDevicesParams{UserID: user.ID, KeptDeviceID: device.ID}); err != nil {
			return err
		}
		if err := renewDevice(ctx, q, opened.Device); err != nil {
			return err
		}
		return saveAttempt(ctx, q, current, left, history.ChangePassword, now)
	})
	if refusal != "" {
		return Opened{}, refusal, err
	}
	return opened, "", err
}

// changePassword replaces the signed-in user's password (UC-003, AC-02.1), records it, and signs out the user's other devices; this one stays signed
// in with a renewed session. A wrong current password answers invalidCredentials and counts toward the lock; a new one the policy refuses, or the
// current one again, answers weakPassword.
func (s Sessions) changePassword(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request changePasswordRequest
	if !web.Read(w, r, &request) {
		return
	}
	opened, refusal, err := s.ReplacePassword(r.Context(), caller.Session, request.CurrentPassword, request.NewPassword)
	s.reply(w, r, opened, refusal, err, http.StatusBadRequest)
}

// SignOut ends the session on session's device, and only that one: the rule signOut answers the app with, which the web's Sign out shares
// (redix-api #161 S1). The error is the database's.
func (s Sessions) SignOut(ctx context.Context, session credentials.Session) error {
	now := moment.Of(s.clock.Now())
	return s.database.InTx(ctx, func(q *store.Queries) error {
		if err := q.RevokeDevice(ctx, session.DeviceID); err != nil {
			return err
		}
		return history.Write(ctx, q, now, session.UserID, history.SignOut, history.Change{Table: "Users", RecordID: session.UserID})
	})
}

// signOut ends the session on this device, and only this one (UC-062), and records it.
func (s Sessions) signOut(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	if s.SignOut(r.Context(), caller.Session) != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// biometricsRequest is the body POST /auth/biometrics (UC-011) reads.
type biometricsRequest struct {
	On bool `json:"on"`
}

// setBiometrics turns fingerprint or face on or off for this phone (UC-011, FR-35) and records it. The check runs on the phone; the server only
// remembers it, so the session stops timing out; the token is renewed, so turning it off starts the 12 hours from now.
func (s Sessions) setBiometrics(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request biometricsRequest
	if !web.Read(w, r, &request) {
		return
	}
	now := moment.Of(s.clock.Now())
	user, device, err := s.signedIn(r.Context(), caller.Session)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	device.UsesBiometrics = request.On
	opened := Opened{User: user, Device: device}
	opened.RefreshToken = renew(&opened.Device, now, s.policy.SessionIdle)
	action := history.TurnOffBiometrics
	if request.On {
		action = history.TurnOnBiometrics
	}
	err = s.database.InTx(r.Context(), func(q *store.Queries) error {
		if err := renewDevice(r.Context(), q, opened.Device); err != nil {
			return err
		}
		return history.Write(r.Context(), q, now, user.ID, action, history.Change{Table: "Users", RecordID: user.ID})
	})
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	s.answer(w, r, opened)
}

// signedIn is session's user and its device; the error is the database's, when either cannot be read.
func (s Sessions) signedIn(ctx context.Context, session credentials.Session) (store.User, store.Device, error) {
	read := s.database.Queries()
	user, err := read.UserWithID(ctx, session.UserID)
	device, deviceErr := read.DeviceWithID(ctx, session.DeviceID)
	return user, device, cmp.Or(err, deviceErr)
}

// reply answers the app with opened, or with refusal as refusedStatus; a failed database answers 500.
func (s Sessions) reply(w http.ResponseWriter, r *http.Request, opened Opened, refusal string, err error, refusedStatus int) {
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	if refusal != "" {
		problem.Refuse(w, r, refusedStatus, refusal)
		return
	}
	s.answer(w, r, opened)
}

// AccessToken is a new access token for opened, and when it expires.
func (s Sessions) AccessToken(opened Opened) (string, time.Time) {
	return s.tokens.Create(credentials.Session{UserID: opened.User.ID, Username: opened.User.Username, DeviceID: opened.Device.ID,
		MustChangePassword: opened.User.MustChangePassword})
}

// saveAttempt keeps what an attempt left on the user, and its History line.
func saveAttempt(ctx context.Context, q *store.Queries, before, after store.User, action history.Action, now moment.Moment) error {
	err := q.SaveUser(ctx, store.SaveUserParams{
		ID: after.ID, FailedSignIns: after.FailedSignIns, LockedUntil: after.LockedUntil, PasswordHash: after.PasswordHash, MustChangePassword: after.MustChangePassword,
	})
	if err != nil {
		return err
	}
	return history.Write(ctx, q, now, after.ID, action, users.Change(before, after))
}

func renewDevice(ctx context.Context, q *store.Queries, device store.Device) error {
	return q.RenewDevice(ctx, store.RenewDeviceParams{
		ID: device.ID, RefreshTokenHash: device.RefreshTokenHash, RefreshExpiresAt: device.RefreshExpiresAt, LastSeenAt: device.LastSeenAt, UsesBiometrics: device.UsesBiometrics,
	})
}

// answer is opened's session with a new access token (Session.OfAsync), naming the default project as projects.DefaultOf decides it; one who
// holds Read project everywhere and chose none is answered the zero id, as .NET answered them.
func (s Sessions) answer(w http.ResponseWriter, r *http.Request, opened Opened) {
	user, device := opened.User, opened.Device
	held, err := s.book.Of(r.Context(), user.ID)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	defaultProject, err := projects.DefaultOf(r.Context(), s.database.Queries(), user.ID, held)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	defaultProjectID := ""
	if held.Holds(defaultProject, access.ReadProject) {
		defaultProjectID = defaultProject.String()
	}
	accessToken, expiresAt := s.AccessToken(opened)
	web.JSON(w, r, http.StatusOK, session{
		AccessToken: accessToken, AccessTokenExpiresAt: moment.Of(expiresAt), RefreshToken: opened.RefreshToken, MustChangePassword: user.MustChangePassword,
		Permissions: held.Everywhere(), DefaultProjectID: defaultProjectID, UsesBiometrics: device.UsesBiometrics,
		UserID: user.ID, Username: user.Username, DisplayName: user.DisplayName, Email: user.Email,
	})
}
