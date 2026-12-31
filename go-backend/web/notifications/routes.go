// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package notifications draws Notifications: the top bar's count, the list and search, and a notification opened in front of what it is about, in
// the web's shell (findings row 779, place 5).
package notifications

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs and lists into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /notifications/count", s.notificationsButton)
	mux.HandleFunc("GET /notification/{id}/open", s.notificationLink)
	mux.HandleFunc("POST /notification/{id}/open", s.Working(s.openNotification))
	s.Contents["notifications"] = s.notificationsTab
	s.Nexts["notifications"] = s.notificationsNext
}
