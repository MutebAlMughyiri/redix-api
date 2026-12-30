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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

// Sessions opens, renews and ends sessions for both doors, the app's API and the web's pages (redix-api #161 S1): sign-in by a code sent by email
// or Telegram (UC-002, redix-api #190), renewal with a device's refresh token, sign-out (UC-062), and a phone that uses biometrics (UC-011).
type Sessions struct {
	database db.DB
	tokens   credentials.Tokens
	book     *access.Book
	clock    clock.Clock
	codes    Codes
	// idle is how long a session lasts unused (NFR-09).
	idle time.Duration
}

// NewSessions is the sessions of database, its access tokens signed by tokens, its holdings kept by book and its sign-ins proved by codes, each
// lasting idle unused (NFR-09): an access token lasts at most half of it, so a session in use renews before its refresh token ends (the owner, 25
// Nov 2026).
func NewSessions(database db.DB, tokens credentials.Tokens, book *access.Book, clock clock.Clock, codes Codes, idle time.Duration) Sessions {
	return Sessions{database: database, tokens: tokens.Lasting(min(credentials.Lifetime, idle/2)), book: book, clock: clock, codes: codes, idle: idle}
}

// Opened is a session a sign-in or a renewal opened: the user as it left them, their device, and the device's new refresh token.
type Opened struct {
	User         store.User
	Device       store.Device
	RefreshToken string
}

// MapSessions routes POST /auth/sign-in-code/finish and /auth/refresh, open without a session; and /auth/sign-out and /auth/biometrics, for a
// signed-in person.
func MapSessions(router *web.Router, gate *access.Gate, s Sessions) {
	// Signs in with the code sent, by email or Telegram, and answers the session: its tokens, the caller's permissions and their default project.
	router.Handle("POST", "/auth/sign-in-code/finish", s.signIn)
	// Renews a session with its refresh token, which a new one replaces; keep only the newest.
	router.Handle("POST", "/auth/refresh", s.refresh)
	// Signs out this install only; the account's other devices stay signed in.
	router.Handle("POST", "/auth/sign-out", gate.SignedIn(s.signOut))
	// Turns fingerprint or face sign-in on or off for this phone.
	router.Handle("POST", "/auth/biometrics", gate.SignedIn(s.setBiometrics))
}

// session is an open session, as every one of these endpoints answers it (Session).
type session struct {
	AccessToken          string              `json:"accessToken"`
	AccessTokenExpiresAt moment.Moment       `json:"accessTokenExpiresAt"`
	RefreshToken         string              `json:"refreshToken"`
	Permissions          []access.Permission `json:"permissions"`
	DefaultProjectID     string              `json:"defaultProjectId"`
	UsesBiometrics       bool                `json:"usesBiometrics"`
	UserID               uuid.UUID           `json:"userId"`
	DisplayName          string              `json:"displayName"`
	Email                string              `json:"email"`
	Mobile               string              `json:"mobile"`
	// NumberOfRows is how many rows each of the person's lists reads at a time, which Settings shows and changes (redix-api #235 R9).
	NumberOfRows int64 `json:"numberOfRows"`
}

// signInRequest is the body POST /auth/sign-in-code/finish (UC-002) reads: the login and install the code was asked with, and the code.
type signInRequest struct {
	Login   string `json:"login"`
	Install string `json:"install"`
	Code    string `json:"code"`
}

// SignIn opens a session on a new device, install's, for whoever holds the address the code for login was sent to, typed (redix-api #190 R1): the
// rule signIn answers the app with, which the web's sign-in shares (#161 S1). An email no account holds becomes a new account's as the code is
// typed, never before (R19, D13). Refused codeWrong (400) for a code that is not the latest sent, unused and unexpired with a try left, and for a
// mobile no account holds. language is the one asked in, kept as the person's emails' (redix-api #124 D6); a code to an email proves it, a code
// to a mobile proves nothing of the email (D11).
func (s Sessions) SignIn(ctx context.Context, login, typed, install, language string) (Opened, error) {
	now := moment.Of(s.clock.Now())
	login = strings.TrimSpace(login)
	account, err := accountOf(ctx, s.database.Queries(), login)
	if err != nil {
		return Opened{}, err
	}
	address := account.Email
	code, err := s.codes.check(ctx, address, typed, now)
	if err != nil {
		return Opened{}, err
	}
	var opened Opened
	err = s.database.InTx(ctx, func(q *store.Queries) error {
		if err := spend(ctx, q, code, now); err != nil {
			return err
		}
		opened, err = s.open(ctx, q, signedIn{address: address, install: install, by: history.SignIn, language: language, proves: users.IsEmail(login)}, now)
		return err
	})
	return opened, err
}

