// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// columns is the path of the columns of the set called set.
func (a project) columns(set string) string {
	a.t.Helper()
	return a.path + "/column-sets/" + a.SetID(a.token, a.path, set) + "/columns"
}

// column adds a text column named name to the purchases' set, as its manager does, and is its id and key.
func (a project) column(name string) (string, string) { return a.columnOf(name, "text", false) }

// columnOf adds to the purchases' set a column called name that holds what, asked of every entry when required, a list of choices; its id and its key.
func (a project) columnOf(name, holds string, required bool, choices ...string) (string, string) {
	a.t.Helper()
	fields := map[string]any{"name": name, "holds": holds, "isRequired": required, "showInReports": true}
	if holds == "list" {
		list := testapi.Field(a.asked("POST", "/lists", map[string]any{"name": name}), "id").(string)
		for _, choice := range choices {
			a.asked("POST", "/lists/"+list+"/choices", map[string]any{"name": choice, "sign": "none"})
		}
		fields["listId"] = list
	}
	a.asked("POST", strings.TrimPrefix(a.columns(testapi.PurchasesSet), a.path), fields)
	column := a.Column(a.token, a.path, testapi.PurchasesSet, name)
	return column["id"].(string), column["key"].(string)
}

// asked asks the project's path for method with fields, as its manager, and is the answer.
func (a project) asked(method, path string, fields map[string]any) any {
	a.t.Helper()
	body, _ := json.Marshal(fields)
	code, answer := a.Ask(method, a.path+path, string(body), a.token)
	if code >= 300 {
		a.t.Fatalf("%s %s %s: %d %v", method, path, body, code, answer)
	}
	return answer
}

// keyOf is the key of the purchases' column called name, which an entry keeps its value under.
func (a project) keyOf(name string) string {
	a.t.Helper()
	return a.Column(a.token, a.path, testapi.PurchasesSet, name)["key"].(string)
}

// requires makes the column called name of set required of every entry, or no longer.
func (a project) requires(set, name string, required bool) {
	a.t.Helper()
	column := a.Column(a.token, a.path, set, name)
	a.asked("PUT", strings.TrimPrefix(a.columns(set), a.path)+"/"+column["id"].(string), map[string]any{"name": name, "isRequired": required, "showInReports": true})
}

