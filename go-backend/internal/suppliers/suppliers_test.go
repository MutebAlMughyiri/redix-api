// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package suppliers_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

const (
	palm      = "شركة النخيل"
	generally = "مورد نقدي عام"
)

// project is an approved project and its manager's token.
type project struct {
	*testapi.API
	t           *testing.T
	token, path string
}

func approved(t *testing.T) project {
	a := project{API: testapi.New(t), t: t}
	a.token, a.path = a.ApprovedProject()
	return a
}

// member is the token of someone in the project holding permissions beside reading it.
func (a project) member(name string, permissions ...string) string {
	a.t.Helper()
	id, token := a.Person(name)
	for _, permission := range append(permissions, "ReadProject") {
		a.Exec("INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)", uuid.NewString(), strings.TrimPrefix(a.path, "/projects/"), id,
			permission)
	}
	return token
}

// item is an item of the project: its id and its name.
func (a project) item() (string, string) {
	a.t.Helper()
	_, categories := a.Ask("GET", a.path+"/categories", ``, a.token)
	item := testapi.Field(categories.([]any)[0], "items").([]any)[0]
	return testapi.Field(item, "id").(string), testapi.Field(item, "name").(string)
}

// supplier is the request for a supplier called name with a VAT number, a mobile and a default item, "" for none.
func supplier(name, vatNumber, mobile, item string) string {
	if item == "" {
		item = uuid.Nil.String()
	}
	body, _ := json.Marshal(map[string]string{"name": name, "vatNumber": vatNumber, "mobile": mobile, "defaultItemId": item})
	return string(body)
}

// added adds that supplier as token's holder; its id.
func (a project) added(name, vatNumber, token string) string {
	a.t.Helper()
	code, answer := a.Ask("POST", a.path+"/suppliers", supplier(name, vatNumber, "", ""), token)
	if code != 201 {
		a.t.Fatalf("adding %s: %d %v", name, code, answer)
	}
	return testapi.Field(answer, "id").(string)
}

// changes asks for method on path with body as the manager, each call of the database failing in turn, and wants 200.
func (a project) changes(method, path, body string) {
	a.t.Helper()
	if code, answer := a.AskEachCallFailing(method, a.path+path, body, a.token); code != 200 {
		a.t.Fatalf("%s %s: %d %v", method, path, code, answer)
	}
}

// refused wants method on path with body, from token's holder, refused with status and, unless it is "", code.
func (a project) refused(method, path, body, token string, status int, code string) {
	a.t.Helper()
	if got, answer := a.Ask(method, a.path+path, body, token); got != status || code != "" && testapi.Field(answer, "code") != code {
		a.t.Errorf("%s %s %s: %d %v, want %d %s", method, path, body, got, answer, status, code)
	}
}

// said is a supplier in a line: its name, VAT number, mobile and default item, then its status and whether it is active.
func said(one any) string {
	return fmt.Sprintf("%v|%v|%v|%v|%v|%v", testapi.Field(one, "name"), testapi.Field(one, "vatNumber"), testapi.Field(one, "mobile"), testapi.Field(one, "defaultItemName"),
		testapi.Field(one, "status"), testapi.Field(one, "isActive"))
}

// register is each supplier of the project as token's holder reads them, as said writes it.
func (a project) register(token string) []string {
	a.t.Helper()
	code, listed := a.AskEachCallFailing("GET", a.path+"/suppliers", ``, token)
	if code != 200 {
		a.t.Fatalf("the register: %d %v", code, listed)
	}
	var lines []string
	for _, one := range listed.([]any) {
		lines = append(lines, said(one))
	}
	return lines
}

// found is the names a search for text offers token's holder.
func (a project) found(text, token string) []string {
	a.t.Helper()
	code, answer := a.Ask("GET", a.path+"/suppliers/search?text="+url.QueryEscape(text), ``, token)
	if code != 200 {
		a.t.Fatalf("searching %s: %d %v", text, code, answer)
	}
	offered, _ := answer.([]any)
	var names []string
	for _, one := range offered {
		names = append(names, testapi.Field(one, "name").(string))
	}
	return names
}

