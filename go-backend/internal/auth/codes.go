// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

const (
	// CodeDigits is how many digits every code REDIX mails has (redix-api #190 R18, D10): the number make draws, and the length the web's code
	// fields hold the browser to and the app reads, so a code that cannot be right spends none of the tries check counts (#107 R8).
	CodeDigits = 4
	// InstallMaxLength is the longest id an app or a browser may name itself by (redix-api #190 D14).
	InstallMaxLength = 64
	// CodeLifetime is how long a code may be typed (redix-api #190 R6; 2 minutes since the owner's 11 Dec 2026), which the app and the web count
	// down on the code's screen, and the app reads to reopen at it while its code may still be typed (findings row 445); triesAllowed is how many
	// times, right or wrong (B6).
	CodeLifetime = 2 * time.Minute
	triesAllowed = 5
)

// Codes sends the codes that prove a person reads an address: to sign in (redix-api #190 R1), by email, Telegram or WhatsApp (redix-api #215),
// and to confirm a new email (redix-api #127, AC-56.1).
type Codes struct {
	database db.DB
	clock    clock.Clock
	sender   email.Sender
	mails    email.Mails
	telegram Telegram
	whatsApp WhatsApp
	log      *slog.Logger
}

// NewCodes is the codes of database, mailed through sender as mails' templates, or carried by the instance's telegram and whatsApp, their failures
// logged to log.
func NewCodes(database db.DB, clock clock.Clock, sender email.Sender, mails email.Mails, telegram Telegram, whatsApp WhatsApp, log *slog.Logger) Codes {
	return Codes{database: database, clock: clock, sender: sender, mails: mails, telegram: telegram, whatsApp: whatsApp, log: log}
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
	// On to the instance's Telegram bot, for the first-time steps; not found where it has none (redix-api #215 D13).
	router.Handle("GET", "/auth/telegram", c.toTelegram)
	// On to a chat with the instance's WhatsApp number, the message written in the language asked, ar or en, as the app opens it in the phone's
	// browser; not found where it has none (D13).
	router.Handle("GET", "/auth/whatsapp", c.toWhatsApp)
}

// toTelegram sends the asker on to the instance's bot, 404 where it has none.
func (c Codes) toTelegram(w http.ResponseWriter, r *http.Request) {
	if !c.telegram.Ready() {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, c.telegram.Link(), http.StatusFound)
}

// toWhatsApp sends the asker on to a chat with the instance's number, signIn.whatsAppMessage written in the language its query asks, English for
// en and Arabic for any other, as Google's start reads it; 404 where the instance has no number.
func (c Codes) toWhatsApp(w http.ResponseWriter, r *http.Request) {
	if !c.whatsApp.Ready() {
		http.NotFound(w, r)
		return
	}
	language := "ar"
	if r.URL.Query().Get("language") == "en" {
		language = "en"
	}
	link, err := c.WhatsAppLink(r.Context(), language)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, link, http.StatusFound)
}

// Ways says which ways beside the email the instance sends a code by: Telegram and WhatsApp, each on where its settings are set (redix-api #215
// R3, D3). The app reads them from GET /config, the web from here.
func (c Codes) Ways() (telegram, whatsApp bool) {
	return c.telegram.Ready(), c.whatsApp.Ready()
}

// TelegramLink is the instance's bot, which the code screen's «افتح بوت REDIX» opens (D13).
func (c Codes) TelegramLink() string {
	return c.telegram.Link()
}

// WhatsAppLink is a chat with the instance's number, signIn.whatsAppMessage written in language, which «افتح واتساب» opens (D13, step 3).
func (c Codes) WhatsAppLink(ctx context.Context, language string) (string, error) {
	words, err := translations.Words(ctx, c.database.Queries(), language)
	return c.whatsApp.Link(words["signIn.whatsAppMessage"]), err
}

// askRequest is the body POST /auth/email-code (UC-002) reads: the email or mobile typed.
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

