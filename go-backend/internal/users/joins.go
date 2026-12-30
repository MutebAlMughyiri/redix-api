// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// A join request (UC-075, redix-api #202): a signed-in person asks to join an existing project by its UUID; whoever approves join requests lets
// them in holding what New user ticks (D2, G2), or rejects the request with a reason. One waits per person per project, a new one replacing it (R12);
// its statuses are a permission request's.

// JoinRequestView is a join request as the person who asked follows it: the UUID they typed and where it stands, naming no project (D4).
type JoinRequestView struct {
	ID              uuid.UUID     `json:"id"`
	ProjectID       uuid.UUID     `json:"projectId"`
	AskedAt         moment.Moment `json:"askedAt"`
	Status          requestStatus `json:"status"`
	RejectionReason string        `json:"rejectionReason"`
}

// Key names one of the caller's join requests on a page, as the next page's before names it (redix-api #235 R2).
func (v JoinRequestView) Key() string { return v.ID.String() }

// IsWaiting says whether the request still waits for a decision, so it is withdrawn rather than dismissed.
func (v JoinRequestView) IsWaiting() bool { return v.Status == waiting }

func viewOfJoin(row store.JoinRequest) JoinRequestView {
	return JoinRequestView{ID: row.ID, ProjectID: row.ProjectID, AskedAt: row.AskedAt, Status: requestStatus(row.Status), RejectionReason: row.RejectionReason}
}

// JoinerView is a join request waiting, as whoever decides it lists it: who asks and when (R13).
type JoinerView struct {
	ID          uuid.UUID     `json:"id"`
	UserID      uuid.UUID     `json:"userId"`
	DisplayName string        `json:"displayName"`
	Email       string        `json:"email"`
	Mobile      string        `json:"mobile"`
	AskedAt     moment.Moment `json:"askedAt"`
}

// Key names a join request on a page, as the next page's before names it (redix-api #235 R2).
func (v JoinerView) Key() string { return v.ID.String() }

func joinFields(row store.JoinRequest) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID, "Status": row.Status, "RejectionReason": row.RejectionReason}
}

// mapJoins routes the join requests: the person's own, open to any session since they hold nothing in the project yet, and the managers' list
// and decisions. A finished project takes them, its records staying readable (G1).
func (u Routes) mapJoins(router *web.Router, gate *access.Gate) {
	// Asks to join the project whose UUID is sent, replacing the caller's request waiting there, and tells whoever approves join requests.
	router.Handle("POST", "/join-requests", gate.SignedIn(u.askToJoin))
	// Lists the caller's join requests waiting or rejected, newest first, each naming no project, a page at a time after the one before names, take of them.
	router.Handle("GET", "/join-requests/mine", gate.SignedIn(u.myJoinRequests))
	// Withdraws the caller's waiting join request, or dismisses their rejected one.
	router.Handle("DELETE", "/join-requests/{requestId:guid}", gate.SignedIn(u.removeJoinRequest))
	const joins = "/projects/{projectId:guid}/join-requests"
	// Lists the join requests waiting in the project, oldest first, each with who asks, a page at a time after the one before names, take of them.
	router.Handle("GET", joins, gate.Needs(access.SeeJoinRequests, u.waitingJoins))
	// Lets in the person whose join request waits, holding ReadProject and the permissions, tables and role name ticked; the person is told.
	router.Handle("POST", joins+"/{requestId:guid}/approve", gate.Needs(access.ApproveJoinRequests, u.approveJoin))
	// Rejects a waiting join request with a reason; the person is told, naming no project.
	router.Handle("POST", joins+"/{requestId:guid}/reject", gate.Needs(access.RejectJoinRequests, u.rejectJoin))
}

// askToJoinRequest is the UUID a person typed or pasted.
type askToJoinRequest struct {
	ProjectID string `json:"projectId"`
}

// askToJoin keeps the person's request to join the project they named (R1) and answers it with 201.
func (u Routes) askToJoin(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var asked askToJoinRequest
	if !web.Read(w, r, &asked) {
		return
	}
	var view JoinRequestView
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) (err error) {
		view, err = AskToJoin(c, asked.ProjectID)
		return err
	})) {
		web.JSON(w, r, http.StatusCreated, view)
	}
}

