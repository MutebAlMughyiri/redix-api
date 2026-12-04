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

// listed is each entry the list at query answers token, as its number and kind, in the list's order.
func (a project) listed(query, token string) []string {
	a.t.Helper()
	var shown []string
	for _, line := range a.lines(a.path+"/entries"+query, token) {
		number, _ := json.Marshal(line["number"])
		shown = append(shown, string(number)+" "+line["kind"].(string))
	}
	return shown
}

// redix-app #104: the entries list gives only what the search keeps - the kinds asked for, the text an entry holds -, newest first, a page of
// take at a time.
func TestApp104_TheListGivesOnlyWhatTheSearchKeepsTheNewestFirstAPageAtATime(t *testing.T) {
	a := approved(t, started)
	saleItem, saleTable := a.sale()
	a.sent(saleItem, saleTable, 100)
	a.sent(saleItem, saleTable, 200)
	for _, amount := range []int{300, 400, 500} {
		a.sent(a.item, a.table, amount)
	}
	for query, want := range map[string][]string{
		"": {"5 purchase", "4 purchase", "3 purchase", "2 revenue", "1 revenue"},
		"?kinds=purchase&kinds=contractorPayment&take=2": {"5 purchase", "4 purchase"},
		"?text=200": {"2 revenue"},
	} {
		if got := a.listed(query, a.token); !slices.Equal(got, want) {
			t.Errorf("%q lists %v, want %v", query, got, want)
		}
	}
}

// redix-app #104: where entries stand, whose they are and their period are read from the query, for whoever reads the project and sees its
// reports.
func TestApp104_WhereEntriesStandWhoseTheyAreAndTheirPeriodAreReadFromTheQuery(t *testing.T) {
	a := approved(t, started)
	saleItem, saleTable := a.sale()
	approvedRevenue := a.sent(saleItem, saleTable, 100)
	if code, answer := a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+approvedRevenue+`"]}`, a.token); code != 200 {
		t.Fatalf("approving: %d %v", code, answer)
	}
	a.sent(a.item, a.table, 300)
	_, reader := a.member("B", "ReadProject", "SeeReports")
	today, tomorrow := a.Clock.Now().Format("2006-01-02"), a.Clock.Now().AddDate(0, 0, 1).Format("2006-01-02")
	for query, want := range map[string][]string{
		"":                                {"2 purchase", "1 revenue"},
		"?statuses=pendingApproval":       {"2 purchase"},
		"?from=" + today + "&to=" + today: {"2 purchase", "1 revenue"},
		"?from=" + tomorrow:               nil,
		"?mine=true":                      nil,
	} {
		if got := a.listed(query, reader); !slices.Equal(got, want) {
			t.Errorf("%q lists %v, want %v", query, got, want)
		}
	}
}

// Findings row 337 (the owner, 24 Nov 2026): the count under the filters is the entries the search keeps of those the caller sees, and those
// they see, the same search the list reads.
func TestR337_TheCountIsWhatTheSearchKeepsOfWhatTheCallerSees(t *testing.T) {
	a := approved(t, started)
	saleItem, saleTable := a.sale()
	a.sent(saleItem, saleTable, 100)
	a.sent(a.item, a.table, 300)
	_, reader := a.member("B", "ReadProject")
	for query, want := range map[string]string{
		"":                         `{"seen":2,"shown":2}`,
		"?kinds=revenue":           `{"seen":2,"shown":1}`,
		"?statuses=approved":       `{"seen":2,"shown":0}`,
		"?mine=true":               `{"seen":2,"shown":0}`,
		"?kinds=purchase&text=300": `{"seen":2,"shown":1}`,
	} {
		code, answer := a.Ask("GET", a.path+"/entries/count"+query, "", reader)
		if got, _ := json.Marshal(answer); code != 200 || string(got) != want {
			t.Errorf("%q counts %d %s, want %s", query, code, got, want)
		}
	}
}

