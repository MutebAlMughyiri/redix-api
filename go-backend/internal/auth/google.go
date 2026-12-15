// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Google signs a person in with their Google account through the browser, on the app and the web alike (redix-api #188): REDIX's server is
// Google's client, so its secret never leaves the server (D1, R5), and Google's page opens in the browser, so a phone needs no Google services
// (R3). It proves an email and nothing more, as a code does; which account that email opens is the sessions' rule (#190 R20).
type Google struct {
	clientID, clientSecret string
	endpoints              GoogleEndpoints
	client                 *http.Client
	log                    *slog.Logger
}

// GoogleEndpoints are where Google asks the person, trades a code for a token, and says who the token belongs to.
type GoogleEndpoints struct {
	Authorize, Token, UserInfo string
}

// googleEndpointsAt are Google's own, as its OpenID Connect discovery document names them, or each of their paths at address, the tests' stand-in
// (Google__Url, redix-api #141 D10).
func googleEndpointsAt(address string) GoogleEndpoints {
	return GoogleEndpoints{
		Authorize: cmp.Or(address, "https://accounts.google.com") + "/o/oauth2/v2/auth",
		Token:     cmp.Or(address, "https://oauth2.googleapis.com") + "/token",
		UserInfo:  cmp.Or(address, "https://openidconnect.googleapis.com") + "/v1/userinfo",
	}
}

// NewGoogle is the Google sign-in of the client the instance's settings name, Google__ClientId and Google__ClientSecret (R7), at Google's own
// addresses or the stand-in address names; a failed trade with Google is logged to log.
func NewGoogle(clientID, clientSecret, address string, log *slog.Logger) Google {
	return Google{clientID: clientID, clientSecret: clientSecret, endpoints: googleEndpointsAt(address), client: &http.Client{Timeout: 15 * time.Second},
		log: log}
}

// Ready says whether the instance is set up for Google: both its settings are set. Where it is not, no button shows and no step answers (R7).
func (g Google) Ready() bool {
	return g.clientID != "" && g.clientSecret != ""
}

// handOffLifetime is how long the app has to trade the code Google's return hands it (redix-api #188 R8).
const handOffLifetime = 2 * time.Minute

// googleCookie carries one sign-in through Google's page: the state Google hands back, the PKCE verifier only the server knows, and what the door
// that began it reads back (D3). Lax, so the browser sends it when Google sends the person back; ten minutes to choose an account.
const googleCookie = "redix_google"

// Begin sends the browser to Google to choose an account, in language, to come back to callback on the address it asked on; carried rides
// along, for the door to read back from Return.
func (g Google) Begin(w http.ResponseWriter, r *http.Request, callback, language string, carried url.Values) {
	state, verifier := randomText(), randomText()
	kept := url.Values{"state": {state}, "verifier": {verifier}}
	maps.Copy(kept, carried)
	keepGoogleCookie(w, callback, kept.Encode(), 10*time.Minute)
	asked := url.Values{"client_id": {g.clientID}, "redirect_uri": {returnAddress(r, callback)}, "response_type": {"code"}, "scope": {"openid email"},
		"state": {state}, "code_challenge": {ChallengeOf(verifier)}, "code_challenge_method": {"S256"}, "prompt": {"select_account"}, "hl": {language}}
	http.Redirect(w, r, g.endpoints.Authorize+"?"+asked.Encode(), http.StatusSeeOther)
}

// Returned is what Google's return to callback says: the email Google proved and verified, "" when the sign-in did not finish; and the values it
// carried from its start.
type Returned struct {
	Email   string
	Carried url.Values
}

// Return reads Google's answer to Google.Begin on callback: the state must be the one it kept; then the server itself trades the code, with its secret
// and the verifier, for the person's email over TLS (R5, D2), taken only when Google has verified it. A cancel on Google's page, a state that is
// not Google.Begin's or a failed trade did not finish. The cookie is spent either way.
func (g Google) Return(w http.ResponseWriter, r *http.Request, callback string) Returned {
	keepGoogleCookie(w, callback, "", -time.Second)
	cookie, err := r.Cookie(googleCookie)
	if err != nil {
		return Returned{Carried: url.Values{}}
	}
	kept, err := url.ParseQuery(cookie.Value)
	if err != nil {
		return Returned{Carried: url.Values{}}
	}
	failed := Returned{Carried: kept}
	query := r.URL.Query()
	if kept.Get("state") == "" || subtle.ConstantTimeCompare([]byte(kept.Get("state")), []byte(query.Get("state"))) != 1 || query.Get("code") == "" {
		return failed
	}
	email, err := g.emailOf(r.Context(), query.Get("code"), kept.Get("verifier"), returnAddress(r, callback))
	if err != nil {
		g.log.Warn("signing in with Google did not finish", "error", err)
		return failed
	}
	return Returned{Email: email, Carried: kept}
}

