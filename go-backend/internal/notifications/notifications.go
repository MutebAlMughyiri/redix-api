// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package notifications keeps what each person is told (redix-api #140).
package notifications

import (
	"context"
	"database/sql"
	"errors"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
	"net/url"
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

// MayTell says whether userID may be told of the change: nobody is told of their own act, the change's actor being told nothing of it (UC-036,
// the owner, 28 Dec 2026).
func MayTell(c changes.Change, userID uuid.UUID) bool { return userID != c.Actor }

// told adds the notification Tell and TellOfEntry make, about the change's project at its moment: its id, uuid.Nil for none. Nobody is told of
// what MayTell refuses, nor of a project they were removed from or are inactive in, but a kind told outside a project (UC-007 R5, the owner,
// 28 Dec 2026), nor again of a kind told once until read.
func told(c changes.Change, userID uuid.UUID, kind Kind) (uuid.UUID, error) {
	if !MayTell(c, userID) {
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

// PageOf is the page of what caller was told that query asks, newest first, about projects they still have, read a page at a time in the
// database (redix-api #235 D5): as many as the caller's paging takes, after the notification its before names, those whose words in caller's language
// or project's name hold its text as spelling reads it (FR-43, D7). kept is false when before names no notification of theirs (D6). The rule both
// doors call, the app's route and the web's Notifications (redix-api #175), the words from book. The error is the database's.
func PageOf(ctx context.Context, read *store.Queries, book translations.Book, caller access.Caller, query url.Values) (page []View, kept bool, err error) {
	after := store.NotificationsOfParams{UserID: caller.UserID, Outsiders: outsiderKinds(), Take: int64(caller.Paging.TakeOf(query))}
	if before := query.Get("before"); before != "" {
		id, _ := uuid.Parse(before)
		after.At, err = read.NotificationAt(ctx, store.NotificationAtParams{ID: id, UserID: caller.UserID})
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, nil
		}
		after.ID = before
	}
	text, words := query.Get("text"), book.In(caller.Language)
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
