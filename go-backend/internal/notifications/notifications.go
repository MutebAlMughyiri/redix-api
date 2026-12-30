// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package notifications keeps what each person is told (redix-api #140).
package notifications

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// Kind is what happened, as the database keeps it.
type Kind int64

// The kinds of thing a person is told.
const (
	EntrySubmitted Kind = iota
	EntryApproved
	EntryRejected
	ProjectApproved
	ProjectRejected
	// PermissionRequested tells whoever approves a project's permission requests of one waiting; PermissionRequestApproved and
	// PermissionRequestRejected tell the person who asked (redix-api #112 R6).
	PermissionRequested
	PermissionRequestApproved
	PermissionRequestRejected
	// JoinRequested tells whoever approves a project's join requests of one waiting; JoinRequestApproved and JoinRequestRejected tell the
	// person who asked, a rejection naming no project (redix-api #202 R14, G6).
	JoinRequested
	JoinRequestApproved
	JoinRequestRejected
	// AddedToProject welcomes a person whom New user added to a project, which tapping it opens, and is emailed even before their first sign-in
	// (redix-api #124 R3).
	AddedToProject
	// ProjectRegistered tells whoever approves the projects people register of one waiting, which tapping opens Registered projects (UC-066, the
	// owner, 28 Dec 2026).
	ProjectRegistered
	// EntryRemoved tells whoever recorded an approved entry that it was removed, which tapping opens the project's Home, the entry read no more;
	// PermissionsChanged tells a person that a manager ticked or unticked one of their permissions, which tapping opens My permissions; and
	// RemovedFromProject tells them they were taken out of the project, the last they are told of it (UC-036, the owner, 28 Dec 2026).
	EntryRemoved
	PermissionsChanged
	RemovedFromProject
)

// TellServerHolders tells everyone holding permission across the server, the admins, kind about the change's project: a project registered
// (UC-066, the owner, 28 Dec 2026).
func TellServerHolders(c changes.Change, permission access.Permission, kind Kind) error {
	holders, err := c.Q.ServerHoldersOf(c.Ctx, string(permission))
	if err != nil {
		return err
	}
	return tellEach(c, holders, kind)
}

// TellHolders tells everyone holding permission in the change's project kind: the admin's decision on the project, to the holders of
// GrantPermissions (redix-api #208 D8); a request waiting is TellHoldersOfRequest's.
func TellHolders(c changes.Change, permission access.Permission, kind Kind) error {
	holders, err := c.Q.HoldersOf(c.Ctx, store.HoldersOfParams{ProjectID: c.ProjectID, Permission: string(permission)})
	if err != nil {
		return err
	}
	return tellEach(c, holders, kind)
}

