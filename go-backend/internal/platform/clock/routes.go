// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package clock

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Map routes PUT /test/clock where clock is Movable, for the tests to run it ahead; every other server has no such route (redix-api #232 R6).
func Map(router *web.Router, clock Clock) {
	if movable, ok := clock.(*Movable); ok {
		router.Handle("PUT", "/test/clock", movable.set)
	}
}

// aheadRequest is the body PUT /test/clock reads: how many seconds ahead of the computer's time the clock runs from now on, 0 for none.
type aheadRequest struct {
	AheadSeconds int64 `json:"aheadSeconds"`
}

// set runs the server's clock as many seconds ahead of the computer's time as the request says, 0 for none: only on a Dev server started to let
// the tests move it, since no other server has this route (redix-api #232 R6). It answers 204.
func (m *Movable) set(w http.ResponseWriter, r *http.Request) {
	var request aheadRequest
	if !web.Read(w, r, &request) {
		return
	}
	m.ahead.Store(request.AheadSeconds)
	w.WriteHeader(http.StatusNoContent)
}
