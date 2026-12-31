// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// permissionWords is permissions named as the app names them in a request, joined by the list separator.
func permissionWords(p shell.Page, permissions []access.Permission) string {
	names := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		names = append(names, p.Words.Of(permission.Word()))
	}
	return strings.Join(names, p.Words.Of(translations.CommonListSeparator))
}

// askedFor is what a request asks as the app says it: a line naming the permissions given, a line naming those taken.
func askedFor(p shell.Page, gives, takes []access.Permission) []string {
	var lines []string
	if len(gives) > 0 {
		lines = append(lines, p.Words.Of(translations.PermissionRequestsGives, permissionWords(p, gives)))
	}
	if len(takes) > 0 {
		lines = append(lines, p.Words.Of(translations.PermissionRequestsTakes, permissionWords(p, takes)))
	}
	return lines
}

// askedIn is a request as the app's PermissionRequestsScreen.askedIn says it, a line each: what it asks, why, and when, in the project's time.
func askedIn(p shell.Page, request users.RequestView, location *time.Location) string {
	return strings.Join(append(askedFor(p, request.Gives, request.Takes), request.Reason, shell.MomentText(request.AskedAt, location)), "\n")
}

// myPermissionsShown is My permissions as the app's screen shows it (redix-api #112): the search typed, the caller's latest request, asked while
// there is one, the tables they see (#184), the project's time, and what the last change said.
type myPermissionsShown struct {
	text     string
	request  users.RequestView
	asked    bool
	tables   []entries.OfferedLine
	location *time.Location
	said     shell.Said
}

// shows is the permissions My permissions lists: those whose name or hint holds the search, as the app's ListSearch keeps them.
func (s myPermissionsShown) shows(p shell.Page) []access.Permission {
	return slices.DeleteFunc(slices.Clone(shell.PermissionTicks), func(permission access.Permission) bool {
		return !shell.SearchHolds(s.text, p.Words.Of(permission.Word()), p.Words.Of(permission.HintWord()))
	})
}

// requestText is the caller's latest request as My permissions says it: where it stands, a rejection's reason in it, and while it waits what
// it asks, the reason and the time.
func (s myPermissionsShown) requestText(p shell.Page) string {
	stands := p.Words.Of("permissionRequests."+s.request.StatusName(), s.request.RejectionReason)
	if !s.request.IsWaiting() {
		return stands
	}
	return stands + "\n" + askedIn(p, s.request, s.location)
}

// myPermissionsOf is My permissions for p's caller with text and said, read through the rules the app's routes answer (users.MyRequestOf,
// entries.SightTablesOf). The error is the database's.
func (s site) myPermissionsOf(ctx context.Context, p shell.Page, text string, saying shell.Said) (myPermissionsShown, error) {
	read := s.Database.Queries()
	requests, err := users.MyRequestOf(ctx, read, p.Project.ID, p.Caller.UserID)
	tables, tablesErr := entries.SightTablesOf(ctx, read, p.Project.ID, p.Caller.Access, p.Caller.Language)
	shown := myPermissionsShown{text: strings.TrimSpace(text), tables: tables, location: p.Location(), said: saying}
	if len(requests) > 0 {
		shown.request, shown.asked = requests[0], true
	}
	return shown, errors.Join(err, tablesErr)
}

// myPermissionsTab is My permissions in its tab (redix-api #112, #173), for everyone in the project; what Ask for permissions said once it was
// sent shows on it, as the app's screen shows its message.
func (s site) myPermissionsTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.myPermissionsOf(r.Context(), p, r.URL.Query().Get("text"), p.Said)
	return myPermissionsPage(p, shown), err
}

// withdrawRequest takes back the caller's waiting request through users.Withdraw, the rule the app's route runs, and draws My permissions again
// saying so, or why not.
func (s site) withdrawRequest(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() {
		http.NotFound(w, r)
		return
	}
	saying, err := s.askingChange(p, r, func(c changes.Change) error { return users.Withdraw(c) }, translations.PermissionRequestsWithdrawn)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shown, err := s.myPermissionsOf(r.Context(), p, "", saying)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, myPermissionsPage(p, shown))
}

