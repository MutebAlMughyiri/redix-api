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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations/wordkey"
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
	{"Asia/Riyadh", wordkey.TimeZoneRiyadh},
	{"Asia/Dubai", wordkey.TimeZoneDubai},
	{"Asia/Kuwait", wordkey.TimeZoneKuwait},
	{"Asia/Bahrain", wordkey.TimeZoneBahrain},
	{"Asia/Qatar", wordkey.TimeZoneDoha},
	{"Asia/Muscat", wordkey.TimeZoneMuscat},
	{"Africa/Cairo", wordkey.TimeZoneCairo},
	{"Asia/Amman", wordkey.TimeZoneAmman},
	{"Europe/Istanbul", wordkey.TimeZoneIstanbul},
	{"Europe/London", wordkey.TimeZoneLondon},
	{"Europe/Paris", wordkey.TimeZoneParis},
	{"Asia/Kolkata", wordkey.TimeZoneNewDelhi},
	{"Asia/Karachi", wordkey.TimeZoneKarachi},
	{"Asia/Dhaka", wordkey.TimeZoneDhaka},
	{"Asia/Manila", wordkey.TimeZoneManila},
	{"Asia/Shanghai", wordkey.TimeZoneBeijing},
	{"America/New_York", wordkey.TimeZoneNewYork},
	{"America/Los_Angeles", wordkey.TimeZoneLosAngeles},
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
	days, err := DaysOf(ctx, q, projectID)
	return err == nil && days.Hold(date, now), err
}

// Days are the days a project's money may be dated, as MayDate says, read once for the many entries of a project file (redix-api #240).
type Days struct {
	first time.Time
	zone  string
}

// DaysOf is the days projectID's money may be dated: its first day and its time zone. The error is the database's.
func DaysOf(ctx context.Context, q *store.Queries, projectID uuid.UUID) (Days, error) {
	project, err := q.ProjectWithID(ctx, projectID)
	if err != nil {
		return Days{}, err
	}
	zone, err := Of(ctx, q, projectID)
	return Days{first: project.StartDate.Time, zone: zone}, err
}

// Hold says whether date is one of d at now: not before the project's first day, not after its today.
func (d Days) Hold(date, now time.Time) bool {
	return !date.Before(d.first) && !date.After(Today(d.zone, now))
}

// Of is the zone the project is in: the one its manager chose, Riyadh for one that chose none.
func Of(ctx context.Context, q *store.Queries, projectID uuid.UUID) (string, error) {
	name, err := q.ProjectTimeZone(ctx, projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return Riyadh, nil
	}
	return name, err
}