// TellHoldersOfRequest tells everyone holding permission in the change's project kind about requestID, a request waiting for their decision,
// which Settle reads for all of them once it is decided or withdrawn (UC-036, the owner, 28 Dec 2026).
func TellHoldersOfRequest(c changes.Change, permission access.Permission, kind Kind, requestID uuid.UUID) error {
	holders, err := c.Q.HoldersOf(c.Ctx, store.HoldersOfParams{ProjectID: c.ProjectID, Permission: string(permission)})
	if err != nil {
		return err
	}
	for _, userID := range holders {
		id, err := told(c, userID, kind)
		if err == nil && id != uuid.Nil {
			err = c.Q.AddNotificationRequest(c.Ctx, store.AddNotificationRequestParams{NotificationID: id, RequestID: requestID})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Settle reads every notice of kind waiting on about, an entry, a request or a project, for everyone it was told to, once it is decided or
// withdrawn: nobody is left a decision already made (UC-036, the owner, 28 Dec 2026).
func Settle(c changes.Change, kind Kind, about uuid.UUID) error {
	return c.Q.SettleNotices(c.Ctx, store.SettleNoticesParams{Kind: int64(kind), About: about})
}

// tellEach tells each of userIDs kind.
func tellEach(c changes.Change, userIDs []uuid.UUID, kind Kind) error {
	for _, userID := range userIDs {
		if err := Tell(c, userID, kind); err != nil {
			return err
		}
	}
	return nil
}

// Tell tells userID kind about the change's project: the one write of a notification, whichever package tells it (findings row 363).
func Tell(c changes.Change, userID uuid.UUID, kind Kind) error {
	_, err := told(c, userID, kind)
	return err
}

// TellOfEntry tells userID kind about entryID of the change's project, which tapping it opens. Who may be told of an entry is its own rule's to
// say (#106 R11).
func TellOfEntry(c changes.Change, userID, entryID uuid.UUID, kind Kind) error {
	id, err := told(c, userID, kind)
	if err != nil || id == uuid.Nil {
		return err
	}
	return c.Q.AddNotificationEntry(c.Ctx, store.AddNotificationEntryParams{NotificationID: id, EntryID: entryID})
}

// ForgetEntry removes every notification that told anyone of entryID, which goes (findings row 363).
func ForgetEntry(ctx context.Context, q *store.Queries, entryID uuid.UUID) error {
	about, err := q.NotificationsAbout(ctx, entryID)
	if err != nil {
		return err
	}
	for _, id := range about {
		if err := q.RemoveNotificationEntry(ctx, id); err != nil {
			return err
		}
		if err := q.RemoveNotification(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// told adds the notification Tell and TellOfEntry make, about the change's project at its moment: its id, uuid.Nil for none. Nobody is told of
// their own act, the change's actor being told nothing of it, nor of a project they were removed from or are inactive in, but a kind told
// outside a project (UC-007 R5, the owner, 28 Dec 2026), nor again of a kind told once until read.
func told(c changes.Change, userID uuid.UUID, kind Kind) (uuid.UUID, error) {
	if userID == c.Actor {
		return uuid.Nil, nil
	}
	id := uuid.Must(uuid.NewV7())
	added, err := c.Q.AddNotification(c.Ctx, store.AddNotificationParams{ID: id, UserID: userID, ProjectID: c.ProjectID, Kind: int64(kind), At: c.Now,
		ForOutsiders: kind.IsForOutsiders(), OnceUntilRead: kind.IsOnceUntilRead()})
	if err != nil || added == 0 {
		return uuid.Nil, err
	}
	return id, nil
}

var kinds = web.Enum{"entrySubmitted", "entryApproved", "entryRejected", "projectApproved", "projectRejected", "permissionRequested",
	"permissionRequestApproved", "permissionRequestRejected", "joinRequested", "joinRequestApproved", "joinRequestRejected", "addedToProject",
	"projectRegistered", "entryRemoved", "permissionsChanged", "removedFromProject"}

// Name is the kind's name, as the API writes it and the app's words key it: notifications.entrySubmitted.
func (k Kind) Name() string { return kinds[k] }

// IsAboutProject says whether the notification is about its project itself, approved, rejected or registered, which opens no screen of the
// project on the app and the web alike: the project list, or Registered projects for one registered (redix-app's NotificationRow.isAboutProject).
func (k Kind) IsAboutProject() bool {
	return k == ProjectApproved || k == ProjectRejected || k == ProjectRegistered
}

// IsForOutsiders says whether k is told to someone who holds nothing in its project, so the bell lists it all the same: a rejected request to
// join, the person never let in (redix-api #202 G6), a project registered, told to the admins (UC-066), and a removal from the project, told
// once it is done (the owner, 28 Dec 2026).
func (k Kind) IsForOutsiders() bool {
	return k == JoinRequestRejected || k == ProjectRegistered || k == RemovedFromProject
}

// IsOnceUntilRead says whether k is told once until its person reads it: permissions changed, which a manager ticking one permission after
// another would otherwise tell, push and mail at every tick (UC-036).
func (k Kind) IsOnceUntilRead() bool { return k == PermissionsChanged }

// outsiderKinds is every kind IsForOutsiders, as the JSON list of numbers the bell's query reads.
func outsiderKinds() string {
	outsiders := []int64{}
	for _, kind := range Kinds() {
		if kind.IsForOutsiders() {
			outsiders = append(outsiders, int64(kind))
		}
	}
	listed, _ := encode.JSON(outsiders)
	return string(listed)
}

// Kinds is every kind, in the order the database numbers them: what a person chooses to have emailed (redix-api #124 R4).
func Kinds() []Kind {
	all := make([]Kind, len(kinds))
	for i := range all {
		all[i] = Kind(i)
	}
	return all
}

// KindNamed is the kind name names, as Name writes it; false for none.
func KindNamed(name string) (Kind, bool) {
	value, err := kinds.Parse(name)
	return Kind(value), err == nil
}

// EmailsByDefault says whether k is emailed to someone who never chose: the welcome, which the owner asked for by name, and an entry waiting for
// a decision, until prod has its push keys (the owner, 28 Dec 2026, decisions); every other kind waits for the person to turn it on
// (redix-api #124 R12, D7).
func (k Kind) EmailsByDefault() bool { return k == AddedToProject || k == EntrySubmitted }

// ByTelegram says whether k also goes to its person's linked Telegram chat: the welcome alone, which the owner asked for by name (redix-api #219
// R2, R3).
func (k Kind) ByTelegram() bool { return k == AddedToProject }

// TelegramWord is the key of k's Telegram text, which names its project: notifications.addedToProjectTelegram (redix-api #219 R2, #225 row 619).
func (k Kind) TelegramWord() string { return "notifications." + k.Name() + "Telegram" }

// IsWelcome says whether k is the welcome, emailed by its own template with the server's links and the stores' badges (redix-api #219 R10, R12).
func (k Kind) IsWelcome() bool { return k == AddedToProject }

// TextIn is what a notice of k says in words, in the bell and on the phone: one about an entry, entryNumber above 0, names the entry by its
// number, notifications.<kind>Numbered, and never its amount, which a lock screen would show (the owner, 28 Dec 2026).
func (k Kind) TextIn(words map[string]string, entryNumber int64) string {
	if entryNumber == 0 {
		return words["notifications."+k.Name()]
	}
	return translations.Fill(words["notifications."+k.Name()+"Numbered"], strconv.FormatInt(entryNumber, 10))
}

// EmailTextIn is what an email of k says in words: the welcome's own, notifications.addedToProjectEmail, which tells a newcomer how to sign in
// and stays out of the bell and the phone, where the welcome says only that they were added (the owner, 28 Dec 2026); any other kind's TextIn.
func (k Kind) EmailTextIn(words map[string]string, entryNumber int64) string {
	if k.IsWelcome() {
		return words["notifications."+k.Name()+"Email"]
	}
	return k.TextIn(words, entryNumber)
}

// MailsUnproven says whether k is emailed to an address no code or Google ever reached: the welcome alone, which comes before the person's first
// sign-in (redix-api #124 R10).
func (k Kind) MailsUnproven() bool { return k == AddedToProject }

// ProjectNameOf is name, its project's, as a notification of k shows it on every door: "" for a rejected request to join, the person never let in
// (redix-api #202 G6, #225 row 618).
func (k Kind) ProjectNameOf(name string) string {
	if k == JoinRequestRejected {
		return ""
	}
	return name
}

// MarshalJSON writes the kind by its name.
func (k Kind) MarshalJSON() ([]byte, error) { return kinds.Write(int64(k)) }

// View is one thing a person was told, as GET /notifications answers it (UC-036) and the web's Notifications lists it.
type View struct {
	ID          uuid.UUID     `json:"id"`
	Kind        Kind          `json:"kind"`
	ProjectID   uuid.UUID     `json:"projectId"`
	ProjectName string        `json:"projectName"`
	EntryID     uuid.UUID     `json:"entryId"`
	EntryNumber int64         `json:"entryNumber"`
	At          moment.Moment `json:"at"`
	IsRead      bool          `json:"isRead"`
}

// Key names a notification on a page, as the next page's before names it (redix-api #235 R2).
func (v View) Key() string { return v.ID.String() }

// Map routes what the signed-in person was told, for them alone (UC-036, FR-20).
func Map(router *web.Router, gate *access.Gate, database db.DB, paging config.Paging) {
	// Lists what the caller was told, newest first, about projects they still have, a page at a time after the notification before names, take of
	// them; text keeps those whose words or project's name holds it.
	router.Handle("GET", "/notifications", gate.SignedIn(func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		page, kept, err := PageOf(r.Context(), database.Queries(), caller, paging, r.URL.Query())
		switch {
		case err != nil:
			problem.Unexpected(w, r, err)
		case !kept:
			problem.Refuse(w, r, http.StatusConflict, "listChanged")
		default:
			web.JSON(w, r, http.StatusOK, page)
		}
	}))
	// Counts what the caller was told and has not seen, about projects they still have: the bell's count.
	router.Handle("GET", "/notifications/unread", gate.SignedIn(func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		unread, err := UnreadOf(r.Context(), database.Queries(), caller.UserID)
		web.Reply(w, r, map[string]int64{"unread": unread}, err)
	}))
	// Marks one of the caller's notifications as seen.
	router.Handle("POST", "/notifications/{id:guid}/read", gate.SignedIn(func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		marked, err := MarkRead(r.Context(), database, web.ID(r, "id"), caller.UserID)
		switch {
		case err != nil:
			problem.Unexpected(w, r, err)
		case !marked:
			problem.Status(w, r, http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
}

// PageOf is the page of what caller was told that query asks, newest first, about projects they still have, read a page at a time in the
// database (redix-api #235 D5): as many as paging.TakeOf says, after the notification its before names, those whose words in caller's language
// or project's name hold its text as spelling reads it (FR-43, D7). kept is false when before names no notification of theirs (D6). The rule both
// doors call, the app's route and the web's Notifications (redix-api #175). The error is the database's.
func PageOf(ctx context.Context, read *store.Queries, caller access.Caller, paging config.Paging, query url.Values) (page []View, kept bool, err error) {
	after := store.NotificationsOfParams{UserID: caller.UserID, Outsiders: outsiderKinds(), Take: int64(paging.TakeOf(query))}
	if before := query.Get("before"); before != "" {
		id, _ := uuid.Parse(before)
		after.At, err = read.NotificationAt(ctx, store.NotificationAtParams{ID: id, UserID: caller.UserID})
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		after.ID = before
	}
	text, words := query.Get("text"), map[string]string{}
	if err == nil && text != "" {
		words, err = translations.Words(ctx, read, caller.Language)
	}
	for err == nil {
		var rows []store.NotificationsOfRow
		if rows, err = read.NotificationsOf(ctx, after); err != nil {
			break
		}
		for _, row := range rows {
			view := viewOf(row)
			if spelling.Holds(text, 0, view.Kind.TextIn(words, view.EntryNumber), view.ProjectName) {
				page = append(page, view)
			}
			if int64(len(page)) == after.Take {
				return page, true, nil
			}
		}
		if int64(len(rows)) < after.Take {
			break
		}
		last := rows[len(rows)-1]
		after.At, after.ID = last.At, last.ID.String()
	}
	return page, true, err
}

// Of is the notification notificationID of userID's, as PageOf lists it, and whether they have it: the one a link or a row on the web opens
// (redix-api #235 D5). The error is the database's.
func Of(ctx context.Context, read *store.Queries, notificationID, userID uuid.UUID) (View, bool, error) {
	row, err := read.NotificationOf(ctx, store.NotificationOfParams{ID: notificationID, UserID: userID, Outsiders: outsiderKinds()})
	if errors.Is(err, sql.ErrNoRows) {
		return View{}, false, nil
	}
	return viewOf(store.NotificationsOfRow(row)), err == nil, err
}

// viewOf is a notification as the lists show it, its project's name left out for a kind told outside the project.
func viewOf(row store.NotificationsOfRow) View {
	kind := Kind(row.Kind)
	return View{ID: row.ID, Kind: kind, ProjectID: row.ProjectID, ProjectName: kind.ProjectNameOf(row.ProjectName), EntryID: row.EntryID,
		EntryNumber: row.EntryNumber, At: row.At, IsRead: row.IsRead}
}

// UnreadOf is how many of what userID was told they have not seen, about projects they still have: the bell's count, which the app asks and the
// web's top bar draws (redix-api #235 D7). The error is the database's.
func UnreadOf(ctx context.Context, read *store.Queries, userID uuid.UUID) (int64, error) {
	return read.UnreadNotifications(ctx, store.UnreadNotificationsParams{UserID: userID, Outsiders: outsiderKinds()})
}

// MarkRead marks notificationID, one of userID's, seen, as POST /notifications/{id}/read does: the rule both doors call, the app's route and the
// web's Notifications (redix-api #175). marked is false for none of theirs; the error is the database's.
func MarkRead(ctx context.Context, database db.DB, notificationID, userID uuid.UUID) (marked bool, err error) {
	err = database.InTx(ctx, func(q *store.Queries) error {
		count, err := q.MarkRead(ctx, store.MarkReadParams{ID: notificationID, UserID: userID})
		marked = count > 0
		return err
	})
	return marked, err
}
