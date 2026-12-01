// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package db_test

import (
	"context"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
)

// redix-api #111 D7 (the owner, 2 Dec 2026): migration 00039 deletes the columns hidden until now with their values on the entries of their
// item, and the hidden mark with them; a shown column and its values stay, and so does a hidden column's key on another item's entry.
func TestR111_D7_TheMigrationDeletesTheHiddenColumnsWithTheirValues(t *testing.T) {
	ctx := context.Background()
	scratch, err := db.OpenScratch(ctx, 38)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = scratch.Close() }()
	for _, statement := range []string{
		`INSERT INTO item_columns (id, item_id, is_hidden, key, name, data_type, is_core, is_required, show_in_reports, sort_order, choices) VALUES
			('hidden', 'steel', 1, 'c_size', 'المقاس', 0, 0, 0, 1, 0, '[]'),
			('shown', 'steel', 0, 'c_color', 'اللون', 0, 0, 0, 1, 1, '[]'),
			('other', 'wood', 0, 'c_size', 'المقاس', 0, 0, 0, 1, 0, '[]')`,
		`INSERT INTO entries (id, project_id, kind, status, entry_date, amount, account_id, description, created_by_user_id, created_at, approved_at,
			column_values, number) VALUES
			('of-steel', 'p', 0, 0, '2026-11-01', 100, 'a', '', 'u', '2026-11-01', '', '{"c_size":"12","c_color":"أحمر"}', 1),
			('of-wood', 'p', 0, 0, '2026-11-01', 100, 'a', '', 'u', '2026-11-01', '', '{"c_size":"8"}', 2)`,
		`INSERT INTO expense_details (entry_id, item_id, subgroup_id, payment_method_id) VALUES ('of-steel', 'steel', 's', 'm'), ('of-wood', 'wood', 's', 'm')`,
	} {
		if _, err := scratch.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := scratch.Up(ctx); err != nil {
		t.Fatal(err)
	}
	for entry, want := range map[string]string{"of-steel": `{"c_color":"أحمر"}`, "of-wood": `{"c_size":"8"}`} {
		var got string
		if err := scratch.QueryRowContext(ctx, `SELECT column_values FROM entries WHERE id = ?`, entry).Scan(&got); err != nil || got != want {
			t.Errorf("%s: %s, want %s (%v)", entry, got, want, err)
		}
	}
	var columns int
	if err := scratch.QueryRowContext(ctx, `SELECT count(*) FROM item_columns WHERE id IN ('shown', 'other')`).Scan(&columns); err != nil || columns != 2 {
		t.Errorf("the shown columns left: %d %v", columns, err)
	}
	if err := scratch.QueryRowContext(ctx, `SELECT count(*) FROM item_columns WHERE id = 'hidden'`).Scan(&columns); err != nil || columns != 0 {
		t.Errorf("the hidden column is still there: %d %v", columns, err)
	}
	if _, err := scratch.ExecContext(ctx, `SELECT is_hidden FROM item_columns`); err == nil {
		t.Error("item_columns still has is_hidden")
	}
}
