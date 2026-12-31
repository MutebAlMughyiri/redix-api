// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"cmp"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/a-h/templ"
	"github.com/google/uuid"
)

// View is how a person left the shell: its top bar, its status bar, its side menu and that menu's width, the details panel's width, its open tabs, and the project they
// work in, kept in cookies and drawn by the server, so nothing flashes on the next open (#161 R18, redix-api #165).
type View struct {
	Top, Status, Side   bool
	Width, DetailsWidth int
	Tabs                []string
	Active              string
	Project             uuid.UUID
	// Records are the record each tab opened for one keeps, as its page's query: whose Permissions, which entry Change opened, which
	// item's report.
	Records map[string]string
	// Hidden are the columns the person hid, by list (ListColumns).
	Hidden url.Values
}

// recordTabs are the tabs a page opens for one record, by the query keys that can name it, which show that record again when their title is
// pressed or the page opens anew, as the app's screen stays on what it opened (redix-api #174); an item's report is opened for an item or for a
// contract, and it and a periodic report are record tabs too (findings row 327). Only the record is kept, never what a form typed beside it, so
// Change entry opens again on its entry as it stands, never on an edit not saved (findings row 301).
var recordTabs = map[string][]string{"userPermissions": {"user"}, "changeEntry": {"entry"}, "joinRequest": {"request"},
	"itemReport": {"item", "contract", "table"}, "periodicReport": {"number"}}

const (
	// lookCookie keeps the bars, the side menu and its width, which the View menu changes; tabsCookie keeps the open tabs. Each is written only by
	// what changes it, so neither save carries a stale copy of the other over it: one cookie for both lost a tab opened while the side menu's
	// line was dragged, the drag's cookie leaving before the tab's answer came back.
	lookCookie = "redix_view"
	tabsCookie = "redix_tabs"
	// projectCookie keeps the project a person chose to work in, as the app keeps the project it opened (redix-api #165).
	projectCookie = "redix_project"
	// projectHeader names the project a tab shows on every request from it, and projectQuery on a file's plain link, so each tab works in its own
	// project, whichever one another tab chose since (findings row 681).
	projectHeader, projectQuery = "X-Redix-Project", "project"
	// columnsCookie keeps the columns a person hid in each list with «الأعمدة» (the owner, 24 Nov 2026).
	columnsCookie = "redix_columns"
	// narrowest and widest are the side menu's width limits, detailsNarrowest and detailsWidest the details panel's; the content keeps the rest
	// (#161 R10, findings row 304).
	narrowest, widest               = 180, 480
	detailsNarrowest, detailsWidest = 240, 560
)

// viewOf is the view r's cookies keep; every bar, the side menu and the home's summary shown until a person hides them, and Home open first, as
// the app opens on a project's home (redix-api #165). A tab contents holds no drawer of is dropped. The project is the one the tab the request came from
// names, its header or its link's query, and the cookie's only for a tab that names none, a page opened afresh (findings row 681).
func viewOf(r *http.Request, contents map[string]tab) View {
	look := preference(r, lookCookie, url.Values{"top": {"1"}, "status": {"1"}, "side": {"1"}})
	tabs := preference(r, tabsCookie, url.Values{"tab": {"home"}, "active": {"home"}})
	v := View{Top: look.Get("top") == "1", Status: look.Get("status") != "0", Side: look.Get("side") == "1",
		Width: sized(look.Get("width"), 248, narrowest, widest), DetailsWidth: sized(look.Get("details"), 320, detailsNarrowest, detailsWidest),
		Hidden: preference(r, columnsCookie, url.Values{})}
	chosen := cmp.Or(r.Header.Get(projectHeader), r.URL.Query().Get(projectQuery))
	if cookie, err := r.Cookie(projectCookie); chosen == "" && err == nil {
		chosen = cookie.Value
	}
	v.Project, _ = uuid.Parse(chosen)
	for _, name := range tabs["tab"] {
		if _, built := contents[name]; built && !slices.Contains(v.Tabs, name) {
			v.Tabs = append(v.Tabs, name)
		}
	}
	if slices.Contains(v.Tabs, tabs.Get("active")) {
		v.Active = tabs.Get("active")
	}
	for _, name := range v.Tabs {
		v = v.recording(name, tabs.Get("record."+name))
	}
	return v
}