// askingChange runs act as one change to p's project, saying done once kept or why it was refused in the app's words; a finished project takes
// it, as its users (findings row 289). The error is the database's.
func (s site) askingChange(p shell.Page, r *http.Request, act func(c changes.Change) error, done string) (shell.Said, error) {
	err := s.Writer().Run(r.Context(), p.Project.ID, p.Caller, act)
	refusal, err := shell.RefusalOf("permissionRequests", err)
	if err != nil || refusal != "" {
		return shell.Said{Refusal: refusal}, err
	}
	return shell.Said{Notice: done}, nil
}

// wanted is the permissions Ask for permissions has ticked, sent as its form sends them, and what they give and take from those p's caller holds:
// Read project is held and asked of no one.
func wanted(p shell.Page, r *http.Request) (gives, takes []string) {
	ticked := r.Form["permission"]
	for _, permission := range shell.PermissionTicks {
		holds, wants := p.May(permission), slices.Contains(ticked, string(permission))
		switch {
		case permission == access.ReadProject:
		case wants && !holds:
			gives = append(gives, string(permission))
		case holds && !wants:
			takes = append(takes, string(permission))
		}
	}
	return gives, takes
}

// namedPermissions is the permissions names name, each known.
func namedPermissions(names []string) []access.Permission {
	var permissions []access.Permission
	for _, name := range names {
		if permission, known := access.Named(name); known {
			permissions = append(permissions, permission)
		}
	}
	return permissions
}

// askTab is Ask for permissions in its tab (redix-api #112), from My permissions: every project permission ticked as the caller holds it.
func (s site) askTab(_ *http.Request, p shell.Page) (templ.Component, error) {
	return askPage(p), nil
}

// askDialog is Ask for permissions' Send in the details panel, as the app's dialog asks it: the reason, below it what the ticks ask.
func (s site) askDialog(w http.ResponseWriter, r *http.Request, p shell.Page) {
	gives, takes := wanted(p, r)
	shell.Draw(w, r, http.StatusOK, askForm(p, askedFor(p, namedPermissions(gives), namedPermissions(takes)), "", ""))
}

// sendRequest keeps what Ask for permissions ticked, with its reason, through users.Ask, the rule the app's route runs, and brings My
// permissions to the front saying it was sent, Ask closed, as the app's screen pops; refused, the dialog says why in the app's words.
func (s site) sendRequest(w http.ResponseWriter, r *http.Request, p shell.Page) {
	gives, takes := wanted(p, r)
	saying, err := s.askingChange(p, r, func(c changes.Change) error {
		_, err := users.Ask(c, gives, takes, r.PostFormValue("reason"))
		return err
	}, translations.PermissionRequestsSent)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if saying.Refusal != "" {
		shell.Draw(w, r, http.StatusOK, askForm(p, askedFor(p, namedPermissions(gives), namedPermissions(takes)), r.PostFormValue("reason"), saying.Refusal))
		return
	}
	w.Header().Set("HX-Retarget", "[id='web.content']")
	s.TurnFrom(w, r, p, func(v shell.View) shell.View { return v.Closing("permissionRequest").Opening("myPermissions") }, saying)
}

// requestsShown is Permission requests as the app's screen lists them (redix-api #112): every request waiting, the page of them that is drawn
// with the mark that asks the next (redix-api #235), the project's time, what the last decision said and whose request it decided.
type requestsShown struct {
	waiting  []users.RequestView
	page     []users.RequestView
	next     shell.NextMark
	location *time.Location
	said     shell.Said
	decided  string
}

// requestOf is the request waiting with requestID.
func (s requestsShown) requestOf(requestID uuid.UUID) (users.RequestView, bool) {
	return shell.Found(s.waiting, requestID, func(request users.RequestView) uuid.UUID { return request.ID })
}

// requestsOf is Permission requests with said and the page query asks, read through users.WaitingRequestsOf, the rule the app's route answers.
// The error is shell.ErrListChanged, or the database's.
func (s site) requestsOf(ctx context.Context, p shell.Page, saying shell.Said, query url.Values) (requestsShown, error) {
	waiting, err := users.WaitingRequestsOf(ctx, s.Database.Queries(), p.Project.ID)
	if err != nil {
		return requestsShown{}, err
	}
	shown := requestsShown{waiting: waiting, location: p.Location(), said: saying}
	shown.page, shown.next, err = shell.PageIn(p.Caller.Paging, waiting, "requests", query)
	return shown, err
}