// AskToJoin keeps the change's actor's request to join the project whose UUID they typed, replacing their request waiting there (R12), and tells
// whoever approves join requests (R14), as askToJoin does: the rule both doors call, the app's route and the web's Access existing project. Refused
// with invalidProjectId (400); noSuchProject (404) alike for a UUID naming no project, one waiting for the admin and a rejected one, so a UUID
// tells nothing of what is behind it (R10); alreadyInProject (409) for someone in it, active or not (R11); adminNotAdded (403) for the admin, who
// holds no project (BR-29). It is the request kept.
func AskToJoin(c changes.Change, typed string) (JoinRequestView, error) {
	projectID, err := uuid.Parse(strings.TrimSpace(typed))
	if err != nil {
		return JoinRequestView{}, changes.Refuse(http.StatusBadRequest, "invalidProjectId")
	}
	c.ProjectID = projectID
	admin, adminErr := c.Q.IsAdmin(c.Ctx, c.Actor)
	joinable, joinableErr := c.Q.IsJoinable(c.Ctx, projectID)
	if err := errors.Join(adminErr, joinableErr); err != nil {
		return JoinRequestView{}, err
	}
	switch {
	case admin:
		return JoinRequestView{}, changes.Refuse(http.StatusForbidden, "adminNotAdded")
	case !joinable:
		return JoinRequestView{}, changes.Refuse(http.StatusNotFound, "noSuchProject")
	}
	if err := outside(c, c.Actor); err != nil {
		return JoinRequestView{}, err
	}
	if err := withdrawWaitingJoin(c, c.Actor); err != nil {
		return JoinRequestView{}, err
	}
	row := store.JoinRequest{ID: uuid.Must(uuid.NewV7()), ProjectID: projectID, UserID: c.Actor, AskedAt: c.Now, Status: int64(waiting)}
	if err := c.Q.AddJoinRequest(c.Ctx, store.AddJoinRequestParams(row)); err != nil {
		return JoinRequestView{}, err
	}
	if err := record(c, history.Create, history.Change{Table: "JoinRequests", RecordID: row.ID, ProjectID: projectID, After: joinFields(row)}); err != nil {
		return JoinRequestView{}, err
	}
	if err := notifications.TellHoldersOfRequest(c, access.ApproveJoinRequests, notifications.JoinRequested, row.ID); err != nil {
		return JoinRequestView{}, err
	}
	return viewOfJoin(row), nil
}

// withdrawWaitingJoin removes userID's join request waiting in the change's project, if any (R12).
func withdrawWaitingJoin(c changes.Change, userID uuid.UUID) error {
	rows, err := c.Q.WaitingJoinRequestOf(c.Ctx, store.WaitingJoinRequestOfParams{ProjectID: c.ProjectID, UserID: userID, Waiting: int64(waiting)})
	for _, row := range rows {
		if err == nil {
			err = removeJoin(c, row)
		}
	}
	return err
}

// removeJoin removes the join request row, as History keeps it, its notices read for everyone it waited for (UC-036).
func removeJoin(c changes.Change, row store.JoinRequest) error {
	if err := c.Q.RemoveJoinRequest(c.Ctx, row.ID); err != nil {
		return err
	}
	if err := notifications.Settle(c, notifications.JoinRequested, row.ID); err != nil {
		return err
	}
	return record(c, history.Delete, history.Change{Table: "JoinRequests", RecordID: row.ID, ProjectID: row.ProjectID, Before: joinFields(row)})
}

// myJoinRequests is a page of the person's join requests waiting or rejected, newest first (D4, redix-api #235).
func (u Routes) myJoinRequests(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := JoinRequestsOf(r.Context(), u.database.Queries(), caller.UserID)
	paging.Answer(w, r, caller.Paging, views, err)
}

// JoinRequestsOf is userID's join requests waiting or rejected, newest first, as myJoinRequests answers them: the rule both doors call, the app's
// project list and the web's project menu. An approved one is gone into its project (G5). The error is the database's.
func JoinRequestsOf(ctx context.Context, q *store.Queries, userID uuid.UUID) ([]JoinRequestView, error) {
	rows, err := q.JoinRequestsOf(ctx, store.JoinRequestsOfParams{UserID: userID, Waiting: int64(waiting), Rejected: int64(rejected)})
	var views []JoinRequestView
	for _, row := range rows {
		views = append(views, viewOfJoin(row))
	}
	return views, err
}

// removeJoinRequest withdraws the person's waiting join request or dismisses their rejected one: 404 for none of theirs.
func (u Routes) removeJoinRequest(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	requestID := web.ID(r, "requestId")
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) error { return RemoveJoinRequest(c, requestID) })) {
		w.WriteHeader(http.StatusOK)
	}
}

// RemoveJoinRequest takes back the change's actor's join request requestID: a waiting one withdrawn, a rejected one dismissed (D4), as
// removeJoinRequest does: the rule both doors call, the app's project list and the web's project menu. NotFound for none of theirs, or one
// approved.
func RemoveJoinRequest(c changes.Change, requestID uuid.UUID) error {
	row, err := changes.Found(c.Q.JoinRequestWithID(c.Ctx, requestID))
	if err == nil && (row.UserID != c.Actor || requestStatus(row.Status) == approved) {
		err = changes.NotFound
	}
	if err != nil {
		return err
	}
	return removeJoin(c, row)
}

