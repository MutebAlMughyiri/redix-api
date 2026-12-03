// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"bytes"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// UC-069 R4 (D9): every thing names its record from History's own values - its own field, or the records its values point at - so a line says
// what it was done to with no table read.
func TestR4_EveryThingNamesItsRecordFromHistorysOwnValues(t *testing.T) {
	account, other, partner, supplier, item, entry, file, contract := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	sara, set, list, named, removed := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	line := func(table string, id uuid.UUID, after string) store.History {
		return store.History{TableName: table, RecordID: id, Action: "Create", Before: `{}`, After: after}
	}
	of := func(id uuid.UUID) string { return `"` + id.String() + `"` }
	known := knowledge{records: recordsOf([]store.History{
		line("Accounts", account, `{"Name":"بنك A"}`),
		line("Accounts", other, `{"Name":"الصندوق"}`),
		line("Partners", partner, `{"Name":"زيد"}`),
		line("Suppliers", supplier, `{"Name":"مؤسسة البناء"}`),
		line("Items", item, `{"Name":"التسليح"}`),
		line("Entries", entry, `{"Number":312,"Description":"خرسانة","Amount":4250.0000}`),
		line("Attachments", file, `{"FileName":"invoice.jpg"}`),
		line("ItemTables", removed, `{"Name":"السقف"}`),
		line("ColumnSets", set, `{"Name":"أعمدة الحديد"}`),
		line("Lists", list, `{"Name":"اللون"}`),
		line("Contracts", contract, `{"SupplierId":`+of(supplier)+`,"ItemId":`+of(item)+`,"Value":10000.0000}`),
	}), people: map[uuid.UUID]string{sara: "سارة"}, tables: map[uuid.UUID]structure.Table{named: {Title: "الأعمدة"}}}
	money := func(text string) fixed.Number {
		number, _ := fixed.Parse(text)
		return number
	}
	for _, c := range []struct {
		line store.History
		want described
	}{
		{line("Accounts", account, `{}`), described{name: "بنك A"}},
		{line("AccountCustodians", account, `{"UserId":`+of(sara)+`}`), described{name: "بنك A", about: "سارة"}},
		{line("Transfers", uuid.New(), `{"FromAccountId":`+of(account)+`,"ToAccountId":`+of(other)+`,"Amount":5000.0000}`),
			described{from: "بنك A", to: "الصندوق", amount: money("5000")}},
		{line("Reconciliations", uuid.New(), `{}`), described{}},
		{line("Contracts", contract, `{}`), described{name: "مؤسسة البناء", about: "التسليح", amount: money("10000")}},
		{line("ContractAttachments", contract, `{"AttachmentId":`+of(file)+`}`), described{name: "مؤسسة البناء", about: "التسليح", amount: money("10000")}},
		{line("SupplierDefaultItems", supplier, `{"ItemId":`+of(item)+`}`), described{name: "مؤسسة البناء"}},
		{line("ItemTables", named, `{"Name":"","ItemId":`+of(item)+`}`), described{name: "الأعمدة", about: "التسليح"}},
		{line("ItemTables", removed, `{"ItemId":`+of(item)+`}`), described{name: "السقف", about: "التسليح"}},
		{line("UntickedTables", uuid.New(), `{"UserId":`+of(sara)+`,"TableId":`+of(named)+`}`), described{name: "الأعمدة", about: "سارة"}},
		{line("Entries", entry, `{}`), described{name: "312", about: "خرسانة", amount: money("4250")}},
		{line("EntryTables", entry, `{"TableId":`+of(named)+`}`), described{name: "312", about: "خرسانة", amount: money("4250")}},
		{line("Invoices", entry, `{"Number":"INV-9"}`), described{name: "INV-9", about: "خرسانة"}},
		{line("EntryAttachments", entry, `{"AttachmentId":`+of(file)+`}`), described{name: "invoice.jpg", about: "خرسانة"}},
		{line("PeriodicReports", uuid.New(), `{"Number":7}`), described{name: "7"}},
		{line("ProjectPermissions", uuid.New(), `{"UserId":`+of(sara)+`,"Permission":15}`), described{name: "approveEntries", about: "سارة"}},
		{line("InactiveMembers", uuid.New(), `{"UserId":`+of(sara)+`}`), described{name: "سارة"}},
		{line("ProjectRoleNames", uuid.New(), `{"UserId":`+of(sara)+`,"RoleName":"محاسب"}`), described{name: "محاسب", about: "سارة"}},
		{line("ChosenPartners", uuid.New(), `{"UserId":`+of(sara)+`,"PartnerId":`+of(partner)+`}`), described{name: "زيد", about: "سارة"}},
		{line("ProjectTimeZones", uuid.New(), `{"TimeZone":"Asia/Dubai"}`), described{name: "Asia/Dubai"}},
		{line("ColumnSets", set, `{}`), described{name: "أعمدة الحديد"}},
		{line("SetColumns", uuid.New(), `{"Name":"الوزن","SetId":`+of(set)+`}`), described{name: "الوزن", about: "أعمدة الحديد"}},
		{line("Lists", list, `{}`), described{name: "اللون"}},
		{line("ListChoices", uuid.New(), `{"Name":"أحمر","ListId":`+of(list)+`}`), described{name: "أحمر", about: "اللون"}},
		{line("EntryAccounts", entry, `{"AccountId":`+of(account)+`}`), described{name: "312", about: "خرسانة", amount: money("4250")}},
	} {
		var got described
		things[c.line.TableName].describe(&got, known.ownValues(c.line), known)
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", c.line.TableName, got, c.want)
		}
	}
}

