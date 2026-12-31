// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"net/http"
	"net/url"
	"regexp"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Where Google sends the person back: the web's own page, and the API's, for the app (redix-api #188 D7). Each is one of the Google client's
// return addresses, on each instance's own address.
const (
	webCallback = "/google/callback"
	appCallback = "/auth/google/callback"
)

// appScheme is what an app that may be sent back is called: REDIX's application id, a build's suffix after it (redix-app config, APP_ID_SUFFIX).
var appScheme = regexp.MustCompile(`^com\.techdetails\.redix(\.[a-z]+)*$`)

// googleStart sends the web's sign-in to Google's page in the same tab (redix-api #188 R1, R2); nothing where the instance offers no Google (R7).
func (s Site) googleStart(w http.ResponseWriter, r *http.Request) {
	if !s.Google.Ready() {
		http.NotFound(w, r)
		return
	}
	s.Google.Begin(w, r, webCallback, languageOf(r), url.Values{})
}

// googleCallback is Google's return to the web: the account holding the email Google proved signs in, made when none holds it, as a code would
// (redix-api #190 R20), and a page sends the browser on to the shell from REDIX's own address, where the session's strict cookies are sent; one that
// did not finish is the sign-in form saying so, where a wrong code's words show.
func (s Site) googleCallback(w http.ResponseWriter, r *http.Request) {
	back := s.Google.Return(w, r, webCallback)
	p, err := s.Page(r)
	if err != nil {
		Failed(w, r, err)
		return
	}
	if back.Email == "" {
		p.content = signInForm(p, translations.SignInGoogleFailed, "")
		Draw(w, r, http.StatusOK, Document(p))
		return
	}
	opened, err := s.Sessions.SignInByGoogle(r.Context(), back.Email, installOf(w, r), p.Language)
	if err != nil {
		Failed(w, r, err)
		return
	}
	s.keep(w, opened)
	Draw(w, r, http.StatusOK, googleBack(p, translations.SignInGoogleReturn, "/"))
}

// GoogleForTheApp is the app's two steps in the phone's browser, on the API's own address, which every instance has (redix-api #188 D1, D9):
// start, which the app opens with its application id, the PKCE challenge of a verifier only it holds, and its language; and callback, Google's
// return, whose page hands the app a code good once for 2 minutes through the app's own link (R8).
func GoogleForTheApp(parts Parts) (start, callback http.HandlerFunc) {
	s := NewSite(parts)
	return s.appGoogleStart, s.appGoogleCallback
}

// appGoogleStart begins the app's sign-in with Google, refusing an app that is not REDIX or a challenge that is no S256 one.
func (s Site) appGoogleStart(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	app, challenge, language := query.Get("app"), query.Get("challenge"), query.Get("language")
	if !s.Google.Ready() {
		http.NotFound(w, r)
		return
	}
	if !appScheme.MatchString(app) || len(challenge) != 43 || (language != "ar" && language != "en") {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	s.Google.Begin(w, r, appCallback, language, url.Values{"app": {app}, "challenge": {challenge}, "language": {language}})
}

// appGoogleCallback is Google's return for the app: its page sends the browser on to the app's own link, with the code the app may trade for a
// session, or with none for the app to say it did not finish; the button is there for a browser that waits for a tap (D9).
func (s Site) appGoogleCallback(w http.ResponseWriter, r *http.Request) {
	back := s.Google.Return(w, r, appCallback)
	p, err := s.pageIn(r, web.LanguageOf(back.Carried.Get("language")))
	if err != nil {
		Failed(w, r, err)
		return
	}
	message, link, err := s.handOff(r, back)
	if err != nil {
		Failed(w, r, err)
		return
	}
	Draw(w, r, http.StatusOK, googleBack(p, message, link))
}

// handOff is what the app's return page says, and the app's link it sends the browser on to: with the code for the email back proved, or with none;
// no link when back carries no app, its cookie lost. The error is the database's.
func (s Site) handOff(r *http.Request, back auth.Returned) (string, string, error) {
	app := back.Carried.Get("app")
	if !appScheme.MatchString(app) {
		return translations.SignInGoogleFailed, "", nil
	}
	link := app + ":/google-signed-in"
	if back.Email == "" {
		return translations.SignInGoogleFailed, link, nil
	}
	code, err := s.Sessions.HandOff(r.Context(), back.Email, back.Carried.Get("challenge"))
	return translations.SignInGoogleReturn, link + "?" + url.Values{"code": {code}}.Encode(), err
}