// Findings row 398 (the owner, 24 Nov 2026): each row says why its caller may not change it now, the code a change would be refused with, and
// nothing while they may - one's own entry waiting for a decision waits, someone else's is not theirs, an approved one is approved, a kind the
// caller may not record is not offered, and a finished project refuses every change; whoever manages any entry changes a waiting one.
func TestR398_ARowSaysWhyItsCallerMayNotChangeIt(t *testing.T) {
	a := approved(t, started)
	_, recorder := a.member("B", "ReadProject", "RecordEntries", "ChargeAnyAccount")
	byRecorder := a
	byRecorder.token = recorder
	own := byRecorder.sent(a.item, a.table, 100)
	others := a.sent(a.item, a.table, 200)
	refusals := func(token string) map[string]any {
		refused := map[string]any{}
		for _, row := range a.lines(a.path+"/entries", token) {
			refused[row["id"].(string)] = row["changeRefusal"]
		}
		return refused
	}
	if got := refusals(recorder); got[own] != "entryWaitingForDecision" || got[others] != "notYourEntry" {
		t.Errorf("the recorder's: %v", got)
	}
	if got := refusals(a.token); got[own] != "" || got[others] != "" {
		t.Errorf("the manager's, who manages any entry: %v", got)
	}
	_, handler := a.member("C", "ReadProject", "ManageAnyEntry")
	if got := refusals(handler); got[own] != "unknownTable" {
		t.Errorf("whoever manages any entry but records none: %v", got)
	}
	if code, answer := a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+others+`"]}`, a.token); code != 200 {
		t.Fatalf("approving: %d %v", code, answer)
	}
	if got := refusals(a.token); got[others] != "entryApproved" {
		t.Errorf("an approved one: %v", got)
	}
	a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+own+`"]}`, a.token)
	if code, answer := a.Ask("POST", a.path+"/close", ``, a.token); code != 200 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	if got := refusals(a.token); got[own] != "projectFinished" {
		t.Errorf("in a finished project: %v", got)
	}
}

// Findings row 348: approving an entry approves the supplier it names while that supplier waits (AC-44.1, BR-30), found from the entry's own rows rather
// than every waiting entry's facts.
func TestAC44_1_R348_ApprovingAPurchaseApprovesTheWaitingSupplierItNames(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("B", "ReadProject", "RecordEntries", "ChargeAnyAccount", "AddSupplier")
	if code, answer := a.Ask("POST", a.path+"/suppliers", `{"name":"مورد ميداني"}`, field); code >= 300 {
		t.Fatalf("the supplier: %d %v", code, answer)
	}
	var supplier string
	var status int
	if err := a.Database.Read.QueryRow(`SELECT id, status FROM suppliers WHERE name = 'مورد ميداني'`).Scan(&supplier, &status); err != nil || status != 1 {
		t.Fatalf("the field's supplier: %v, status %d, want waiting", err, status)
	}
	body, _ := json.Marshal(map[string]any{"id": uuid.Must(uuid.NewV7()), "itemId": a.item, "tableId": a.table, "date": a.Clock.Now().Format("2006-01-02"),
		"movement": "plus", "amount": 120, "accountId": a.account, "paymentMethodId": a.method, "supplierId": supplier, "description": "", "columnValues": map[string]string{}, "submit": true})
	code, answer := a.Ask("POST", a.path+"/entries", string(body), field)
	if code != 201 {
		t.Fatalf("the purchase: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", a.path+"/entries/approve", `{"entryIds":["`+testapi.Field(answer, "id").(string)+`"]}`, a.token); code != 200 {
		t.Fatalf("approving: %d %v", code, answer)
	}
	if err := a.Database.Read.QueryRow(`SELECT status FROM suppliers WHERE id = ?`, supplier).Scan(&status); err != nil || status != 0 {
		t.Errorf("the supplier once its purchase is approved: %v, status %d, want approved", err, status)
	}
}
