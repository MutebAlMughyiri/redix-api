// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package notifications

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// noticesShown is Notifications as the app's screen lists them (UC-036): the search typed, the page of what the person was told that it keeps,
// newest first, with the mark that asks the next (redix-api #235), and each project's time.
type noticesShown struct {
	text      string
	page      []notifications.View
	next      shell.NextMark
	locations map[uuid.UUID]*time.Location
}

// lineOf is what a notification's row says under its words, as the app's row does: its project and its day, in the project's time.
func (s noticesShown) lineOf(notice notifications.View) string {
	return shell.PartsLine(notice.ProjectName, shell.DayText(notice.At, s.locations[notice.ProjectID]))
}

// noticeTabs are the tabs a notification opens, as the app's _screens choose its screen: an entry sent for approval opens Approvals, a request
// for permissions Permission requests, a request decided or permissions changed My permissions, a request to join Join requests, a join
// approved, a welcome or an approved entry removed, which is read no more, the project's Home (redix-api #124, the owner, 28 Dec 2026); any
// other about an entry opens Entries with the entry in the details panel; one about a project itself opens the project list, as the app's
// opening does, Home with no project chosen (Kind.IsAboutProject, redix-api #225 row 594), and a project registered Registered projects (UC-066,
// the owner, 28 Dec 2026). A rejected join, or a removal from the project, names no project the person may open, so it stays on Notifications.
var noticeTabs = [...]string{notifications.EntrySubmitted: "approvals", notifications.EntryApproved: "entries", notifications.EntryRejected: "entries",
	notifications.PermissionRequested: "requests", notifications.PermissionRequestApproved: "myPermissions",
	notifications.PermissionRequestRejected: "myPermissions", notifications.JoinRequested: "joinRequests", notifications.JoinRequestApproved: "home",
	notifications.JoinRequestRejected: "entries", notifications.ProjectApproved: "home", notifications.ProjectRejected: "home",
	notifications.AddedToProject: "home", notifications.ProjectRegistered: "registered", notifications.EntryRemoved: "home",
	notifications.PermissionsChanged: "myPermissions", notifications.RemovedFromProject: "entries"}

// noticesOf is the page of Notifications query asks, with the search typed, read through notifications.PageOf, the rule the app's route
// answers. The error is shell.ErrListChanged, or the database's.
func (s site) noticesOf(ctx context.Context, p shell.Page, query url.Values) (noticesShown, error) {
	read := s.Database.Queries()
	page, kept, err := notifications.PageOf(ctx, read, s.Words, p.Caller, query)
	switch {
	case err != nil:
		return noticesShown{}, err
	case !kept:
		return noticesShown{}, shell.ErrListChanged
	}
	shown := noticesShown{text: strings.TrimSpace(query.Get("text")), page: page, next: shell.MarkAfter(p.Caller.Paging, page, "notifications", query),
		locations: map[uuid.UUID]*time.Location{}}
	for _, notice := range page {
		if _, known := shown.locations[notice.ProjectID]; !known {
			zone, err := zones.Of(ctx, read, notice.ProjectID)
			if err != nil {
				return noticesShown{}, err
			}
			shown.locations[notice.ProjectID] = zones.Location(zone)
		}
	}
	return shown, nil
}

// notificationsTab is Notifications in its tab (UC-036, redix-api #175), from the top bar, with or without a project.
func (s site) notificationsTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.noticesOf(r.Context(), p, r.URL.Query())
	return noticesList(p, shown), err
}

// notificationsNext is Notifications' page after the notification the request's before names, with the search typed (redix-api #235 R5).
func (s site) notificationsNext(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.noticesOf(r.Context(), p, r.URL.Query())
	return templ.Join(noticeRows(p, shown), shell.NextPageMark(shown.next, true)), err
}

// notificationsButton is the top bar's Notifications with how many are unread, which the shell asks once it is drawn (D2) and every minute after
// (the owner, 28 Dec 2026): the count alone, as the app's bell reads it (notifications.UnreadOf, redix-api #235 D7). It reads the access token
// alone, never renewing the session, since a count the page asks for by itself is not use and must not keep a session open past its 10 minutes
// unused (decisions, 25 Nov 2026); once that token has run out it answers 204, the count left as it was until the person's next click.
func (s site) notificationsButton(w http.ResponseWriter, r *http.Request) {
	caller, err := s.Accessed(r)
	if err != nil && !errors.Is(err, access.ErrDatabase) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var unread int64
	p, pageErr := s.Page(r)
	if err = cmp.Or(err, pageErr); err == nil {
		unread, err = notifications.UnreadOf(r.Context(), s.Database.Queries(), caller.UserID)
	}
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, noticesCount(p, unread, false))
}

// notificationLink is a notification's emailed link: the whole page, which opens the notification by posting to the same address as it loads,
// so reading a link marks nothing (redix-api #232 R1); signed out, the sign-in form, which comes back to the link once signed in (UC-077 R10).
func (s site) notificationLink(w http.ResponseWriter, r *http.Request) {
	p, err := s.Page(r)
	if err == nil {
		p, err = s.ForSession(w, r, p)
	}
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if p.In {
		p.NotificationLink = r.URL.Path
	}
	shell.Draw(w, r, http.StatusOK, shell.Document(p))
}

// openNotification marks the notification the path names as opened, through notifications.MarkRead, and opens what it is about, as the app's
// row does: its project chosen, the tab noticeTabs names in front, an entry's panel beside Entries, in the whole shell. A notification about a
// project the person may no longer open stays on Notifications, opened; one about a project itself opens the project list. 404 for one that is
// not theirs.
func (s site) openNotification(w http.ResponseWriter, r *http.Request, p shell.Page) {
	noticeID, _ := uuid.Parse(r.PathValue("id"))
	notice, ok, err := notifications.Of(r.Context(), s.Database.Queries(), noticeID, p.Caller.UserID)
	switch {
	case err != nil:
		shell.Failed(w, r, err)
		return
	case !ok:
		http.NotFound(w, r)
		return
	}
	if _, err := notifications.MarkRead(r.Context(), s.Database, notice.ID, p.Caller.UserID); err != nil {
		shell.Failed(w, r, err)
		return
	}
	projectID := notice.ProjectID
	if notice.Kind.IsAboutProject() {
		projectID = uuid.Nil
	}
	if _, openable := p.Openable(projectID); projectID != uuid.Nil && !openable {
		s.drawNotices(w, r, p)
		return
	}
	tab := noticeTabs[notice.Kind]
	if p.View.Project != projectID {
		p.View.Tabs = []string{"home"}
	}
	p.View.Project = projectID
	p.View = p.View.Opening(tab)
	p.Project = p.ProjectOf()
	if p, err = s.Front(r, p); err != nil {
		shell.Failed(w, r, err)
		return
	}
	if tab == "entries" {
		panel, found, err := entries.PanelOf(r.Context(), s.Database.Queries(), p, notice.EntryID)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		if found {
			p.Details = panel
		}
	}
	p.View.KeepProject(w)
	p.View.KeepTabs(w)
	shell.Reshell(w, r, p)
}

// drawNotices draws the notifications again, with how many are unread, for one whose project the person may no longer open.
func (s site) drawNotices(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shown, err := s.noticesOf(r.Context(), p, nil)
	var unread int64
	if err == nil {
		unread, err = notifications.UnreadOf(r.Context(), s.Database.Queries(), p.Caller.UserID)
	}
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, noticesList(p, shown), noticesCount(p, unread, true))
}