// signedIn is how a session is opened: for whoever holds address, which a code or Google proved, on install's device, recorded as by says, in
// language, the person's emails' from then on (redix-api #124 D6); proves when what proved it reached the email itself (D11).
type signedIn struct {
	address, install string
	by               history.Action
	language         string
	proves           bool
}

// open is a session opened on a new device as how says.
func (s Sessions) open(ctx context.Context, q *store.Queries, how signedIn, now moment.Moment) (Opened, error) {
	user, err := holderOf(ctx, q, how.address, now)
	if err != nil {
		return Opened{}, err
	}
	opened := Opened{User: user, Device: store.Device{ID: uuid.Must(uuid.NewV7()), UserID: user.ID, Install: how.install}}
	opened.RefreshToken = renew(&opened.Device, now, s.idle)
	err = errors.Join(q.AddDevice(ctx, store.AddDeviceParams{ID: opened.Device.ID, UserID: user.ID, RefreshTokenHash: opened.Device.RefreshTokenHash,
		RefreshExpiresAt: opened.Device.RefreshExpiresAt, LastSeenAt: now, Install: how.install}),
		q.SetLanguage(ctx, store.SetLanguageParams{Language: how.language, ID: user.ID}),
		history.Write(ctx, q, now, user.ID, how.by, history.Change{Table: "Users", RecordID: user.ID}))
	if how.proves {
		err = errors.Join(err, q.ProveEmail(ctx, user.ID))
	}
	return opened, err
}

// holderOf is the account holding address, made for an email none holds (redix-api #190 R19), or codeWrong for a mobile none holds.
func holderOf(ctx context.Context, q *store.Queries, address string, now moment.Moment) (store.User, error) {
	user, err := q.UserWithEmail(ctx, address)
	if !errors.Is(err, sql.ErrNoRows) {
		return user, err
	}
	if users.IsMobile(address) {
		return store.User{}, changes.Refuse(http.StatusBadRequest, codeWrong)
	}
	if user, err = users.New(ctx, q, "", "", address, now); err != nil {
		return store.User{}, err
	}
	return user, users.Add(ctx, q, user, user.ID, now)
}

// signIn opens a session with the code the email brought (FR-01, AC-01.1) and records it in History: codeWrong (400).
func (s Sessions) signIn(w http.ResponseWriter, r *http.Request) {
	var request signInRequest
	if !web.Read(w, r, &request) {
		return
	}
	if len(request.Install) > InstallMaxLength {
		problem.Status(w, r, http.StatusBadRequest)
		return
	}
	opened, err := s.SignIn(r.Context(), request.Login, request.Code, request.Install, web.Language(r))
	s.reply(w, r, opened, err)
}

// refreshRequest is the body POST /auth/refresh (UC-002) reads.
type refreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

// Renew renews a session from its device's refresh token: the rule refresh answers the app with, which the web's pages renew their cookie with
// (redix-api #161 S1). A session that had ended unused, which a phone's fingerprint or face opens again (UC-011), is recorded as a sign-in by it
// (redix-api #190 R8). The token it replaced last renews too, read and renewed in one transaction, so a renewal whose answer was lost, or two at
// the same moment, leave the person signed in (findings row 688). Refused sessionExpired (401).
func (s Sessions) Renew(ctx context.Context, refreshToken string) (opened Opened, err error) {
	now := moment.Of(s.clock.Now())
	return opened, s.database.InTx(ctx, func(q *store.Queries) error {
		device, err := q.DeviceWithRefreshToken(ctx, hashOf(refreshToken))
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !canRefresh(device, now)) {
			return changes.Refuse(http.StatusUnauthorized, sessionExpired)
		}
		if err != nil {
			return err
		}
		user, err := q.UserWithID(ctx, device.UserID)
		if err != nil {
			return err
		}
		byFingerprint := !device.RefreshExpiresAt.After(now.Time)
		opened = Opened{User: user, Device: device}
		opened.RefreshToken = renew(&opened.Device, now, s.idle)
		if err := renewDevice(ctx, q, opened.Device); err != nil || !byFingerprint {
			return err
		}
		return history.Write(ctx, q, now, user.ID, history.SignInByFingerprint, history.Change{Table: "Users", RecordID: user.ID})
	})
}

