// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"encoding/json"
	"strings"
	"testing"
)

// keptReport is a report as periodic_reports keeps it, some of its kinds written as numbers - an account type, what a column holds, a choice's sign, which nothing reads any more (redix-api #193 R49) - and its figures in the scales they were computed with.
const keptReport = `{"projectName":"p","number":2,"issuedAt":"2026-11-16T13:32:44.03815Z","previousExpenses":100.0000,"expenses":140.0000,` +
	`"surplus":-140.0000,` +
	`"categories":[{"id":"01a1e48f-2bd8-71de-8fdf-642e5c13804e","name":"c","total":140.0000,"items":[{"id":"01a1e48f-2bd8-7228-8e25-1d181a1e4551","name":"i","total":140.0000,"type":"expenses"}],"standsAlone":false}],` +
	`"accounts":[{"name":"a","type":1,"balance":12.50}],"accountsTotal":12.50,"reconciliationDifference":152.5000,"pendingCount":0,"pendingAmount":0,` +
	`"items":[{"itemId":"01a1e48f-2bd8-7228-8e25-1d181a1e4551","itemName":"i","categoryName":"c","total":140.0000,"tables":[{"id":"01a1e48f-2bd8-7fbd-bba2-546c9a823b82",` +
	`"kind":"table","name":"i","columns":[{"name":"t","holds":4,"isRequired":false,"choices":[{"name":"r","sign":2}]}],"amountName":"n","rows":[{"entryId":"01a1e48f-2cba-7804-a3d3-861cc3963894","date":"2026-11-16","amount":100.0000,"isOutsideContract":false,` +
	`"values":["x"],"isNew":false,"number":1}],"total":140.0000,"value":0.0000,"isOpenValue":false,"paid":0,"remaining":0,"isOverrun":false}],` +
	`"showsTablePercentages":false,"type":"expenses"}],` +
	`"revenueCategories":[],"pendingRevenueCount":0,"pendingRevenueAmount":0,"expensesDifference":40.0000,"revenue":0}`

func TestBR26_R193_R4_AKeptReportIsAnsweredAsItWasIssuedWithItsOwnCopyOfItsColumns(t *testing.T) {
	var report Snapshot
	if err := json.Unmarshal([]byte(keptReport), &report); err != nil {
		t.Fatal(err)
	}
	answered, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	named := strings.NewReplacer(`"type":1`, `"type":"cashCustody"`, `"holds":4`, `"holds":"list"`, `,"sign":2`, ``).Replace(keptReport)
	if string(answered) != named {
		t.Errorf("the kept report was answered as\n%s\nwant\n%s", answered, named)
	}
}
