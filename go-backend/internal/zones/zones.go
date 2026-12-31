// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package zones holds the time zones a project may be in, and the one answer to which a project is in (redix-app #107; D3, the owner 17 Nov 2026):
// one short list, each zone by its IANA name and the word naming its city. The zone database is built into the binary, so a server without zone
// files still knows them. Every moment stays UTC; only an entry's calendar day is counted in its project's zone.
package zones

import (
	"context"
	"database/sql"
	"errors"
	"time"
	_ "time/tzdata"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// Zone is one time zone a project may be in.
type Zone struct {
	// Name is the IANA name, as a project keeps it: Asia/Riyadh.
	Name string
	// WordKey is the word naming its city in the app's languages.
	WordKey string
}

// Riyadh is the zone of every project whose manager chose none (D1).
const Riyadh = "Asia/Riyadh"

// All are the zones offered, Saudi Arabia first.
var All = []Zone{
	{"Asia/Riyadh", translations.TimeZoneRiyadh},
	{"Asia/Dubai", translations.TimeZoneDubai},
	{"Asia/Kuwait", translations.TimeZoneKuwait},
	{"Asia/Bahrain", translations.TimeZoneBahrain},
	{"Asia/Qatar", translations.TimeZoneDoha},
	{"Asia/Muscat", translations.TimeZoneMuscat},
	{"Africa/Cairo", translations.TimeZoneCairo},
	{"Asia/Amman", translations.TimeZoneAmman},
	{"Europe/Istanbul", translations.TimeZoneIstanbul},
	{"Europe/London", translations.TimeZoneLondon},
	{"Europe/Paris", translations.TimeZoneParis},
	{"Asia/Kolkata", translations.TimeZoneNewDelhi},
	{"Asia/Karachi", translations.TimeZoneKarachi},
	{"Asia/Dhaka", translations.TimeZoneDhaka},
	{"Asia/Manila", translations.TimeZoneManila},
	{"Asia/Shanghai", translations.TimeZoneBeijing},
	{"America/New_York", translations.TimeZoneNewYork},
	{"America/Los_Angeles", translations.TimeZoneLosAngeles},
}

// locations holds every zone on the list, loaded once from the database built in (redix-api #160 B12).
var locations = loaded()

func loaded() map[string]*time.Location {
	loaded := map[string]*time.Location{}
	for _, zone := range All {
		loaded[zone.Name], _ = time.LoadLocation(zone.Name)
	}
	return loaded
}

// Offered is whether name is on the list.
func Offered(name string) bool {
	_, offered := locations[name]
	return offered
}

// Location is the zone named name, Riyadh's for a name not on the list.
func Location(name string) *time.Location {
	if location, offered := locations[name]; offered {
		return location
	}
	return locations[Riyadh]
}

// OffsetMinutes is how far the zone named name is ahead of UTC at now, in minutes: what the app adds to its corrected clock (G1).
func OffsetMinutes(name string, now time.Time) int {
	_, seconds := now.In(Location(name)).Zone()
	return seconds / 60
}

// Today is the calendar day it is at now in the zone named name: an entry's today in its project (BR-12).
func Today(name string, now time.Time) time.Time {
	local := now.In(Location(name))
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

// MayDate says whether date is a day projectID's money may be dated: from the project's first day to today in its time zone at now (BR-12,
// redix-app #107), an entry's and a transfer's alike (redix-api #107 R3). The error is the database's.
func MayDate(ctx context.Context, q *store.Queries, projectID uuid.UUID, date, now time.Time) (bool, error) {
	project, err := q.ProjectWithID(ctx, projectID)
	if err != nil {
		return false, err
	}
	zone, err := Of(ctx, q, projectID)
	if err != nil {
		return false, err
	}
	return !date.Before(project.StartDate.Time) && !date.After(Today(zone, now)), nil
}

// Of is the zone the project is in: the one its manager chose, Riyadh for one that chose none.
func Of(ctx context.Context, q *store.Queries, projectID uuid.UUID) (string, error) {
	name, err := q.ProjectTimeZone(ctx, projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return Riyadh, nil
	}
	return name, err
}