// waitingJoins is a page of the join requests waiting in the project, oldest first, each with who asks (R13, redix-api #235).
func (u Routes) waitingJoins(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := WaitingJoinsOf(r.Context(), u.database.Queries(), web.ID(r, "projectId"))
	paging.Answer(w, r, caller.Paging, views, err)
}

// WaitingJoinsOf is every join request waiting in projectID, oldest first, each with who asks, as waitingJoins answers them: the rule both doors
// call, the app's Join requests and the web's. The error is the database's.
func WaitingJoinsOf(ctx context.Context, q *store.Queries, projectID uuid.UUID) ([]JoinerView, error) {
	rows, err := q.WaitingJoinRequests(ctx, store.WaitingJoinRequestsParams{ProjectID: projectID, Waiting: int64(waiting)})
	var views []JoinerView
	for _, row := range rows {
		views = append(views, JoinerView{ID: row.JoinRequest.ID, UserID: row.JoinRequest.UserID, DisplayName: row.DisplayName, Email: row.Email,
			Mobile: row.Mobile, AskedAt: row.JoinRequest.AskedAt})
	}
	return views, err
}

// approveJoin lets in the person whose request waits, holding what was ticked (D2).
func (u Routes) approveJoin(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var ticks Ticks
	if !web.Read(w, r, &ticks) {
		return
	}
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return ApproveJoin(c, web.ID(r, "requestId"), ticks) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// ApproveJoin lets in the person whose request requestID waits in the change's project, holding ReadProject and what ticks gives, as adding them
// by email does (D2, G2), and closes the request, as approveJoin does: the rule both doors call, the app's Join request and the web's. Refused
// with Ticks' refusals (400); NotFound for no such request waiting; alreadyInProject (409) for someone let in meanwhile (G3).
func ApproveJoin(c changes.Change, requestID uuid.UUID, ticks Ticks) error {
	row, err := waitingJoin(c, requestID)
	if err != nil {
		return err
	}
	checked, err := ticks.checked(c)
	if err == nil {
		err = outside(c, row.UserID)
	}
	if err != nil {
		return err
	}
	if err := join(c, row.UserID, checked); err != nil {
		return err
	}
	return closeJoin(c, row, approved, "")
}

// rejectJoin refuses a waiting join request with its reason; the person is told, naming no project (G6).
func (u Routes) rejectJoin(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var rejection rejectRequest
	if !web.Read(w, r, &rejection) {
		return
	}
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return RejectJoin(c, web.ID(r, "requestId"), rejection.Reason) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// RejectJoin refuses the join request requestID waiting in the change's project with reason, as rejectJoin does: the rule both doors call, the
// app's Join request and the web's. Refused with reasonRequired or invalidReason (400); NotFound for no such request waiting.
func RejectJoin(c changes.Change, requestID uuid.UUID, reason string) error {
	why, code := naming.Reason(reason)
	if code != "" {
		return changes.Refuse(http.StatusBadRequest, code)
	}
	row, err := waitingJoin(c, requestID)
	if err != nil {
		return err
	}
	return closeJoin(c, row, rejected, why)
}

// waitingJoin is the join request requestID waiting in the change's project: NotFound for none.
func waitingJoin(c changes.Change, requestID uuid.UUID) (store.JoinRequest, error) {
	row, err := changes.Found(c.Q.JoinRequestWithID(c.Ctx, requestID))
	if err == nil && (row.ProjectID != c.ProjectID || requestStatus(row.Status) != waiting) {
		err = changes.NotFound
	}
	return row, err
}

// closeJoin closes the waiting request row as status, with reason when rejected, reads its notices for everyone it waited for (UC-036), and
// tells the person who asked (R14).
func closeJoin(c changes.Change, row store.JoinRequest, status requestStatus, reason string) error {
	closed := row
	closed.Status, closed.RejectionReason = int64(status), reason
	if err := c.Q.DecideJoinRequest(c.Ctx, store.DecideJoinRequestParams{ID: row.ID, Status: closed.Status, RejectionReason: reason}); err != nil {
		return err
	}
	if err := record(c, closings[status].action, history.Change{Table: "JoinRequests", RecordID: row.ID, ProjectID: row.ProjectID, Before: joinFields(row), After: joinFields(closed)}); err != nil {
		return err
	}
	if err := notifications.Settle(c, notifications.JoinRequested, row.ID); err != nil {
		return err
	}
	return notifications.Tell(c, row.UserID, closings[status].join)
}
