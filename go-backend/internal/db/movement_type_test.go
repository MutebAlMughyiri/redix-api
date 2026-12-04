// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package db_test

import (
	"context"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
)

// redix-api #193 R47, R49, R50, R60: migration 00044 gives every set «نوع الحركة» and «الحساب» after its date, each asked and printed; a set's own list
// called «نوع الحركة» becomes the movement type in its place, its choices off the entries, whose amounts stay as they are, and the list goes; a set that
// calls something else by one of the two names keeps it; and a choice of any other list loses its sign and nothing more.
func TestR193_R47_R49_R50_R60_TheMigrationGivesEverySetItsMovementTypeAndItsAccount(t *testing.T) {
	ctx := context.Background()
	scratch, err := db.OpenScratch(ctx, 43)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = scratch.Close() }()
	for _, statement := range []string{
		`INSERT INTO lists (id, project_id, name, sort_order) VALUES ('moves', 'p', 'نوع الحركة', 0), ('kinds', 'p', 'نوع القيد', 1)`,
		`INSERT INTO list_choices (id, list_id, name, sign, sort_order, is_offered) VALUES ('in', 'moves', 'إضافة مبلغ', 1, 0, 1), ('out', 'moves', 'سحب مبلغ', 2, 1, 1),
			('back', 'kinds', 'مرتجع', 2, 0, 1)`,
		`INSERT INTO column_sets (id, project_id, name, sort_order) VALUES ('capital', 'p', 'رأس المال', 0), ('plain', 'p', 'مشتريات', 1), ('named', 'p', 'أخرى', 2)`,
		`INSERT INTO set_columns (id, set_id, key, name, holds, is_required, show_in_reports, sort_order) VALUES
			('c1', 'capital', 'movedBy', 'نوع الحركة', 4, 0, 0, 0), ('c2', 'capital', 'k2', 'التاريخ', 5, 1, 1, 1), ('c3', 'capital', 'k3', 'المبلغ', 6, 1, 1, 2),
			('c4', 'plain', 'k4', 'التاريخ', 5, 1, 1, 0), ('c5', 'plain', 'kind', 'نوع القيد', 4, 0, 1, 1), ('c6', 'plain', 'k6', 'حسابي', 9, 0, 0, 2), ('c7', 'plain', 'k7', 'المبلغ', 6, 1, 1, 3),
			('c8', 'named', 'k8', 'التاريخ', 5, 1, 1, 0), ('c9', 'named', 'k9', 'نوع الحركة', 1, 0, 1, 1), ('c10', 'named', 'k10', 'الحساب', 1, 0, 1, 2), ('c11', 'named', 'k11', 'المبلغ', 6, 1, 1, 3)`,
		`INSERT INTO column_lists (column_id, list_id) VALUES ('c1', 'moves'), ('c5', 'kinds')`,
		`INSERT INTO item_tables (id, item_id, name, set_id, sort_order) VALUES ('partner', 'i', '', 'capital', 0), ('steel', 'j', '', 'plain', 0)`,
		`INSERT INTO entries (id, project_id, kind, status, entry_date, amount, description, created_by_user_id, created_at, approved_at, number, column_values) VALUES
			('e1', 'p', 1, 2, '2026-11-01', -5000, '', 'u', 'at', 'at', 1, '{"movedBy":"out","other":"x"}'),
			('e2', 'p', 0, 2, '2026-11-01', 7000, '', 'u', 'at', 'at', 2, '{"kind":"back"}')`,
		`INSERT INTO entry_tables (entry_id, table_id, is_outside_contract) VALUES ('e1', 'partner', 0), ('e2', 'steel', 0)`,
	} {
		if _, err := scratch.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := scratch.UpTo(ctx, 44); err != nil {
		t.Fatal(err)
	}
	columnsOf := func(set string) string {
		return `SELECT group_concat(name || ' ' || holds || ' ' || is_required || show_in_reports, ', ') FROM (SELECT * FROM set_columns WHERE set_id = '` + set + `' ORDER BY sort_order)`
	}
	for query, want := range map[string]string{
		columnsOf("capital"): "نوع الحركة 13 11, الحساب 9 11, التاريخ 5 11, المبلغ 6 11",
		columnsOf("plain"):   "التاريخ 5 11, نوع الحركة 13 11, نوع القيد 4 01, حسابي 9 11, المبلغ 6 11",
		columnsOf("named"):   "التاريخ 5 11, نوع الحركة 2 13 11, الحساب 2 9 11, نوع الحركة 1 01, الحساب 1 01, المبلغ 6 11",
		`SELECT group_concat(id || ' ' || amount || ' ' || column_values, ', ') FROM (SELECT * FROM entries ORDER BY id)`: `e1 -5000 {"other":"x"}, e2 7000 {"kind":"back"}`,
		`SELECT group_concat(id, ' ') FROM lists`:                                                                                 "kinds",
		`SELECT group_concat(id || name, ' ') FROM list_choices`:                                                                  "backمرتجع",
		`SELECT group_concat(column_id, ' ') FROM column_lists`:                                                                   "c5",
		`SELECT count(*) FROM pragma_table_info('list_choices') WHERE name = 'sign'`:                                              "0",
		`SELECT count(*) FROM (SELECT set_id FROM set_columns GROUP BY set_id, sort_order HAVING count(*) > 1)`:                   "0",
		`SELECT count(*) FROM translation_keys WHERE key IN ('lists.plus', 'lists.minus', 'lists.none', 'columns.removeAccount')`: "0",
	} {
		var got string
		if err := scratch.QueryRowContext(ctx, query).Scan(&got); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", query, got, err, want)
		}
	}
}
