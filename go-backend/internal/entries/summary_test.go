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

// AC-34.1: an expense waiting for approval counts among the pending alone; approved, it shows at once in the expenses, the surplus and its
// category.
func TestAC34_1_AnApprovalShowsAtOnceInTheSurplusThePendingAndTheCategories(t *testing.T) {
	a := approved(t, started)
	expense := a.sent(a.item, a.table, 300)
	waiting := a.summary(a.token)
	if testapi.Field(waiting, "expenses") != 0.0 || testapi.Field(testapi.Field(waiting, "waiting"), "expensesCount") != 1.0 ||
		testapi.Field(testapi.Field(waiting, "waiting"), "expensesAmount") != 300.0 || categoryTotal(waiting, "الحديد") != 0.0 {
		t.Errorf("waiting for approval: %v", waiting)
	}
	a.approve(expense)
	approved := a.summary(a.token)
	if testapi.Field(approved, "expenses") != 300.0 || testapi.Field(approved, "surplus") != -300.0 ||
		testapi.Field(testapi.Field(approved, "waiting"), "expensesCount") != 0.0 || categoryTotal(approved, "الحديد") != 300.0 {
		t.Errorf("approved: %v", approved)
	}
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

// UC-063: completion is the approved expenses as a percentage of the approved revenue; whoever reads the project sees it and the cost, and no
// route takes a completion typed by hand.
func TestUC063_CompletionIsExpensesAsAPercentageOfRevenueEveryoneSeesItAndNobodyTypesIt(t *testing.T) {
	a := approved(t, started)
	sale, table := a.sale()
	a.approve(a.sent(sale, table, 1000), a.sent(a.item, a.table, 250))
	_, reader := a.member("C", "ReadProject")
	summary := a.summary(reader)
	if testapi.Field(summary, "completionPercent") != 25.0 || testapi.Field(summary, "expenses") != 250.0 || testapi.Field(summary, "revenue") != 1000.0 {
		t.Errorf("whoever reads the project: %v", summary)
	}
	if code, _ := a.Ask("POST", a.path+"/completion", `{"percent":50}`, a.token); code != 404 {
		t.Errorf("a completion typed by hand: %d", code)
	}
}

// AC-30.1, FR-30: an item's report holds its purchases and its payments, a table per subgroup and each contract, adding up to its total.
func TestAC30_1_AnItemsSubgroupsAndContractPaymentsAddUpToItsTotal(t *testing.T) {
	a := approved(t, started)
	_, supplier := a.Ask("POST", a.path+"/suppliers", `{"name":"شركة النخيل"}`, a.token)
	a.Ask("PUT", a.path+"/items/"+a.item+"/type", `{"type":"both"}`, a.token)
	if code, answer := a.Ask("POST", a.path+"/contracts", `{"supplierId":"`+testapi.Field(supplier, "id").(string)+`","itemId":"`+a.item+`","value":1000,"isOpenValue":false}`,
		a.token); code >= 300 {
		t.Fatalf("the contract: %d %v", code, answer)
	}
	var contract string
	if err := a.Database.Read.QueryRow("SELECT id FROM contracts").Scan(&contract); err != nil {
		t.Fatal(err)
	}
	a.approve(a.sent(a.item, a.table, 115), a.sent(a.item, a.table, 50), a.sent(a.item, contract, 300))
	code, report := a.Ask("GET", a.path+"/reports/items/"+a.item, ``, a.token)
	if code != 200 || testapi.Field(report, "total") != 465.0 {
		t.Fatalf("the item's report: %d %v", code, report)
	}
	subgroups, contracts := testapi.Field(report, "subgroups").([]any), testapi.Field(report, "contracts").([]any)
	if len(subgroups) != 1 || testapi.Field(subgroups[0], "total") != 165.0 || len(contracts) != 1 || testapi.Field(contracts[0], "paymentsTotal") != 300.0 ||
		testapi.Field(contracts[0], "remaining") != 700.0 {
		t.Errorf("its tables and contract: %v %v", subgroups, contracts)
	}
}

// BR-33: an item of another project is not found through this project's report.
func TestBR33_AnItemOfAnotherProjectIsNotFound(t *testing.T) {
	a := approved(t, started)
	other := approved(t, started)
	if code, _ := a.Ask("GET", a.path+"/reports/items/"+other.item, ``, a.token); code != 404 {
		t.Errorf("another project's item: %d", code)
	}
}

// FR-41, findings row 60: a column of the item's own that shows in reports prints in its table with the value each entry holds.
func TestFR41_AnItemsOwnColumnsPrintWhenTheyShowInReports(t *testing.T) {
	a := approved(t, started)
	_, key := a.column("اللون")
	id := uuid.Must(uuid.NewV7()).String()
	sent, _ := json.Marshal(map[string]any{"id": id, "itemId": a.item, "tableId": a.table, "date": "2026-11-16", "amount": 50, "accountId": a.account,
		"paymentMethodId": a.method, "description": "", "columnValues": map[string]string{key: "أبيض"}, "submit": true})
	if code, answer := a.Ask("POST", a.path+"/entries", string(sent), a.token); code != 201 {
		t.Fatalf("entry: %d %v", code, answer)
	}
	a.approve(id)
	_, report := a.Ask("GET", a.path+"/reports/items/"+a.item, ``, a.token)
	table := testapi.Field(report, "subgroups").([]any)[0]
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