// Asked is a code to send once the answer is out: to an email, or to a Telegram chat (redix-api #215 R1). Nothing is sent to what is not an email
// or to no chat.
type Asked struct {
	to   string
	chat int64
	code string
}

// Ask makes a code for the account the login typed names, an email's or a mobile's (accountOf): the rule both doors call, the app's route and the
// web's sign-in. Every ask makes a code and sends it, in every environment, however many came before (the owner, 11 Dec 2026). A mobile's goes to
// its account's Telegram chat where the instance has its bot, and otherwise to its account's email (redix-api #215 R1, R17); a mobile no account
// holds, or with no Telegram linked yet, makes a code sent nowhere, so it answers as any other does (R18).
func (c Codes) Ask(ctx context.Context, typed string) (Asked, error) {
	login := strings.TrimSpace(typed)
	if !users.IsEmail(login) && !users.IsMobile(login) {
		return Asked{}, changes.Refuse(http.StatusBadRequest, invalidLogin)
	}
	var asked Asked
	err := c.database.InTx(ctx, func(q *store.Queries) error {
		account, err := accountOf(ctx, q, login)
		if err != nil {
			return err
		}
		asked = Asked{to: account.Email}
		if users.IsMobile(login) && c.telegram.Ready() {
			asked = Asked{chat: account.TelegramChat}
		}
		asked.code, err = c.make(ctx, q, account.Email, moment.Of(c.clock.Now()))
		return err
	})
	return asked, err
}

// SendToSignIn sends asked's code to sign in with, in language: to its Telegram chat, or mailed as the sign-in template (redix-api #215 R1). A
// failure is logged, since the answer is already out.
func (c Codes) SendToSignIn(r *http.Request, asked Asked, language string) {
	c.telegram.sendCode(context.WithoutCancel(r.Context()), asked.chat, asked.code, language)
	c.mail(r, asked, c.mails.SignIn.Template(language))
}

// MailToConfirm mails asked's code to confirm an email with as the confirmation template in language; a failure is logged, since the answer is
// already out.
func (c Codes) MailToConfirm(r *http.Request, asked Asked, language string) {
	c.mail(r, asked, c.mails.Confirm.Template(language))
}

func (c Codes) mail(r *http.Request, asked Asked, template string) {
	if !users.IsEmail(asked.to) {
		return
	}
	if err := c.sender.Deliver(context.WithoutCancel(r.Context()), asked.to, template, asked.code); err != nil {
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
	return c.Ask(r.Context(), address)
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

// accountOf is the account login names (redix-api #190 R16): the one holding the email, or the mobile in its one form (#215 R15). For a login no
// account holds, an account of that login as its email and no Telegram chat: its code is kept for the login, and mailed only to an email.
func accountOf(ctx context.Context, read *store.Queries, login string) (store.User, error) {
	find, key := read.UserWithEmail, login
	if users.IsMobile(login) {
		find, key = read.UserWithMobile, users.MobileOf(login)
	}
	account, err := find(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return store.User{Email: login}, nil
	}
	return account, err
}

// make keeps a new code of CodeDigits digits for address, asked at askedAt, and is the code; only its hash is kept. The codes asked more than a day
// ago, long expired, go.
func (c Codes) make(ctx context.Context, q *store.Queries, address string, askedAt moment.Moment) (string, error) {
	number, err := rand.Int(rand.Reader, big.NewInt(int64(math.Pow10(CodeDigits))))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%0*d", CodeDigits, number.Int64())
	id := uuid.Must(uuid.NewV7())
	asked := store.AddCodeParams{ID: id, Address: address, CodeHash: hashOf(id.String() + code), AskedAt: askedAt,
		ExpiresAt: moment.Of(askedAt.Add(CodeLifetime)), UsedAt: moment.Never}
	return code, errors.Join(q.DeleteCodesBefore(ctx, moment.Of(askedAt.Add(-24*time.Hour))), q.AddCode(ctx, asked))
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
