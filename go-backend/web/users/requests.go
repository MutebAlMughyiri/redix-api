// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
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

// requestAction is Approve or Reject on a permission request, on a route of its own: the permission it needs (redix-api #208 R3), the rule
// the app's route runs, what Permission requests says once it is done, and whether it rejects, its sheet kept when refused (findings row 776).
type requestAction struct {
	path    string
	needs   access.Permission
	decide  func(c changes.Change, requestID uuid.UUID, r *http.Request) error
	done    string
	rejects bool
}

// requestActions are the decisions on a permission request waiting.
var requestActions = []requestAction{
	{path: "approve", needs: access.ApprovePermissionRequests, done: translations.PermissionRequestsApprovedDone,
		decide: func(c changes.Change, requestID uuid.UUID, _ *http.Request) error { return users.Approve(c, requestID) }},
	{path: "reject", needs: access.RejectPermissionRequests, done: translations.PermissionRequestsRejectedDone, rejects: true,
		decide: func(c changes.Change, requestID uuid.UUID, r *http.Request) error {
			return users.Reject(c, requestID, r.PostFormValue("reason"))
		}},
}

// decideRequest approves the request the path names or rejects it with its reason, through users.Approve and users.Reject, the rules the app's
// routes run, and draws Permission requests again saying so, the details panel closed; a rejection refused keeps its sheet, saying why. 403
// without the action's own permission, ApprovePermissionRequests or RejectPermissionRequests (redix-api #208 R3); 404 for no request waiting
// with that id.
func (s site) decideRequest(action requestAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !p.InProject() || r.ParseForm() != nil {
			http.NotFound(w, r)
			return
		}
		if !p.May(action.needs) {
			s.Forbidden(w, r, p, action.needs)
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
		saying, err := s.askingChange(p, r, func(c changes.Change) error { return action.decide(c, requestID, r) }, action.done)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		if action.rejects && saying.Refusal != "" {
			shell.Draw(w, r, http.StatusOK, requestRejectForm(p, request, shown.location, saying.Refusal))
			return
		}
		if shown, err = s.requestsOf(r.Context(), p, saying, nil); err != nil {
			shell.Failed(w, r, err)
			return
		}
		shown.decided = request.DisplayName
		if action.rejects {
			shell.Draw(w, r, http.StatusOK, shell.ContentBeside(p, "requests", requestsList(p, shown)))
			return
		}
		shell.Draw(w, r, http.StatusOK, requestsList(p, shown), shell.DetailsPanel(true))
	}
}

// readOnlyTick and readOnlyTables are what a tick does on My permissions: nothing, it only shows.
func readOnlyTick(_ access.Permission) templ.Attributes { return templ.Attributes{"disabled": true} }

func readOnlyTables(_ []uuid.UUID, _ bool) templ.Attributes {
	return templ.Attributes{"disabled": true}
}
