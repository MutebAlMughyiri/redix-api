// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// project is an approved project, its manager signed in at the moment the test stands at, who may record an expense on an item of its own, through a bank account and a payment method.
type project struct {
	*testapi.API
	t                            *testing.T
	token, admin, path           string
	item, table, account, method string
}

func approved(t *testing.T, at time.Time) project {
	a := project{API: testapi.New(t), t: t}
	a.Clock.Set(at)
	_, a.token = a.Person("x")
	a.admin = a.Admin()
	return a.another()
}

// another is a new project of the same manager in the same database, approved, with its bank account «حساب المؤسسة», an item of purchases and
// a payment method paying from the account.
func (a project) another() project {
	a.t.Helper()
	_, answer := a.Ask("POST", "/projects", `{"name":"مشروع A","startDate":"2026-11-01","units":[]}`, a.token)
	id := testapi.Field(answer, "id").(string)
	a.path = "/projects/" + id
	a.Ask("POST", a.path+"/approve", ``, a.admin)
	a.ImportTables(a.token, a.path)
	a.Ask("POST", a.path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, a.token)
	_, category := a.Ask("POST", a.path+"/categories", `{"name":"الحديد","isRevenue":false}`, a.token)
	a.item = a.itemIn(testapi.Field(category, "id").(string), "التسليح", "expenses")
	read := a.Database.Read
	if err := read.QueryRow("SELECT id FROM item_tables WHERE item_id = ?", a.item).Scan(&a.table); err != nil {
		a.t.Fatal(err)
	}
	if err := read.QueryRow("SELECT id FROM accounts WHERE project_id = ?", id).Scan(&a.account); err != nil {
		a.t.Fatal(err)
	}
	if code, answer := a.Ask("POST", a.path+"/payment-methods", `{"name":"شبكة","accountIds":["`+a.account+`"]}`, a.token); code >= 300 {
		a.t.Fatalf("payment method: %d %v", code, answer)
	}
	if err := read.QueryRow("SELECT id FROM payment_methods WHERE project_id = ?", id).Scan(&a.method); err != nil {
		a.t.Fatal(err)
	}
	return a
}

// itemIn adds an item called name of itemType to the category categoryID, standing alone for ""; its id.
func (a project) itemIn(categoryID, name, itemType string) string {
	a.t.Helper()
	code, item := a.NewItem(a.token, a.path, categoryID, name, itemType)
	if code != 201 {
		a.t.Fatalf("item %s: %d %v", name, code, item)
	}
	return testapi.Field(item, "id").(string)
}