// UC-069 R2 (D4): a file kept shows nowhere on its own, and a part shows only when its owner wrote nothing in the same request; a line written
// before History kept the request's trace id belongs with the lines of its moment and its person (D3).
func TestR2_AFileNeverShowsAloneAndAPartOnlyWithoutItsOwner(t *testing.T) {
	sara, ali := uuid.New(), uuid.New()
	first, second := moment.Of(time.Date(2026, 11, 5, 23, 7, 21, 993673700, time.UTC)), moment.Of(time.Date(2026, 11, 5, 23, 7, 22, 205843400, time.UTC))
	rows := []store.History{
		{ID: 1, TableName: "Attachments", TraceID: "a"},
		{ID: 2, TableName: "Entries", TraceID: "b"},
		{ID: 3, TableName: "EntryTables", TraceID: "b"},
		{ID: 4, TableName: "EntryAttachments", TraceID: "c"},
		{ID: 5, TableName: "Units", TraceID: ""},
		{ID: 6, TableName: "Users", TraceID: "d"},
		{ID: 7, TableName: "Entries", At: first, UserID: sara},
		{ID: 8, TableName: "EntryTables", At: first, UserID: sara},
		{ID: 9, TableName: "EntryTables", At: second, UserID: sara},
		{ID: 10, TableName: "EntryTables", At: first, UserID: ali},
	}
	var kept []int64
	for _, row := range shown(rows) {
		kept = append(kept, row.ID)
	}
	if want := []int64{2, 4, 5, 7, 9, 10}; !slices.Equal(kept, want) {
		t.Errorf("the lines that stand for an action: %v, want %v", kept, want)
	}
}

// redix-api #76 row 283: knownAbout asks every value of a line whether it is an id; one written as a string is read, and a number, a list or a
// value not kept is no id - none of them a value the server could not read, so none is logged.
func TestRow283_AValueThatIsNoIdIsNoIdAndLogsNothing(t *testing.T) {
	var logged bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	id := uuid.New()
	kept := valuesIn(`{"Id":"` + id.String() + `","Kind":2,"Amount":12.5,"Names":["a"]}`)
	if kept.id("Id") != id || kept.id("Kind") != uuid.Nil || kept.id("Amount") != uuid.Nil || kept.id("Names") != uuid.Nil || kept.id("Missing") != uuid.Nil {
		t.Errorf("ids: %v %v %v %v %v", kept.id("Id"), kept.id("Kind"), kept.id("Amount"), kept.id("Names"), kept.id("Missing"))
	}
	if logged.Len() != 0 {
		t.Errorf("logged: %s", logged.String())
	}
}