// FR-06: a supplier is added approved by whoever keeps the settings, its spaces cut off, with its VAT number, mobile and default item, each of which
// an edit changes or takes away; the register lists suppliers by name.
func TestFR06_ASupplierIsAddedWithAllItsDetailsWhichAnEditChangesOrTakesAway(t *testing.T) {
	a := approved(t)
	item, itemName := a.item()
	code, answer := a.AskEachCallFailing("POST", a.path+"/suppliers", supplier(" "+palm+" ", " 300000000000003 ", " 0500000000 ", item), a.token)
	if want := palm + "|300000000000003|0500000000|" + itemName + "|approved|true"; code != 201 || said(answer) != want || testapi.Field(answer, "defaultItemId") != item {
		t.Fatalf("added: %d %v, want %s", code, answer, want)
	}
	a.added("باسم", "", a.token)
	path := "/suppliers/" + testapi.Field(answer, "id").(string)
	for _, edit := range [][2]string{
		{supplier("النخيل", "300000000000003", "0511111111", item), "النخيل|300000000000003|0511111111|" + itemName + "|approved|true"},
		{supplier("النخيل", "  ", "", ""), "النخيل||||approved|true"},
	} {
		a.changes("PUT", path, edit[0])
		if got, want := a.register(a.token), []string{edit[1], "باسم||||approved|true", generally + "||||approved|true"}; !slices.Equal(got, want) {
			t.Errorf("the register: %q, want %q", got, want)
		}
	}
	if got := a.Count("SELECT count(*) FROM supplier_default_items"); got != 0 {
		t.Errorf("%d default items left", got)
	}
}

// BR-16, redix-api #107 D1: a VAT number is none or at most twenty digits, which another supplier may hold too; a name is of 1 to 100 characters, a
// mobile at most twenty ASCII digits with a leading plus at most, and a default item the project's own; each is refused when added, from the field
// too, and when edited.
func TestBR16_R107_D1_ASupplierIsRefusedForItsNameVatNumberMobileOrItem(t *testing.T) {
	a := approved(t)
	field := a.member("B", "AddSupplier")
	path := "/suppliers/" + a.added(palm, "12345678901234567890", a.token)
	for _, vatNumber := range []string{"", "", "12345", "12345678901234567890"} {
		a.added("مورد", vatNumber, a.token)
	}
	elsewhere := a
	elsewhere.token, elsewhere.path = a.ApprovedProject()
	foreign, _ := elsewhere.item()
	for body, code := range map[string]string{
		supplier("   ", "", "", ""): "invalidName", supplier(strings.Repeat("ن", 101), "", "", ""): "invalidName",
		supplier("مورد", "٣٠٠٠٠٠٠٠٠٠٠٠٠٠٣", "", ""): "invalidVatNumber", supplier("مورد", "300000 00000003", "", ""): "invalidVatNumber",
		supplier("مورد", strings.Repeat("1", 21), "", ""): "invalidVatNumber", supplier("مورد", "30000000000000a", "", ""): "invalidVatNumber",
		supplier("مورد", "", strings.Repeat("5", 21), ""): "invalidMobile", supplier("مورد", "", "٠٥٠٠٠٠٠٠٠٠", ""): "invalidMobile",
		supplier("مورد", "", "050 000", ""): "invalidMobile", supplier("مورد", "", "", foreign): "unknownItem", supplier("مورد", "", "", uuid.NewString()): "unknownItem",
	} {
		for _, token := range []string{a.token, field} {
			a.refused("POST", "/suppliers", body, token, 400, code)
		}
		a.refused("PUT", path, body, a.token, 400, code)
	}
	a.changes("PUT", path, supplier(strings.Repeat("ن", 100), "", "+9665000000000000000", ""))
}

