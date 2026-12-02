// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// expense is the request of an expense id of amount on the item's table, sent for approval when submit, with what extra adds or changes.
func (a project) expense(id string, amount float64, submit bool, extra map[string]any) string {
	fields := map[string]any{"paymentMethodId": a.method}
	maps.Copy(fields, extra)
	return a.entryBody(id, a.item, a.table, amount, submit, fields)
}

// refusesExpense fails the test unless an expense with what extra adds, sent for approval when submit, is refused as token's holder with said.
func (a project) refusesExpense(token string, submit bool, extra map[string]any, said string) {
	a.t.Helper()
	a.refused("POST", a.path+"/entries", a.expense(uuid.NewString(), 6000, submit, extra), token, 400, said)
}

// suppliedBy adds a supplier called name as token's holder; its id.
func (a project) suppliedBy(name, token string) string {
	a.t.Helper()
	code, answer := a.Ask("POST", a.path+"/suppliers", `{"name":"`+name+`"}`, token)
	if code != 201 {
		a.t.Fatalf("the supplier: %d %v", code, answer)
	}
	return testapi.Field(answer, "id").(string)
}

// UC-022, D10, FR-21: an expense is a row of the ledger, with the id the phone made, holding its total on its one date and its description, the
// spaces cut off; kept as a draft it waits, created in the History, and sent it waits for approval, submitted in the History, by whoever recorded it.
func TestUC022_D10_FR21_AnExpenseIsItsTotalOnItsOneDateWithTheIdThePhoneMadeAndTheHistorySaysWho(t *testing.T) {
	a := approved(t, started)
	for _, sent := range []struct {
		submit         bool
		status, action string
	}{{false, "draft", "Create"}, {true, "pendingApproval", "Submit"}} {
		id := uuid.NewString()
		code, answer := a.AskEachCallFailing("POST", a.path+"/entries", a.expense(id, 6000, sent.submit, map[string]any{"description": " دفعة أولى "}), a.token)
		if code != 201 || testapi.Field(answer, "id") != id || testapi.Field(answer, "status") != sent.status || testapi.Field(answer, "amount") != 6000.0 {
			t.Errorf("%d %v", code, answer)
		}
		if got := a.Count("SELECT count(*) FROM entries WHERE id = ? AND entry_date = '2026-11-16' AND description = 'دفعة أولى'", id); got != 1 {
			t.Errorf("rows of the entry: %d", got)
		}
		if got := a.Count(`SELECT count(*) FROM history JOIN entries ON entries.id = history.record_id WHERE table_name = 'Entries' AND record_id = ? AND action = ?
			AND user_id = created_by_user_id AND json_extract(after, '$.Amount') = 6000`, id, sent.action); got != 1 {
			t.Errorf("%s lines with its total, by whoever recorded it: %d", sent.action, got)
		}
	}
}

// BR-01, FR-08, redix-api #129 R2, R5, D1: a purchase's total is the amount typed, or, left out, its unit price times its quantity, both kept with
// the entry as typed; a table without the unit price is refused one, and takes its amount.
func TestBR01_FR08_R129_R2_R5_D1_APurchasesTotalIsTheAmountTypedOrElseThePriceTimesTheQuantityBothKept(t *testing.T) {
	a := approved(t, started)
	for _, typed := range []struct {
		amount float64
		price  string
		total  float64
	}{{0, "230", 1150}, {1150, "999", 1150}} {
		id := uuid.NewString()
		body := a.expense(id, typed.amount, false, map[string]any{"description": " مواد لياسة ", "columnValues": map[string]string{"unitPrice": typed.price, "quantity": "5"}})
		if code, answer := a.Ask("POST", a.path+"/entries", body, a.token); code != 201 || testapi.Field(answer, "amount") != typed.total {
			t.Errorf("%v typed, %s by 5: %d %v", typed.amount, typed.price, code, answer)
		}
		if got := a.valuesOf(id); !strings.Contains(got, `"`+typed.price+`"`) || !strings.Contains(got, `"5"`) {
			t.Errorf("kept with the entry: %s", got)
		}
		if got := a.Count("SELECT count(*) FROM entries WHERE id = ? AND description = 'مواد لياسة'", id); got != 1 {
			t.Errorf("the description was not kept")
		}
	}
	var price string
	if err := a.Database.Read.QueryRow("SELECT id FROM item_columns WHERE item_id = ? AND key = 'unitPrice'", a.item).Scan(&price); err != nil {
		t.Fatal(err)
	}
	if code, answer := a.Ask("DELETE", a.path+"/items/"+a.item+"/columns/"+price, ``, a.token); code != 200 {
		t.Fatalf("deleting the unit price: %d %v", code, answer)
	}
	a.refusesExpense(a.token, false, map[string]any{"columnValues": map[string]string{"unitPrice": "230", "quantity": "5"}}, "unknownColumn")
	if code, answer := a.Ask("POST", a.path+"/entries", a.expense(uuid.NewString(), 900, false, map[string]any{"columnValues": map[string]string{"quantity": "5"}}),
		a.token); code != 201 || testapi.Field(answer, "amount") != 900.0 {
		t.Errorf("with its amount typed: %d %v", code, answer)
	}
}

