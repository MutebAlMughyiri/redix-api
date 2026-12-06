// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// revenue records amount on item's table, sent for approval with description; its id.
func (a project) revenue(item, table string, amount float64, description string) string {
	a.t.Helper()
	id := uuid.NewString()
	if code, answer := a.Ask("POST", a.path+"/entries", a.entryBody(id, item, table, amount, true, map[string]any{"description": description}), a.token); code != 201 {
		a.t.Fatalf("revenue of %v: %d %v", amount, code, answer)
	}
	return id
}

// R10, FR-28: revenue goes on a revenue item's table, waits for approval and counts only once approved, reaching its account; an entry on an
// expense table is an expense, which is asked its payment method while its column is required.
func TestR10_FR28_RevenueWaitsForApprovalCountsOnceApprovedAndReachesItsAccount(t *testing.T) {
	a := approved(t, started)
	a.requires(testapi.PurchasesSet, "طريقة الدفع", true)
	if code, answer := a.Ask("POST", a.path+"/entries", a.entryBody(uuid.NewString(), a.item, a.table, 70, true, nil), a.token); code != 400 ||
		testapi.Field(answer, "code") != "requiredColumnMissing" {
		t.Errorf("on an expense table with no method: %d %v", code, answer)
	}
	item, table := a.itemOf(structure.Revenue)
	id := uuid.NewString()
	if code, answer := a.AskEachCallFailing("POST", a.path+"/entries", a.entryBody(id, item, table, 70, true, map[string]any{"description": "إيجار"}), a.token); code != 201 ||
		testapi.Field(answer, "status") != "pendingApproval" {
		t.Fatalf("the revenue: %d %v", code, answer)
	}
	summary := a.summary(a.token)
	if testapi.Field(summary, "revenue") != 0.0 || testapi.Field(testapi.Field(summary, "waiting"), "revenueAmount") != 70.0 {
		t.Errorf("while it waits: %v", summary)
	}
	if row := a.listedRows("", a.token)[id]; row["kind"] != "revenue" || row["status"] != "pendingApproval" || row["description"] != "إيجار" {
		t.Errorf("the list: %v", row)
	}
	a.approve(id)
	if got := testapi.Field(a.summary(a.token), "revenue"); got != 70.0 {
		t.Errorf("once approved: %v", got)
	}
	if got := a.balances()[a.account]; got != 70.0 {
		t.Errorf("its account: %v", got)
	}
}

// A waiting revenue entry is deleted with everything it holds, leaving only its History.
func TestAWaitingRevenueEntryIsDeletedWithEverythingItHolds(t *testing.T) {
	a := approved(t, started)
	sale, table := a.sale()
	revenue := a.revenue(sale, table, 70, "")
	capital := a.movement(a.capitalTable("B"), 500, false, true, a.token)
	for _, id := range []string{revenue, capital} {
		if code, answer := a.AskEachCallFailing("DELETE", a.path+"/entries/"+id, ``, a.token); code != 200 {
			t.Fatalf("delete: %d %v", code, answer)
		}
	}
	if listed := a.entryIDs("/entries", a.token); len(listed) != 0 {
		t.Errorf("the list: %v", listed)
	}
	if got := a.Count("SELECT count(*) FROM entries WHERE id IN (?, ?)", revenue, capital); got != 0 {
		t.Errorf("rows kept: %d", got)
	}
}

// AC-32.1, AC-32.2, D19, UC-026: the statement lists the approved purchases with their supplier and what was bought - the item when nothing
// is described - a credit note taking away from it, and neither one waiting nor one removed; a period across quarters has a section per quarter, and a
// period ending before it starts is invalidPeriod.
func TestAC32_1_AC32_2_D19_UC026_TheStatementListsTheApprovedPurchasesPerQuarter(t *testing.T) {
	a := approved(t, started)
	_, supplier := a.Ask("POST", a.path+"/suppliers", `{"name":"شركة النخيل","vatNumber":"325856719869553"}`, a.token)
	described := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.entryBody(described, a.item, a.table, 100.01, true, map[string]any{"paymentMethodId": a.method,
		"supplierId": testapi.Field(supplier, "id"), "description": "بلاط"}), a.token)
	plain := a.sent(a.item, a.table, 50)
	a.sent(a.item, a.table, 30)
	creditNote := uuid.NewString()
	a.Ask("POST", a.path+"/entries", a.takenOut(creditNote, 15, true, "مرتجع"), a.token)
	removed := a.sent(a.item, a.table, 70)
	a.approve(described, plain, creditNote, removed)
	_, remover := a.remover()
	a.removed(removed, remover)
	quarters, err := entries.VatQuarters(changes.Change{Ctx: t.Context(), Q: a.Database.Queries(), ProjectID: uuid.MustParse(strings.TrimPrefix(a.path, "/projects/"))},
		time.Date(2026, 8, 15, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
	if err != nil || len(quarters) != 2 || len(quarters[0].Purchases) != 0 {
		t.Fatalf("the quarters: %v %v", quarters, err)
	}
	var said []string
	for _, row := range quarters[1].Purchases {
		said = append(said, row.Party+" "+row.VatNumber+" "+row.Description+" "+row.Total.String())
	}
	if want := []string{"شركة النخيل 325856719869553 بلاط 100.0100", "  التسليح 50.0000", "  مرتجع -15.0000"}; !slices.Equal(said, want) {
		t.Errorf("the purchases: %q, want %q", said, want)
	}
	if code, answer := a.Ask("GET", a.path+"/vat-statement/xlsx?from=2026-08-15&to=2026-08-14", ``, a.token); code != 400 || testapi.Field(answer, "code") != "invalidPeriod" {
		t.Errorf("a period ending before it starts: %d %v", code, answer)
	}
}
