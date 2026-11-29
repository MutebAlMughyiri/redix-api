// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"net/url"
	"regexp"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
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
func (s site) googleStart(w http.ResponseWriter, r *http.Request) {
	if !s.Google.Ready() {
		http.NotFound(w, r)
		return
	}
	s.Google.Begin(w, r, webCallback, languageOf(r), url.Values{})
}

// googleCallback is Google's return to the web: the account holding the email Google proved signs in as its password would (R4, R6), and a page
// sends the browser on to the shell from REDIX's own address, where the session's strict cookies are sent; a refusal is the sign-in form saying
// it, where a wrong password's words show.
func (s site) googleCallback(w http.ResponseWriter, r *http.Request) {
	back := s.Google.Return(w, r, webCallback)
	p, err := s.page(r)
	if err != nil {
		failed(w)
		return
	}
	user, refusal, err := s.googleAccount(r, back)
	var opened auth.Opened
	if err == nil && refusal == "" {
		opened, refusal, err = s.Sessions.SignInByGoogle(r.Context(), user.ID)
	}
	if err != nil {
		failed(w)
		return
	}
	if refusal != "" {
		p.content = signInForm(p, "signIn."+refusal, "")
		draw(w, r, http.StatusOK, document(p))
		return
	}
	s.keep(w, opened)
	draw(w, r, http.StatusOK, googleBack(p, "signIn.googleReturn", "/"))
}

// googleAccount is the account holding the email back proved (R4), or back's refusal, or googleNoAccount. The error is the database's.
func (s site) googleAccount(r *http.Request, back auth.Returned) (store.User, string, error) {
	if back.Refusal != "" {
		return store.User{}, back.Refusal, nil
	}
	return s.Sessions.GoogleAccount(r.Context(), back.Email)
}

// GoogleForTheApp is the app's two steps in the phone's browser, on the API's own address, which every instance has (redix-api #188 D1, D9):
// start, which the app opens with its application id, the PKCE challenge of a verifier only it holds, and its language; and callback, Google's
// return, whose page hands the app a code good once for 2 minutes, or the refusal, through the app's own link (R8).
func GoogleForTheApp(parts Parts) (start, callback http.HandlerFunc) {
	s := newSite(parts)
	return s.appGoogleStart, s.appGoogleCallback
}

// appGoogleStart begins the app's sign-in with Google, refusing an app that is not REDIX or a challenge that is no S256 one.
func (s site) appGoogleStart(w http.ResponseWriter, r *http.Request) {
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

// appGoogleCallback is Google's return for the app: its page sends the browser on to the app's own link, with the code the account holding
// Google's email may trade for a session, or with the refusal for the app to say; the button is there for a browser that waits for a tap (D9).
func (s site) appGoogleCallback(w http.ResponseWriter, r *http.Request) {
	back := s.Google.Return(w, r, appCallback)
	language := back.Carried.Get("language")
	if language != "en" {
		language = "ar"
	}
	p, err := s.pageIn(r, language)
	if err != nil {
		failed(w)
		return
	}
	message, link, err := s.handOff(r, back)
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, googleBack(p, message, link))
}

// handOff is what the app's return page says, and the app's link it sends the browser on to: the hand-off code for the account holding the
// email back proved, or the refusal; no link when back carries no app, its cookie lost. The error is the database's.
func (s site) handOff(r *http.Request, back auth.Returned) (string, string, error) {
	app := back.Carried.Get("app")
	if !appScheme.MatchString(app) {
		return "signIn.googleFailed", "", nil
	}
	link := app + ":/google-signed-in?"
	user, refusal, err := s.googleAccount(r, back)
	if err != nil || refusal != "" {
		return "signIn." + refusal, link + url.Values{"refusal": {refusal}}.Encode(), err
	}
	code, err := s.Codes.HandOff(r.Context(), user.ID, back.Email, back.Carried.Get("challenge"))
	return "signIn.googleReturn", link + url.Values{"user": {user.ID.String()}, "code": {code}}.Encode(), err
}
