// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// DateText is a day as the web writes it for a person to read, as the app's formatDate does: 23.11.2026 (NFR-04, findings row 338). A date
// field's value stays the form's own, 2026-11-23.
func DateText(day time.Time) string { return day.Format("02.01.2006") }

// DayText is the day a moment falls on in location, the project's time zone, as the web writes a day.
func DayText(at moment.Moment, location *time.Location) string { return DateText(at.In(location)) }

// MomentText is a moment in location, the project's time zone, as the web writes it for a person to read, as the app writes a moment's day and
// time: 23.11.2026 14:05 (NFR-04, findings row 338).
func MomentText(at moment.Moment, location *time.Location) string {
	return at.In(location).Format("02.01.2006 15:04")
}

// typedDateText is a date as a date field sent it, 2026-11-23, as the web writes a day; what is no date stays as it was typed.
func typedDateText(typed string) string {
	day, err := time.Parse(time.DateOnly, typed)
	if err != nil {
		return typed
	}
	return DateText(day)
}

// Today is the day it is in the project's time zone, Add entry's first date (BR-12).
func (s Site) Today(p Page) string {
	return zones.Today(p.Project.TimeZone, s.Clock.Now()).Format(time.DateOnly)
}

// Datable is the first and the last day an entry or a transfer may be dated, the project's start and its today (BR-12, zones.MayDate), which
// their date fields hold the browser to (redix-api #107).
type Datable struct{ First, Last string }

// DatableOf is the days an entry or a transfer of p's project may be dated.
func (s Site) DatableOf(p Page) Datable {
	return Datable{First: p.Project.StartDate.Format(time.DateOnly), Last: s.Today(p)}
}
