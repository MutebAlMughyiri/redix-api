// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// changed asks for method on path with body, each call of the database failing in turn, and wants 200.
func (a project) changed(method, path, body string) {
	a.t.Helper()
	if code, answer := a.AskEachCallFailing(method, a.path+path, body, a.token); code != 200 {
		a.t.Fatalf("%s %s %s: %d %v", method, path, body, code, answer)
	}
}

// tablesOf is item's tables as token's holder reads them, in their order: each its kind, its name and how many approved entries it holds; and their ids.
func (a project) tablesOf(item, token string) (tables, ids []string) {
	a.t.Helper()
	code, answer := a.AskEachCallFailing("GET", a.path+"/items/"+item+"/tables", ``, token)
	if code != 200 {
		a.t.Fatalf("the tables: %d %v", code, answer)
	}
	for _, table := range answer.([]any) {
		tables = append(tables, fmt.Sprint(testapi.Field(table, "kind"), " ", testapi.Field(table, "name"), " ", testapi.Field(table, "count")))
		ids = append(ids, testapi.Field(table, "id").(string))
	}
	return tables, ids
}

// groupOf adds a group called name to the item; its id.
func (a project) groupOf(name string) string {
	a.t.Helper()
	a.changed("POST", "/items/"+a.item+"/subgroups", `{"name":"`+name+`"}`)
	var group string
	if err := a.Database.Read.QueryRow("SELECT id FROM subgroups WHERE item_id = ? AND name = ?", a.item, name).Scan(&group); err != nil {
		a.t.Fatal(err)
	}
	return group
}

// order is the request that puts ids in their order.
func order(ids []string) string { return `{"ids":["` + strings.Join(ids, `","`) + `"]}` }

// AC-46.8, UC-012 R10, R7: an item lists its general table, named after it, each group and each contract, with what each holds approved, a new one last,
// and one order puts them all; an expense is offered them in that order, a disabled contract left out, and a disabled item or category, or an item with
// no table, not at all.
func TestAC46_8_R10_R7_AnItemsTablesAreOneOrderedListAndAnExpenseIsOfferedTheActiveOnes(t *testing.T) {
	a := approved(t, started)
	contract, group, ended := a.contractOf("مؤسسة الإتقان", 34000), a.groupOf("مواد"), a.contractOf("شركة النخيل", 5000)
	a.approve(a.sent(a.item, group, 70))
	tables, ids := a.tablesOf(a.item, a.token)
	if !slices.Equal(tables, []string{"general التسليح 0", "contract مؤسسة الإتقان 0", "subgroup مواد 1", "contract شركة النخيل 0"}) {
		t.Errorf("its tables: %q", tables)
	}
	route := "/items/" + a.item + "/tables/reorder"
	for _, wrong := range [][]string{ids[1:], append(slices.Clone(ids), ids[0]), append(slices.Clone(ids[1:]), uuid.NewString())} {
		a.refused("POST", a.path+route, order(wrong), a.token, 400, "invalidOrder")
	}
	a.changed("POST", route, order([]string{ended, group, contract, a.table}))
	if _, ids = a.tablesOf(a.item, a.token); !slices.Equal(ids, []string{ended, group, contract, a.table}) {
		t.Errorf("put in order: %q", ids)
	}
	a.Ask("POST", a.path+"/contracts/"+ended+"/disable", ``, a.token)
	offered := func() []string {
		return slices.DeleteFunc(a.tablesOffered(a.token), func(id string) bool { return !slices.Contains(ids, id) })
	}
	if got := offered(); !slices.Equal(got, []string{group, contract, a.table}) {
		t.Errorf("offered: %q", got)
	}
	_, answer := a.Ask("GET", a.path+"/entry-tables", ``, a.token)
	for _, category := range answer.([]any) {
		if slices.Contains(names(testapi.Field(category, "items")), any("دفعات العظم")) {
			t.Error("an item of contractor payments with no contract is offered")
		}
	}
	var category string
	if err := a.Database.Read.QueryRow("SELECT category_id FROM items WHERE id = ?", a.item).Scan(&category); err != nil {
		t.Fatal(err)
	}
	for _, disabled := range []string{"/items/" + a.item, "/categories/" + category} {
		a.Ask("POST", a.path+disabled+"/disable", ``, a.token)
		if got := offered(); len(got) != 0 {
			t.Errorf("%s disabled: %q", disabled, got)
		}
		a.Ask("POST", a.path+disabled+"/enable", ``, a.token)
	}
	another := a.another()
	a.refused("GET", another.path+"/items/"+a.item+"/tables", ``, a.token, 404, "")
}

