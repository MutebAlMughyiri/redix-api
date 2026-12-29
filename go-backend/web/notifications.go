// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// noticesShown is Notifications as the app's screen lists them (UC-036): what the person was told, newest first, the search typed, and each
// project's time.
type noticesShown struct {
	all       []notifications.View
	text      string
	locations map[uuid.UUID]*time.Location
}

// shown is the notifications whose words or project hold the search, as the app's ListSearch keeps them.
func (s noticesShown) shown(p page) []notifications.View {
	return slices.DeleteFunc(slices.Clone(s.all), func(notice notifications.View) bool {
		return !searchHolds(s.text, notice.Kind.TextIn(p.words, notice.EntryNumber), notice.ProjectName)
	})
}

// unread is how many the person has not opened yet, as the app's bell counts them.
func (s noticesShown) unread() int { return unreadOf(s.all) }

// unreadOf is how many of all the person has not opened yet.
func unreadOf(all []notifications.View) int {
	count := 0
	for _, notice := range all {
		if !notice.IsRead {
			count++
		}
	}
	return count
}

// lineOf is what a notification's row says under its words, as the app's row does: its project and its day, in the project's time.
func (s noticesShown) lineOf(notice notifications.View) string {
	return parts(notice.ProjectName, dayText(notice.At, s.locations[notice.ProjectID]))
}

// noticeTabs are the tabs a notification opens, as the app's _screens choose its screen: an entry sent for approval opens Approvals, a request
// for permissions Permission requests, a request decided or permissions changed My permissions, a request to join Join requests, a join
// approved, a welcome or an approved entry removed, which is read no more, the project's Home (redix-api #124, the owner, 28 Dec 2026); any
// other about an entry opens Entries with the entry in the details panel; one about a project itself opens the project list, as the app's
// opening does, Home with no project chosen (Kind.IsAboutProject, redix-api #225 row 594), and a project registered Registered projects (UC-066,
// the owner, 28 Dec 2026). A rejected join, or a removal from the project, names no project the person may open, so it stays on Notifications.
var noticeTabs = map[string]string{"entrySubmitted": "approvals", "permissionRequested": "requests", "permissionRequestApproved": "myPermissions",
	"permissionRequestRejected": "myPermissions", "joinRequested": "joinRequests", "joinRequestApproved": "home", "projectApproved": "home",
	"projectRejected": "home", "addedToProject": "home", "projectRegistered": "registered", "entryRemoved": "home",
	"permissionsChanged": "myPermissions"}

// noticesOf is Notifications with the search text, read through notifications.ListOf, the rule the app's route answers. The error is the
// database's.
func (s site) noticesOf(ctx context.Context, p page, text string) (noticesShown, error) {
	read := s.Database.Queries()
	all, err := notifications.ListOf(ctx, read, p.caller.UserID)
	if err != nil {
		return noticesShown{}, err
	}
	shown := noticesShown{all: all, text: strings.TrimSpace(text), locations: map[uuid.UUID]*time.Location{}}
	for _, notice := range all {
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
func (s site) notificationsTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.noticesOf(r.Context(), p, r.URL.Query().Get("text"))
	return noticesList(p, shown), err
}

// notificationsButton is the top bar's Notifications with how many are unread, which the shell asks once it is drawn (D2) and every minute after
// (the owner, 28 Dec 2026): the list alone, no project's time zone, which only the list's days need (findings row 384). It reads the access token
// alone, never renewing the session, since a count the page asks for by itself is not use and must not keep a session open past its 10 minutes
// unused (decisions, 25 Nov 2026); once that token has run out it answers 204, the count left as it was until the person's next click.
func (s site) notificationsButton(w http.ResponseWriter, r *http.Request) {
	caller, err := s.accessed(r)
	if err != nil && !errors.Is(err, access.ErrDatabase) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var all []notifications.View
	p, pageErr := s.page(r)
	if err = cmp.Or(err, pageErr); err == nil {
		all, err = notifications.ListOf(r.Context(), s.Database.Queries(), caller.UserID)
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	draw(w, r, http.StatusOK, noticesCount(p, unreadOf(all), false))
}

// notificationLink is a notification's emailed link: the whole page, which opens the notification by posting to the same address as it loads,
// so reading a link marks nothing (redix-api #232 R1); signed out, the sign-in form, which comes back to the link once signed in (UC-077 R10).
func (s site) notificationLink(w http.ResponseWriter, r *http.Request) {
	p, err := s.page(r)
	if err == nil {
		p, err = s.shellFor(w, r, p)
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	if p.in {
		p.notificationLink = r.URL.Path
	}
	draw(w, r, http.StatusOK, document(p))
}

// openNotification marks the notification the path names as opened, through notifications.MarkRead, and opens what it is about, as the app's
// row does: its project chosen, the tab noticeTabs names in front, an entry's panel beside Entries, in the whole shell. A notification about a
// project the person may no longer open stays on Notifications, opened; one about a project itself opens the project list. 404 for one that is
// not theirs.
func (s site) openNotification(w http.ResponseWriter, r *http.Request, p page) {
	shown, err := s.noticesOf(r.Context(), p, "")
	if err != nil {
		failed(w, r, err)
		return
	}
	noticeID, _ := uuid.Parse(r.PathValue("id"))
	notice, ok := found(shown.all, noticeID, func(notice notifications.View) uuid.UUID { return notice.ID })
	if !ok {
		http.NotFound(w, r)
		return
	}
	if _, err := notifications.MarkRead(r.Context(), s.Database, notice.ID, p.caller.UserID); err != nil {
		failed(w, r, err)
		return
	}
	projectID := notice.ProjectID
	if notice.Kind.IsAboutProject() {
		projectID = uuid.Nil
	}
	if _, openable := p.openable(projectID); projectID != uuid.Nil && !openable {
		if shown, err = s.noticesOf(r.Context(), p, ""); err != nil {
			failed(w, r, err)
			return
		}
		draw(w, r, http.StatusOK, noticesList(p, shown), noticesCount(p, shown.unread(), true))
		return
	}
	tab, named := noticeTabs[notice.Kind.Name()]
	if !named {
		tab = "entries"
	}
	if p.view.Project != projectID {
		p.view.Tabs = []string{"home"}
	}
	p.view.Project = projectID
	p.view = p.view.opening(tab)
	if p, err = s.open(r, p, p.caller); err != nil {
		failed(w, r, err)
		return
	}
	if !named {
		row, found, err := entries.RowOf(r.Context(), s.Database.Queries(), p.project.ID, p.caller, notice.EntryID)
		if err != nil {
			failed(w, r, err)
			return
		}
		if found {
			p.details = entryPanel(p, row, said{})
		}
	}
	p.view.keepProject(w)
	p.view.keepTabs(w)
	reshell(w, r, p)
}
