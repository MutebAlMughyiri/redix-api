// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package zones

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/dbtest"
)

// Every zone offered loads from the database built into the binary, and none but Riyadh's stands in for a name not on the list.
func TestEveryZoneOfferedLoads(t *testing.T) {
	for _, zone := range All {
		if location, err := time.LoadLocation(zone.Name); err != nil || Location(zone.Name).String() != location.String() {
			t.Errorf("%s: %v", zone.Name, err)
		}
	}
	if Location("Mars/Olympus").String() != Riyadh || Offered("Mars/Olympus") {
		t.Error("a zone not on the list was taken")
	}
}

// BR-12 in a project's zone: at 17:00 UTC on 16 Nov 2026 it is already the 17th in Shanghai, still the 16th in New York and in Riyadh at 20:00.
func TestBR12_AProjectsTodayIsTheServersClockInItsZone(t *testing.T) {
	at := time.Date(2026, 11, 16, 17, 0, 0, 0, time.UTC)
	for zone, day := range map[string]int{"Asia/Shanghai": 17, "America/New_York": 16, Riyadh: 16} {
		if got := Today(zone, at); got.Day() != day || got.Location() != time.UTC {
			t.Errorf("%s: %v, not the %dth", zone, got, day)
		}
	}
	if OffsetMinutes(Riyadh, at) != 180 || OffsetMinutes("Asia/Kolkata", at) != 330 || OffsetMinutes("America/Los_Angeles", at) != -480 {
		t.Error(OffsetMinutes(Riyadh, at), OffsetMinutes("Asia/Kolkata", at), OffsetMinutes("America/Los_Angeles", at))
	}
}

// redix-api #97 row 8: the zones the database's lookup table lk_time_zone takes are exactly the ones offered, so the list in the code and the
// table guarding the column never drift apart.
func TestR97_TheZonesTheDatabaseTakesAreTheZonesOffered(t *testing.T) {
	database, _ := dbtest.Open(t, filepath.Join(t.TempDir(), "redix.db"))
	rows, err := database.Read.Query("SELECT name FROM lk_time_zone ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, name)
	}
	var offered []string
	for _, zone := range All {
		offered = append(offered, zone.Name)
	}
	slices.Sort(offered)
	if !slices.Equal(kept, offered) {
		t.Errorf("the database takes %v, the code offers %v", kept, offered)
	}
}