// refresh renews a session with its device's refresh token, which it replaces (#126 R6). An unknown, revoked or expired one answers sessionExpired.
func (s Sessions) refresh(w http.ResponseWriter, r *http.Request) {
	var request refreshRequest
	if !web.Read(w, r, &request) {
		return
	}
	opened, err := s.Renew(r.Context(), request.RefreshToken)
	s.reply(w, r, opened, err)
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
	if err := s.SignOut(r.Context(), caller.Session); err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// biometricsRequest is the body POST /auth/biometrics (UC-011) reads.
type biometricsRequest struct {
	On bool `json:"on"`
}

// setBiometrics turns fingerprint or face on or off for this phone (UC-011, FR-35) and records it. The check runs on the phone; the server only
// remembers it, so the session stops timing out; the token is renewed, so turning it off starts the session timeout, Sessions__IdleTimeout, from now.
func (s Sessions) setBiometrics(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request biometricsRequest
	if !web.Read(w, r, &request) {
		return
	}
	now := moment.Of(s.clock.Now())
	action := history.TurnOffBiometrics
	if request.On {
		action = history.TurnOnBiometrics
	}
	var opened Opened
	err := s.database.InTx(r.Context(), func(q *store.Queries) error {
		user, device, err := userAndDeviceOf(r.Context(), q, caller.Session)
		if err != nil {
			return err
		}
		device.UsesBiometrics = request.On
		opened = Opened{User: user, Device: device}
		opened.RefreshToken = renew(&opened.Device, now, s.idle)
		if err := renewDevice(r.Context(), q, opened.Device); err != nil {
			return err
		}
		return history.Write(r.Context(), q, now, user.ID, action, history.Change{Table: "Users", RecordID: user.ID})
	})
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	s.answer(w, r, opened)
}

// userAndDeviceOf is session's user and its device, read through q inside the change that renews the device, so a renewal at the same moment is
// read after it (findings row 688); the error is the database's, when either cannot be read.
func userAndDeviceOf(ctx context.Context, q *store.Queries, session credentials.Session) (store.User, store.Device, error) {
	user, err := q.UserWithID(ctx, session.UserID)
	device, deviceErr := q.DeviceWithID(ctx, session.DeviceID)
	return user, device, cmp.Or(err, deviceErr)
}

// reply answers the app with opened, or with why it was not.
func (s Sessions) reply(w http.ResponseWriter, r *http.Request, opened Opened, err error) {
	if !changes.Answered(w, r, err) {
		s.answer(w, r, opened)
	}
}

// AccessToken is a new access token for opened, and when it expires.
func (s Sessions) AccessToken(opened Opened) (string, time.Time) {
	return s.tokens.Create(credentials.Session{UserID: opened.User.ID, DeviceID: opened.Device.ID})
}

func renewDevice(ctx context.Context, q *store.Queries, device store.Device) error {
	return q.RenewDevice(ctx, store.RenewDeviceParams{
		ID: device.ID, RefreshTokenHash: device.RefreshTokenHash, PreviousRefreshTokenHash: device.PreviousRefreshTokenHash, RefreshExpiresAt: device.RefreshExpiresAt, LastSeenAt: device.LastSeenAt, UsesBiometrics: device.UsesBiometrics,
	})
}

// answer is opened's session with a new access token, naming the default project as projects.DefaultOf decides it, "" while there is none.
func (s Sessions) answer(w http.ResponseWriter, r *http.Request, opened Opened) {
	user, device := opened.User, opened.Device
	held, err := s.book.Of(r.Context(), user.ID)
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	defaultProject, err := projects.DefaultOf(r.Context(), s.database.Queries(), user.ID, held)
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	defaultProjectID := ""
	if defaultProject != uuid.Nil {
		defaultProjectID = defaultProject.String()
	}
	accessToken, expiresAt := s.AccessToken(opened)
	web.JSON(w, r, http.StatusOK, session{
		AccessToken: accessToken, AccessTokenExpiresAt: moment.Of(expiresAt), RefreshToken: opened.RefreshToken,
		Permissions: held.Everywhere(), DefaultProjectID: defaultProjectID, UsesBiometrics: device.UsesBiometrics,
		UserID: user.ID, DisplayName: user.DisplayName, Email: user.Email, Mobile: user.Mobile, NumberOfRows: user.NumberOfRows,
	})
}
