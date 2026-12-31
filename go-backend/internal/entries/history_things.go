// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// What a line of the project history is filtered under (R5), then what a line of one's own history is.
var areas = web.Enum{"entries", "accounts", "suppliers", "structure", "project", "people", "signIn", "biometrics", "details"}

// What a line of the project history says was done (D5).
var actions = web.Enum{"created", "changed", "deleted", "disabled", "enabled", "drafted", "sent", "approved", "rejected", "restored", "registered",
	"closed", "attached", "given", "taken", "issued", "archived", "retrieved"}

// What a line of the project history says it was done to (D5).
var thingNames = web.Enum{"entry", "file", "account", "custody", "transfer", "reconciliation", "paymentMethod", "supplier",
	"contract", "contractDocument", "category", "item", "table", "column", "columnChoice", "project", "projectLocation", "unit", "timeZone", "document",
	"periodicReport", "permission", "person", "roleName", "permissionRequest", "tableSight", "joinRequest"}

// What a line of one's own history says happened to one's login (R6).
var loginKinds = web.Enum{"signIn", "fingerprint", "google", "signOut", "biometricsOn", "biometricsOff", "created", "changed"}

// one is the value of enum named name.
func one(enum web.Enum, name string) named { return named{int64(slices.Index(enum, name)), enum} }

// actionOf is what a line of action says was done; a Create is said as its thing says it (an entry's is a draft, a report's is issued).
var actionOf = map[history.Action]string{history.Create: "created", history.Update: "changed", history.Delete: "deleted", history.Disable: "disabled", history.Enable: "enabled",
	history.Submit: "sent", history.Approve: "approved", history.Reject: "rejected", history.Restore: "restored", history.RegisterProject: "registered",
	history.ApproveProject: "approved", history.RejectProject: "rejected", history.CloseProject: "closed", history.Attach: "attached", history.Give: "given",
	history.Take: "taken", history.Archive: "archived", history.Retrieve: "retrieved"}

// thing is what a History table's record is in the project history: what a line calls it and the kind it is filtered under; the tables whose
// line stands for its line when the same request wrote one (R2); what its actions are said as where actionOf does not say them so; who may
// see its lines (R3); and how a line names it, from what History knows of it (R4).
type thing struct {
	name     string
	area     string
	owners   []string
	saidAs   map[history.Action]string
	seen     func(sight, values) bool
	describe func(*described, values, knowledge)
}

// always are owners every request has: a file kept never shows alone, but through what it is attached to (D4).
var always = []string{""}

