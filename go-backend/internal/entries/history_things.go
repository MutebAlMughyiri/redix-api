// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"cmp"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// HistoryArea is what a line of the project history is filtered under (R5), then what a line of one's own history is (UC-069).
type HistoryArea int64

// The areas, in the order the API names them.
const (
	AreaEntries HistoryArea = iota
	AreaAccounts
	AreaSuppliers
	AreaStructure
	AreaProject
	AreaPeople
	AreaSignIn
	AreaBiometrics
	AreaDetails
)

var areas = web.Enum{"entries", "accounts", "suppliers", "structure", "project", "people", "signIn", "biometrics", "details"}

// MarshalJSON writes the area by its name.
func (v HistoryArea) MarshalJSON() ([]byte, error) { return areas.Write(int64(v)) }

// Name is the area by its name, as the API writes it and the web's words key it: "entries".
func (v HistoryArea) Name() string { return areas[v] }

// HistoryAction is what a line of the project history says was done (D5).
type HistoryAction int64

// The actions, in the order the API names them.
const (
	ActionCreated HistoryAction = iota
	ActionChanged
	ActionDeleted
	ActionDisabled
	ActionEnabled
	ActionDrafted
	ActionSent
	ActionApproved
	ActionRejected
	ActionRestored
	ActionRegistered
	ActionClosed
	ActionAttached
	ActionGiven
	ActionTaken
	ActionIssued
	ActionArchived
	ActionRetrieved
)

var actions = web.Enum{"created", "changed", "deleted", "disabled", "enabled", "drafted", "sent", "approved", "rejected", "restored", "registered", "closed", "attached", "given", "taken", "issued", "archived", "retrieved"}

// MarshalJSON writes the action by its name.
func (v HistoryAction) MarshalJSON() ([]byte, error) { return actions.Write(int64(v)) }

// Name is the action by its name, as the API writes it and the web's words key it: "created".
func (v HistoryAction) Name() string { return actions[v] }

// HistoryThing is what a line of the project history says it was done to (D5).
type HistoryThing int64

// The things, in the order the API names them.
const (
	ThingEntry HistoryThing = iota
	ThingFile
	ThingAccount
	ThingCustody
	ThingTransfer
	ThingReconciliation
	ThingPaymentMethod
	ThingSupplier
	ThingContract
	ThingContractDocument
	ThingCategory
	ThingItem
	ThingTable
	ThingColumn
	ThingColumnChoice
	ThingProject
	ThingProjectLocation
	ThingUnit
	ThingTimeZone
	ThingDocument
	ThingPeriodicReport
	ThingPermission
	ThingPerson
	ThingRoleName
	ThingPermissionRequest
	ThingTableSight
	ThingJoinRequest
)

var thingNames = web.Enum{"entry", "file", "account", "custody", "transfer", "reconciliation", "paymentMethod", "supplier", "contract", "contractDocument", "category", "item", "table", "column", "columnChoice", "project", "projectLocation", "unit", "timeZone", "document", "periodicReport", "permission", "person", "roleName", "permissionRequest", "tableSight", "joinRequest"}

// MarshalJSON writes the thing by its name.
func (v HistoryThing) MarshalJSON() ([]byte, error) { return thingNames.Write(int64(v)) }

// Name is the thing by its name, as the API writes it and the web's words key it: "entry".
func (v HistoryThing) Name() string { return thingNames[v] }

// LoginHistoryKind is what a line of one's own history says happened to one's login (R6).
type LoginHistoryKind int64

// The kinds, in the order the API names them.
const (
	LoginSignIn LoginHistoryKind = iota
	LoginFingerprint
	LoginGoogle
	LoginSignOut
	LoginBiometricsOn
	LoginBiometricsOff
	LoginCreated
	LoginChanged
)

var loginKinds = web.Enum{"signIn", "fingerprint", "google", "signOut", "biometricsOn", "biometricsOff", "created", "changed"}

// MarshalJSON writes the kind by its name.
func (v LoginHistoryKind) MarshalJSON() ([]byte, error) { return loginKinds.Write(int64(v)) }

// Name is the kind by its name, as the API writes it and the web's words key it: "signIn".
func (v LoginHistoryKind) Name() string { return loginKinds[v] }

// actionOf is what a line of action says was done; a Create is said as its thing says it (an entry's is a draft, a report's is issued).
var actionOf = map[history.Action]HistoryAction{history.Create: ActionCreated, history.Update: ActionChanged, history.Delete: ActionDeleted, history.Disable: ActionDisabled,
	history.Enable: ActionEnabled, history.Submit: ActionSent, history.Approve: ActionApproved, history.Reject: ActionRejected, history.Restore: ActionRestored,
	history.RegisterProject: ActionRegistered, history.ApproveProject: ActionApproved, history.RejectProject: ActionRejected, history.CloseProject: ActionClosed,
	history.Attach: ActionAttached, history.Give: ActionGiven, history.Take: ActionTaken, history.Archive: ActionArchived, history.Retrieve: ActionRetrieved}

// thing is what a History table's record is in the project history: what a line calls it and the kind it is filtered under; the tables whose
// line stands for its line when the same request wrote one (R2); what its actions are said as where actionOf does not say them so; who may
// see its lines (R3); and how a line names it, from what History knows of it (R4).
type thing struct {
	name     HistoryThing
	area     HistoryArea
	owners   []string
	saidAs   map[history.Action]HistoryAction
	seen     func(sight, values) bool
	describe func(*described, values, knowledge)
}

