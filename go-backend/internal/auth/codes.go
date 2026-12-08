// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/email"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/limits"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

const (
	// CodeDigits is how many digits every code REDIX mails has (redix-api #190 R18, D10): the number make draws, and the length the web's code
	// fields hold the browser to and the app reads, so a code that cannot be right spends none of the tries check counts (#107 R8).
	CodeDigits = 4
	// InstallMaxLength is the longest id an app or a browser may name itself by (redix-api #190 D14).
	InstallMaxLength = 64
	// CodeLifetime is how long a code may be typed (redix-api #190 R6), which the app reads to reopen at the code screen while its code may
	// still be typed (findings row 445); triesAllowed is how many times, right or wrong (B6).
	CodeLifetime = 15 * time.Minute
	triesAllowed = 5
	// blockLasts is how long an install that asked for too many logins is blocked (redix-api #190 B7).
	blockLasts = time.Hour
)

// Codes mails the codes that prove a person reads an address: to sign in (redix-api #190 R1), and to confirm a new email
// (redix-api #127, AC-56.1). They are rationed, so nobody sends many and the mail service's budget is never spent (R11, B1 to B7).
type Codes struct {
	database  db.DB
	clock     clock.Clock
	sender    email.Rationed
	rations   environment.Rations
	perCaller *limits.Window
	log       *slog.Logger
}

// NewCodes is the codes of database, mailed through sender as rations allows, their failures logged to log.
func NewCodes(database db.DB, clock clock.Clock, sender email.Sender, rations environment.Rations, log *slog.Logger) Codes {
	return Codes{database: database, clock: clock, sender: email.Rationed{Database: database, Clock: clock, Sender: sender, Daily: rations.EmailsADay},
		rations: rations, perCaller: limits.PerHour(rations.CodesPerCaller, clock), log: log}
}

// MapCodes routes POST /auth/email-code, open with no session; and POST /me/email and /me/email/confirm, for a signed-in person.
func MapCodes(router *web.Router, gate *access.Gate, c Codes) {
	// Mails a sign-in code to the account the login names, in the asker's language. It answers 202 whatever the login, so the answer never says
	// whether an account holds it.
	router.Handle("POST", "/auth/email-code", c.askToSignIn)
	// Sends a code to the new email address, in the language asked; the email changes only once the code confirms it.
	router.Handle("POST", "/me/email", gate.SignedIn(c.askToConfirm))
	// Makes the new email the caller's own with the code sent to it, unless another account took it meanwhile.
	router.Handle("POST", "/me/email/confirm", gate.SignedIn(c.confirm))
}

// askRequest is the body POST /auth/email-code (UC-002) reads: the email or mobile typed, and the install it was typed on.
type askRequest struct {
	Login   string `json:"login"`
	Install string `json:"install"`
}