// things lists every History table a project's lines are of; a table missing here shows nothing.
var things = map[string]thing{
	"Entries":             {name: "entry", area: "entries", saidAs: map[history.Action]string{history.Create: "drafted"}, seen: sight.entry, describe: entry},
	"EntryTables":         {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntryAccounts":       {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntryPaymentMethods": {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntrySuppliers":      {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntryAttachments":    {name: "file", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: fileOfEntry},
	"Attachments":         {name: "file", area: "entries", owners: always, seen: sight.everyone, describe: nameIn("FileName")},
	"Accounts":            {name: "account", area: "accounts", seen: sight.everyone, describe: nameIn("Name")},
	"AccountCustodians":   {name: "custody", area: "accounts", owners: []string{"Accounts"}, seen: sight.everyone, describe: custody},
	"Transfers":           {name: "transfer", area: "accounts", seen: sight.everyone, describe: transfer},
	"Reconciliations":     {name: "reconciliation", area: "accounts", seen: sight.everyone, describe: nothing},
	"PaymentMethods":      {name: "paymentMethod", area: "accounts", seen: sight.everyone, describe: nameIn("Name")},
	"Suppliers":           {name: "supplier", area: "suppliers", seen: sight.everyone, describe: nameIn("Name")},
	"Contracts":           {name: "contract", area: "suppliers", seen: sight.everyone, describe: contract},
	"ContractAttachments": {name: "contractDocument", area: "suppliers", owners: []string{"Contracts"}, seen: sight.everyone, describe: contractDocument},
	"Categories":          {name: "category", area: "structure", seen: sight.everyone, describe: nameIn("Name")},
	"Items":               {name: "item", area: "structure", owners: []string{"Projects"}, seen: sight.everyone, describe: item},
	"ItemTables":          {name: "table", area: "structure", owners: []string{"Items"}, seen: sight.table, describe: itemTable},
	"ProjectColumns":      {name: "column", area: "structure", owners: []string{"Projects"}, seen: sight.everyone, describe: nameIn("Name")},
	"ColumnChoices": {name: "columnChoice", area: "structure", owners: []string{"ProjectColumns"}, seen: sight.everyone,
		describe: partOf("ProjectColumns", "ColumnId")},
	"Projects":         {name: "project", area: "project", seen: sight.everyone, describe: nameIn("Name")},
	"Units":            {name: "unit", area: "project", seen: sight.everyone, describe: nameIn("Name")},
	"ProjectTimeZones": {name: "timeZone", area: "project", seen: sight.everyone, describe: nameIn("TimeZone")},
	"Documents":        {name: "document", area: "project", seen: sight.everyone, describe: nameIn("Name")},
	"PeriodicReports": {name: "periodicReport", area: "project", saidAs: map[history.Action]string{history.Create: "issued"}, seen: sight.reports,
		describe: periodicReport},
	"ProjectPermissions": {name: "permission", area: "people", owners: []string{"Projects"}, seen: sight.seesUsers, describe: permission},
	"InactiveMembers":    {name: "person", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: person},
	"ProjectRoleNames":   {name: "roleName", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: roleName},
	"UntickedTables":     {name: "tableSight", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: tableSight},
	"PermissionRequests": {name: "permissionRequest", area: "people", saidAs: map[history.Action]string{history.Create: "sent"}, seen: sight.seesUsers,
		describe: person},
	"JoinRequests": {name: "joinRequest", area: "people", saidAs: map[history.Action]string{history.Create: "sent"}, seen: sight.seesUsers, describe: person},
}

// described is what a line says of its record (D5): its name, what else it is about, its amount (0 for none), the accounts money went between,
// and the name it had before a rename.
type described struct {
	name, about, nameWas, from, to string
	amount                         fixed.Number
}

// nameIn names a record by its own field.
func nameIn(field string) func(*described, values, knowledge) {
	return func(d *described, record values, _ knowledge) { d.name = record.text(field) }
}

func nothing(*described, values, knowledge) {}

func entry(d *described, record values, _ knowledge) {
	if number := record.whole("Number"); number > 0 {
		d.name = strconv.FormatInt(number, 10)
	}
	d.about, d.amount = record.text("Description"), record.number("Amount")
}

// entryOfPart names the entry a part belongs to: a part's line names its entry's id as its own record.
func entryOfPart(d *described, record values, known knowledge) {
	entry(d, known.of("Entries", record.id("Id")), known)
}

func fileOfEntry(d *described, record values, known knowledge) {
	entryOfPart(d, record, known)
	d.name, d.amount = known.of("Attachments", record.id("AttachmentId")).text("FileName"), 0
}

// custody names the account a custodian line is of, which it names as its own record, and the custodian.
func custody(d *described, record values, known knowledge) {
	d.name, d.about = known.nameOf("Accounts", record.id("Id")), known.people[record.id("UserId")]
}

func transfer(d *described, record values, known knowledge) {
	d.amount = record.number("Amount")
	d.from, d.to = known.nameOf("Accounts", record.id("FromAccountId")), known.nameOf("Accounts", record.id("ToAccountId"))
}

func contract(d *described, record values, known knowledge) {
	d.name, d.about = known.nameOf("Suppliers", record.id("SupplierId")), known.nameOf("Items", record.id("ItemId"))
	d.amount = record.number("Value")
}

// contractDocument names the contract a document line is of, which it names as its own record.
func contractDocument(d *described, record values, known knowledge) {
	contract(d, known.of("Contracts", record.id("Id")), known)
}

// partOf names a record by its own name and the record of table it is a part of, whose id it keeps under field.
func partOf(table, field string) func(*described, values, knowledge) {
	return func(d *described, record values, known knowledge) {
		d.name, d.about = record.text("Name"), known.nameOf(table, record.id(field))
	}
}

func periodicReport(d *described, record values, _ knowledge) {
	d.name = strconv.FormatInt(record.whole("Number"), 10)
}

func permission(d *described, record values, known knowledge) {
	d.name, d.about = web.Camel(record.text("Permission")), known.people[record.id("UserId")]
}

func person(d *described, record values, known knowledge) { d.name = known.people[record.id("UserId")] }

func roleName(d *described, record values, known knowledge) {
	d.name, d.about = record.text("RoleName"), known.people[record.id("UserId")]
}

// item names an item by the name its line kept, a built-in one by its word in the reader's language (findings row 660).
func item(d *described, record values, known knowledge) {
	d.name = cmp.Or(known.builtInName(record.id("Id")), record.text("Name"))
}

// itemTable names a table and the item it is of, whose name one without a name shows.
func itemTable(d *described, record values, known knowledge) {
	d.about = known.itemNameOf(record.id("ItemId"))
	d.name = cmp.Or(known.tableNameOf(record.id("Id")), d.about)
}

// tableSight names the table a sight line is of, and the person (#106).
func tableSight(d *described, record values, known knowledge) {
	d.name, d.about = known.tableNameOf(record.id("TableId")), known.people[record.id("UserId")]
}

// loginKind is what a line of a login says happened to it, and the kind of one's history it is filtered under.
type loginKind struct{ kind, area string }

var loginKindOf = map[history.Action]loginKind{history.SignIn: {"signIn", "signIn"}, history.SignInByFingerprint: {"fingerprint", "signIn"},
	history.SignInByGoogle: {"google", "signIn"}, history.SignOut: {"signOut", "signIn"},
	history.TurnOnBiometrics: {"biometricsOn", "biometrics"}, history.TurnOffBiometrics: {"biometricsOff", "biometrics"}, history.Create: {"created", "details"},
	history.Update: {"changed", "details"}}
