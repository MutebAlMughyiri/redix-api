// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"net/http"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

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
