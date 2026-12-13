// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/google/uuid"
)

// DailyNotice is whether a person is told of the day's withdrawals, and at what time of the day, HH:mm in each project's zone, as
// GET and PUT /me/daily-notice carry it: one setting for all their projects (redix-api #121 R5, D5).
type DailyNotice struct {
	IsOn bool   `json:"isOn"`
	At   string `json:"at"`
}

// DailyNoticeOf is userID's setting, as GET /me/daily-notice answers it. The error is the database's.
func DailyNoticeOf(ctx context.Context, read *store.Queries, userID uuid.UUID) (DailyNotice, error) {
	user, err := read.UserWithID(ctx, userID)
	return NoticeOf(user), err
}

// SetDailyNotice keeps the change's actor's setting, recorded in History, as PUT /me/daily-notice and the web's settings do: invalidTime (400) for
// an at that is not HH:mm, a one-digit hour too, which time.Parse alone accepts (UC-076 R6).
func SetDailyNotice(c changes.Change, notice DailyNotice) error {
	at, err := time.Parse("15:04", notice.At)
	if err != nil || at.Format("15:04") != notice.At {
		return changes.Refuse(http.StatusBadRequest, "invalidTime")
	}
	user, err := c.Q.UserWithID(c.Ctx, c.Actor)
	if err != nil {
		return err
	}
	minute := int64(at.Hour()*60 + at.Minute())
	if err := c.Q.SetDailyNotice(c.Ctx, store.SetDailyNoticeParams{IsOn: notice.IsOn, Minute: minute, ID: user.ID}); err != nil {
		return err
	}
	was, is := history.Changed(noticeFields(NoticeOf(user)), noticeFields(DailyNotice{IsOn: notice.IsOn, At: clockOf(minute)}))
	return record(c, history.Update, history.Change{Table: "Users", RecordID: user.ID, Before: was, After: is})
}

// NoticeOf is the setting user holds, its minute written as HH:mm, as the web's Settings shows it under the day's notice.
func NoticeOf(user store.User) DailyNotice {
	return DailyNotice{IsOn: user.DailyNoticeIsOn, At: clockOf(user.DailyNoticeMinute)}
}

// clockOf is minute, 0 to 1439, as HH:mm.
func clockOf(minute int64) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }

// noticeFields is what History keeps of the setting.
func noticeFields(notice DailyNotice) map[string]any {
	return map[string]any{"DailyNoticeIsOn": notice.IsOn, "DailyNoticeAt": notice.At}
}
