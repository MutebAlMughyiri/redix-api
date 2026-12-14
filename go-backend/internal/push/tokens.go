// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package push

import (
	"context"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// tokenMost is the longest token kept, past any either service hands.
const tokenMost = 4096

// keepRequest is the body PUT /me/push reads.
type keepRequest struct {
	Service string `json:"service"`
	Token   string `json:"token"`
}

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

// KeepToken keeps token, reached through the service named, as deviceID's, its pushes in language, in place of what the phone kept before:
// invalidPushService (400) for a service that is not one, invalidPushToken (400) for an empty token or one past tokenMost.
func KeepToken(ctx context.Context, database db.DB, deviceID uuid.UUID, service, token, language string) error {
	named, err := services.Parse(service)
	if err != nil {
		return changes.Refuse(http.StatusBadRequest, "invalidPushService")
	}
	if token == "" || len(token) > tokenMost {
		return changes.Refuse(http.StatusBadRequest, "invalidPushToken")
	}
	return database.InTx(ctx, func(q *store.Queries) error {
		return q.KeepPushToken(ctx, store.KeepPushTokenParams{DeviceID: deviceID, Service: named, Token: token, Language: language})
	})
}
