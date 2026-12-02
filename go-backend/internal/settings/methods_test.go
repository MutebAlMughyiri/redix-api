// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package settings_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// withMethods is an approved project with a bank account and the methods named names, in their order, and that account's id.
func withMethods(t *testing.T, names ...string) (api, string) {
	a := approved(t)
	bank := a.account("حساب المؤسسة")
	for _, name := range names {
		a.added(body(name, bank), name)
	}
	return a, bank
}

// listed is the name of each of the project's methods at path, in their order.
func (a api) listed(path string) []any {
	a.t.Helper()
	var names []any
	for _, method := range a.ask("GET", path, ``, 200).([]any) {
		names = append(names, testapi.Field(method, "name"))
	}
	return names
}

// idOf is the id of the project's method named name.
func (a api) idOf(name string) string {
	a.t.Helper()
	var id string
	if err := a.Database.Read.QueryRow("SELECT id FROM payment_methods WHERE project_id = ? AND name = ?", strings.TrimPrefix(a.project, "/projects/"), name).
		Scan(&id); err != nil {
		a.t.Fatal(err)
	}
	return id
}

// member is someone in the project holding permissions, and their token.
func (a api) member(name string, permissions ...string) string {
	id, token := a.Person(name)
	for _, permission := range permissions {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), strings.TrimPrefix(a.project, "/projects/"),
			id, permission)
	}
	return token
}

// refused wants path asked as token refused with status and code.
func (a api) refused(method, path, body, token string, status int, code string) {
	a.t.Helper()
	if got, answer := a.Ask(method, a.project+path, body, token); got != status || testapi.Field(answer, "code") != code {
		a.t.Errorf("%s %s: %d %v, want %d %s", method, path, got, answer, status, code)
	}
}

// UC-014: a method is added at the end of the list, and renamed in its place.
func TestUC014_AMethodIsAddedAtTheEndAndRenamedInItsPlace(t *testing.T) {
	a, bank := withMethods(t, "شبكة", "تحويل", "كاش")
	a.added(body("  Cheque  ", bank), "Cheque")
	if got := a.listed("/payment-methods"); !slices.Equal(got, []any{"شبكة", "تحويل", "كاش", "Cheque"}) || !slices.Contains(a.listed("/payment-methods/offered"), "Cheque") {
		t.Errorf("added: %v", got)
	}
	id := a.idOf("تحويل")
	if code, answer := a.AskEachCallFailing("PUT", a.project+"/payment-methods/"+id, body("Bank transfer", bank), a.token); code != 200 {
		t.Fatalf("rename: %d %v", code, answer)
	}
	if got := a.listed("/payment-methods"); !slices.Equal(got, []any{"شبكة", "Bank transfer", "كاش", "Cheque"}) || a.idOf("Bank transfer") != id {
		t.Errorf("renamed: %v", got)
	}
	treasury := a.account("الخزنة")
	for _, accounts := range [][]string{{bank, treasury}, {treasury}} {
		if code, answer := a.AskEachCallFailing("PUT", a.project+"/payment-methods/"+id, body("Bank transfer", accounts...), a.token); code != 200 {
			t.Fatalf("paying from %v: %d %v", accounts, code, answer)
		}
		if got := a.methods()[id]; !slices.Equal(got, sorted(accounts...)) {
			t.Errorf("pays from %v, want %v", got, accounts)
		}
	}
}

// UC-014: a method needs a name of 1 to 100 characters.
func TestUC014_AMethodNeedsANameOfAtMost100Characters(t *testing.T) {
	a, bank := withMethods(t, "شبكة")
	a.refused("POST", "/payment-methods", body(strings.Repeat("m", 101), bank), a.token, 400, "invalidName")
	a.refused("POST", "/payment-methods", body("   ", bank), a.token, 400, "invalidName")
	a.refused("PUT", "/payment-methods/"+a.idOf("شبكة"), body("", bank), a.token, 400, "invalidName")
	a.ask("POST", "/payment-methods", body(strings.Repeat("m", 100), bank), 200)
	if got := len(a.listed("/payment-methods")); got != 2 {
		t.Errorf("methods: %d", got)
	}
}