// BR-19, FR-44, redix-api #129: the supplier is optional: a purchase with none holds no supplier row, and one naming a supplier of the register
// keeps it; a disabled one, another project's and one nobody registered are refused, and a waiting one is for whoever added it alone.
func TestBR19_FR44_R129_TheSupplierIsOptionalAndOfTheRegisterAndAWaitingOneIsItsAddersAlone(t *testing.T) {
	a := approved(t, started)
	_, field := a.member("B", fieldPermissions...)
	_, other := a.member("C", fieldPermissions...)
	named, waiting, disabled := a.suppliedBy("شركة النخيل", a.token), a.suppliedBy("مورد من الموقع", field), a.suppliedBy("مؤسسة الواحة", a.token)
	if code, answer := a.Ask("POST", a.path+"/suppliers/"+disabled+"/disable", ``, a.token); code != 200 {
		t.Fatalf("disabling: %d %v", code, answer)
	}
	for _, kept := range []struct {
		supplier any
		token    string
		rows     int
	}{{nil, a.token, 0}, {named, a.token, 1}, {waiting, field, 1}} {
		id, extra := uuid.NewString(), map[string]any{}
		if kept.supplier != nil {
			extra["supplierId"] = kept.supplier
		}
		if code, answer := a.AskEachCallFailing("POST", a.path+"/entries", a.expense(id, 6000, true, extra), kept.token); code != 201 {
			t.Errorf("with the supplier %v: %d %v", kept.supplier, code, answer)
		}
		if got := a.Count("SELECT count(*) FROM purchase_details WHERE entry_id = ?", id); got != kept.rows {
			t.Errorf("supplier rows: %d, want %d", got, kept.rows)
		}
	}
	a.refusesExpense(other, false, map[string]any{"supplierId": waiting}, "unknownSupplier")
	for _, supplier := range []string{uuid.NewString(), disabled, a.another().suppliedBy("شركة أخرى", a.token)} {
		a.refusesExpense(a.token, false, map[string]any{"supplierId": supplier}, "unknownSupplier")
	}
}

// Open question 4, BR-33: the field charges an account they are the custodian of and no other; whoever holds ChargeAnyAccount charges any active
// one, another's custody too; a disabled one and another project's are refused.
func TestOpenQuestion4_BR33_TheFieldChargesWhatTheyHoldAndFinanceAnyActiveAccountOfTheProject(t *testing.T) {
	a := approved(t, started)
	member, field := a.member("B", "ReadProject", "RecordEntries")
	if code, answer := a.Ask("POST", a.path+"/accounts", `{"name":"عهدة","type":"cashCustody","custodianId":"`+member.String()+`"}`, a.token); code != 200 {
		t.Fatalf("the custody: %d %v", code, answer)
	}
	custody := a.accountNamed("عهدة")
	if code, answer := a.Ask("PUT", a.path+"/payment-methods/"+a.method, `{"name":"شبكة","accountIds":["`+a.account+`","`+custody+`"]}`, a.token); code != 200 {
		t.Fatalf("the method: %d %v", code, answer)
	}
	_, someone := a.member("C", "ReadProject", "RecordEntries")
	a.refusesExpense(field, false, nil, "accountNotOffered")
	a.refusesExpense(someone, false, map[string]any{"accountId": custody}, "accountNotOffered")
	a.refusesExpense(a.token, false, map[string]any{"accountId": a.another().account}, "accountNotOffered")
	for _, token := range []string{field, a.token} {
		if code, answer := a.Ask("POST", a.path+"/entries", a.expense(uuid.NewString(), 6000, false, map[string]any{"accountId": custody}), token); code != 201 {
			t.Errorf("from the custody: %d %v", code, answer)
		}
	}
	if code, answer := a.Ask("POST", a.path+"/accounts/"+custody+"/disable", ``, a.token); code != 200 {
		t.Fatalf("disabling: %d %v", code, answer)
	}
	a.refusesExpense(a.token, false, map[string]any{"accountId": custody}, "accountNotOffered")
}

