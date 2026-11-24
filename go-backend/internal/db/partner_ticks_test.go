// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package db_test

import (
	"context"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
)

// #184 D4 (the owner, 24 Nov 2026): migration 00029 turns who saw which partner's capital into partner tables ticked, so nobody gains or loses
// sight: who saw every partner has none unticked, who saw chosen ones has the others unticked, and who saw none has every partner unticked.
func TestR184_TheMigrationTurnsCapitalSightIntoPartnerTicksAndNobodyGainsOrLosesSight(t *testing.T) {
	ctx := context.Background()
	scratch, err := db.OpenScratch(ctx, 28)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = scratch.Close() }()
	for _, statement := range []string{
		`INSERT INTO projects (id, name, start_date, status, rejection_reason, description, is_template, last_entry_number) VALUES ('p', 'مشروع A', '2026-11-01', 0, '', '', 0, 0)`,
		`INSERT INTO partners (id, project_id, name, sort_order, is_deleted) VALUES ('khalid', 'p', 'خالد', 0, 0), ('saad', 'p', 'سعد', 1, 0)`,
		`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES
			('1', 'p', 'all', 'ReadProject'), ('2', 'p', 'all', 'SeeAllCapital'),
			('3', 'p', 'chosen', 'ReadProject'), ('4', 'p', 'chosen', 'SeeChosenCapital'),
			('5', 'p', 'none', 'ReadProject')`,
		`INSERT INTO chosen_partners (id, project_id, user_id, partner_id) VALUES ('c', 'p', 'chosen', 'khalid')`,
	} {
		if _, err := scratch.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := scratch.Up(ctx); err != nil {
		t.Fatal(err)
	}
	unseen := map[string][]string{}
	rows, err := scratch.QueryContext(ctx, `SELECT user_id, partner_id FROM unseen_partners ORDER BY user_id, partner_id`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var user, partner string
		if err := rows.Scan(&user, &partner); err != nil {
			t.Fatal(err)
		}
		unseen[user] = append(unseen[user], partner)
	}
	if len(unseen["all"]) != 0 || len(unseen["chosen"]) != 1 || unseen["chosen"][0] != "saad" || len(unseen["none"]) != 2 {
		t.Errorf("unticked after the migration: %v", unseen)
	}
	var capital int
	if err := scratch.QueryRowContext(ctx, `SELECT count(*) FROM project_permissions WHERE permission IN ('SeeAllCapital', 'SeeChosenCapital')`).Scan(&capital); err != nil || capital != 0 {
		t.Errorf("capital permissions left: %d %v", capital, err)
	}
}
