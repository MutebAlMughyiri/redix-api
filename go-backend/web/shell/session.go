// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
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
func (s Site) session(w http.ResponseWriter, r *http.Request) (access.Caller, bool, error) {
	caller, err := s.Accessed(r)
	if err == nil {
		return caller, true, nil
	}
	if errors.Is(err, access.ErrDatabase) {
		return access.Caller{}, false, err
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
	caller, err = s.Gate.Check(r.Context(), s.keep(w, opened))
	return caller, err == nil, err
}

// Accessed is the caller whose access token r's cookie carries, never renewing the session: http.ErrNoCookie without one, the gate's refusal for
// one that has run out.
func (s Site) Accessed(r *http.Request) (access.Caller, error) {
	token, err := r.Cookie(accessCookie)
	if err != nil {
		return access.Caller{}, err
	}
	return s.Gate.Check(r.Context(), token.Value)
}

// keep sets opened's session in the cookies a page's script cannot read and only this site is sent (#161 R17), and is its new access token.
func (s Site) keep(w http.ResponseWriter, opened auth.Opened) string {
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

// setSession keeps the session's cookie name for lasts. Lax, so a notification's link opened from webmail arrives signed in (findings row 695): a
// change from another site is refused by the cross-origin protection every unsafe method passes (web.go), not by the cookie.
func setSession(w http.ResponseWriter, name, value string, lasts time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: int(lasts.Seconds()), HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode})
}

// ended is the sign-in form's message for r: the session ended, when r still carried one, as the app says it (signIn.sessionExpired).
func ended(r *http.Request) string {
	if _, err := r.Cookie(refreshCookie); err == nil {
		return translations.SignInSessionExpired
	}
	return ""
}

// installOf is the id r's browser keeps, made and kept the first time it is asked for (#190 D14).
func installOf(w http.ResponseWriter, r *http.Request) string {
	if kept, err := r.Cookie(installCookie); err == nil {
		return kept.Value
	}
	install := uuid.NewString()
	SetPreference(w, installCookie, install)
	return install
}

// loginOf is the email or mobile r's form types, a mobile in either digits (#107 R6).
func loginOf(r *http.Request) string {
	return strings.TrimSpace(spelling.WesternDigits(r.PostFormValue("login")))
}

// agreementParts is the agreement line's word cut at its two places, the terms of use in {0} and the privacy policy in {1}: the text before,
// between and after them (findings row 441). A word without them is all before.
func agreementParts(word string) (before, between, after string) {
	before, rest, _ := strings.Cut(word, "{0}")
	between, after, _ = strings.Cut(rest, "{1}")
	return before, between, after
}

// storeLink is one store the sign-in names: its word's key after "stores.", and REDIX's page there, "" while the store does not list REDIX.
type storeLink struct {
	name, address string
}

// stores are the stores the sign-in names, in the owner's order: the App Store, Google Play, AppGallery (redix-api #162 R2).
func (s Site) stores() []storeLink {
	return []storeLink{{"appStore", s.Stores.AppStore}, {"googlePlay", s.Stores.GooglePlay}, {"appGallery", s.Stores.AppGallery}}
}

// askForCode sends a sign-in code through the rule the app's route uses (UC-002, #190 R1): the code's form in the sign-in's place, whoever the
// login names; a refusal says why in the app's words, the form kept as typed. The code leaves once the answer is out, as the app's route sends it
// after answering 202: a mobile's to its Telegram where the instance has its bot (redix-api #215 R4).
func (s Site) askForCode(w http.ResponseWriter, r *http.Request) {
	p, err := s.Page(r)
	if err != nil {
		Failed(w, r, err)
		return
	}
	login := loginOf(r)
	asked, err := s.Codes.Ask(r.Context(), login)
	if s.signInRefused(w, r, p, err) {
		return
	}
	Draw(w, r, http.StatusOK, codeForm(p, login, users.IsMobile(login) && s.Codes.ByTelegram(), s.Codes.TelegramLink()))
	_ = http.NewResponseController(w).Flush()
	s.Codes.SendToSignIn(r, asked, p.Language)
}

// signIn signs in with the code the email brought, through the rule the app's route uses (UC-002, #190 R1, R19): the shell's parts arrive, the name
// and Sign out in the top bar (#161 R6); a refusal says why in the app's words, the form kept as typed.
func (s Site) signIn(w http.ResponseWriter, r *http.Request) {
	p, err := s.Page(r)
	if err != nil {
		Failed(w, r, err)
		return
	}
	opened, err := s.Sessions.SignIn(r.Context(), loginOf(r), spelling.WesternDigits(r.PostFormValue("code")), installOf(w, r), p.Language)
	if s.signInRefused(w, r, p, err) {
		return
	}
	s.arrive(w, r, p, opened)
}

// signInRefused says whether err refused a sign-in's step, once it has answered why: in the form's own line, the rest of it left as it stands, as
// 422, which htmx is told to swap (#161 S4); 500 for a failing database.
func (s Site) signInRefused(w http.ResponseWriter, r *http.Request, p Page, err error) bool {
	refusal, err := RefusalOf("signIn", err)
	switch {
	case err != nil:
		Failed(w, r, err)
	case refusal != "":
		w.Header().Set("HX-Retarget", "[id='signIn.message']")
		w.Header().Set("HX-Reswap", "outerHTML")
		Draw(w, r, http.StatusUnprocessableEntity, FormMessage(p, "signIn.message", refusal))
	default:
		return false
	}
	return true
}

// backToSignIn is the sign-in form again, back from its code's, the login as it was typed (#190 R14).
func (s Site) backToSignIn(w http.ResponseWriter, r *http.Request) {
	p, err := s.Page(r)
	if err != nil {
		Failed(w, r, err)
		return
	}
	Draw(w, r, http.StatusOK, signInForm(p, "", loginOf(r)))
}

