// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package db_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
)

// beforeSheetTables is a project of release 41: an item of each kind with its column sets, its named tables, two contracts, four partners - one called
// as the capital's sheet, two deleted, one of them with an entry -, an entry in each kind of table, what people do not see, and a report issued then.
var beforeSheetTables = []string{
	`INSERT INTO projects (id, name, start_date, status, rejection_reason, description, last_entry_number) VALUES ('p', 'مشروع A', '2026-11-01', 0, '', '', 0)`,
	`INSERT INTO items (id, project_id, name, type, sort_order, is_active, shows_table_percentages) VALUES
		('purchases', 'p', 'الحديد', 0, 0, 1, 0), ('payments', 'p', 'دفعات العظم', 1, 1, 1, 0), ('both', 'p', 'بلاط', 2, 2, 1, 0),
		('sale', 'p', 'البيع', 3, 3, 1, 0), ('refund', 'p', 'استرجاع الضرائب', 4, 4, 1, 0), ('other', 'p', 'إيرادات أخرى', 5, 5, 1, 0), ('capital', 'p', 'رأس المال', 6, 6, 1, 1)`,
	`INSERT INTO item_column_sets (item_id, is_contracts, set_id) VALUES ('purchases', 0, 'bought'), ('payments', 1, 'paid'), ('both', 0, 'bought'), ('both', 1, 'paid'),
		('sale', 0, 'received'), ('refund', 0, 'received'), ('other', 0, 'received'), ('capital', 0, 'moved')`,
	`INSERT INTO subgroups (id, item_id, name, sort_order) VALUES ('steel', 'purchases', '', 0), ('rods', 'purchases', 'مستودع', 1), ('never', 'payments', '', 0),
		('tiles', 'both', '', 0), ('glue', 'both', 'مواد', 2), ('sold', 'sale', '', 0), ('refunded', 'refund', '', 0), ('others', 'other', '', 0), ('none', 'capital', '', 0)`,
	`INSERT INTO contracts (id, project_id, item_id, sort_order, supplier_id, value, is_open_value, unit_price, quantity, notes, is_active) VALUES
		('frame', 'p', 'payments', 1, 'supplier', 10000000, 0, 5, 6, 'عظم', 1), ('tiling', 'p', 'both', 1, 'supplier', 0, 1, 0, 0, '', 0)`,
	`INSERT INTO partners (id, project_id, name, sort_order, is_deleted) VALUES ('khalid', 'p', 'خالد', 0, 0), ('saad', 'p', 'سعد', 1, 1),
		('gone', 'p', 'ماجد', 2, 1), ('whole', 'p', 'رأس المال', 3, 0)`,
	`INSERT INTO entries (id, project_id, kind, status, entry_date, amount, description, created_by_user_id, created_at, approved_at, number) VALUES
		('e1', 'p', 0, 2, '2026-11-01', 1000, '', 'u', 'at', 'at', 1), ('e3', 'p', 1, 2, '2026-11-01', 2000, '', 'u', 'at', 'at', 3),
		('e5', 'p', 4, 2, '2026-11-01', 3000, '', 'u', 'at', 'at', 5), ('e6', 'p', 2, 2, '2026-11-01', 5000, '', 'u', 'at', 'at', 6),
		('e7', 'p', 3, 2, '2026-11-01', 700, '', 'u', 'at', 'at', 7)`,
	`INSERT INTO entry_attachments (entry_id, attachment_id, role) VALUES ('e1', 'bill', 0), ('e3', 'receipt', 1), ('e5', 'paper', 3), ('e6', 'bank', 2)`,
	`INSERT INTO expense_details (entry_id, item_id, subgroup_id) VALUES ('e1', 'purchases', 'rods'), ('e2', 'both', 'tiles')`,
	`INSERT INTO contractor_payment_details (entry_id, contract_id, is_outside_contract) VALUES ('e3', 'frame', 0), ('e4', 'tiling', 1)`,
	`INSERT INTO revenue_details (entry_id, item_id, subgroup_id) VALUES ('e5', 'sale', 'sold')`,
	`INSERT INTO capital_movement_details (entry_id, partner_id) VALUES ('e6', 'khalid'), ('e7', 'saad')`,
	`INSERT INTO unseen_groups (id, project_id, user_id, subgroup_id) VALUES ('1', 'p', 'someone', 'rods'), ('2', 'p', 'someone', 'never')`,
	`INSERT INTO unseen_contracts (id, project_id, user_id, contract_id) VALUES ('3', 'p', 'someone', 'frame')`,
	`INSERT INTO unseen_partners (id, project_id, user_id, partner_id) VALUES ('4', 'p', 'someone', 'saad'), ('5', 'p', 'partner', 'khalid'),
		('6', 'p', 'someone', 'gone'), ('7', 'p', 'manager', 'khalid')`,
	`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES ('m', 'p', 'manager', 'ManageUsers')`,
	`INSERT INTO contract_attachments (contract_id, attachment_id) VALUES ('frame', 'file')`,
	`INSERT INTO partner_users (partner_id, project_id, user_id) VALUES ('khalid', 'p', 'partner')`,
	`INSERT INTO periodic_reports (id, project_id, number, issued_at, issued_by_user_id, expenses_total, snapshot) VALUES ('r', 'p', 7, '2026-11-10T06:30:00.0000000Z', 'u', 5000000,
		'{"number":7,"capital":1000.0000,"capitalTotal":1000.0000,"partners":[{"id":"khalid","name":"خالد","balance":1000.0000,"sharePercent":100.0000000000}],"vatRefunds":0,"sales":250.0000,"otherRevenue":0,"revenue":1250.0000,"expenses":500.0000,
		"categories":[{"name":"التشطيب","total":500.0000,"items":[{"id":"both","total":500.0000,"type":"both"}]}],
		"revenueCategories":[{"name":"","total":250.0000,"items":[{"id":"sale","total":250.0000,"type":"sale"}]},
			{"name":"","total":1000.0000,"items":[{"id":"capital","total":1000.0000,"type":"capital"}]}],
		"items":[{"itemName":"بلاط","type":"both","total":500.0000,
			"subgroups":[{"id":"tiles","name":"","total":100.2500,"sortOrder":0,"rows":[{"amount":100.2500}]},{"id":"glue","name":"مواد","total":99.7500,"sortOrder":2,"rows":[]}],
			"contracts":[{"id":"tiling","contractorName":"مؤسسة الإتقان","value":1000.0000,"isOpenValue":false,"paid":250.0000,"remaining":750.0000,"isOverrun":false,
				"paymentsTotal":300.0000,"sortOrder":1,"payments":[{"amount":250.0000},{"amount":50.0000,"isOutsideContract":true}]}]},
			{"itemName":"رأس المال","type":"capital","showsEveryTable":true,"total":1000.0000,"subgroups":[{"id":"khalid","name":"خالد","total":1000.0000,"sortOrder":0,"rows":[]}],"contracts":[]}]}')`,
}

