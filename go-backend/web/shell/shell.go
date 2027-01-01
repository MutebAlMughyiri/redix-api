// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"net/http"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// phoneCookie keeps a phone's choice of the web over the app (redix-api #176 R7).
const phoneCookie = "redix_phone"

// home is the whole page: on a phone that has not chosen the web, the page sending it to the app (redix-api #176 R1, R7); otherwise the shell as
// its cookies leave it, signed in, or with the sign-in form in its content area (#161 R5, R6).
func (s Site) home(w http.ResponseWriter, r *http.Request) {
	p, err := s.Page(r)
	if err == nil && onAPhone(r) && !choseTheWeb(r) {
		p.content = phonePage(p)
	} else if err == nil {
		p, err = s.ForSession(w, r, p)
	}
	if err != nil {
		Failed(w, r, err)
		return
	}
	Draw(w, r, http.StatusOK, Document(p))
}

// onAPhone says whether r comes from a phone's browser, as the browser says it: a phone's client hint, or "Mobi" in its User-Agent, which every
// phone browser sends and no computer's or tablet's does (redix-api #176 R4, R5, D2).
func onAPhone(r *http.Request) bool {
	return r.Header.Get("Sec-CH-UA-Mobile") == "?1" || strings.Contains(r.UserAgent(), "Mobi")
}

// choseTheWeb says whether the person on this phone chose the web over the app (redix-api #176 R7).
func choseTheWeb(r *http.Request) bool {
	chosen, err := r.Cookie(phoneCookie)
	return err == nil && chosen.Value == "web"
}

// webAnyway keeps, on this phone, its person's choice of the web over the app for a year, and opens it (redix-api #176 R7).
func (s Site) webAnyway(w http.ResponseWriter, r *http.Request) {
	SetPreference(w, phoneCookie, "web")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ForSession is p as r's session leaves it: open for a signed-in caller, the sign-in form otherwise. The error is the database's.
func (s Site) ForSession(w http.ResponseWriter, r *http.Request, p Page) (Page, error) {
	caller, signedIn, err := s.session(w, r)
	if err != nil || !signedIn {
		p.content = signInForm(p, ended(r), "")
		return p, err
	}
	return s.Open(r, p, caller)
}

// openTab opens the tab named name and brings it to the front: its content in the content area, the tabs and the side menu marked beside it;
// only the content area changes, the frame stays (#161 R5). A tab opened for one record keeps it (recordTabs).
func (s Site) openTab(w http.ResponseWriter, r *http.Request, p Page, caller access.Caller) {
	name := r.PathValue("name")
	if _, built := s.Contents[name]; !built {
		http.NotFound(w, r)
		return
	}
	s.turn(w, r, p, caller, func(v View) View { return v.Opening(name).recording(name, r.URL.RawQuery) })
}

// closeTab closes the tab named name; the last tab left comes to the front.
func (s Site) closeTab(w http.ResponseWriter, r *http.Request, p Page, caller access.Caller) {
	name := r.PathValue("name")
	s.turn(w, r, p, caller, func(v View) View { return v.Closing(name) })
}

// turn changes the view's tabs of caller's page p with change, keeps it, and answers the front tab's content with the tabs and the side menu.
func (s Site) turn(w http.ResponseWriter, r *http.Request, p Page, caller access.Caller, change func(View) View) {
	p.View = change(p.View)
	p.View.KeepTabs(w)
	p, err := s.Open(r, p, caller)
	if err != nil {
		Failed(w, r, err)
		return
	}
	Draw(w, r, http.StatusOK, p.content, tabs(p, true), itemLinks(p), DetailsPanel(true))
}

// TurnFrom is turn for an action that identified p itself (working), which its change did not touch: the person, their projects and the
// one they work in are not read again (findings row 381).
func (s Site) TurnFrom(w http.ResponseWriter, r *http.Request, p Page, change func(View) View, saying Said) {
	p.View = change(p.View)
	p.View.KeepTabs(w)
	p.Said = saying
	p, err := s.Front(r, p)
	if err != nil {
		Failed(w, r, err)
		return
	}
	Draw(w, r, http.StatusOK, p.content, tabs(p, true), itemLinks(p), DetailsPanel(true))
}

// keepView keeps what the View menu, the fold arrows and the two lines chose: the bars, the side menu, its width and the details panel's (#161
// R9, R10, R18, findings rows 304, 320). The shell already shows the choice; nothing is drawn.
func (s Site) keepView(w http.ResponseWriter, r *http.Request) {
	v := viewOf(r, s.Contents)
	v.Top, v.Status, v.Side = r.PostFormValue("top") == "on", r.PostFormValue("status") == "on", r.PostFormValue("side") == "on"
	v.Width = sized(r.PostFormValue("width"), v.Width, narrowest, widest)
	v.DetailsWidth = sized(r.PostFormValue("details"), v.DetailsWidth, detailsNarrowest, detailsWidest)
	v.keepLook(w)
	w.WriteHeader(http.StatusNoContent)
}

// chooseLanguage keeps the language chosen in Settings or at the sign-in form's foot (#161 R11, R12) and opens the page again in it: every word
// changes, so the whole page is drawn again, once.
func (s Site) chooseLanguage(w http.ResponseWriter, r *http.Request) {
	language := r.PathValue("language")
	if !slices.Contains(web.Languages, language) {
		http.NotFound(w, r)
		return
	}
	SetPreference(w, languageCookie, language)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
