// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package testapi

import (
	_ "embed"
	"net/http"
	"strings"
)

// tables is the project file the tests' projects import (redix-api #193 R13): three column sets, one list, and main categories of both sides with
// items of every type but the capital, which a new project has (R12).
//
//go:embed tables.json
var tables []byte

// The column sets of a project the tests record in: of purchases, of a contract's payments and of revenue.
const (
	PurchasesSet = "أعمدة المشتريات"
	PaymentsSet  = "أعمدة العقود"
	RevenueSet   = "أعمدة الإيرادات"
)

// ApprovedProject is a project a new manager started and a new admin approved, holding the tables of tables.json: the manager's token and the
// project's path.
func (a *API) ApprovedProject() (token, path string) {
	a.t.Helper()
	token, path = a.NewProject()
	a.ImportTables(token, path)
	return token, path
}

// NewProject is a project a new manager started and a new admin approved, holding what every new one does (R12): the manager's token and the
// project's path.
func (a *API) NewProject() (token, path string) {
	a.t.Helper()
	_, token = a.Person("x")
	code, answer := a.Ask("POST", "/projects", `{"name":"مشروع A","startDate":"2026-11-01","units":[]}`, token)
	if code != http.StatusCreated {
		a.t.Fatalf("start: %d %v", code, answer)
	}
	path = "/projects/" + Field(answer, "id").(string)
	if code, _ := a.Ask("POST", path+"/approve", ``, a.Admin()); code != http.StatusOK {
		a.t.Fatalf("approve: %d", code)
	}
	return token, path
}

// ImportTables imports tables.json into the project at path, as the holder of token.
func (a *API) ImportTables(token, path string) {
	a.t.Helper()
	if code, answer := a.AskWithFile(path+"/project-file", "tables.json", tables, token, nil); code != http.StatusOK {
		a.t.Fatalf("import the tables: %d %v", code, answer)
	}
}

// named is the row called name of the list GET path answers; nil for none.
func (a *API) named(token, path, name string) any {
	a.t.Helper()
	code, answer := a.Ask("GET", path, ``, token)
	rows, _ := answer.([]any)
	if code != http.StatusOK {
		a.t.Fatalf("%s: %d %v", path, code, answer)
	}
	for _, row := range rows {
		if Field(row, "name") == name {
			return row
		}
	}
	return nil
}

// SetID is the id of the column set called name of the project at path.
func (a *API) SetID(token, path, name string) string {
	a.t.Helper()
	set := a.named(token, path+"/column-sets", name)
	if set == nil {
		a.t.Fatalf("%s holds no column set %s", path, name)
	}
	return Field(set, "id").(string)
}

// Column is the column called name of the column set called set, of the project at path.
func (a *API) Column(token, path, set, name string) map[string]any {
	a.t.Helper()
	column := a.named(token, path+"/column-sets/"+a.SetID(token, path, set)+"/columns", name)
	if column == nil {
		a.t.Fatalf("the column set %s holds no column %s", set, name)
	}
	return column.(map[string]any)
}

// NewItem adds the item called name, of itemType, to categoryID - standing alone for "" - with the column sets of tables.json its type needs, as the
// holder of token: the answer's status and the item.
func (a *API) NewItem(token, path, categoryID, name, itemType string) (int, any) {
	a.t.Helper()
	set := PurchasesSet
	if strings.Contains(" sale vatRefund otherRevenue capital ", " "+itemType+" ") {
		set = RevenueSet
	}
	body := `{"name":"` + name + `","type":"` + itemType + `","setId":"` + a.SetID(token, path, set) + `","contractsSetId":"` + a.SetID(token, path, PaymentsSet) + `"`
	if categoryID != "" {
		body += `,"categoryId":"` + categoryID + `"`
	}
	return a.Ask("POST", path+"/items", body+`}`, token)
}
