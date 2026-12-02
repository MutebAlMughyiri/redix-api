// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package email

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
)

// redix-api #190 B5, D8: each email sent is counted under its UTC day, the one past the day's limit is refused and never reaches the sender, and the
// next day starts again.
func TestR190_B5_TheDaysEmailsAreCountedAndTheOnePastTheLimitIsRefused(t *testing.T) {
	database, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "redix.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }()
	ctx, folder := context.Background(), t.TempDir()
	stands := clock.NewFake(time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC))
	rationed := Rationed{Database: database, Clock: stands, Sender: Folder{Path: folder}, Daily: 2}
	state := func(when string, sent int, paused bool) {
		t.Helper()
		files, _ := os.ReadDir(folder)
		stopped, err := rationed.Paused(ctx, database.Queries())
		if err != nil || len(files) != sent || stopped != paused {
			t.Errorf("%s: %d emails, want %d; paused %v, want %v; %v", when, len(files), sent, stopped, paused, err)
		}
	}
	state("before any", 0, false)
	for n, when := range []string{"the first", "the second"} {
		if err := rationed.Deliver(ctx, "a@example.com", "s", "b"); err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		state(when, n+1, n == 1)
	}
	if err := rationed.Deliver(ctx, "a@example.com", "s", "b"); !errors.Is(err, ErrDailyLimit) {
		t.Errorf("the third: %v", err)
	}
	state("the third", 2, true)
	stands.Advance(14 * time.Hour)
	state("the next day", 2, false)
	if err := rationed.Deliver(ctx, "a@example.com", "s", "b"); err != nil {
		t.Errorf("the next day's first: %v", err)
	}
	state("the next day's first", 3, false)
}
