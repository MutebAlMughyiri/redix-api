// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// dailyNoticeDialog is Settings' day's notice in the details panel, for everyone signed in: on or off, and its time (redix-api #121 R5, R12).
func (s site) dailyNoticeDialog(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	draw(w, r, http.StatusOK, dailyNoticePanel(p, users.NoticeOf(p.me), ""))
}

// keepDailyNotice keeps the setting typed through users.SetDailyNotice, the rule PUT /me/daily-notice runs, and draws the panel again, the line
// under Settings' day's notice beside it; refused, the panel keeps what was typed and says why (UC-076 R6).
func (s site) keepDailyNotice(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	typed := users.DailyNotice{IsOn: r.PostFormValue("isOn") == "true", At: r.PostFormValue("at")}
	err := s.writer().Run(r.Context(), uuid.Nil, p.caller, func(c changes.Change) error { return users.SetDailyNotice(c, typed) })
	refusal, err := refusalOf("dailyNotice", err)
	me, meErr := s.Database.Queries().UserWithID(r.Context(), p.caller.UserID)
	p.me = me
	switch {
	case err != nil || meErr != nil:
		failed(w)
	case refusal != "":
		draw(w, r, http.StatusOK, dailyNoticePanel(p, typed, refusal))
	default:
		draw(w, r, http.StatusOK, dailyNoticeKept(p))
	}
}

// dailyNoticeText is what the line under Settings' day's notice says: its time when it is on, Off when not (redix-api #121).
func dailyNoticeText(p page) string {
	notice := users.NoticeOf(p.me)
	if !notice.IsOn {
		return p.words.Of("dailyNotice.off")
	}
	return p.words.Of("dailyNotice.line", notice.At)
}
