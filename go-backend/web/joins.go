// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/a-h/templ"
	"github.com/google/uuid"
)

// Joining a project by its UUID (UC-075, redix-api #202): Access existing project and the person's requests in the project menu; Join requests
// and a request's approval, each for whoever holds its own permission (redix-api #208 R3).

// projectIDPattern is a project's UUID as More info copies it, which the browser holds Access existing project's field to before sending (R16);
// the API checks it again.
const projectIDPattern = `\s*[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\s*`

// joinRequestText is a join request as the person's project menu says it (D4): waiting, or rejected and why, over the UUID they typed.
func joinRequestText(p page, request users.JoinRequestView) string {
	stands := p.words.Of(translations.ProjectsJoinWaiting)
	if !request.IsWaiting() {
		stands = p.words.Of(translations.ProjectsJoinRejected, request.RejectionReason)
	}
	return stands + "\n" + request.ProjectID.String()
}

// joinRemoval is how a join request is taken back, by its id's end and its word: Withdraw while it waits, Dismiss once rejected (D4).
func joinRemoval(request users.JoinRequestView) (string, string) {
	if request.IsWaiting() {
		return "withdraw", translations.ProjectsJoinWithdraw
	}
	return "dismiss", translations.ProjectsJoinDismiss
}

// joinTab is Access existing project in its tab (R1, R3), from the project menu beside Register new project.
func (s site) joinTab(_ *http.Request, p page) (templ.Component, error) {
	return joinProjectPage(p, "", ""), nil
}

// askToJoin sends the UUID typed through users.AskToJoin, the rule the app's route runs: the form again, emptied and saying the request waits,
// the project menu beside it holding it; or as typed, saying why not in the app's words.
func (s site) askToJoin(w http.ResponseWriter, r *http.Request, p page) {
	typed := r.PostFormValue("projectId")
	err := s.writer().Run(r.Context(), uuid.Nil, p.caller, func(c changes.Change) error {
		_, err := users.AskToJoin(c, typed)
		return err
	})
	refusal, err := refusalOf("joinProject", err)
	if err == nil && refusal == "" {
		p, err = s.identify(r, p, p.caller)
	}
	switch {
	case err != nil:
		failed(w, r, err)
	case refusal != "":
		draw(w, r, http.StatusOK, joinProjectPage(p, typed, refusal))
	default:
		p.notice = p.words.Of(translations.JoinProjectSent)
		draw(w, r, http.StatusOK, joinProjectPage(p, "", ""), projectMenuBeside(p))
	}
}

// removeJoinRequest withdraws the caller's waiting join request or dismisses their rejected one through users.RemoveJoinRequest, the rule the
// app's route runs, and answers the project menu in place; one already gone shows gone.
func (s site) removeJoinRequest(w http.ResponseWriter, r *http.Request, p page) {
	requestID, _ := uuid.Parse(r.PathValue("id"))
	err := s.writer().Run(r.Context(), uuid.Nil, p.caller, func(c changes.Change) error {
		return users.RemoveJoinRequest(c, requestID)
	})
	if _, err = refusalOf("joinProject", err); err == nil {
		p, err = s.identify(r, p, p.caller)
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	draw(w, r, http.StatusOK, projectMenu(p, ""))
}

// joinsShown is Join requests as the app's screen lists them (D3): every request waiting, the page of them that is drawn with the mark that
// asks the next (redix-api #235), the project's time, and what the last decision said.
type joinsShown struct {
	waiting  []users.JoinerView
	page     []users.JoinerView
	next     nextMark
	location *time.Location
	said     said
}

// joinerOf is the request waiting with requestID.
func (s joinsShown) joinerOf(requestID uuid.UUID) (users.JoinerView, bool) {
	return found(s.waiting, requestID, func(joiner users.JoinerView) uuid.UUID { return joiner.ID })
}

// joinerText is who asks as Join requests says it, a line each: their email, their mobile when they gave one, and when, in the project's time
// location (R13).
func joinerText(joiner users.JoinerView, location *time.Location) string {
	lines := []string{joiner.Email, joiner.Mobile, momentText(joiner.AskedAt, location)}
	return strings.Join(slices.DeleteFunc(lines, func(line string) bool { return line == "" }), "\n")
}

// joinsOf is Join requests with said and the page query asks, read through users.WaitingJoinsOf, the rule the app's route answers. The error is
// errListChanged, or the database's.
func (s site) joinsOf(ctx context.Context, p page, saying said, query url.Values) (joinsShown, error) {
	waiting, err := users.WaitingJoinsOf(ctx, s.Database.Queries(), p.project.ID)
	if err != nil {
		return joinsShown{}, err
	}
	shown := joinsShown{waiting: waiting, location: p.location(), said: saying}
	shown.page, shown.next, err = pageIn(p.caller.Paging, waiting, "joinRequests", query)
	return shown, err
}

// joinRequestsTab is Join requests in its tab (D3), for whoever sees join requests, saying what the decision that brought it said.
func (s site) joinRequestsTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.joinsOf(r.Context(), p, p.said, r.URL.Query())
	return joinRequestsList(p, shown), err
}

// joinRequestsNext is Join requests' page after the request the request's before names (redix-api #235 R5).
func (s site) joinRequestsNext(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.joinsOf(r.Context(), p, said{}, r.URL.Query())
	return templ.Join(joinerRows(p, shown), nextPageMark(shown.next, true)), err
}

