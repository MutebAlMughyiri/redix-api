// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// sale is an item of the project's revenue and its table, which revenue goes on.
func (a project) sale() (item, table string) { return a.itemOf(structure.Revenue) }

// itemOf is the first item of type itemType but the project's own that has a table, and its table.
func (a project) itemOf(itemType structure.ItemType) (item, table string) {
	a.t.Helper()
	project := strings.TrimPrefix(a.path, "/projects/")
	if err := a.Database.Read.QueryRow(`SELECT items.id, item_tables.id FROM items JOIN item_tables ON item_tables.item_id = items.id
		WHERE items.project_id = ? AND items.type = ? AND items.id <> ? ORDER BY items.rowid`, project, int64(itemType), a.item).Scan(&item, &table); err != nil {
		a.t.Fatal(err)
	}
	return item, table
}

// sent records amount on item's table, today, and sends it for approval: an expense through the project's payment method, revenue with none. It
// is the entry's id.
func (a project) sent(item, table string, amount int) string {
	a.t.Helper()
	body := map[string]any{"id": uuid.Must(uuid.NewV7()), "itemId": item, "tableId": table, "date": a.Clock.Now().Format("2006-01-02"), "movement": "plus", "amount": amount,
		"accountId": a.account, "description": "", "columnValues": map[string]string{}, "submit": true}
	if item == a.item {
		body["paymentMethodId"] = a.method
	}
	sent, _ := json.Marshal(body)
	code, answer := a.Ask("POST", a.path+"/entries", string(sent), a.token)
	if code != 201 {
		a.t.Fatalf("recording %d: %d %v", amount, code, answer)
	}
	return testapi.Field(answer, "id").(string)
}