// requestsTab is Permission requests in its tab (redix-api #112, #173), for whoever sees permission requests (#208 R3).
func (s site) requestsTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.requestsOf(r.Context(), p, shell.Said{}, r.URL.Query())
	return requestsList(p, shown), err
}

// requestsNext is Permission requests' page after the request the request's before names (redix-api #235 R5).
func (s site) requestsNext(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.requestsOf(r.Context(), p, shell.Said{}, r.URL.Query())
	return templ.Join(requestRows(p, shown), shell.NextPageMark(shown.next, true)), err
}

// rejectDialog is a request's Reject in the details panel, as the app's sheet asks it: who asked and what, and the reason. 404 without
// RejectPermissionRequests, or for no request waiting with that id.
func (s site) rejectDialog(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() || !p.May(access.RejectPermissionRequests) {
		http.NotFound(w, r)
		return
	}
	shown, err := s.requestsOf(r.Context(), p, shell.Said{}, nil)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	requestID, _ := uuid.Parse(r.PathValue("id"))
	request, found := shown.requestOf(requestID)
	if !found {
		http.NotFound(w, r)
		return
	}
	shell.Draw(w, r, http.StatusOK, requestRejectForm(p, request, shown.location, ""))
}

// requestNeeds is the permission each decision on a permission request needs (redix-api #208 R3).
var requestNeeds = map[string]access.Permission{"approve": access.ApprovePermissionRequests, "reject": access.RejectPermissionRequests}

// decideRequest approves the request the path names or rejects it with its reason, through users.Approve and users.Reject, the rules the app's
// routes run, and draws Permission requests again saying so, the details panel closed; a rejection refused keeps its sheet, saying why. 403
// without the action's own permission, ApprovePermissionRequests or RejectPermissionRequests (redix-api #208 R3); 404 for an action there is
// none of, or no request waiting with that id.
func (s site) decideRequest(w http.ResponseWriter, r *http.Request, p shell.Page) {
	action := r.PathValue("action")
	needs, known := requestNeeds[action]
	if !p.InProject() || r.ParseForm() != nil || !known {
		http.NotFound(w, r)
		return
	}
	if !p.May(needs) {
		s.Forbidden(w, r, p, needs)
		return
	}
	shown, err := s.requestsOf(r.Context(), p, shell.Said{}, nil)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	requestID, _ := uuid.Parse(r.PathValue("id"))
	request, found := shown.requestOf(requestID)
	if !found {
		http.NotFound(w, r)
		return
	}
	act, done := func(c changes.Change) error { return users.Approve(c, requestID) }, translations.PermissionRequestsApprovedDone
	if action == "reject" {
		act, done = func(c changes.Change) error { return users.Reject(c, requestID, r.PostFormValue("reason")) }, translations.PermissionRequestsRejectedDone
	}
	saying, err := s.askingChange(p, r, act, done)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if action == "reject" && saying.Refusal != "" {
		shell.Draw(w, r, http.StatusOK, requestRejectForm(p, request, shown.location, saying.Refusal))
		return
	}
	if shown, err = s.requestsOf(r.Context(), p, saying, nil); err != nil {
		shell.Failed(w, r, err)
		return
	}
	shown.decided = request.DisplayName
	if action == "reject" {
		shell.Draw(w, r, http.StatusOK, shell.ContentBeside(p, "requests", requestsList(p, shown)))
		return
	}
	shell.Draw(w, r, http.StatusOK, requestsList(p, shown), shell.DetailsPanel(true))
}

// readOnlyTick and readOnlyTables are what a tick does on My permissions: nothing, it only shows.
func readOnlyTick(_ access.Permission) templ.Attributes { return templ.Attributes{"disabled": true} }

func readOnlyTables(_ []uuid.UUID, _ bool) templ.Attributes {
	return templ.Attributes{"disabled": true}
}

// askedChanged grays Ask for permissions' Send until a tick differs from what the caller holds, as the app's button waits for something asked.
// A constant of our own, holding no person's data.
const askedChanged = `document.getElementById('permissionRequest.send').disabled = [...this.querySelectorAll('input[name=permission]')].every(box => box.checked === box.defaultChecked)`