// UC-022, BR-12, NFR-04: what was typed is refused when it cannot be kept, saying why: a figure that is none, is nothing or has more than two
// decimals, a deduction with no reason, a column there is none of, too long a description, no id, and a day outside the project's, whose first day
// and today are taken.
func TestUC022_BR12_WhatWasTypedIsRefusedWhenItCannotBeKeptSayingWhy(t *testing.T) {
	a := approved(t, started)
	route := a.path + "/entries"
	a.refused("POST", route, a.expense(uuid.Nil.String(), 6000, false, nil), a.token, 400, "invalidEntryId")
	for amount, said := range map[float64]string{0: "invalidAmount", -5: "deductionNeedsDescription", 1.234: "invalidAmount", 1000000000000000.99: "invalidAmount"} {
		a.refused("POST", route, a.expense(uuid.NewString(), amount, false, nil), a.token, 400, said)
	}
	a.refused("POST", route, a.expense(uuid.NewString(), 0, false, map[string]any{"columnValues": map[string]string{"unitPrice": "999999999999999.99",
		"quantity": "999999999999999.99"}}), a.token, 400, "invalidAmount")
	for _, typed := range [][3]string{{"product", "أسمنت", "unknownColumn"}, {"custom.nothing", "1", "unknownColumn"}, {"unitPrice", "1.234", "invalidColumnValue"},
		{"unitPrice", "-5", "invalidColumnValue"}, {"quantity", "كثير", "invalidColumnValue"}, {"quantity", "-2", "invalidColumnValue"},
		{"quantity", "2.125", "invalidColumnValue"}} {
		a.refusesExpense(a.token, false, map[string]any{"columnValues": map[string]string{typed[0]: typed[1]}}, typed[2])
	}
	a.refusesExpense(a.token, false, map[string]any{"description": strings.Repeat("م", 2001)}, "invalidDescription")
	for date, code := range map[string]int{"2026-10-31": 400, "2026-11-01": 201, "2026-11-16": 201, "2026-11-17": 400, "0001-01-01": 400} {
		if got, refused := a.dated(date); got != code || code == 400 && refused != "invalidDate" {
			t.Errorf("%s: %d %v, want %d", date, got, refused, code)
		}
	}
}

