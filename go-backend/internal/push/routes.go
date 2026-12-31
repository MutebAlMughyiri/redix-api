// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package push

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Map routes the push token of the caller's phone (redix-api #53).
func Map(router *web.Router, gate *access.Gate, database db.DB) {
	// Keeps the push token of the caller's phone, its pushes in the language Accept-Language asks (D6): invalidPushService or invalidPushToken
	// (400); 204.
	router.Handle("PUT", "/me/push", gate.SignedIn(func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		var request keepRequest
		if !web.Read(w, r, &request) {
			return
		}
		if !changes.Answered(w, r, KeepToken(r.Context(), database, caller.DeviceID, request.Service, request.Token, web.Language(r))) {
			w.WriteHeader(http.StatusNoContent)
		}
	}))
}
