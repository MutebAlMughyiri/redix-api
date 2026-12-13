// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// The session's cookies: the access token, at most half the session timeout, and the device's refresh token, the web's session timeout unused,
// 12 hours to start with (#161 S2, NFR-09, #190 Q1); and the id this browser keeps, which every code it asks for names (#190 D14).
const (
	accessCookie  = "redix_access"
	refreshCookie = "redix_refresh"
	installCookie = "redix_install"
)

// session is the caller r's cookies speak for. An access token found expired is renewed from the refresh cookie inside this request, and both
// cookies kept again (#161 S2); a session that cannot be renewed has its cookies cleared. false when no session is open; the error is the
// database's.
func (s site) session(w http.ResponseWriter, r *http.Request) (access.Caller, bool, error) {
	if token, err := r.Cookie(accessCookie); err == nil {
		caller, err := s.Gate.Check(r.Context(), token.Value)
		if err == nil {
			return caller, true, nil
		}
		if errors.Is(err, access.ErrDatabase) {
			return access.Caller{}, false, err
		}
	}
	refresh, err := r.Cookie(refreshCookie)
	if err != nil {
		return access.Caller{}, false, nil
	}
	opened, err := s.Sessions.Renew(r.Context(), refresh.Value)
	if _, refused := errors.AsType[changes.Refusal](err); refused {
		forget(w)
		return access.Caller{}, false, nil
	}
	if err != nil {
		return access.Caller{}, false, err
	}
	caller, err := s.Gate.Check(r.Context(), s.keep(w, opened))
	return caller, err == nil, err
}

// keep sets opened's session in the cookies a page's script cannot read and only this site is sent (#161 R17), and is its new access token.
func (s site) keep(w http.ResponseWriter, opened auth.Opened) string {
	token, expires := s.Sessions.AccessToken(opened)
	now := s.Clock.Now()
	setSession(w, accessCookie, token, expires.Sub(now))
	setSession(w, refreshCookie, opened.RefreshToken, opened.Device.RefreshExpiresAt.Sub(now))
	return token
}

// forget clears the session's cookies.
func forget(w http.ResponseWriter) {
	setSession(w, accessCookie, "", -time.Second)
	setSession(w, refreshCookie, "", -time.Second)
}

func setSession(w http.ResponseWriter, name, value string, lasts time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: int(lasts.Seconds()), HttpOnly: true, Secure: true,
		SameSite: http.SameSiteStrictMode})
}

// ended is the sign-in form's message for r: the session ended, when r still carried one, as the app says it (signIn.sessionExpired).
func ended(r *http.Request) string {
	if _, err := r.Cookie(refreshCookie); err == nil {
		return "signIn.sessionExpired"
	}
	return ""
}

// installOf is the id r's browser keeps, made and kept the first time it is asked for (#190 D14).
func installOf(w http.ResponseWriter, r *http.Request) string {
	if kept, err := r.Cookie(installCookie); err == nil {
		return kept.Value
	}
	install := uuid.NewString()
	setPreference(w, installCookie, install)
	return install
}

// loginOf is the email or mobile r's form types, a mobile in either digits (#107 R6).
func loginOf(r *http.Request) string {
	return strings.TrimSpace(westernDigits(r.PostFormValue("login")))
}

// agreementParts is the agreement line's word cut at its two places, the terms of use in {0} and the privacy policy in {1}: the text before,
// between and after them (findings row 441). A word without them is all before.
func agreementParts(word string) (before, between, after string) {
	before, rest, _ := strings.Cut(word, "{0}")
	between, after, _ = strings.Cut(rest, "{1}")
	return before, between, after
}

// askForCode sends a sign-in code through the rule the app's route uses (UC-002, #190 R1): the code's form in the sign-in's place, whoever the
// login names; a refusal says why in the app's words, the form kept as typed. The code leaves once the answer is out, as the app's route sends it
// after answering 202. A mobile's code goes the way codeWay says (redix-api #215 R4): with both ways on, the choice comes first; by WhatsApp, the
// person writes to get it, so none is asked for here.
func (s site) askForCode(w http.ResponseWriter, r *http.Request) {
	p, err := s.page(r)
	if err != nil {
		failed(w)
		return
	}
	login := loginOf(r)
	way := s.codeWay(login, r.PostFormValue("way"))
	if way == wayChoice {
		draw(w, r, http.StatusOK, channelChoice(p, login))
		return
	}
	if way == wayWhatsApp {
		link, err := s.Codes.WhatsAppLink(r.Context(), p.language)
		if err != nil {
			failed(w)
			return
		}
		draw(w, r, http.StatusOK, codeForm(p, login, way, link))
		return
	}
	asked, err := s.Codes.Ask(r.Context(), login)
	if s.signInRefused(w, r, p, err) {
		return
	}
	draw(w, r, http.StatusOK, codeForm(p, login, way, s.Codes.TelegramLink()))
	_ = http.NewResponseController(w).Flush()
	s.Codes.SendToSignIn(r, asked, p.language)
}

// The ways a sign-in's code reaches the person, as the code form says it (redix-api #215 R4), and the choice between Telegram and WhatsApp.
const (
	wayEmail    = "email"
	wayTelegram = "telegram"
	wayWhatsApp = "whatsApp"
	wayChoice   = "choice"
)

