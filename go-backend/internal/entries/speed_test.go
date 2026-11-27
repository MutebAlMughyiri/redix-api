// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"testing"
	"time"
)

// NFR-05: a list of 1,000 entries answers within two seconds, and the periodic report holding them, and 200 more, is issued within five.
func TestNFR05_AThousandEntriesAreListedWithinTwoSecondsAndTheirReportIssuedWithinFive(t *testing.T) {
	a := approved(t, started)
	a.manyEntries()
	for _, timed := range []struct {
		method, path string
		within       time.Duration
	}{{"GET", "/entries?take=1000", 2 * time.Second}, {"POST", "/periodic-reports", 5 * time.Second}} {
		started := time.Now()
		code, answer := a.Ask(timed.method, a.path+timed.path, ``, a.token)
		if took := time.Since(started); code != 200 || took > timed.within {
			t.Errorf("%s %s: %d in %s, want 200 within %s", timed.method, timed.path, code, took, timed.within)
		}
		if listed, isList := answer.([]any); timed.method == "GET" && (!isList || len(listed) != 1000) {
			t.Errorf("the list holds %d entries, want 1,000", len(listed))
		}
	}
}
