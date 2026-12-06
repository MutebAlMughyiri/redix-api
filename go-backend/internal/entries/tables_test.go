// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// refused asks for method on path with body as token's holder, and fails the test unless it answers code and, when said is not "", the refusal said.
func (a project) refused(method, path, body, token string, code int, said string) {
	a.t.Helper()
	got, answer := a.Ask(method, path, body, token)
	if got != code || said != "" && testapi.Field(answer, "code") != said {
		a.t.Errorf("%s %s %s: %d %v, want %d %s", method, path, body, got, answer, code, said)
	}
}

// names is the name of each row of rows.
func names(rows any) []any {
	var named []any
	for _, row := range rows.([]any) {
		named = append(named, testapi.Field(row, "name"))
	}
	return named
}

// tableNamed adds a table called name to the item, asking the purchases' set; its id.
func (a project) tableNamed(name string) string {
	a.t.Helper()
	code, answer := a.Ask("POST", a.path+"/items/"+a.item+"/tables", `{"name":"`+name+`","setId":"`+a.SetID(a.token, a.path, testapi.PurchasesSet)+`"}`, a.token)
	if code >= 300 {
		a.t.Fatalf("the table %s: %d %v", name, code, answer)
	}
	_, tables := a.Ask("GET", a.path+"/items/"+a.item+"/tables", ``, a.token)
	at := slices.IndexFunc(tables.([]any), func(table any) bool { return testapi.Field(table, "name") == name })
	return testapi.Field(tables.([]any)[at], "id").(string)
}
