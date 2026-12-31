// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projects"
	"github.com/google/uuid"
)

// MapCodes routes POST /auth/sign-in-code, open with no session; and POST /me/email and /me/email/confirm, for a signed-in person.
func MapCodes(router *web.Router, gate *access.Gate, c Codes) {
	// Sends a sign-in code to the account the login names, in the asker's language: by Telegram to a mobile linked there where the instance has
	// its bot, otherwise by email (redix-api #215). It answers 202 whatever the login, so the answer never says
	// whether an account holds it.
	router.Handle("POST", "/auth/sign-in-code", c.askToSignIn)
	// Sends a code to the new email address, in the language asked; the email changes only once the code confirms it.
	router.Handle("POST", "/me/email", gate.SignedIn(c.askToConfirm))
	// Makes the new email the caller's own with the code sent to it, unless another account took it meanwhile.
	router.Handle("POST", "/me/email/confirm", gate.SignedIn(c.confirm))
	// On to the instance's Telegram bot, for the first-time steps; not found where it has none (redix-api #215 D13).
	router.Handle("GET", "/auth/telegram", c.toTelegram)
}

// toTelegram sends the asker on to the instance's bot, 404 where it has none.
func (c Codes) toTelegram(w http.ResponseWriter, r *http.Request) {
	if !c.telegram.Ready() {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, c.telegram.Link(), http.StatusFound)
}

// askRequest is the body POST /auth/sign-in-code (UC-002) reads: the email or mobile typed.
type askRequest struct {
	Login string `json:"login"`
}

// askToSignIn answers 202 whoever the login names, so the answer never says whether an account holds it, then sends the code in the asker's
// language (redix-api #190 R6, #215 R18). invalidLogin (400) for neither an email nor a mobile.
func (c Codes) askToSignIn(w http.ResponseWriter, r *http.Request) {
	var request askRequest
	if !web.Read(w, r, &request) {
		return
	}
	asked, err := c.Ask(r.Context(), request.Login)
	if changes.Answered(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_ = http.NewResponseController(w).Flush()
	c.SendToSignIn(r, asked, web.Language(r))
}

// changeEmailRequest is the body POST /me/email reads (UC-010).
type changeEmailRequest struct {
	Email string `json:"email"`
}

// askToConfirm emails a code to the new email the signed-in user typed (UC-010, #127): an email that is not one answers emailInvalid (400), one
// another account holds emailTaken (409); then as Ask refuses.
func (c Codes) askToConfirm(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request changeEmailRequest
	if !web.Read(w, r, &request) {
		return
	}
	asked, err := c.AskToConfirmEmail(r, caller, request.Email)
	if changes.Answered(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_ = http.NewResponseController(w).Flush()
	c.MailToConfirm(r, asked, web.Language(r))
}

// confirmEmailRequest is the body POST /me/email/confirm (UC-010) reads: the email the code was sent to, and the code.
type confirmEmailRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

// confirm makes the email the code was sent to the user's (AC-56.1), unless another account took it meanwhile.
func (c Codes) confirm(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request confirmEmailRequest
	if !web.Read(w, r, &request) {
		return
	}
	if !changes.Answered(w, r, c.ConfirmEmail(r.Context(), caller.Session, request.Email, request.Code)) {
		w.WriteHeader(http.StatusNoContent)
	}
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

// signInRequest is the body POST /auth/sign-in-code/finish (UC-002) reads: the login and install the code was asked with, and the code.
type signInRequest struct {
	Login   string `json:"login"`
	Install string `json:"install"`
	Code    string `json:"code"`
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

// refresh renews a session with its device's refresh token, which it replaces (#126 R6). An unknown, revoked or expired one answers sessionExpired.
func (s Sessions) refresh(w http.ResponseWriter, r *http.Request) {
	var request refreshRequest
	if !web.Read(w, r, &request) {
		return
	}
	opened, err := s.Renew(r.Context(), request.RefreshToken)
	s.reply(w, r, opened, err)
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

// reply answers the app with opened, or with why it was not.
func (s Sessions) reply(w http.ResponseWriter, r *http.Request, opened Opened, err error) {
	if !changes.Answered(w, r, err) {
		s.answer(w, r, opened)
	}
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

// MapGoogle routes POST /auth/google/finish, open with no session: the app's last step, trading the code REDIX's return page handed it for a
// session (R8).
func MapGoogle(router *web.Router, s Sessions) {
	// Exchanges the code Google's return page gave the app, with the verifier the app began with, for a session, answered as a sign-in answers it.
	router.Handle("POST", "/auth/google/finish", s.finishGoogle)
}

// googleFinish is the body POST /auth/google/finish reads: the code the app was handed, the verifier whose challenge it began with, and its
// install.
type googleFinish struct {
	Code     string `json:"code"`
	Verifier string `json:"verifier"`
	Install  string `json:"install"`
}

// finishGoogle trades the code Google's return page handed the app, with the verifier whose challenge the app began with, for a session as a
// sign-in answers it; googleFailed (401) for a wrong, spent or expired code or verifier (redix-api #188 R8).
func (s Sessions) finishGoogle(w http.ResponseWriter, r *http.Request) {
	var request googleFinish
	if !web.Read(w, r, &request) {
		return
	}
	if len(request.Install) > InstallMaxLength {
		problem.Status(w, r, http.StatusBadRequest)
		return
	}
	ctx, now := r.Context(), moment.Of(s.clock.Now())
	var opened Opened
	err := s.database.InTx(ctx, func(q *store.Queries) error {
		address, err := q.TakeGoogleCode(ctx, store.TakeGoogleCodeParams{CodeHash: hashOf(request.Code + ChallengeOf(request.Verifier)), NowAt: now})
		if errors.Is(err, sql.ErrNoRows) {
			return changes.Refuse(http.StatusUnauthorized, googleFailed)
		}
		if err != nil {
			return err
		}
		opened, err = s.open(ctx, q, signedIn{address: address, install: request.Install, by: history.SignInByGoogle, language: web.Language(r), proves: true}, now)
		return err
	})
	s.reply(w, r, opened, err)
}