// AC-38.1, AC-40.1, BR-33, AC-04.1: an expense goes on a table of an active item that takes purchases, of its own project, the item's general one
// or another chosen, through an active method, with a file of the project, by someone in it who records entries, until it is finished.
func TestAC38_1_AC40_1_BR33_AC04_1_AnExpenseGoesOnATableOfItsProjectThatTakesPurchasesUntilItIsFinished(t *testing.T) {
	a := approved(t, started)
	if code, answer := a.Ask("POST", a.path+"/items/"+a.item+"/subgroups", `{"name":"حديد ١٢"}`, a.token); code != 200 {
		t.Fatalf("the subgroup: %d %v", code, answer)
	}
	var chosen string
	if err := a.Database.Read.QueryRow("SELECT id FROM subgroups WHERE item_id = ? AND name = 'حديد ١٢'", a.item).Scan(&chosen); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{a.table, chosen} {
		id := uuid.NewString()
		if code, answer := a.Ask("POST", a.path+"/entries", a.expense(id, 6000, false, map[string]any{"tableId": table}), a.token); code != 201 {
			t.Errorf("on %s: %d %v", table, code, answer)
		}
		if got := a.Count("SELECT count(*) FROM expense_details WHERE entry_id = ? AND subgroup_id = ?", id, table); got != 1 {
			t.Errorf("rows on the table: %d", got)
		}
	}
	another := a.another()
	_, member := a.member("B", "ReadProject")
	_, approver := a.member("C", "ReadProject", "ApproveEntries", "SeeReports", "MoveMoney")
	for _, token := range []string{member, approver} {
		a.refusesExpense(token, false, nil, "unknownTable")
	}
	_, outsider := a.Person("D")
	a.refused("POST", a.path+"/entries", a.expense(uuid.NewString(), 6000, false, nil), outsider, 403, "")
	contracts, contractsTable := a.itemOf(structure.ContractorPayments)
	a.refusesExpense(a.token, false, map[string]any{"itemId": contracts, "tableId": contractsTable}, "unknownTable")
	a.refusesExpense(a.token, false, map[string]any{"tableId": contractsTable}, "unknownTable")
	a.refusesExpense(a.token, false, map[string]any{"itemId": another.item, "tableId": another.table}, "unknownTable")
	a.refusesExpense(a.token, false, map[string]any{"attachmentId": another.kept("invoice.pdf")}, "unknownAttachment")
	for disabled, said := range map[string]string{"/items/" + a.item: "unknownTable", "/payment-methods/" + a.method: "unknownPaymentMethod"} {
		if code, answer := a.Ask("POST", a.path+disabled+"/disable", ``, a.token); code != 200 {
			t.Fatalf("disabling %s: %d %v", disabled, code, answer)
		}
		a.refusesExpense(a.token, false, nil, said)
		if code, answer := a.Ask("POST", a.path+disabled+"/enable", ``, a.token); code != 200 {
			t.Fatalf("enabling %s: %d %v", disabled, code, answer)
		}
	}
	if code, answer := a.Ask("POST", a.path+"/close", ``, a.token); code != 200 {
		t.Fatalf("finishing: %d %v", code, answer)
	}
	a.refused("POST", a.path+"/entries", a.expense(uuid.NewString(), 6000, false, nil), a.token, 409, "projectFinished")
}

// FR-41, AC-41.1, BR-21: a required column, built in or added, is asked of its item alone, and only when sending, a draft waiting for it; a blank
// value is none, and one typed is kept with its spaces cut off; a deleted column is asked no more, and its value refused.
func TestFR41_AC41_1_BR21_ARequiredColumnIsAskedOfItsItemAloneWhenSendingUntilItIsDeleted(t *testing.T) {
	a := approved(t, started)
	id, key := a.columnOf("المساحة م²", "number", true)
	other, otherTable := a.itemOf(structure.Both)
	onOther := map[string]any{"itemId": other, "tableId": otherTable}
	if code, answer := a.Ask("POST", a.path+"/entries", a.expense(uuid.NewString(), 6000, true, onOther), a.token); code != 201 {
		t.Errorf("another item's: %d %v", code, answer)
	}
	a.draftOf(a.token, 6000, nil)
	for _, values := range []map[string]string{{}, {key: "  "}} {
		a.refusesExpense(a.token, true, map[string]any{"columnValues": values}, "requiredColumnMissing")
	}
	entry := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.expense(entry, 6000, true, map[string]any{"columnValues": map[string]string{key: " 125.5 "}}), a.token); code != 201 {
		t.Errorf("with its value: %d %v", code, answer)
	}
	if got := a.valuesOf(entry); got != `{"`+key+`":"125.5"}` {
		t.Errorf("kept: %s", got)
	}
	if code, answer := a.Ask("DELETE", a.path+"/items/"+a.item+"/columns/"+id, ``, a.token); code != 200 {
		t.Fatalf("deleting the column: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", a.path+"/entries", a.expense(uuid.NewString(), 6000, true, nil), a.token); code != 201 {
		t.Errorf("with the column deleted: %d %v", code, answer)
	}
	a.refusesExpense(a.token, false, map[string]any{"columnValues": map[string]string{key: "1"}}, "unknownColumn")
	for _, builtIn := range []string{"unitPrice", "quantity", "description"} {
		a.Exec("UPDATE item_columns SET is_required = 1 WHERE item_id = ? AND key = ?", a.item, builtIn)
		code, answer := a.Ask("POST", a.path+"/entries", a.expense(uuid.NewString(), 6000, true, nil), a.token)
		if code != 400 || testapi.Field(answer, "code") != "requiredColumnMissing" || testapi.Field(answer, "columnKey") != builtIn {
			t.Errorf("%s required: %d %v", builtIn, code, answer)
		}
		a.Exec("UPDATE item_columns SET is_required = 0 WHERE item_id = ? AND key = ?", a.item, builtIn)
	}
}

