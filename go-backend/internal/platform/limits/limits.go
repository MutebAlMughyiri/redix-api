// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package limits owns the fixed windows that cap how often one caller may ask for an email code per hour (redix-api #140, N15). One process owns
// them (R3), so they live in memory.
package limits

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
)

// Window lets each caller ask permits times an hour, counted from their first ask.
type Window struct {
	mu      sync.Mutex
	permits int
	clock   clock.Clock
	asked   map[string]window
}

type window struct {
	start time.Time
	count int
}

// PerHour is a window of permits an hour.
func PerHour(permits int, clock clock.Clock) *Window {
	return &Window{permits: permits, clock: clock, asked: map[string]window{}}
}

// AllowsCaller counts one ask by r's caller, by its address, and says whether it is within the window's permits.
func (w *Window) AllowsCaller(r *http.Request) bool {
	key := clientOf(r)
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.clock.Now()
	for other, open := range w.asked {
		if !now.Before(open.start.Add(time.Hour)) {
			delete(w.asked, other)
		}
	}
	open, ok := w.asked[key]
	if !ok {
		open = window{start: now}
	}
	if open.count >= w.permits {
		return false
	}
	open.count++
	w.asked[key] = open
	return true
}

// clientOf is the address a request came from (G14): the connection's own. The API answers the internet itself, with no proxy in front
// (#145 D1), so a forwarded header is anyone's to write and is never read.
func clientOf(r *http.Request) string {
	address, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return address
}
