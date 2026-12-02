// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// column adds a text column named name to the item, as its manager does, and is its id and key.
func (a project) column(name string) (string, string) { return a.columnOf(name, "text", false) }

// columnOf adds to the item a column called name of dataType, asked of every entry when required, with choices; its id and its key.
func (a project) columnOf(name, dataType string, required bool, choices ...string) (string, string) {
	a.t.Helper()
	fields := map[string]any{"name": name, "dataType": dataType, "isRequired": required, "showInReports": true, "choices": []any{}}
	for _, choice := range choices {
		fields["choices"] = append(fields["choices"].([]any), map[string]any{"name": choice, "sign": "none"})
	}
	body, _ := json.Marshal(fields)
	if code, answer := a.Ask("POST", a.path+"/items/"+a.item+"/columns", string(body), a.token); code >= 300 {
		a.t.Fatalf("column: %d %v", code, answer)
	}
	var id, key string
	if err := a.Database.Read.QueryRow("SELECT id, key FROM item_columns WHERE item_id = ? AND name = ?", a.item, name).Scan(&id, &key); err != nil {
		a.t.Fatal(err)
	}
	return id, key
}

// holding records an expense whose column key holds value, and is its id.
func (a project) holding(key, value string) string {
	a.t.Helper()
	id := uuid.Must(uuid.NewV7())
	sent, _ := json.Marshal(map[string]any{"id": id, "itemId": a.item, "tableId": a.table, "date": "2026-11-16", "amount": 100, "accountId": a.account,
		"paymentMethodId": a.method, "description": "", "columnValues": map[string]string{key: value}})
	if code, answer := a.Ask("POST", a.path+"/entries", string(sent), a.token); code != 201 {
		a.t.Fatalf("entry: %d %v", code, answer)
	}
	return id.String()
}

// valuesOf is what the entry keeps of its item's columns.
func (a project) valuesOf(entry string) string {
	a.t.Helper()
	var kept string
	if err := a.Database.Read.QueryRow("SELECT column_values FROM entries WHERE id = ?", entry).Scan(&kept); err != nil {
		a.t.Fatal(err)
	}
	return kept
}

// redix-api #111 R6, R13, BR-21, AC-41.2: the warning names how many entries hold a value of the column; deleting it takes the column away and its value off each
// of those entries, each with a History line keeping the value as it was, and leaves the other columns' values; a core column is refused
// coreColumn, and the deleted column is not found.
func TestR111_R6_R13_DeletingAColumnTakesItsValuesOffTheEntriesWithTheirHistory(t *testing.T) {
	a := approved(t, started)
	sizeID, size := a.column("المقاس")
	_, color := a.column("اللون")
	holding := a.holding(size, "12")
	a.holding(color, "أحمر")
	path := a.path + "/items/" + a.item + "/columns/" + sizeID
	if code, answer := a.AskEachCallFailing("GET", path+"/values-count", ``, a.token); code != 200 || testapi.Field(answer, "entries") != 1.0 {
		t.Errorf("values count: %d %v", code, answer)
	}
	if code, answer := a.AskEachCallFailing("DELETE", path, ``, a.token); code != 200 {
		t.Fatalf("delete: %d %v", code, answer)
	}
	if got := a.valuesOf(holding); got != `{}` {
		t.Errorf("the entry still keeps %s", got)
	}
	if got := a.Count("SELECT count(*) FROM item_columns WHERE id = ?", sizeID); got != 0 {
		t.Error("the column is still there")
	}
	if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Entries' AND record_id = ? AND action = 'Update' AND before LIKE '%12%'`, holding); got != 1 {
		t.Errorf("History lines keeping the value: %d", got)
	}
	if got := a.Count(`SELECT count(*) FROM entries WHERE column_values LIKE '%أحمر%'`); got != 1 {
		t.Error("another column's value went too")
	}
	if code, _ := a.Ask("GET", path+"/values-count", ``, a.token); code != 404 {
		t.Errorf("the deleted column's count: %d", code)
	}
	var core string
	if err := a.Database.Read.QueryRow("SELECT id FROM item_columns WHERE item_id = ? AND is_core = 1", a.item).Scan(&core); err != nil {
		t.Fatal(err)
	}
	if code, answer := a.Ask("DELETE", a.path+"/items/"+a.item+"/columns/"+core, ``, a.token); code != 409 || testapi.Field(answer, "code") != "coreColumn" {
		t.Errorf("a core column: %d %v", code, answer)
	}
}

// redix-api #111 R6, AC-41.3: a template column deleted with applyToAllItems goes from every item of its type, with its values on their entries;
// without it, the items keep theirs.
func TestR111_R6_ATemplateColumnDeletedForAllItemsTakesTheirValuesOff(t *testing.T) {
	a := approved(t, started)
	add := `{"name":"المورّد الفرعي","dataType":"text","isRequired":false,"showInReports":true,"choices":[],"applyToAllItems":true}`
	if code, answer := a.Ask("POST", a.path+"/default-columns/purchases", add, a.token); code >= 300 {
		t.Fatalf("template column: %d %v", code, answer)
	}
	var templateColumn, key string
	if err := a.Database.Read.QueryRow("SELECT id, key FROM default_columns WHERE project_id = ? AND name = 'المورّد الفرعي'", a.path[len("/projects/"):]).
		Scan(&templateColumn, &key); err != nil {
		t.Fatal(err)
	}
	holding := a.holding(key, "مؤسسة ب")
	if code, answer := a.AskEachCallFailing("DELETE", a.path+"/default-columns/purchases/"+templateColumn+"?applyToAllItems=true", ``, a.token); code != 200 {
		t.Fatalf("delete: %d %v", code, answer)
	}
	if got := a.Count("SELECT count(*) FROM item_columns WHERE key = ?", key); got != 0 {
		t.Errorf("%d items keep the column", got)
	}
	if got := a.valuesOf(holding); got != `{}` {
		t.Errorf("the entry still keeps %s", got)
	}
}
