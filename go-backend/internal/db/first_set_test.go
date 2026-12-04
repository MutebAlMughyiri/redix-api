// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package db_test

import (
	"context"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
)

// redix-api #193 R43: migration 00043 takes the column set and the list every project was given from each where nothing uses them, with the set's columns and
// the list's choices, and leaves them where a table or a column uses them, and every other set and list.
func TestR193_R43_TheMigrationTakesTheFirstSetAndListNothingUses(t *testing.T) {
	ctx := context.Background()
	scratch, err := db.OpenScratch(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = scratch.Close() }()
	for _, statement := range []string{
		`INSERT INTO lists (id, project_id, name, sort_order) VALUES ('l1', 'unused', 'نوع الحركة', 0), ('l2', 'used', 'نوع الحركة', 0), ('l3', 'unused', 'نوع القيد', 1)`,
		`INSERT INTO list_choices (id, list_id, name, sign, sort_order, is_offered) VALUES ('h1', 'l1', 'إضافة مبلغ', 1, 0, 1), ('h2', 'l2', 'إضافة مبلغ', 1, 0, 1)`,
		`INSERT INTO column_sets (id, project_id, name, sort_order) VALUES ('s1', 'unused', 'أعمدة رأس المال', 0), ('s2', 'used', 'أعمدة رأس المال', 0), ('s3', 'unused', 'أعمدتي', 1)`,
		`INSERT INTO set_columns (id, set_id, key, name, holds, is_required, show_in_reports, sort_order) VALUES ('c1', 's1', 'k1', 'نوع الحركة', 4, 0, 1, 0),
			('c2', 's2', 'k2', 'نوع الحركة', 4, 0, 1, 0), ('c3', 's3', 'k3', 'التاريخ', 5, 1, 1, 0)`,
		`INSERT INTO column_lists (column_id, list_id) VALUES ('c1', 'l1'), ('c2', 'l2')`,
		`INSERT INTO item_tables (id, item_id, name, set_id, sort_order) VALUES ('t', 'capital', '', 's2', 0)`,
	} {
		if _, err := scratch.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := scratch.UpTo(ctx, 43); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		`SELECT group_concat(id, ' ') FROM (SELECT id FROM column_sets ORDER BY id)`:               "s2 s3",
		`SELECT group_concat(id, ' ') FROM (SELECT id FROM set_columns ORDER BY id)`:               "c2 c3",
		`SELECT group_concat(column_id, ' ') FROM (SELECT column_id FROM column_lists ORDER BY 1)`: "c2",
		`SELECT group_concat(id, ' ') FROM (SELECT id FROM lists ORDER BY id)`:                     "l2 l3",
		`SELECT group_concat(id, ' ') FROM (SELECT id FROM list_choices ORDER BY id)`:              "h2",
	} {
		var got string
		if err := scratch.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", query, got, err, want)
		}
	}
}