// removesColumn removes the column called name of set, with its values.
func (a project) removesColumn(set, name string) {
	a.t.Helper()
	a.asked("DELETE", strings.TrimPrefix(a.columns(set), a.path)+"/"+a.Column(a.token, a.path, set, name)["id"].(string), map[string]any{})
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

// redix-api #193 R7, D2, BR-21, AC-41.2: the question before removing a column names how many tables use its set and how many of their entries hold a
// value of it; removing it takes the column away and its value off each of those entries, of every item using the set, each with a History line
// keeping the value as it was, and leaves the other columns' values; the date and the amount are never removed, and a removed column is not found.
func TestR193_R7_D2_RemovingAColumnTakesItsValuesOffTheEntriesOfEveryItemUsingItsSet(t *testing.T) {
	a := approved(t, started)
	sizeID, size := a.column("المقاس")
	_, color := a.column("اللون")
	first := a.holding(size, "12")
	other := a
	other.item, other.table = a.itemOf(structure.Expenses)
	second := other.holding(size, "12")
	a.holding(color, "أحمر")
	path := a.columns(testapi.PurchasesSet) + "/" + sizeID
	if code, answer := a.AskEachCallFailing("GET", path+"/use", ``, a.token); code != 200 || testapi.Field(answer, "entries") != 2.0 ||
		testapi.Field(answer, "tables").(float64) < 2 {
		t.Errorf("its use: %d %v", code, answer)
	}
	if code, answer := a.AskEachCallFailing("DELETE", path, ``, a.token); code != 200 {
		t.Fatalf("remove: %d %v", code, answer)
	}
	for _, entry := range []string{first, second} {
		if got := a.valuesOf(entry); got != `{}` {
			t.Errorf("the entry still keeps %s", got)
		}
		if got := a.Count(`SELECT count(*) FROM history WHERE table_name = 'Entries' AND record_id = ? AND action = 'Update' AND before LIKE '%12%'`, entry); got != 1 {
			t.Errorf("History lines keeping the value: %d", got)
		}
	}
	if got := a.Count("SELECT count(*) FROM set_columns WHERE id = ?", sizeID); got != 0 {
		t.Error("the column is still there")
	}
	if got := a.Count(`SELECT count(*) FROM entries WHERE column_values LIKE '%أحمر%'`); got != 1 {
		t.Error("another column's value went too")
	}
	for method, route := range map[string]string{"GET": path + "/use", "DELETE": path} {
		a.refused(method, route, ``, a.token, 404, "")
	}
	for _, fixed := range []string{"التاريخ", "التكلفة"} {
		a.refused("DELETE", a.columns(testapi.PurchasesSet)+"/"+a.Column(a.token, a.path, testapi.PurchasesSet, fixed)["id"].(string), ``, a.token, 409, "fixedColumn")
	}
}

// redix-api #193 D2: removing a column an entry keeps in its own place - its account, its supplier, its file - stops asking it and printing it, and
// leaves it on the entries that hold it.
func TestR193_D2_WhatAnEntryKeepsInItsOwnPlaceStaysOnItWhenItsColumnIsRemoved(t *testing.T) {
	a := approved(t, started)
	entry := a.bought(115, nil)
	column := a.columns(testapi.PurchasesSet) + "/" + a.Column(a.token, a.path, testapi.PurchasesSet, "المورد")["id"].(string)
	if code, answer := a.AskEachCallFailing("GET", column+"/use", ``, a.token); code != 200 || testapi.Field(answer, "entries") != 1.0 {
		t.Errorf("its use: %d %v", code, answer)
	}
	a.removesColumn(testapi.PurchasesSet, "المورد")
	if got := a.Count("SELECT count(*) FROM entry_suppliers WHERE entry_id = ?", entry); got != 1 {
		t.Errorf("the entry's suppliers: %d", got)
	}
	if row := a.Workbook(a.path+"/reports/items/"+a.item+"/xlsx", a.token).Row("التسليح", 2); slices.Contains(row, "المورد") {
		t.Errorf("the report still prints it: %q", row)
	}
	a.refusesExpense(a.token, false, map[string]any{"supplierId": a.suppliedBy("مؤسسة الواحة", a.token)}, "unknownColumn")
}

// redix-api #193 R8: the account is a column like any other: a set without it records expenses that touch no account, and one whose account is not
// required sends them without it; while required, sending names it.
func TestR193_R8_TheAccountIsOptionalLikeAnyOtherColumn(t *testing.T) {
	a := approved(t, started)
	none := map[string]any{"accountId": uuid.Nil}
	a.refused("POST", a.path+"/entries", a.expense(uuid.NewString(), 100, true, none), a.token, 400, "requiredColumnMissing")
	a.requires(testapi.PurchasesSet, "الحساب", false)
	entry := uuid.NewString()
	if code, answer := a.AskEachCallFailing("POST", a.path+"/entries", a.expense(entry, 100, true, none), a.token); code != 201 {
		t.Fatalf("with no account: %d %v", code, answer)
	}
	a.approve(entry)
	if got := a.balances()[a.account]; got != 0.0 {
		t.Errorf("the account's balance: %v", got)
	}
	if got := testapi.Field(a.summary(a.token), "expenses"); got != 100.0 {
		t.Errorf("the expenses: %v", got)
	}
	a.removesColumn(testapi.PurchasesSet, "الحساب")
	a.refused("POST", a.path+"/entries", a.expense(uuid.NewString(), 100, false, nil), a.token, 400, "unknownColumn")
	if code, answer := a.Ask("POST", a.path+"/entries", a.expense(uuid.NewString(), 100, true, none), a.token); code != 201 {
		t.Errorf("a set without the account: %d %v", code, answer)
	}
}
