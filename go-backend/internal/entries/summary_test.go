// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// approve approves the entries ids as the project's manager.
func (a project) approve(ids ...string) {
	a.t.Helper()
	sent, _ := json.Marshal(map[string]any{"entryIds": ids})
	if code, answer := a.Ask("POST", a.path+"/entries/approve", string(sent), a.token); code != 200 {
		a.t.Fatalf("approving %v: %d %v", ids, code, answer)
	}
}

// summary is the project's summary as token's holder reads it.
func (a project) summary(token string) any {
	a.t.Helper()
	code, summary := a.Ask("GET", a.path+"/summary", ``, token)
	if code != 200 {
		a.t.Fatalf("summary: %d %v", code, summary)
	}
	return summary
}

// categoryTotal is the total the summary gives the category named name.
func categoryTotal(summary any, name string) any {
	for _, category := range testapi.Field(summary, "categories").([]any) {
		if testapi.Field(category, "name") == name {
			return testapi.Field(category, "total")
		}
	}
	return nil
}

// UC-049: the summary carries the difference of the last reconciliation, once there is one.
func TestUC049_TheSummaryCarriesTheReconciliationDifferenceOnceThereIsOne(t *testing.T) {
	a := approved(t, started)
	if summary := a.summary(a.token); testapi.Field(summary, "wasReconciled") != false || testapi.Field(summary, "reconciliationDifference") != 0.0 {
		t.Errorf("before any reconciliation: %v", summary)
	}
	if code, answer := a.AskEachCallFailing("POST", a.path+"/reconciliations", `{"balances":[{"accountId":"`+a.account+`","actualBalance":25}]}`, a.token); code != 200 {
		t.Fatalf("reconciliation: %d %v", code, answer)
	}
	if summary := a.summary(a.token); testapi.Field(summary, "wasReconciled") != true || testapi.Field(summary, "reconciliationDifference") != 25.0 {
		t.Errorf("after a reconciliation of 25: %v", summary)
	}
}

// FR-41, findings row 60: a column of the item's own that shows in reports prints in its table with the value each entry holds.
func TestFR41_AnItemsOwnColumnsPrintWhenTheyShowInReports(t *testing.T) {
	a := approved(t, started)
	_, key := a.column("اللون")
	id := uuid.Must(uuid.NewV7()).String()
	sent, _ := json.Marshal(map[string]any{"id": id, "itemId": a.item, "tableId": a.table, "date": "2026-11-16", "movement": "plus", "amount": 50, "accountId": a.account,
		"paymentMethodId": a.method, "description": "", "columnValues": map[string]string{key: "أبيض"}, "submit": true})
	if code, answer := a.Ask("POST", a.path+"/entries", string(sent), a.token); code != 201 {
		t.Fatalf("entry: %d %v", code, answer)
	}
	a.approve(id)
	_, report := a.Ask("GET", a.path+"/reports/items/"+a.item, ``, a.token)
	table := testapi.Field(report, "tables").([]any)[0]
	var names []any
	for _, column := range testapi.Field(table, "columns").([]any) {
		names = append(names, testapi.Field(column, "name"))
	}
	place := slices.Index(names, "اللون")
	if place < 0 {
		t.Fatalf("the column does not print: %v", names)
	}
	if values := testapi.Field(testapi.Field(table, "rows").([]any)[0], "values").([]any); values[place] != "أبيض" {
		t.Errorf("the entry's value under the column: %v", values)
	}
}