// AC-40.1: a disabled method leaves Add entry and stays on the list; enabling brings it back.
func TestAC40_1_ADisabledMethodLeavesEntryAndStaysOnTheListAndEnablingBringsItBack(t *testing.T) {
	a, _ := withMethods(t, "شبكة", "كاش")
	cash := a.idOf("كاش")
	if code, answer := a.AskEachCallFailing("POST", a.project+"/payment-methods/"+cash+"/disable", ``, a.token); code != 200 {
		t.Fatalf("disable: %d %v", code, answer)
	}
	if slices.Contains(a.listed("/payment-methods/offered"), "كاش") || !slices.Contains(a.listed("/payment-methods"), "كاش") {
		t.Errorf("disabled: offered %v, listed %v", a.listed("/payment-methods/offered"), a.listed("/payment-methods"))
	}
	if code, answer := a.AskEachCallFailing("POST", a.project+"/payment-methods/"+cash+"/enable", ``, a.token); code != 200 {
		t.Fatalf("enable: %d %v", code, answer)
	}
	if got := a.listed("/payment-methods/offered"); !slices.Equal(got, []any{"شبكة", "كاش"}) {
		t.Errorf("enabled: %v", got)
	}
}

// UC-014: a method no expense was paid with is deleted; one an expense was paid with is refused paymentMethodUsed and stays, to be disabled.
func TestUC014_AMethodIsDeletedUnlessAnExpenseWasPaidWithIt(t *testing.T) {
	a, bank := withMethods(t, "شبكة", "تحويل", "كاش")
	if code, answer := a.AskEachCallFailing("DELETE", a.project+"/payment-methods/"+a.idOf("كاش"), ``, a.token); code != 200 {
		t.Fatalf("delete: %d %v", code, answer)
	}
	var item, table string
	if err := a.Database.Read.QueryRow(`SELECT items.id, subgroups.id FROM items JOIN subgroups ON subgroups.item_id = items.id JOIN categories ON categories.id = items.category_id
		WHERE categories.project_id = ? AND items.type = 0 LIMIT 1`, strings.TrimPrefix(a.project, "/projects/")).Scan(&item, &table); err != nil {
		t.Fatal(err)
	}
	used := a.idOf("شبكة")
	a.ask("POST", "/entries", `{"id":"`+uuid.NewString()+`","itemId":"`+item+`","tableId":"`+table+`","date":"2026-11-16","amount":100,"accountId":"`+bank+
		`","paymentMethodId":"`+used+`","description":"","columnValues":{}}`, 201)
	a.refused("DELETE", "/payment-methods/"+used, ``, a.token, 409, "paymentMethodUsed")
	a.ask("POST", "/payment-methods/"+used+"/disable", ``, 200)
	if got := a.listed("/payment-methods"); !slices.Equal(got, []any{"شبكة", "تحويل"}) {
		t.Errorf("the methods: %v", got)
	}
}

// BR-33: one project's methods change no other project's nor the default template's, and one project's route never reaches another's.
func TestBR33_OneProjectsMethodsChangeNoOtherAndItsRouteNeverReachesAnothers(t *testing.T) {
	a, bank := withMethods(t, "شبكة", "كاش")
	otherToken, other := a.ApprovedProject()
	a.Ask("POST", other+"/accounts", `{"name":"حساب B","type":"bank"}`, otherToken)
	var otherBank string
	if err := a.Database.Read.QueryRow("SELECT id FROM accounts WHERE project_id = ?", strings.TrimPrefix(other, "/projects/")).Scan(&otherBank); err != nil {
		t.Fatal(err)
	}
	a.Ask("POST", other+"/payment-methods", body("شبكة", otherBank), otherToken)
	var theirs string
	if err := a.Database.Read.QueryRow("SELECT id FROM payment_methods WHERE project_id = ?", strings.TrimPrefix(other, "/projects/")).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	a.added(body("Cheque", bank), "Cheque")
	a.ask("PUT", "/payment-methods/"+a.idOf("شبكة"), body("Card", bank), 200)
	a.ask("DELETE", "/payment-methods/"+a.idOf("كاش"), ``, 200)
	for _, ask := range [][3]string{{"PUT", "/payment-methods/" + theirs, body("Taken", bank)}, {"POST", "/payment-methods/" + theirs + "/disable", ``},
		{"DELETE", "/payment-methods/" + theirs, ``}} {
		if code, _ := a.Ask(ask[0], a.project+ask[1], ask[2], a.token); code != 404 {
			t.Errorf("%s %s through this project: %d", ask[0], ask[1], code)
		}
	}
	if _, listed := a.Ask("GET", other+"/payment-methods", ``, otherToken); len(listed.([]any)) != 1 || testapi.Field(listed.([]any)[0], "name") != "شبكة" ||
		testapi.Field(listed.([]any)[0], "isActive") != true {
		t.Errorf("the other project's methods: %v", listed)
	}
	if got := a.Count("SELECT count(*) FROM payment_methods WHERE project_id = ?", access.DefaultTemplate); got != 0 {
		t.Errorf("the default template's methods: %d", got)
	}
}

