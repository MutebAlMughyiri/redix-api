// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// numberOf is the entry id's «رقم القيد».
func (a project) numberOf(id string) any {
	a.t.Helper()
	code, answer := a.Ask("GET", a.path+"/entries/"+id, ``, a.token)
	if code != 200 {
		a.t.Fatalf("entry %s: %d %v", id, code, answer)
	}
	return testapi.Field(testapi.Field(answer, "entry"), "number")
}

// numbers is the number of each row the list at path answers token, in its order.
func (a project) numbers(path, token string) []any {
	a.t.Helper()
	code, rows := a.Ask("GET", a.path+path, ``, token)
	if code != 200 {
		a.t.Fatalf("%s: %d %v", path, code, rows)
	}
	var numbers []any
	for _, row := range rows.([]any) {
		numbers = append(numbers, testapi.Field(row, "number"))
	}
	return numbers
}

// AC-54.1: every entry has «رقم القيد», one more than the last its project gave.
func TestAC54_1_AKeptEntryHasANumberAndTheNextOneKeptInTheProjectHasTheNext(t *testing.T) {
	a := approved(t, started)
	first, second := a.sent(a.item, a.table, 100), a.sent(a.item, a.table, 200)
	if a.numberOf(first) != 1.0 || a.numberOf(second) != 2.0 {
		t.Errorf("numbers: %v, %v", a.numberOf(first), a.numberOf(second))
	}
}

// AC-54.1, R5: each project counts its own numbers and takes none of another's.
func TestAC54_1_R5_EachProjectCountsItsOwnAndTakesNoneOfAnotherProjectsNumbers(t *testing.T) {
	a := approved(t, started)
	a.sent(a.item, a.table, 100)
	a.sent(a.item, a.table, 200)
	token, path := a.ApprovedProject()
	a.Ask("POST", path+"/accounts", `{"name":"حساب B","type":"bank"}`, token)
	var account, item, table string
	other := strings.TrimPrefix(path, "/projects/")
	if err := a.Database.Read.QueryRow("SELECT id FROM accounts WHERE project_id = ?", other).Scan(&account); err != nil {
		t.Fatal(err)
	}
	if err := a.Database.Read.QueryRow(`SELECT items.id, subgroups.id FROM items JOIN subgroups ON subgroups.item_id = items.id JOIN categories ON categories.id = items.category_id
		WHERE categories.project_id = ? AND items.type = 3`, other).Scan(&item, &table); err != nil {
		t.Fatal(err)
	}
	revenue := uuid.NewString()
	sent := strings.Replace(a.entryBody(revenue, item, table, 70, true, nil), a.account, account, 1)
	if code, answer := a.Ask("POST", path+"/entries", sent, token); code != 201 {
		t.Fatalf("the other project's entry: %d %v", code, answer)
	}
	if _, answer := a.Ask("GET", path+"/entries/"+revenue, ``, token); testapi.Field(testapi.Field(answer, "entry"), "number") != 1.0 {
		t.Errorf("the other project's first entry: %v", answer)
	}
}

// AC-54.2, R3: the number is given when the server first keeps the entry, so a draft and a pending entry have theirs, and a deleted draft
// leaves its number unused.
func TestAC54_2_ADraftAndAPendingEntryHaveTheirNumberAndADeletedDraftLeavesItsNumberUnused(t *testing.T) {
	a := approved(t, started)
	draft := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.purchase(draft, 100, false, ""), a.token)
	pending := a.sent(a.item, a.table, 200)
	if a.numberOf(draft) != 1.0 || a.numberOf(pending) != 2.0 {
		t.Fatalf("draft %v, pending %v", a.numberOf(draft), a.numberOf(pending))
	}
	if code, answer := a.Ask("DELETE", a.path+"/entries/"+draft, ``, a.token); code != 200 {
		t.Fatalf("delete: %d %v", code, answer)
	}
	if next := a.sent(a.item, a.table, 300); a.numberOf(next) != 3.0 {
		t.Errorf("after a deleted draft: %v", a.numberOf(next))
	}
	if listed := a.numbers("/entries", a.token); slices.Contains(listed, 1.0) || len(listed) != 2 {
		t.Errorf("listed: %v", listed)
	}
}

