// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"testing"
	"time"
)

// NFR-05: a list of 1,000 entries answers within two seconds, and the periodic report holding them is issued within five.
func TestNFR05_AThousandEntriesAreListedWithinTwoSecondsAndTheirReportIssuedWithinFive(t *testing.T) {
	a := approved(t, time.Date(2026, 11, 16, 17, 0, 0, 0, time.UTC))
	ids := make([]string, 1000)
	for i := range ids {
		ids[i] = a.sent(a.item, a.table, i+1)
	}
	approval, _ := json.Marshal(map[string][]string{"entryIds": ids})
	if code, answer := a.Ask("POST", a.path+"/entries/approve", string(approval), a.token); code != 200 {
		t.Fatalf("approving: %d %v", code, answer)
	}
	for _, timed := range []struct {
		method, path string
		within       time.Duration
	}{{"GET", "/entries", 2 * time.Second}, {"POST", "/periodic-reports", 5 * time.Second}} {
		started := time.Now()
		code, answer := a.Ask(timed.method, a.path+timed.path, ``, a.token)
		if took := time.Since(started); code != 200 || took > timed.within {
			t.Errorf("%s %s: %d in %s, want 200 within %s", timed.method, timed.path, code, took, timed.within)
		}
		if listed, isList := answer.([]any); timed.method == "GET" && (!isList || len(listed) != len(ids)) {
			t.Errorf("the list holds %d entries, want %d", len(listed), len(ids))
		}
	}
}
