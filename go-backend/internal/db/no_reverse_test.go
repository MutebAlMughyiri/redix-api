// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
)

// Findings row 437, D5: migration 00047 makes every History line that says Reverse say Approve, leaves every other line as it was, takes the
// Reverse action away, and puts the append-only guard back (AC-21.1).
func TestRow437_D5_TheMigrationMakesEveryReverseAnApprovalAndHistoryStaysAppendOnly(t *testing.T) {
	ctx := context.Background()
	scratch, err := db.OpenScratch(ctx, 46)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = scratch.Close() }()
	for _, statement := range []string{
		`INSERT INTO users (id, display_name, mobile, created_at, email) VALUES ('u', 'Dev', '', '2026-11-16T10:00:00.0000000Z', 'dev@example.test')`,
		`INSERT INTO history (at, project_id, user_id, action, table_name, record_id, before, after) VALUES
			('2026-11-16T10:00:00.0000000Z', 'p', 'u', 'Reverse', 'Entries', 'reversed', '{}', '{}'),
			('2026-11-16T10:00:01.0000000Z', 'p', 'u', 'Approve', 'Entries', 'approved', '{}', '{}'),
			('2026-11-16T10:00:02.0000000Z', 'p', 'u', 'Reject', 'Entries', 'rejected', '{}', '{}')`,
	} {
		if _, err := scratch.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := scratch.UpTo(ctx, 47); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		`SELECT group_concat(record_id || ' ' || action, ', ') FROM (SELECT record_id, action FROM history ORDER BY id)`: "reversed Approve, approved Approve, rejected Reject",
		`SELECT count(*) FROM lk_history_action WHERE name = 'Reverse'`:                                                  "0",
	} {
		var got string
		if err := scratch.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", query, got, err, want)
		}
	}
	if _, err := scratch.ExecContext(ctx, `UPDATE history SET action = 'Reject'`); err == nil || !strings.Contains(err.Error(), "append-only") {
		t.Errorf("an update after the migration: %v", err)
	}
}