// AC-54.3: changing, moving to another table, approving, removing and restoring an entry keep its number.
func TestAC54_3_ChangingMovingApprovingRemovingAndRestoringAnEntryKeepsItsNumber(t *testing.T) {
	a := approved(t, started)
	_, remover := a.member("B", "ReadProject", "SeeReports", "RemoveApprovedEntries")
	a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 50, false, ""), a.token)
	id := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.purchase(id, 100, false, ""), a.token)
	sale, saleTable := a.sale()
	steps := []struct{ name, method, path, body, token string }{
		{"changed", "PUT", "/entries/" + id, a.purchase(id, 150, false, ""), a.token},
		{"moved to revenue and sent", "PUT", "/entries/" + id, a.entryBody(id, sale, saleTable, 150, true, nil), a.token},
		{"approved", "POST", "/entries/approve", `{"entryIds":["` + id + `"]}`, a.token},
		{"removed", "DELETE", "/entries/" + id, ``, remover},
		{"restored", "POST", "/entries/" + id + "/restore", ``, remover},
	}
	for _, step := range steps {
		if code, answer := a.Ask(step.method, a.path+step.path, step.body, step.token); code != 200 {
			t.Fatalf("%s: %d %v", step.name, code, answer)
		}
		if step.name != "removed" && a.numberOf(id) != 2.0 {
			t.Errorf("%s: number %v", step.name, a.numberOf(id))
		}
	}
}

// FR-54, AC-54.2: an upload sent again answers its number and takes no other.
func TestFR54_AnUploadSentAgainAnswersItsNumberAndTakesNoOther(t *testing.T) {
	a := approved(t, started)
	id := uuid.NewString()
	body := a.purchase(id, 100, true, "")
	a.Ask("POST", a.path+"/entries", body, a.token)
	if code, answer := a.Ask("POST", a.path+"/entries", body, a.token); code != 200 || testapi.Field(answer, "number") != 1.0 {
		t.Errorf("sent again: %d %v", code, answer)
	}
	if next := a.sent(a.item, a.table, 200); a.numberOf(next) != 2.0 {
		t.Errorf("the next: %v", a.numberOf(next))
	}
}

// AC-54.4: Finance's inbox leads each waiting entry with its own number, never its place in the inbox.
func TestAC54_4_TheInboxShowsEachWaitingEntrysOwnNumber(t *testing.T) {
	a := approved(t, started)
	a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 100, false, ""), a.token)
	a.sent(a.item, a.table, 200)
	if inbox := a.numbers("/entries/pending", a.token); !slices.Equal(inbox, []any{2.0}) {
		t.Errorf("the inbox: %v", inbox)
	}
}

// AC-54.5, R9: the number filter lists that entry alone, with every other filter; a number no entry has, or one of an entry the caller may not
// see, lists nothing; no number lists every entry.
func TestAC54_5_R9_TheNumberFilterListsThatEntryAloneAndNothingForANumberNoEntryTheCallerSeesHas(t *testing.T) {
	a := approved(t, started)
	for _, amount := range []float64{100, 200, 300} {
		a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), amount, false, ""), a.token)
	}
	for query, want := range map[string]int{"?number=2": 1, "?number=2&text=200": 1, "?number=2&text=300": 0, "?number=99": 0, "?number=0": 3} {
		if listed := a.numbers("/entries"+query, a.token); len(listed) != want || want == 1 && listed[0] != 2.0 {
			t.Errorf("%s: %v", query, listed)
		}
	}
	_, field := a.member("B", "ReadProject", "AddSupplier", "RecordEntries", "DeleteEntries", "AttachFiles", "SeeReports")
	if listed := a.numbers("/entries?number=1", field); len(listed) != 0 {
		t.Errorf("someone else's draft by its number: %v", listed)
	}
}

// D3, G1: entries arriving one after another each take a number of their own, by one atomic update of the project's counter, as .NET's
// recording sent them; the unique index refuses a second entry of the project with the same number, so two at the same moment cannot share one.
func TestD3_G1_EntriesArrivingAtTheSameMomentEachTakeANumberOfTheirOwn(t *testing.T) {
	a := approved(t, started)
	for range 8 {
		a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 100, false, ""), a.token)
	}
	listed := a.numbers("/entries", a.token)
	slices.SortFunc(listed, func(x, y any) int { return int(x.(float64) - y.(float64)) })
	if !slices.Equal(listed, []any{1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0}) {
		t.Errorf("numbers: %v", listed)
	}
	if err := a.Database.Exec(context.Background(), "UPDATE entries SET number = 1 WHERE number = 2"); err == nil {
		t.Error("the database kept a second entry numbered 1")
	}
}