// always are owners every request has: a file kept never shows alone, but through what it is attached to (D4).
var always = []string{""}

// things lists every History table a project's lines are of; a table missing here shows nothing.
var things = map[string]thing{
	"Entries":             {name: ThingEntry, area: AreaEntries, saidAs: map[history.Action]HistoryAction{history.Create: ActionDrafted}, seen: sight.entry, describe: entry},
	"EntryTables":         {name: ThingEntry, area: AreaEntries, owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntryAccounts":       {name: ThingEntry, area: AreaEntries, owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntryPaymentMethods": {name: ThingEntry, area: AreaEntries, owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntrySuppliers":      {name: ThingEntry, area: AreaEntries, owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntryAttachments":    {name: ThingFile, area: AreaEntries, owners: []string{"Entries"}, seen: sight.entry, describe: fileOfEntry},
	"Attachments":         {name: ThingFile, area: AreaEntries, owners: always, seen: sight.everyone, describe: nameIn("FileName")},
	"Accounts":            {name: ThingAccount, area: AreaAccounts, seen: sight.everyone, describe: nameIn("Name")},
	"AccountCustodians":   {name: ThingCustody, area: AreaAccounts, owners: []string{"Accounts"}, seen: sight.everyone, describe: custody},
	"Transfers":           {name: ThingTransfer, area: AreaAccounts, seen: sight.everyone, describe: transfer},
	"Reconciliations":     {name: ThingReconciliation, area: AreaAccounts, seen: sight.everyone, describe: nothing},
	"PaymentMethods":      {name: ThingPaymentMethod, area: AreaAccounts, seen: sight.everyone, describe: nameIn("Name")},
	"Suppliers":           {name: ThingSupplier, area: AreaSuppliers, seen: sight.everyone, describe: nameIn("Name")},
	"Contracts":           {name: ThingContract, area: AreaSuppliers, seen: sight.everyone, describe: contract},
	"ContractAttachments": {name: ThingContractDocument, area: AreaSuppliers, owners: []string{"Contracts"}, seen: sight.everyone, describe: contractDocument},
	"Categories":          {name: ThingCategory, area: AreaStructure, seen: sight.everyone, describe: nameIn("Name")},
	"Items":               {name: ThingItem, area: AreaStructure, owners: []string{"Projects"}, seen: sight.everyone, describe: item},
	"ItemTables":          {name: ThingTable, area: AreaStructure, owners: []string{"Items"}, seen: sight.table, describe: itemTable},
	"ProjectColumns":      {name: ThingColumn, area: AreaStructure, owners: []string{"Projects"}, seen: sight.everyone, describe: nameIn("Name")},
	"ColumnChoices": {name: ThingColumnChoice, area: AreaStructure, owners: []string{"ProjectColumns"}, seen: sight.everyone,
		describe: partOf("ProjectColumns", "ColumnId")},
	"Projects":         {name: ThingProject, area: AreaProject, seen: sight.everyone, describe: nameIn("Name")},
	"Units":            {name: ThingUnit, area: AreaProject, seen: sight.everyone, describe: nameIn("Name")},
	"ProjectTimeZones": {name: ThingTimeZone, area: AreaProject, seen: sight.everyone, describe: nameIn("TimeZone")},
	"Documents":        {name: ThingDocument, area: AreaProject, seen: sight.everyone, describe: nameIn("Name")},
	"PeriodicReports": {name: ThingPeriodicReport, area: AreaProject, saidAs: map[history.Action]HistoryAction{history.Create: ActionIssued}, seen: sight.reports,
		describe: periodicReport},
	"ProjectPermissions": {name: ThingPermission, area: AreaPeople, owners: []string{"Projects"}, seen: sight.seesUsers, describe: permission},
	"InactiveMembers":    {name: ThingPerson, area: AreaPeople, owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: person},
	"ProjectRoleNames":   {name: ThingRoleName, area: AreaPeople, owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: roleName},
	"UntickedTables":     {name: ThingTableSight, area: AreaPeople, owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: tableSight},
	"PermissionRequests": {name: ThingPermissionRequest, area: AreaPeople, saidAs: map[history.Action]HistoryAction{history.Create: ActionSent}, seen: sight.seesUsers,
		describe: person},
	"JoinRequests": {name: ThingJoinRequest, area: AreaPeople, saidAs: map[history.Action]HistoryAction{history.Create: ActionSent}, seen: sight.seesUsers, describe: person},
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
type loginKind struct {
	kind LoginHistoryKind
	area HistoryArea
}

var loginKindOf = map[history.Action]loginKind{history.SignIn: {LoginSignIn, AreaSignIn}, history.SignInByFingerprint: {LoginFingerprint, AreaSignIn},
	history.SignInByGoogle: {LoginGoogle, AreaSignIn}, history.SignOut: {LoginSignOut, AreaSignIn},
	history.TurnOnBiometrics: {LoginBiometricsOn, AreaBiometrics}, history.TurnOffBiometrics: {LoginBiometricsOff, AreaBiometrics}, history.Create: {LoginCreated, AreaDetails},
	history.Update: {LoginChanged, AreaDetails}}