// FR-41, redix-api #129 R5: a value fits its column - a number, an amount of two decimals, a day, a text, the id of a choice of its list -, or is
// refused naming the column.
func TestFR41_R129_R5_AValueFitsItsColumnOrIsRefusedNamingIt(t *testing.T) {
	a := approved(t, started)
	for dataType, values := range map[string][2]string{"number": {"125.5", "كثير"}, "amount": {"1234.56", "1.234"}, "date": {"2026-11-05", "05.11.2026"},
		"text": {"نص حر", ""}, "list": {"", "أحمر"}} {
		id, key := a.columnOf("عمود "+dataType, dataType, false, "أحمر")
		fits := values[0]
		if dataType == "list" {
			if code, answer := a.Ask("PUT", a.path+"/items/"+a.item+"/columns/"+id,
				`{"name":"عمود list","isRequired":false,"showInReports":true,"newChoices":[{"name":"أزرق","sign":"none"}]}`, a.token); code != 200 {
				t.Fatalf("gaining a choice: %d %v", code, answer)
			}
			if err := a.Database.Read.QueryRow("SELECT json_extract(choices, '$[1].Id') FROM item_columns WHERE key = ?", key).Scan(&fits); err != nil {
				t.Fatal(err)
			}
		}
		entry := a.draftOf(a.token, 6000, map[string]any{"columnValues": map[string]string{key: fits}})
		if got := a.valuesOf(entry); got != fmt.Sprintf(`{"%s":"%s"}`, key, fits) {
			t.Errorf("%s: kept %s", dataType, got)
		}
		if values[1] == "" {
			continue
		}
		code, answer := a.Ask("POST", a.path+"/entries", a.expense(uuid.NewString(), 6000, false, map[string]any{"columnValues": map[string]string{key: values[1]}}), a.token)
		if code != 400 || testapi.Field(answer, "code") != "invalidColumnValue" || testapi.Field(answer, "columnKey") != key {
			t.Errorf("%s holding %s: %d %v", dataType, values[1], code, answer)
		}
	}
}

// AC-16.3: an upload sent again lands once and answers its entry; someone else's id is refused and tells them nothing of it.
func TestAC16_3_AnExpenseSentAgainLandsOnceAndSomeoneElsesIdIsRefusedSayingNothingOfIt(t *testing.T) {
	a := approved(t, started)
	body := a.expense(uuid.NewString(), 6000, false, map[string]any{"description": "سر"})
	for _, code := range []int{201, 200} {
		got, answer := a.Ask("POST", a.path+"/entries", body, a.token)
		if got != code || testapi.Field(answer, "status") != "draft" {
			t.Errorf("%d %v, want %d", got, answer, code)
		}
	}
	if got := a.Count("SELECT count(*) FROM entries"); got != 1 {
		t.Errorf("entries: %d", got)
	}
	_, field := a.member("B", fieldPermissions...)
	code, answer := a.Ask("POST", a.path+"/entries", body, field)
	if code != 409 || testapi.Field(answer, "code") != "entryExists" || testapi.Field(answer, "id") != nil || strings.Contains(fmt.Sprint(answer), "سر") {
		t.Errorf("someone else's id: %d %v", code, answer)
	}
}

// AC-43.1: the suppliers' search puts first what the caller themselves used most, and then goes by name.
func TestAC43_1_TheSupplierSearchPutsFirstWhatTheCallerUsedMostThenGoesByName(t *testing.T) {
	a := approved(t, started)
	a.suppliedBy("شركة النخيل", a.token)
	most, once := a.suppliedBy("مؤسسة الواحة", a.token), a.suppliedBy("مصنع الحديد", a.token)
	for _, supplier := range []string{most, once, most} {
		a.draftOf(a.token, 100, map[string]any{"supplierId": supplier})
	}
	_, reader := a.member("B", "ReadProject")
	for token, want := range map[string][]any{
		a.token: {"مؤسسة الواحة", "مصنع الحديد", "شركة النخيل", "مورد نقدي عام"}, reader: {"شركة النخيل", "مؤسسة الواحة", "مصنع الحديد", "مورد نقدي عام"}} {
		code, found := a.AskEachCallFailing("GET", a.path+"/suppliers/search?text=", ``, token)
		if got := names(found); code != 200 || !slices.Equal(got, want) {
			t.Errorf("%d %v, want %v", code, got, want)
		}
	}
}