// codeWay is the way login's code goes (redix-api #215 R4, R17, D4): an email's by email; a mobile's by the way chosen when it is on, else by the one
// way on, else the choice when both are; by email where neither is.
func (s site) codeWay(login, chosen string) string {
	telegram, whatsApp := s.Codes.Ways()
	var ways []string
	if telegram {
		ways = append(ways, wayTelegram)
	}
	if whatsApp {
		ways = append(ways, wayWhatsApp)
	}
	switch {
	case !users.IsMobile(login) || len(ways) == 0:
		return wayEmail
	case slices.Contains(ways, chosen):
		return chosen
	case len(ways) == 2:
		return wayChoice
	}
	return ways[0]
}

// signIn signs in with the code the email brought, through the rule the app's route uses (UC-002, #190 R1, R19): the shell's parts arrive, the name
// and Sign out in the top bar (#161 R6); a refusal says why in the app's words, the form kept as typed.
func (s site) signIn(w http.ResponseWriter, r *http.Request) {
	p, err := s.page(r)
	if err != nil {
		failed(w)
		return
	}
	opened, err := s.Sessions.SignIn(r.Context(), loginOf(r), westernDigits(r.PostFormValue("code")), installOf(w, r))
	if s.signInRefused(w, r, p, err) {
		return
	}
	s.arrive(w, r, p, opened)
}

// signInRefused says whether err refused a sign-in's step, once it has answered why: in the form's own line, the rest of it left as it stands, as
// 422, which htmx is told to swap (#161 S4); 500 for a failing database.
func (s site) signInRefused(w http.ResponseWriter, r *http.Request, p page, err error) bool {
	refusal, err := codeRefusalOf(err)
	switch {
	case err != nil:
		failed(w)
	case refusal != "":
		w.Header().Set("HX-Retarget", "[id='signIn.message']")
		w.Header().Set("HX-Reswap", "outerHTML")
		draw(w, r, http.StatusUnprocessableEntity, formMessage(p, "signIn.message", refusal))
	default:
		return false
	}
	return true
}

// codeRefusalOf is why a code was not sent or not taken, as a word: an email's own refusal as Users says it, every other as the sign-in does; ""
// when nothing refused. The error is the database's.
func codeRefusalOf(err error) (string, error) {
	var refused changes.Refusal
	if errors.As(err, &refused) && strings.HasPrefix(refused.Code, "email") {
		return refusalOf("users", err)
	}
	return refusalOf("signIn", err)
}

// backToSignIn is the sign-in form again, back from its code's, the login as it was typed (#190 R14).
func (s site) backToSignIn(w http.ResponseWriter, r *http.Request) {
	p, err := s.page(r)
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, signInForm(p, "", loginOf(r)))
}

// arrive keeps opened's session in its cookies and answers the whole shell, its parts arriving with their motion, Home in front, as the app opens
// on its home; the tabs left open before stay behind it (the owner, 23 Nov 2026, findings row 324).
func (s site) arrive(w http.ResponseWriter, r *http.Request, p page, opened auth.Opened) {
	p.view = p.view.opening("home")
	p.view.keepTabs(w)
	caller, err := s.Gate.Check(r.Context(), s.keep(w, opened))
	if err == nil {
		p, err = s.open(r, p, caller)
	}
	if err != nil {
		failed(w)
		return
	}
	p.arriving = true
	reshell(w, r, p)
}

// signOut ends this browser's session through the rule the app's route uses (UC-062, #161 R16), clears its cookies, and answers the sign-in form.
func (s site) signOut(w http.ResponseWriter, r *http.Request) {
	p, err := s.page(r)
	if err != nil {
		failed(w)
		return
	}
	caller, signedIn, err := s.session(w, r)
	if err == nil && signedIn {
		err = s.Sessions.SignOut(r.Context(), caller.Session)
	}
	if err != nil {
		failed(w)
		return
	}
	forget(w)
	p.content = signInForm(p, "", "")
	reshell(w, r, p)
}

// working is r's page for its signed-in caller, their projects and the one they work in, with no tab drawn: the action reads only what it
// answers (findings row 300); false once it has answered - 500 for a failing database, the sign-in form in the whole shell for a session that
// ended.
func (s site) working(w http.ResponseWriter, r *http.Request) (page, bool) {
	p, caller, ok := s.signedIn(w, r)
	if !ok {
		return p, false
	}
	p, err := s.identify(r, p, caller)
	if err != nil {
		failed(w)
	}
	return p, err == nil
}

// workingIn is working for a route that reads what the tab named tab shows: 403 for whoever may not open that tab, as the tab asked for by its
// address refuses them (redix-api #208 R10).
func (s site) workingIn(w http.ResponseWriter, r *http.Request, tab string) (page, bool) {
	p, ok := s.working(w, r)
	if ok && p.tabRefusal(tab) != "" {
		forbidden(w)
		return p, false
	}
	return p, ok
}

// signedIn is r's page and its signed-in caller, before anything about them is read: the one opening of working and of the actions that change
// the view before opening it; false once it has answered, as working does.
func (s site) signedIn(w http.ResponseWriter, r *http.Request) (page, access.Caller, bool) {
	p, err := s.page(r)
	if err != nil {
		failed(w)
		return p, access.Caller{}, false
	}
	caller, signedIn, err := s.session(w, r)
	if err != nil {
		failed(w)
		return p, caller, false
	}
	if !signedIn {
		p.content = signInForm(p, ended(r), "")
		reshell(w, r, p)
	}
	return p, caller, signedIn
}

// reshell answers the whole shell in place of whatever part asked, without loading the page again (#161 R5, R6).
func reshell(w http.ResponseWriter, r *http.Request, p page) {
	w.Header().Set("HX-Retarget", "[id='web.shell']")
	w.Header().Set("HX-Reswap", "outerHTML")
	draw(w, r, http.StatusOK, shell(p))
}
