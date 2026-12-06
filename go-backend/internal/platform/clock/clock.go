// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package clock owns what time it is, so every rule that waits - a token's 15 minutes, a lock, an hourly limit - reads the one clock, as .NET's
// TimeProvider was (redix-api #140, N17).
package clock

import "time"

// Clock says what time it is.
type Clock interface {
	Now() time.Time
}

// System is the computer's clock, in UTC.
type System struct{}

// Now is the computer's time in UTC.
func (System) Now() time.Time { return time.Now().UTC() }