// UC-012: an item with an entry, or that a contract names, keeps its type, or what is kept on it would be refused, but one of purchases or of contractor
// payments may become both; a group an expense or revenue is kept on is not removed.
func TestUC012_WhatIsKeptOnAnItemOrAGroupHoldsItsTypeAndTheGroup(t *testing.T) {
	a := approved(t, started)
	group := a.groupOf("مواد")
	a.sent(a.item, group, 70)
	typed := "/items/" + a.item + "/type"
	a.refused("PUT", a.path+typed, `{"type":"contractorPayments"}`, a.token, 409, "itemHasEntries")
	a.changed("PUT", typed, `{"type":"both"}`)
	a.refused("DELETE", a.path+"/items/"+a.item+"/subgroups/"+group, ``, a.token, 409, "subgroupInUse")
	_, rentals := a.Ask("POST", a.path+"/categories", `{"name":"إيجارات"}`, a.token)
	items := a.path + "/categories/" + testapi.Field(rentals, "id").(string) + "/items"
	_, rental := a.Ask("POST", items, `{"name":"إيجار المعدات","type":"both"}`, a.token)
	revenue := a
	revenue.item = testapi.Field(rental, "id").(string)
	rent := revenue.groupOf("إيجار")
	revenue.changed("PUT", "/items/"+revenue.item+"/type", `{"type":"otherRevenue"}`)
	a.revenue(revenue.item, rent, 70, "")
	a.refused("DELETE", a.path+"/items/"+revenue.item+"/subgroups/"+rent, ``, a.token, 409, "subgroupInUse")
	_, contracted := a.Ask("POST", items, `{"name":"دفعات","type":"contractorPayments"}`, a.token)
	paid := a
	paid.item = testapi.Field(contracted, "id").(string)
	paid.contractOf("مؤسسة الإتقان", 34000)
	a.refused("PUT", a.path+"/items/"+paid.item+"/type", `{"type":"purchases"}`, a.token, 409, "itemHasContract")
	a.refused("PUT", a.path+"/items/"+paid.item+"/type", `{"type":"contractorPayments"}`, a.token, 409, "itemHasContract")
}

// redix-api #109, #101 R3, R5, R13, #184: a partner is a table of رأس المال, last among its tables, which are put in order as any item's and offered in it
// to whoever moves money; رأس المال stays itself while partners are its tables, takes no revenue, and its tables are shown to each reader as they are
// ticked.
func TestR109_R101_R184_PartnersAreTheTablesOfRasAlMalInTheirOrderForWhoeverTheyAreTickedFor(t *testing.T) {
	a := approved(t, started)
	capital := a.capitalItem()
	first, second := a.partnerNamed("B", ""), a.partnerNamed("ريم", "")
	if tables, ids := a.tablesOf(capital, a.token); !slices.Equal(tables, []string{"partner B 0", "partner ريم 0"}) || !slices.Equal(ids, []string{first, second}) {
		t.Errorf("its tables: %q", tables)
	}
	a.refused("PUT", a.path+"/items/"+capital+"/type", `{"type":"otherRevenue"}`, a.token, 409, "itemHasPartners")
	a.changed("POST", "/items/"+capital+"/tables/reorder", order([]string{second, first}))
	offered := slices.DeleteFunc(a.tablesOffered(a.token), func(id string) bool { return id != first && id != second })
	if !slices.Equal(offered, []string{second, first}) {
		t.Errorf("offered: %q", offered)
	}
	general := a.itemGroup(capital)
	a.refused("POST", a.path+"/entries", a.entryBody(uuid.NewString(), capital, general, 100, true, nil), a.token, 400, "unknownTable")
	if _, sale := a.itemOf(structure.Sale); !slices.Contains(a.tablesOffered(a.token), sale) || slices.Contains(a.tablesOffered(a.token), general) {
		t.Error("revenue goes into every revenue item but رأس المال")
	}
	readerID, reader := a.member("C", "ReadProject", "SeeReports")
	a.Ask("POST", a.path+"/users/"+readerID.String()+"/tables", `{"seen":false,"tableIds":["`+first+`"]}`, a.token)
	if _, ids := a.tablesOf(capital, reader); !slices.Equal(ids, []string{second}) {
		t.Errorf("a reader ticked for the second alone: %q", ids)
	}
}

// itemGroup is item's general group.
func (a project) itemGroup(item string) string {
	a.t.Helper()
	var group string
	if err := a.Database.Read.QueryRow("SELECT id FROM subgroups WHERE item_id = ?", item).Scan(&group); err != nil {
		a.t.Fatal(err)
	}
	return group
}
