// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package clock owns what time it is, so every rule that waits - a token's 15 minutes, a lock, an hourly limit - reads the one clock (redix-api
// #140, N17).
package clock

import (
	"sync/atomic"
	"time"
)

// Clock says what time it is.
type Clock interface {
	Now() time.Time
}

// System is the computer's clock, in UTC.
type System struct{}

// Now is the computer's time in UTC.
func (System) Now() time.Time { return time.Now().UTC() }

// Movable is the computer's clock run ahead by as many seconds as the tests set, on a Dev server started to let them, so a rule that waits - a
// token's 15 minutes, a session's 12 hours - is proved without waiting (redix-api #232 R6). Every request may read it at once.
type Movable struct{ ahead atomic.Int64 }

// Now is the computer's time in UTC, run ahead as the tests set.
func (m *Movable) Now() time.Time {
	return System{}.Now().Add(time.Duration(m.ahead.Load()) * time.Second)
}

// Of is the computer's clock, or one the tests can move where movable, as a Dev server's own variable asks (redix-api #232 R6).
func Of(movable bool) Clock {
	if movable {
		return &Movable{}
	}
	return System{}
}