// redix-api #193 R28, R29, R30, R39, R41, R42, G18: migration 00042 makes every named table, contract and partner one list, each under its id with its
// columns and its place; every entry, untick and file stays where it was and moves its account as it did, what came out of the capital below zero; a
// nameless table, and a partner called as the sheet, keeps no name of its own, so it shows its sheet's; a table nothing could be recorded in and a
// deleted partner with no entry go, one with an entry comes back; whoever signed in as a partner still sees its table; the seven types are two sides;
// and a report issued before keeps every figure, its tables one list.
func TestR193_R28_R29_R30_R39_R41_R42_TheMigrationKeepsEveryTableAndEntryWhereItWasAndEveryIssuedFigure(t *testing.T) {
	ctx := context.Background()
	scratch, err := db.OpenScratch(ctx, 41)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = scratch.Close() }()
	for _, statement := range beforeSheetTables {
		if _, err := scratch.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	if err := scratch.UpTo(ctx, 42); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string][]string{
		`SELECT id || ' ' || item_id || ' "' || name || '" ' || set_id || ' ' || sort_order FROM item_tables ORDER BY item_id, sort_order, id`: {
			`tiles both "" bought 0`, `tiling both "" paid 1`, `glue both "مواد" bought 2`, `khalid capital "خالد" moved 0`, `saad capital "سعد" moved 1`, `whole capital "" moved 3`,
			`others other "" received 0`, `frame payments "" paid 1`, `steel purchases "" bought 0`, `rods purchases "مستودع" bought 1`,
			`refunded refund "" received 0`, `sold sale "" received 0`},
		`SELECT entry_id || ' ' || table_id || ' ' || is_outside_contract FROM entry_tables ORDER BY entry_id`: {
			"e1 rods 0", "e2 tiles 0", "e3 frame 0", "e4 tiling 1", "e5 sold 0", "e6 khalid 0", "e7 saad 0"},
		`SELECT id || ' ' || kind || ' ' || amount FROM entries ORDER BY id`:              {"e1 0 1000", "e3 1 2000", "e5 2 3000", "e6 2 5000", "e7 2 -700"},
		`SELECT entry_id || ' ' || role FROM entry_attachments ORDER BY entry_id`:         {"e1 0", "e3 1", "e5 2", "e6 2"},
		`SELECT id || ' ' || name FROM lk_entry_kind ORDER BY id`:                         {"0 Purchase", "1 ContractorPayment", "2 Revenue"},
		`SELECT id || ' ' || name FROM lk_entry_attachment_role ORDER BY id`:              {"0 Invoice", "1 Receipt", "2 Other"},
		`SELECT user_id || ' ' || table_id FROM unseen_tables ORDER BY user_id, table_id`: {"someone frame", "someone rods", "someone saad"},
		`SELECT id || ' ' || user_id || ' ' || table_id FROM unticked_tables ORDER BY id`: {"1 someone rods", "3 someone frame", "4 someone saad", "7 manager khalid"},
		`SELECT id || ' ' || supplier_id || ' ' || value || ' ' || is_open_value || ' ' || unit_price || ' ' || quantity || ' ' || notes || ' ' || is_active FROM contracts ORDER BY id`: {
			"frame supplier 10000000 0 5 6 عظم 1", "tiling supplier 0 1 0 0  0"},
		`SELECT contract_id || ' ' || attachment_id FROM contract_attachments`: {"frame file"},
		`SELECT id || ' ' || type FROM items ORDER BY id`:                      {"both 0", "capital 1", "other 1", "payments 0", "purchases 0", "refund 1", "sale 1"},
		`SELECT id || ' ' || name FROM lk_item_type ORDER BY id`:               {"0 Expenses", "1 Revenue"},
		`SELECT number || ' ' || expenses_total FROM periodic_reports`:         {"7 5000000"},
	} {
		rows, err := scratch.QueryContext(ctx, query)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		var got []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			got = append(got, line)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s:\n%q, want\n%q", query, got, want)
		}
	}
	var snapshot string
	if err := scratch.QueryRowContext(ctx, `SELECT snapshot FROM periodic_reports`).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	want := `{"number":7,"revenue":1250.0000,"expenses":500.0000,
		"categories":[{"name":"التشطيب","total":500.0000,"items":[{"id":"both","total":500.0000,"type":"expenses"}]}],
		"revenueCategories":[{"name":"","total":250.0000,"items":[{"id":"sale","total":250.0000,"type":"revenue"}]},
			{"name":"","total":1000.0000,"items":[{"id":"capital","total":1000.0000,"type":"revenue"}]}],
		"items":[{"itemName":"بلاط","type":"expenses","total":500.0000,"tables":[
			{"id":"tiles","name":"بلاط","total":100.2500,"rows":[{"amount":100.2500}],"kind":"table"},
			{"id":"tiling","value":1000.0000,"isOpenValue":false,"paid":250.0000,"remaining":750.0000,"isOverrun":false,"kind":"contract","name":"مؤسسة الإتقان",
				"total":300.0000,"rows":[{"amount":250.0000},{"amount":50.0000,"isOutsideContract":true}]},
			{"id":"glue","name":"مواد","total":99.7500,"rows":[],"kind":"table"}]},
			{"itemName":"رأس المال","type":"revenue","total":1000.0000,"tables":[{"id":"khalid","name":"خالد","total":1000.0000,"rows":[],"kind":"table"}]}]}`
	if got, want := sorted(t, snapshot), sorted(t, want); got != want {
		t.Errorf("the issued report:\n%s\nwant\n%s", got, want)
	}
}

// sorted is text's JSON with each object's keys in their order.
func sorted(t *testing.T, text string) string {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err)
	}
	written, _ := json.MarshalIndent(value, "", " ")
	return string(written)
}