// arrive keeps opened's session in its cookies and answers the whole shell, its parts arriving with their motion, Home in front, as the app opens
// on its home; the tabs left open before stay behind it (the owner, 23 Nov 2026, findings row 324).
func (s Site) arrive(w http.ResponseWriter, r *http.Request, p Page, opened auth.Opened) {
	p.View = p.View.Opening("home")
	p.View.KeepTabs(w)
	caller, err := s.Gate.Check(r.Context(), s.keep(w, opened))
	if err == nil {
		p, err = s.Open(r, p, caller)
	}
	if err != nil {
		Failed(w, r, err)
		return
	}
	if link := notificationArrivedAt(r); link != "" {
		w.Header().Set("HX-Redirect", link)
		return
	}
	p.arriving = true
	Reshell(w, r, p)
}

// notificationArrivedAt is the emailed notification link this tab was opened at signed out, so the sign-in goes on to open it (redix-api #124
// AC4); "" at the web's first page, where every other sign-in starts, reshell having put the address back there.
func notificationArrivedAt(r *http.Request) string {
	_, link, opened := strings.Cut(r.Header.Get("HX-Current-URL"), "/notification/")
	if !opened {
		return ""
	}
	return "/notification/" + link
}

// signOut ends this browser's session through the rule the app's route uses (UC-062, #161 R16), clears its cookies, and answers the sign-in form.
func (s Site) signOut(w http.ResponseWriter, r *http.Request) {
	p, err := s.Page(r)
	if err != nil {
		Failed(w, r, err)
		return
	}
	caller, signedIn, err := s.session(w, r)
	if err == nil && signedIn {
		err = s.Sessions.SignOut(r.Context(), caller.Session)
	}
	if err != nil {
		Failed(w, r, err)
		return
	}
	forget(w)
	p.content = signInForm(p, "", "")
	Reshell(w, r, p)
}

// Working is a route for a signed-in person at work: handle gets the page workingPage opens, and runs only when it opens (redix-api #156): the
// one check of every route the web lists with it, where each once opened its page itself.
func (s Site) Working(handle func(http.ResponseWriter, *http.Request, Page)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if p, ok := s.workingPage(w, r); ok {
			handle(w, r, p)
		}
	}
}

// InProjectForm is working for a route that changes the project open in the page with what its form sends: 404 with no project open or a form
// that cannot be read, before handle runs (redix-api #156).
func (s Site) InProjectForm(handle func(http.ResponseWriter, *http.Request, Page)) http.HandlerFunc {
	return s.Working(func(w http.ResponseWriter, r *http.Request, p Page) {
		if !p.InProject() || r.ParseForm() != nil {
			http.NotFound(w, r)
			return
		}
		handle(w, r, p)
	})
}

// workingPage is r's page for its signed-in caller, their projects and the one they work in, with no tab drawn: the action reads only what it
// answers (findings row 300); false once it has answered - 500 for a failing database, the sign-in form in the whole shell for a session that
// ended.
func (s Site) workingPage(w http.ResponseWriter, r *http.Request) (Page, bool) {
	p, caller, ok := s.signedIn(w, r)
	if !ok {
		return p, false
	}
	p, err := s.Identify(r, p, caller)
	if err != nil {
		Failed(w, r, err)
	}
	return p, err == nil
}

// WorkingIn is working for a route that reads what the tab named tab shows: 403 for whoever may not open that tab, as the tab asked for by its
// address refuses them (redix-api #208 R10).
func (s Site) WorkingIn(tab string, handle func(http.ResponseWriter, *http.Request, Page)) http.HandlerFunc {
	return s.Working(func(w http.ResponseWriter, r *http.Request, p Page) {
		if p.TabRefusal(tab) != "" {
			s.Forbidden(w, r, p, tabNeeds[tab][0])
			return
		}
		handle(w, r, p)
	})
}

// viewing is a route for a signed-in person that changes their view before their page is opened in it: handle gets the page and the caller
// signedIn gives, and runs only when they are signed in, the check made where web.go lists the route (findings row 750).
func (s Site) viewing(handle func(http.ResponseWriter, *http.Request, Page, access.Caller)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if p, caller, ok := s.signedIn(w, r); ok {
			handle(w, r, p, caller)
		}
	}
}

// signedIn is r's page and its signed-in caller, before anything about them is read: the one opening of workingPage and of the routes that
// change the view before opening it (viewing); false once it has answered, as workingPage does.
func (s Site) signedIn(w http.ResponseWriter, r *http.Request) (Page, access.Caller, bool) {
	p, err := s.Page(r)
	if err != nil {
		Failed(w, r, err)
		return p, access.Caller{}, false
	}
	caller, signedIn, err := s.session(w, r)
	if err != nil {
		Failed(w, r, err)
		return p, caller, false
	}
	if !signedIn {
		p.content = signInForm(p, ended(r), "")
		Reshell(w, r, p)
	}
	return p, caller, signedIn
}

// Reshell answers the whole shell in place of whatever part asked, without loading the page again (#161 R5, R6), the address back at the web's
// first page, so a sign-in later in this tab goes home and not to an emailed link opened before it; to a browser opening an address itself, as
// an emailed notification's link opens it, the whole page (redix-api #124 AC4).
func Reshell(w http.ResponseWriter, r *http.Request, p Page) {
	if r.Header.Get("HX-Request") != "true" {
		Draw(w, r, http.StatusOK, Document(p))
		return
	}
	w.Header().Set("HX-Retarget", "[id='web.shell']")
	w.Header().Set("HX-Reswap", "outerHTML")
	w.Header().Set("HX-Replace-Url", "/")
	Draw(w, r, http.StatusOK, shell(p))
}