// askToSignIn answers 202 whoever the login names, so the answer never says whether an account holds it, then mails the code in the asker's
// language (redix-api #190 R6). invalidLogin (400) for neither an email nor a mobile; tooManyCodes, codesPaused or deviceBlocked (429) past the
// rations.
func (c Codes) askToSignIn(w http.ResponseWriter, r *http.Request) {
	var request askRequest
	if !web.Read(w, r, &request) {
		return
	}
	asked, err := c.Ask(r, request.Login, request.Install)
	if changes.Answered(w, r, err) {
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_ = http.NewResponseController(w).Flush()
	c.MailToSignIn(r, asked, web.Language(r))
}

// Asked is a code to mail once the answer is out; nothing is mailed to no address.
type Asked struct{ to, code string }

// Ask makes a code for the address typed names - an email, or the email of the account whose mobile it is - asked for on install: the rule both
// doors call, the app's route and the web's sign-in. Rationed by B1 to B5 and B7 (redix-api #190): within the wait after a code nothing is made,
// answered as if it were (B1); tooManyCodes past an address's or a caller's codes (B2, B3), codesPaused past the day's emails (B4, B5),
// deviceBlocked for an install that asked for too many logins (B7). A mobile no account holds makes a code mailed to nobody, so it answers as any
// other does.
func (c Codes) Ask(r *http.Request, typed, install string) (Asked, error) {
	login := strings.TrimSpace(typed)
	if install == "" || len(install) > InstallMaxLength {
		return Asked{}, changes.Refusal{Status: http.StatusBadRequest}
	}
	if !users.IsEmail(login) && !users.IsMobile(login) {
		return Asked{}, changes.Refuse(http.StatusBadRequest, invalidLogin)
	}
	if !c.perCaller.AllowsCaller(r) {
		return Asked{}, changes.Refuse(http.StatusTooManyRequests, tooManyCodes)
	}
	ctx, now := r.Context(), moment.Of(c.clock.Now())
	var asked Asked
	var refused error
	err := c.database.InTx(ctx, func(q *store.Queries) error {
		blocked, err := c.blocks(ctx, q, login, install, now)
		if err != nil {
			return err
		}
		if blocked {
			refused = changes.Refuse(http.StatusTooManyRequests, deviceBlocked)
			return nil
		}
		address, known, err := addressOf(ctx, q, login)
		if err != nil {
			return err
		}
		last, err := q.LastCode(ctx, address)
		if err != nil || len(last) > 0 && last[0].AskedAt.After(now.Add(-c.rations.CodesWait)) {
			return err
		}
		isNewcomers := !known && users.IsEmail(address)
		if err := c.rationed(ctx, q, address, isNewcomers, now); err != nil {
			return err
		}
		code, err := c.make(ctx, q, store.AddCodeParams{Login: login, Address: address, Install: install, IsNewcomers: isNewcomers, AskedAt: now})
		if known || isNewcomers {
			asked = Asked{to: address, code: code}
		}
		return err
	})
	return asked, cmp.Or(err, refused)
}

// blocks says whether install may ask for no code now: it asked for too many logins within an hour, and login, one more, blocks it for an hour,
// whatever it asks, or an earlier one did (redix-api #190 B7). Every login counts, an account's or not, so a block tells nobody which have one.
func (c Codes) blocks(ctx context.Context, q *store.Queries, login, install string, now moment.Moment) (bool, error) {
	blocked, err := q.InstallIsBlocked(ctx, store.InstallIsBlockedParams{Install: install, NowAt: now})
	if err != nil || blocked {
		return blocked, err
	}
	others, err := q.OtherLoginsSince(ctx, store.OtherLoginsSinceParams{Install: install, Login: login, SinceAt: moment.Of(now.Add(-time.Hour))})
	if err != nil || others < int64(c.rations.LoginsPerInstall) {
		return false, err
	}
	return true, q.BlockInstall(ctx, store.BlockInstallParams{Install: install, EndsAt: moment.Of(now.Add(blockLasts))})
}

// rationed refuses one more code for address when it would pass its hour's or its day's (tooManyCodes, redix-api #190 B2), the day's emails, or,
// for an address no account holds, the part of them newcomers may take (codesPaused, B4, B5).
func (c Codes) rationed(ctx context.Context, q *store.Queries, address string, isNewcomers bool, now moment.Moment) error {
	inAnHour, hourErr := q.CodesSince(ctx, store.CodesSinceParams{Address: address, SinceAt: moment.Of(now.Add(-time.Hour))})
	inADay, dayErr := q.CodesSince(ctx, store.CodesSinceParams{Address: address, SinceAt: moment.Of(now.Add(-24 * time.Hour))})
	newcomers, newcomersErr := q.NewcomerCodesSince(ctx, moment.Of(now.Truncate(24*time.Hour)))
	paused, pausedErr := c.sender.Paused(ctx, q)
	if err := errors.Join(hourErr, dayErr, newcomersErr, pausedErr); err != nil {
		return err
	}
	if inAnHour >= int64(c.rations.CodesPerAddressAnHour) || inADay >= int64(c.rations.CodesPerAddressADay) {
		return changes.Refuse(http.StatusTooManyRequests, tooManyCodes)
	}
	if paused || isNewcomers && newcomers >= int64(c.rations.NewcomerEmailsADay) {
		return changes.Refuse(http.StatusTooManyRequests, codesPaused)
	}
	return nil
}

// MailToSignIn mails asked's code to sign in with, in language; a failure is logged, since the answer is already out.
func (c Codes) MailToSignIn(r *http.Request, asked Asked, language string) {
	c.mail(r, asked, language, "email.signInSubject", "email.signInBody")
}

// MailToConfirm mails asked's code to confirm an email with, in language; a failure is logged, since the answer is already out.
func (c Codes) MailToConfirm(r *http.Request, asked Asked, language string) {
	c.mail(r, asked, language, "email.confirmSubject", "email.confirmBody")
}

func (c Codes) mail(r *http.Request, asked Asked, language, subjectKey, bodyKey string) {
	if asked.to == "" {
		return
	}
	if err := email.Send(context.WithoutCancel(r.Context()), c.database, c.sender, asked.to, language, subjectKey, bodyKey, asked.code); err != nil {
		c.log.Error("a code was not sent", "error", err)
	}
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

// AskToConfirmEmail makes a code to confirm typed as caller's email, as askToConfirm does: the rule both doors call, the app's route and the web's
// My email (redix-api #175). Refused as users.RefusalOfEmail refuses, then as Ask.
func (c Codes) AskToConfirmEmail(r *http.Request, caller access.Caller, typed string) (Asked, error) {
	read, address := c.database.Queries(), strings.TrimSpace(typed)
	if err := users.RefusalOfEmail(r.Context(), read, address, caller.UserID); err != nil {
		return Asked{}, err
	}
	device, err := read.DeviceWithID(r.Context(), caller.DeviceID)
	if err != nil {
		return Asked{}, err
	}
	return c.Ask(r, address, device.Install)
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

// ConfirmEmail makes typedEmail the email of the session's user when typedCode is the one sent to it, as confirm does: the rule both doors call,
// the app's route and the web's My email (redix-api #175). codeWrong (400) for a code that is not its latest, unused and unexpired with a try left;
// refused as users.RefusalOfEmail refuses when another account took the email meanwhile. Every other device of theirs is signed out (findings
// row 440).
func (c Codes) ConfirmEmail(ctx context.Context, session credentials.Session, typedEmail, typedCode string) error {
	address, now := strings.TrimSpace(typedEmail), moment.Of(c.clock.Now())
	code, err := c.check(ctx, address, typedCode, now)
	if err != nil {
		return err
	}
	return c.database.InTx(ctx, func(q *store.Queries) error {
		user, err := q.UserWithID(ctx, session.UserID)
		if err != nil {
			return err
		}
		if err := users.RefusalOfEmail(ctx, q, address, session.UserID); err != nil {
			return err
		}
		if err := spend(ctx, q, code, now); err != nil {
			return err
		}
		changed, err := users.ChangeEmail(ctx, q, user, address, session.DeviceID)
		if err != nil {
			return err
		}
		return history.Write(ctx, q, now, session.UserID, history.Update, users.Change(user, changed))
	})
}

// addressOf is the address a code login asks for goes to, and whether an account holds it: the email itself, or the email of the account whose
// mobile it is (redix-api #190 R16); a mobile no account holds is its own address, which nothing is mailed to.
func addressOf(ctx context.Context, read *store.Queries, login string) (string, bool, error) {
	find := read.UserWithEmail
	if users.IsMobile(login) {
		find = read.UserWithMobile
	}
	user, err := find(ctx, login)
	if errors.Is(err, sql.ErrNoRows) {
		return login, false, nil
	}
	return user.Email, true, err
}

// make keeps asked with a new code of CodeDigits digits, and is the code; only its hash is kept. The codes asked more than a day ago, which no
// ration counts, go.
func (c Codes) make(ctx context.Context, q *store.Queries, asked store.AddCodeParams) (string, error) {
	number, err := rand.Int(rand.Reader, big.NewInt(int64(math.Pow10(CodeDigits))))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%0*d", CodeDigits, number.Int64())
	asked.ID = uuid.Must(uuid.NewV7())
	asked.CodeHash = hashOf(asked.ID.String() + code)
	asked.ExpiresAt, asked.UsedAt = moment.Of(asked.AskedAt.Add(CodeLifetime)), moment.Never
	return code, errors.Join(q.DeleteCodesBefore(ctx, moment.Of(asked.AskedAt.Add(-24*time.Hour))), q.AddCode(ctx, asked))
}

// check is the latest code sent to address when typed is it, unused, unexpired and with a try left, or codeWrong (400); each check counts a try,
// right or wrong (redix-api #190 R6). A database that fails is its error, never a wrong code.
func (c Codes) check(ctx context.Context, address, typed string, now moment.Moment) (store.EmailCode, error) {
	last, err := c.database.Queries().LastCode(ctx, address)
	if err != nil {
		return store.EmailCode{}, err
	}
	if len(last) == 0 || !last[0].UsedAt.Equal(moment.Never.Time) || !last[0].ExpiresAt.After(now.Time) {
		return store.EmailCode{}, changes.Refuse(http.StatusBadRequest, codeWrong)
	}
	var counted int64
	err = c.database.InTx(ctx, func(q *store.Queries) error {
		var err error
		counted, err = q.CountTry(ctx, store.CountTryParams{ID: last[0].ID, TriesAllowed: triesAllowed})
		return err
	})
	if err != nil {
		return store.EmailCode{}, err
	}
	right := subtle.ConstantTimeCompare([]byte(last[0].CodeHash), []byte(hashOf(last[0].ID.String()+strings.TrimSpace(typed)))) == 1
	if counted == 0 || !right {
		return store.EmailCode{}, changes.Refuse(http.StatusBadRequest, codeWrong)
	}
	return last[0], nil
}

// spend marks code used at now, or refuses codeWrong when a request carrying it at the same moment spent it first, so a code opens once however
// many requests carry it (findings row 426).
func spend(ctx context.Context, q *store.Queries, code store.EmailCode, now moment.Moment) error {
	spent, err := q.SpendCode(ctx, store.SpendCodeParams{ID: code.ID, UsedAt: now, Unused: moment.Never})
	if err == nil && spent == 0 {
		return changes.Refuse(http.StatusBadRequest, codeWrong)
	}
	return err
}
