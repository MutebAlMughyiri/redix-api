// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
)

// dateText is a day as the web writes it for a person to read, as the app's formatDate does: 23.11.2026 (NFR-04, findings row 338). A date
// field's value stays the form's own, 2026-11-23.
func dateText(day time.Time) string { return day.Format("02.01.2006") }

// dayText is the day a moment falls on in location, the project's time zone, as the web writes a day.
func dayText(at moment.Moment, location *time.Location) string { return dateText(at.In(location)) }

// momentText is a moment in location, the project's time zone, as the web writes it for a person to read, as the app writes a moment's day and
// time: 23.11.2026 14:05 (NFR-04, findings row 338).
func momentText(at moment.Moment, location *time.Location) string {
	return at.In(location).Format("02.01.2006 15:04")
}

// timeText is the time a moment falls at in location, the project's time zone, as the web writes it: 14:05 (the owner, 24 Nov 2026).
func timeText(at moment.Moment, location *time.Location) string {
	return at.In(location).Format("15:04")
}

// typedDateText is a date as a date field sent it, 2026-11-23, as the web writes a day; what is no date stays as it was typed.
func typedDateText(typed string) string {
	day, err := time.Parse(time.DateOnly, typed)
	if err != nil {
		return typed
	}
	return dateText(day)
}