// UC-014: everyone with access reads the methods, and only whoever holds ManageSettings changes them.
func TestUC014_EveryoneWithAccessReadsMethodsAndOnlyFinanceChangesThem(t *testing.T) {
	a, bank := withMethods(t, "شبكة", "كاش")
	reader := a.member("B", "ReadProject", "RecordEntries")
	if code, listed := a.Ask("GET", a.project+"/payment-methods", ``, reader); code != 200 || len(listed.([]any)) != 2 {
		t.Errorf("the reader reads: %d %v", code, listed)
	}
	for _, ask := range [][3]string{{"POST", "/payment-methods", body("Cheque", bank)}, {"DELETE", "/payment-methods/" + a.idOf("كاش"), ``}} {
		if code, _ := a.Ask(ask[0], a.project+ask[1], ask[2], reader); code != 403 {
			t.Errorf("%s %s by the reader: %d", ask[0], ask[1], code)
		}
	}
	if code, answer := a.Ask("POST", a.project+"/payment-methods", body("Cheque", bank), a.member("C", "ReadProject", "ManageSettings")); code != 200 {
		t.Errorf("whoever holds ManageSettings: %d %v", code, answer)
	}
}

// AC-04.1: a finished project refuses every change to its methods and stays readable.
func TestAC04_1_AFinishedProjectRefusesEveryMethodChangeAndStaysReadable(t *testing.T) {
	a, bank := withMethods(t, "شبكة", "كاش")
	cash := a.idOf("كاش")
	a.ask("POST", "/close", ``, 200)
	a.refused("POST", "/payment-methods", body("Cheque", bank), a.token, 409, "projectFinished")
	a.refused("PUT", "/payment-methods/"+cash, body("Cash", bank), a.token, 409, "projectFinished")
	a.refused("POST", "/payment-methods/"+cash+"/disable", ``, a.token, 409, "projectFinished")
	a.refused("DELETE", "/payment-methods/"+cash, ``, a.token, 409, "projectFinished")
	if got := a.listed("/payment-methods"); !slices.Equal(got, []any{"شبكة", "كاش"}) {
		t.Errorf("readable: %v", got)
	}
}

// UC-014: a method added after a delete goes last, and no two methods share a place.
func TestUC014_AMethodAddedAfterADeleteGoesLastAndNoTwoMethodsShareAPlace(t *testing.T) {
	a, bank := withMethods(t, "شبكة", "تحويل", "كاش")
	a.ask("DELETE", "/payment-methods/"+a.idOf("شبكة"), ``, 200)
	a.added(body("Cheque", bank), "Cheque")
	a.added(body("Card", bank), "Card")
	if got := a.listed("/payment-methods"); !slices.Equal(got, []any{"تحويل", "كاش", "Cheque", "Card"}) {
		t.Errorf("the order: %v", got)
	}
	project := strings.TrimPrefix(a.project, "/projects/")
	if places, methods := a.Count("SELECT count(DISTINCT sort_order) FROM payment_methods WHERE project_id = ?", project),
		a.Count("SELECT count(*) FROM payment_methods WHERE project_id = ?", project); places != methods {
		t.Errorf("%d places for %d methods", places, methods)
	}
}