// BR-15: there is no delete: a disabled supplier stays in the register, is offered no more, and is enabled again.
func TestBR15_ADisabledSupplierStaysInTheRegisterOfferedNoMoreUntilEnabled(t *testing.T) {
	a := approved(t)
	path := "/suppliers/" + a.added(palm, "300000000000003", a.token)
	for _, step := range []struct {
		action, line string
		offered      []string
	}{{"/disable", palm + "|300000000000003|||approved|false", nil}, {"/enable", palm + "|300000000000003|||approved|true", []string{palm}}} {
		a.changes("POST", path+step.action, ``)
		if got := a.register(a.token); !slices.Equal(got, []string{step.line, generally + "||||approved|true"}) {
			t.Errorf("%s: the register %q", step.action, got)
		}
		if got := a.found("نخيل", a.token); !slices.Equal(got, step.offered) {
			t.Errorf("%s: offered %q", step.action, got)
		}
	}
}

// UC-017: an approved project starts with the general cash supplier, which is renamed and never disabled, while another with its name may be.
func TestUC017_AProjectStartsWithTheGeneralCashSupplierWhichIsRenamedAndNeverDisabled(t *testing.T) {
	a := approved(t)
	if got := a.register(a.token); !slices.Equal(got, []string{generally + "||||approved|true"}) {
		t.Fatalf("the register: %q", got)
	}
	_, listed := a.Ask("GET", a.path+"/suppliers", ``, a.token)
	path := "/suppliers/" + testapi.Field(listed.([]any)[0], "id").(string)
	a.refused("POST", path+"/disable", ``, a.token, 409, "generalCashSupplier")
	a.changes("PUT", path, supplier("نقدي", "", "", ""))
	a.refused("POST", path+"/disable", ``, a.token, 409, "generalCashSupplier")
	a.changes("POST", "/suppliers/"+a.added(generally, "", a.token)+"/disable", ``)
	if got := a.register(a.token); !slices.Equal(got, []string{generally + "||||approved|false", "نقدي||||approved|true"}) {
		t.Errorf("the register: %q", got)
	}
}

// FR-44, AC-44.1, BR-19, BR-31: what the field adds waits for approval, everyone in the project seeing so in the register, and is offered to whoever
// added it and to whoever keeps the settings only.
func TestFR44_AC44_1_BR19_BR31_WhatTheFieldAddsWaitsAndIsOfferedToItsAdderAndFinanceOnly(t *testing.T) {
	a := approved(t)
	adder, another, reader := a.member("B", "AddSupplier"), a.member("C", "AddSupplier"), a.member("D")
	a.added(palm, "300000000000003", adder)
	for token, offered := range map[string][]string{a.token: {palm}, adder: {palm}, another: nil, reader: nil} {
		if got := a.register(token); !slices.Equal(got, []string{palm + "|300000000000003|||pendingApproval|true", generally + "||||approved|true"}) {
			t.Errorf("the register: %q", got)
		}
		for _, text := range []string{"نخيل", "300000000000003"} {
			if got := a.found(text, token); !slices.Equal(got, offered) {
				t.Errorf("%s: offered %q, want %q", text, got, offered)
			}
		}
	}
}