// emailOf trades Google's code for an access token, and the token for the account's email, once Google says it verified it.
func (g Google) emailOf(ctx context.Context, code, verifier, redirect string) (string, error) {
	traded := url.Values{"code": {code}, "client_id": {g.clientID}, "client_secret": {g.clientSecret}, "redirect_uri": {redirect},
		"grant_type": {"authorization_code"}, "code_verifier": {verifier}}
	var token struct {
		AccessToken string `json:"access_token"`
	}
	if err := g.ask(ctx, http.MethodPost, g.endpoints.Token, strings.NewReader(traded.Encode()), "", &token); err != nil {
		return "", err
	}
	var person struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}
	if err := g.ask(ctx, http.MethodGet, g.endpoints.UserInfo, nil, token.AccessToken, &person); err != nil {
		return "", err
	}
	if !person.EmailVerified || person.Email == "" {
		return "", errors.New("the account's email is not verified by Google")
	}
	return person.Email, nil
}

// ask sends Google a request, a form when body is one and with bearer's token when there is one, and reads its JSON answer into answer.
func (g Google) ask(ctx context.Context, method, address string, body io.Reader, bearer string, answer any) error {
	request, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := g.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", address, response.Status)
	}
	return json.NewDecoder(response.Body).Decode(answer)
}

// keepGoogleCookie keeps value in googleCookie for lasts, sent only back to callback; a negative lasts clears it.
func keepGoogleCookie(w http.ResponseWriter, callback, value string, lasts time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: googleCookie, Value: value, Path: callback, MaxAge: int(lasts.Seconds()), HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode})
}

// returnAddress is path on the address r came to, which Google must know as one of the client's return addresses: each instance answers HTTPS itself,
// with no proxy in front (D7).
func returnAddress(r *http.Request, path string) string {
	scheme := "https"
	if r.TLS == nil {
		scheme = "http"
	}
	return scheme + "://" + r.Host + path
}

// ChallengeOf is the PKCE challenge of verifier: its SHA-256, base64url without padding (RFC 7636, S256). The server sends Google its own; the app
// sends the server its own, so only the app that began a sign-in can finish it (R8).
func ChallengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// randomText is 32 random bytes in base64url: a state or a verifier.
func randomText() string {
	random := make([]byte, 32)
	_, _ = rand.Read(random)
	return base64.RawURLEncoding.EncodeToString(random)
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

// SignInByGoogle opens a session on a new device, install's, for whoever holds address, the email Google proved (redix-api #188 R4, #190 R20): the
// web's way in by Google, in language.
func (s Sessions) SignInByGoogle(ctx context.Context, address, install, language string) (Opened, error) {
	var opened Opened
	err := s.database.InTx(ctx, func(q *store.Queries) error {
		var err error
		opened, err = s.open(ctx, q, signedIn{address: address, install: install, by: history.SignInByGoogle, language: language, proves: true},
			moment.Of(s.clock.Now()))
		return err
	})
	return opened, err
}

// HandOff is the code REDIX's return page hands the app once Google proved address: good once, for 2 minutes, and only for the app holding the
// verifier of challenge, so a code another app catches opens nothing (redix-api #188 R8). The ended ones go.
func (s Sessions) HandOff(ctx context.Context, address, challenge string) (string, error) {
	code, now := randomText(), moment.Of(s.clock.Now())
	return code, s.database.InTx(ctx, func(q *store.Queries) error {
		return errors.Join(q.DeleteGoogleCodesBefore(ctx, now), q.AddGoogleCode(ctx, store.AddGoogleCodeParams{CodeHash: hashOf(code + challenge),
			Address: address, ExpiresAt: moment.Of(now.Add(handOffLifetime))}))
	})
}