// sized is a width as the cookie or the View menu keeps it, between least and most; absent when it keeps none, as a cookie kept before the
// details panel's width was.
func sized(kept string, absent, least, most int) int {
	width, err := strconv.Atoi(kept)
	if err != nil {
		return absent
	}
	return min(max(width, least), most)
}

// preference is the values r's cookie called name keeps, or absent when it keeps none.
func preference(r *http.Request, name string, absent url.Values) url.Values {
	if cookie, err := r.Cookie(name); err == nil {
		if values, err := url.ParseQuery(cookie.Value); err == nil {
			return values
		}
	}
	return absent
}

// keepLook sets v's bars, side menu and the two widths in their cookie.
func (v View) keepLook(w http.ResponseWriter) {
	SetPreference(w, lookCookie, url.Values{"top": {flag(v.Top)}, "status": {flag(v.Status)}, "side": {flag(v.Side)}, "width": {strconv.Itoa(v.Width)},
		"details": {strconv.Itoa(v.DetailsWidth)}}.Encode())
}

// KeepProject keeps, in v's cookie, the project v works in.
func (v View) KeepProject(w http.ResponseWriter) { SetPreference(w, projectCookie, v.Project.String()) }

// KeepTabs sets v's open tabs in their cookie.
func (v View) KeepTabs(w http.ResponseWriter) {
	kept := url.Values{"tab": v.Tabs, "active": {v.Active}}
	for name, record := range v.Records {
		kept.Set("record."+name, record)
	}
	SetPreference(w, tabsCookie, kept.Encode())
}

// SetPreference keeps a choice of the person's in the cookie called name for a year: the look, the tabs, the language. The page's script never
// reads it, and only this site is sent it.
func SetPreference(w http.ResponseWriter, name, value string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: 365 * 24 * 60 * 60, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}

// flag is a bar or the side menu as the cookie keeps it: "1" shown, "0" hidden.
func flag(shown bool) string {
	if shown {
		return "1"
	}
	return "0"
}

// Opening is v with the tab named name open and in front.
func (v View) Opening(name string) View {
	if !slices.Contains(v.Tabs, name) {
		v.Tabs = append(slices.Clone(v.Tabs), name)
	}
	v.Active = name
	return v
}

// recording is v keeping the record query names as the record of the tab named name, when it is a tab opened for one and query names one.
func (v View) recording(name, query string) View {
	values, _ := url.ParseQuery(query)
	record := url.Values{}
	for _, key := range recordTabs[name] {
		if value := values.Get(key); value != "" {
			record.Set(key, value)
		}
	}
	if len(record) == 0 {
		return v
	}
	v.Records = maps.Clone(v.Records)
	if v.Records == nil {
		v.Records = map[string]string{}
	}
	v.Records[name] = record.Encode()
	return v
}

// recordOf is r as the front tab's page reads it: with the record that tab keeps, when r names none - its search asked for, or nothing at all.
func (v View) recordOf(r *http.Request) *http.Request {
	record, kept := v.Records[v.Active]
	query := r.URL.Query()
	if !kept || slices.ContainsFunc(recordTabs[v.Active], func(key string) bool { return query.Get(key) != "" }) {
		return r
	}
	values, _ := url.ParseQuery(record)
	for key := range values {
		query.Set(key, values.Get(key))
	}
	again := r.Clone(r.Context())
	again.URL.RawQuery = query.Encode()
	return again
}

// Closing is v without the tab named name, and the record it kept; the last tab left comes to the front when it was.
func (v View) Closing(name string) View {
	v.Records = maps.Clone(v.Records)
	delete(v.Records, name)
	v.Tabs = slices.DeleteFunc(slices.Clone(v.Tabs), func(open string) bool { return open == name })
	if v.Active == name {
		v.Active = ""
		if len(v.Tabs) > 0 {
			v.Active = v.Tabs[len(v.Tabs)-1]
		}
	}
	return v
}

// widths are the side menu's and the details panel's widths as the shell's style holds them; numbers of our own, so they are safe in a style.
func (v View) widths() templ.SafeCSS {
	return templ.SafeCSS(fmt.Sprintf("--side-w: %dpx; --details-w: %dpx", v.Width, v.DetailsWidth))
}