// FR-43, AC-43.1: three letters of a name, or digits of a VAT number, find a supplier, spelling variants and tashkeel alike both ways, shown as it was
// typed; fewer letters, tashkeel counting for none, narrow nothing down; a rename moves what finds it; a number nobody holds finds nothing.
func TestFR43_AC43_1_ASearchFindsByThreeLettersOfTheNameOrDigitsOfTheVatNumberHoweverSpelled(t *testing.T) {
	a := approved(t)
	for name, text := range map[string]string{"سَعِيد الحَرْبي": "سعيد", "مؤسسة الواحة": "الواحه", "محمد للبناء": "مُحَمَّد", "شئون العقار": "شيون",
		"أحمد للمقاولات": "احمد", "مصطفى للتجارة": "مصطفي", "إبراهيم وأولاده": "ابراهيم", "ادهم": "أدهم", "آل سعود": "ال سعود"} {
		a.added(name, "", a.token)
		if got := a.found(text, a.token); !slices.Equal(got, []string{name}) {
			t.Errorf("%s: %q, want %s", text, got, name)
		}
	}
	first := a.added(palm, "300000000000003", a.token)
	a.added("مصنع الحديد", "311111111111113", a.token)
	for text, want := range map[string][]string{"نخي": {palm}, "300000000000003": {palm}, "1111": {"مصنع الحديد"}, "322222222222223": nil} {
		if got := a.found(text, a.token); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	every := a.found("", a.token)
	if !slices.Equal(every, []string{"إبراهيم وأولاده", "أحمد للمقاولات", "ادهم", "آل سعود", "سَعِيد الحَرْبي", "شئون العقار", palm, "مؤسسة الواحة", "محمد للبناء",
		"مصطفى للتجارة", "مصنع الحديد", generally}) {
		t.Errorf("no text, by name: %q", every)
	}
	for _, text := range []string{"نخ", "نَخِ"} {
		if got := a.found(text, a.token); !slices.Equal(got, every) {
			t.Errorf("%s: %q, want every one", text, got)
		}
	}
	a.changes("PUT", "/suppliers/"+first, supplier("مؤسسة الصقر", "", "", ""))
	if renamed, before := a.found("الصقر", a.token), a.found("نخيل", a.token); !slices.Equal(renamed, []string{"مؤسسة الصقر"}) || before != nil {
		t.Errorf("by its new name %q, by its old %q", renamed, before)
	}
}

// AC-43.1: a search offers at most twenty suppliers.
func TestAC43_1_ASearchOffersAtMostTwentySuppliers(t *testing.T) {
	a := approved(t)
	for at := range 25 {
		a.added(fmt.Sprintf("مورد البناء %d", at), "", a.token)
	}
	for _, text := range []string{"", "البناء"} {
		if got := a.found(text, a.token); len(got) != 20 {
			t.Errorf("%q offers %d", text, len(got))
		}
	}
}

// BR-31, BR-33, AC-04.1: everyone in the project reads and searches its suppliers and no other project's, who may add only adds, who keeps the settings
// changes them, its own alone, and nobody once it is finished.
func TestBR31_BR33_AC04_1_WhoReadsAddsAndChangesSuppliersOfTheirProjectAloneWhileItIsNotFinished(t *testing.T) {
	a := approved(t)
	path := "/suppliers/" + a.added(palm, "", a.token)
	reader := a.member("B", "ApproveEntries", "RecordEntries", "ManageStructure", "SeeReports")
	adder := a.member("C", "AddSupplier")
	another := a
	another.token, another.path = a.ApprovedProject()
	another.added("موردهم", "", another.token)
	add := [3]string{"POST", "/suppliers", supplier("مورد", "", "", "")}
	changes := [][3]string{{"PUT", path, supplier("مورد", "", "", "")}, {"POST", path + "/disable", ``}, {"POST", path + "/enable", ``}}
	if got := a.found("نخيل", reader); !slices.Equal(got, []string{palm}) {
		t.Errorf("a reader finds %q", got)
	}
	a.refused(add[0], add[1], add[2], reader, 403, "")
	for _, change := range changes {
		a.refused(change[0], change[1], change[2], reader, 403, "")
		a.refused(change[0], change[1], change[2], adder, 403, "")
		another.refused(change[0], change[1], change[2], another.token, 404, "")
	}
	for _, read := range []string{"/suppliers", "/suppliers/search"} {
		another.refused("GET", read, ``, reader, 403, "")
	}
	if got := another.found("نخيل", another.token); got != nil {
		t.Errorf("the other project finds %q", got)
	}
	if code, answer := a.Ask("POST", a.path+"/close", ``, a.token); code != 200 {
		t.Fatalf("finishing: %d %v", code, answer)
	}
	a.refused(add[0], add[1], add[2], adder, 409, "projectFinished")
	for _, change := range append(changes, add) {
		a.refused(change[0], change[1], change[2], a.token, 409, "projectFinished")
	}
	if got := a.register(reader); !slices.Equal(got, []string{palm + "||||approved|true", generally + "||||approved|true"}) {
		t.Errorf("the finished project's register: %q", got)
	}
}