// joinRequestShown is a join request's approval as the app's screen asks it (D2, G2): who asks, New user's ticks, and the project's time.
type joinRequestShown struct {
	joiner   users.JoinerView
	ticks    newUserShown
	location *time.Location
}

// joinRequestOf is the approval of the request waiting with requestID, its ticks as New user starts them, and whether one waits. The error is the
// database's.
func (s site) joinRequestOf(ctx context.Context, p page, requestID uuid.UUID) (joinRequestShown, bool, error) {
	joins, err := s.joinsOf(ctx, p, said{}, nil)
	if err != nil {
		return joinRequestShown{}, false, err
	}
	ticks, err := s.newUserOf(ctx, p, everyMemberTicked(), "")
	if err != nil {
		return joinRequestShown{}, false, err
	}
	joiner, found := joins.joinerOf(requestID)
	return joinRequestShown{joiner: joiner, ticks: ticks, location: joins.location}, found, nil
}

// joinRequestTab is a waiting join request in its tab, from Join requests: who asks and what they will hold, ticked as New user ticks it. A
// request decided meanwhile leaves Join requests in its place.
func (s site) joinRequestTab(r *http.Request, p page) (templ.Component, error) {
	requestID, _ := uuid.Parse(r.URL.Query().Get("request"))
	shown, found, err := s.joinRequestOf(r.Context(), p, requestID)
	if err != nil || !found {
		return s.joinRequestsTab(r, p)
	}
	return joinRequestPage(p, shown), nil
}

// deciding is the request the path names for p's caller, who decides it: 404 without a project or for no request waiting with that id, 403
// without needs, ApproveJoinRequests or RejectJoinRequests (redix-api #208 R3); false once answered.
func (s site) deciding(w http.ResponseWriter, r *http.Request, p page, needs access.Permission) (joinRequestShown, bool) {
	if !p.inProject() || r.ParseForm() != nil {
		http.NotFound(w, r)
		return joinRequestShown{}, false
	}
	if !p.may(needs) {
		s.forbidden(w, r, p, needs)
		return joinRequestShown{}, false
	}
	requestID, _ := uuid.Parse(r.PathValue("id"))
	shown, found, err := s.joinRequestOf(r.Context(), p, requestID)
	switch {
	case err != nil:
		failed(w, r, err)
	case !found:
		http.NotFound(w, r)
	}
	return shown, err == nil && found
}

// approveJoin lets in the person whose request the path names, holding what the form ticked, through users.ApproveJoin, the rule the app's route
// runs, and brings Join requests to the front saying so, the request's tab closed; refused, the tab says why in the app's words.
func (s site) approveJoin(w http.ResponseWriter, r *http.Request, p page) {
	shown, ok := s.deciding(w, r, p, access.ApproveJoinRequests)
	if !ok {
		return
	}
	ticks := p.ticksOf(r.PostForm, shown.ticks)
	err := s.writer().Run(r.Context(), p.project.ID, p.caller, func(c changes.Change) error {
		return users.ApproveJoin(c, shown.joiner.ID, ticks)
	})
	refusal, err := refusalOf("users", err)
	switch {
	case err != nil:
		failed(w, r, err)
	case refusal != "":
		shown.ticks.typed, shown.ticks.refusal = users.NewPerson{Ticks: ticks}, refusal
		draw(w, r, http.StatusOK, joinRequestPage(p, shown))
	default:
		s.turnFrom(w, r, p, func(v view) view { return v.closing("joinRequest").opening("joinRequests") },
			said{notice: translations.JoinRequestApproved, values: []string{shown.joiner.DisplayName}})
	}
}

// joinRejectDialog is a join request's Reject in the details panel, as the app's sheet asks it: who asks, and the reason.
func (s site) joinRejectDialog(w http.ResponseWriter, r *http.Request, p page) {
	shown, ok := s.deciding(w, r, p, access.RejectJoinRequests)
	if ok {
		draw(w, r, http.StatusOK, joinRejectForm(p, shown, ""))
	}
}

// rejectJoin refuses the request the path names with the reason typed, through users.RejectJoin, the rule the app's route runs, and brings Join
// requests to the front saying so, the panel and the request's tab closed; refused, the sheet says why.
func (s site) rejectJoin(w http.ResponseWriter, r *http.Request, p page) {
	shown, ok := s.deciding(w, r, p, access.RejectJoinRequests)
	if !ok {
		return
	}
	err := s.writer().Run(r.Context(), p.project.ID, p.caller, func(c changes.Change) error {
		return users.RejectJoin(c, shown.joiner.ID, r.PostFormValue("reason"))
	})
	refusal, err := refusalOf("permissionRequests", err)
	switch {
	case err != nil:
		failed(w, r, err)
	case refusal != "":
		draw(w, r, http.StatusOK, joinRejectForm(p, shown, refusal))
	default:
		w.Header().Set("HX-Retarget", "[id='web.content']")
		s.turnFrom(w, r, p, func(v view) view { return v.closing("joinRequest").opening("joinRequests") },
			said{notice: translations.JoinRequestRejected, values: []string{shown.joiner.DisplayName}})
	}
}
