// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/stored"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// «سجل المشروع» and «سجلي» (UC-069, redix-api #86): every action in a project, one line per request, each shown only to whoever may see its
// record; and every line of one's own login.

// What a line of the project history is filtered under (R5), then what a line of one's own history is.
var areas = web.Enum{"entries", "accounts", "partners", "suppliers", "structure", "project", "people", "signIn", "password", "biometrics", "details"}

// What a line of the project history says was done (D5).
var actions = web.Enum{"created", "changed", "deleted", "disabled", "enabled", "drafted", "sent", "approved", "rejected", "restored", "registered",
	"closed", "attached", "given", "taken", "issued", "archived", "retrieved"}

// What a line of the project history says it was done to (D5).
var thingNames = web.Enum{"entry", "invoice", "file", "account", "custody", "transfer", "reconciliation", "paymentMethod", "partner", "partnerLogin", "supplier",
	"contract", "contractDocument", "category", "item", "subgroup", "column", "defaultColumn", "project", "unit", "timeZone", "document",
	"periodicReport", "permission", "person", "roleName", "partnerSight", "permissionRequest", "tableSight"}

// What a line of one's own history says happened to one's login (R6).
var loginKinds = web.Enum{"signIn", "signOut", "signInFailed", "locked", "passwordChanged", "passwordReset", "biometricsOn", "biometricsOff",
	"created", "changed"}

// one is the value of enum named name.
func one(enum web.Enum, name string) named { return named{int64(slices.Index(enum, name)), enum} }

// actionOf is what a line of action says was done; a Create is said as its thing says it (an entry's is a draft, a report's is issued).
var actionOf = map[string]string{"Create": "created", "Update": "changed", "Delete": "deleted", "Disable": "disabled", "Enable": "enabled",
	"Submit": "sent", "Approve": "approved", "Reject": "rejected", "Restore": "restored", "Reverse": "approved", "RegisterProject": "registered",
	"ApproveProject": "approved", "RejectProject": "rejected", "CloseProject": "closed", "Attach": "attached", "AssignProject": "given",
	"RemoveProject": "taken", "Archive": "archived", "Retrieve": "retrieved"}

// thing is what a History table's record is in the project history: what a line calls it and the kind it is filtered under; the tables whose
// line stands for its line when the same request wrote one (R2); what its actions are said as where actionOf does not say them so; who may
// see its lines (R3); and how a line names it, from what History knows of it (R4).
type thing struct {
	name     string
	area     string
	owners   []string
	saidAs   map[string]string
	seen     func(sight, values) bool
	describe func(*described, values, knowledge)
}

// always are owners every request has: a file kept never shows alone, but through what it is attached to (D4).
var always = []string{""}

// things lists every History table a project's lines are of; a table missing here shows nothing, and TestR2_EveryProjectTableIsAThing fails.
var things = map[string]thing{
	"Entries":                  {name: "entry", area: "entries", saidAs: map[string]string{"Create": "drafted"}, seen: sight.entry, describe: entry},
	"ExpenseDetails":           {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"PurchaseDetails":          {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"ContractorPaymentDetails": {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"RevenueDetails":           {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"CapitalMovementDetails":   {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"Invoices":                 {name: "invoice", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: invoice},
	"EntryAttachments":         {name: "file", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: fileOfEntry},
	"Attachments":              {name: "file", area: "entries", owners: always, seen: sight.everyone, describe: nameIn("FileName")},
	"Accounts":                 {name: "account", area: "accounts", seen: sight.everyone, describe: nameIn("Name")},
	"AccountCustodians":        {name: "custody", area: "accounts", owners: []string{"Accounts"}, seen: sight.everyone, describe: custody},
	"Transfers":                {name: "transfer", area: "accounts", seen: sight.everyone, describe: transfer},
	"Reconciliations":          {name: "reconciliation", area: "accounts", seen: sight.everyone, describe: nothing},
	"PaymentMethods":           {name: "paymentMethod", area: "accounts", seen: sight.everyone, describe: nameIn("Name")},
	"Partners":                 {name: "partner", area: "partners", seen: sight.partner, describe: nameIn("Name")},
	"PartnerUsers":             {name: "partnerLogin", area: "partners", owners: []string{"Partners"}, seen: sight.partner, describe: partnerLogin},
	"Suppliers":                {name: "supplier", area: "suppliers", seen: sight.everyone, describe: nameIn("Name")},
	"SupplierDefaultItems": {name: "supplier", area: "suppliers", owners: []string{"Suppliers"},
		saidAs: map[string]string{"Create": "changed", "Update": "changed", "Delete": "changed"}, seen: sight.everyone, describe: supplierOfItem},
	"Contracts":               {name: "contract", area: "suppliers", seen: sight.everyone, describe: contract},
	"ContractAttachments":     {name: "contractDocument", area: "suppliers", owners: []string{"Contracts"}, seen: sight.everyone, describe: contractDocument},
	"Categories":              {name: "category", area: "structure", seen: sight.everyone, describe: nameIn("Name")},
	"Items":                   {name: "item", area: "structure", seen: sight.everyone, describe: nameIn("Name")},
	"Subgroups":               {name: "subgroup", area: "structure", owners: []string{"Items"}, seen: sight.everyone, describe: ofItem},
	"ItemColumns":             {name: "column", area: "structure", owners: []string{"Items", "DefaultColumns"}, seen: sight.everyone, describe: ofItem},
	"DefaultColumns":          {name: "defaultColumn", area: "structure", seen: sight.everyone, describe: nameIn("Name")},
	"Projects":                {name: "project", area: "project", seen: sight.everyone, describe: nameIn("Name")},
	"Units":                   {name: "unit", area: "project", seen: sight.everyone, describe: nameIn("Name")},
	"ProjectTimeZones":        {name: "timeZone", area: "project", seen: sight.everyone, describe: nameIn("TimeZone")},
	"ProjectStructureSources": {name: "project", area: "project", owners: []string{"Projects"}, seen: sight.everyone, describe: nothing},
	"Documents":               {name: "document", area: "project", seen: sight.everyone, describe: nameIn("Name")},
	"PeriodicReports": {name: "periodicReport", area: "project", saidAs: map[string]string{"Create": "issued"}, seen: sight.reports,
		describe: periodicReport},
	"ProjectPermissions": {name: "permission", area: "people", owners: []string{"Projects"}, seen: sight.managingUsers, describe: permission},
	"InactiveMembers":    {name: "person", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.managingUsers, describe: person},
	"ProjectRoleNames":   {name: "roleName", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.managingUsers, describe: roleName},
	"ChosenPartners":     {name: "partnerSight", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.managingUsers, describe: partnerSight},
	"UnseenGroups":       {name: "tableSight", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.managingUsers, describe: tableSight},
	"UnseenContracts":    {name: "tableSight", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.managingUsers, describe: tableSight},
	"UnseenPartners":     {name: "tableSight", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.managingUsers, describe: tableSight},
	"PermissionRequests": {name: "permissionRequest", area: "people", saidAs: map[string]string{"Create": "sent"}, seen: sight.managingUsers,
		describe: person},
}

// values is everything History knows of one record: each value its lines kept, the newest winning, so a deleted record keeps its name (R4).
type values map[string]json.RawMessage

func (v values) text(name string) string {
	var text string
	stored.Read(v[name], &text)
	return text
}

// id is the id a value kept under name holds; uuid.Nil for none, and for a value that is no id - a kind, an amount - which knownAbout asks every
// value of a line about, so it is read from the stored text itself: an id is written as a plain JSON string, with nothing to unescape.
func (v values) id(name string) uuid.UUID {
	id, _ := uuid.Parse(strings.Trim(string(v[name]), `"`))
	return id
}

func (v values) number(name string) fixed.Number {
	number, _ := fixed.Parse(string(bytes.Trim(v[name], `"`)))
	return number
}

func (v values) whole(name string) int64 {
	var whole float64
	stored.Read(v[name], &whole)
	return int64(whole)
}

// record names one record as History does: its table and its id.
type record struct {
	table string
	id    uuid.UUID
}

// knowledge is what the lines of a project say of every record, and the names of everyone.
type knowledge struct {
	records map[record]values
	people  map[uuid.UUID]string
}

func (k knowledge) of(table string, id uuid.UUID) values { return k.records[record{table, id}] }

func (k knowledge) nameOf(table string, id uuid.UUID) string { return k.of(table, id).text("Name") }

// knowledgeOf is what rows, oldest first, say of each record: every value a line kept before or after it, the newest winning.
func knowledgeOf(rows []store.History, people map[uuid.UUID]string) knowledge {
	known := knowledge{records: map[record]values{}, people: people}
	for _, row := range rows {
		key := record{row.TableName, row.RecordID}
		if known.records[key] == nil {
			known.records[key] = values{}
		}
		known.records[key].add(row)
	}
	return known
}

// add takes in the values row kept before and after its change, these winning.
func (v values) add(row store.History) {
	for _, kept := range []string{row.Before, row.After} {
		maps.Copy(v, valuesIn(kept))
	}
}

// ownValues are what History knows of row's record, with row's own values over them: a line says what its own change did, and knows the id of
// the record it names.
func (k knowledge) ownValues(row store.History) values {
	own := values{"Id": json.RawMessage(strconv.Quote(row.RecordID.String()))}
	maps.Copy(own, k.of(row.TableName, row.RecordID))
	own.add(row)
	return own
}

// valuesIn are the values a line kept, before or after its change.
func valuesIn(kept string) values {
	var some values
	stored.Read([]byte(kept), &some)
	return some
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

// invoice names an invoice number, and the entry it is of, which its line names as its own record.
func invoice(d *described, record values, known knowledge) {
	entryOfPart(d, record, known)
	d.name, d.amount = record.text("Number"), 0
}

// supplierOfItem names the supplier a default item is of, which its line names as its own record.
func supplierOfItem(d *described, record values, known knowledge) {
	d.name = known.nameOf("Suppliers", record.id("Id"))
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

// partnerLogin names the partner a login line is of, which it names as its own record, and the login.
func partnerLogin(d *described, record values, known knowledge) {
	d.name, d.about = known.nameOf("Partners", record.id("Id")), known.people[record.id("UserId")]
}

func contract(d *described, record values, known knowledge) {
	d.name, d.about = known.nameOf("Suppliers", record.id("SupplierId")), known.nameOf("Items", record.id("ItemId"))
	d.amount = record.number("Value")
}

// contractDocument names the contract a document line is of, which it names as its own record.
func contractDocument(d *described, record values, known knowledge) {
	contract(d, known.of("Contracts", record.id("Id")), known)
}

func ofItem(d *described, record values, known knowledge) {
	d.name, d.about = record.text("Name"), known.nameOf("Items", record.id("ItemId"))
}

func periodicReport(d *described, record values, _ knowledge) {
	d.name = strconv.FormatInt(record.whole("Number"), 10)
}

func permission(d *described, record values, known knowledge) {
	if number := record.whole("Permission"); number >= 0 && number < int64(len(access.All)) {
		d.name = web.Camel(string(access.All[number]))
	}
	d.about = known.people[record.id("UserId")]
}

func person(d *described, record values, known knowledge) { d.name = known.people[record.id("UserId")] }

func roleName(d *described, record values, known knowledge) {
	d.name, d.about = record.text("RoleName"), known.people[record.id("UserId")]
}

func partnerSight(d *described, record values, known knowledge) {
	d.name, d.about = known.nameOf("Partners", record.id("PartnerId")), known.people[record.id("UserId")]
}

// tableSight names the table a sight line is of, a group by its name and a contract by its contractor's, and the person (#106).
func tableSight(d *described, record values, known knowledge) {
	table := record.id("TableId")
	d.name = cmp.Or(known.nameOf("Subgroups", table), known.nameOf("Suppliers", known.of("Contracts", table).id("SupplierId")))
	d.about = known.people[record.id("UserId")]
}

// sight is what the caller may see in the project (R3): the entries that the Entries screens show them, and their permissions.
type sight struct {
	caller    access.Caller
	projectID uuid.UUID
	entries   map[uuid.UUID]bool
}

// sightOf is what caller sees of the entries rows are about, and the decisions on them, read for those entries alone (#87): each row's record,
// and for an entry's part the entry its own values, owns, name.
func sightOf(c changes.Change, caller access.Caller, known facts, rows []store.History, owns []values) (sight, []store.EntryDecision, error) {
	ids := make([]uuid.UUID, 0, 2*len(rows))
	for i, row := range rows {
		ids = append(ids, row.RecordID, owns[i].id("Id"))
	}
	about, err := entriesIn(c, known, ids)
	if err != nil {
		return sight{}, nil, err
	}
	decisions, err := c.Q.DecisionsOf(c.Ctx, store.DecisionsOfParams{Entries: db.IDList(ids), ProjectID: c.ProjectID})
	if err != nil {
		return sight{}, nil, err
	}
	sees := sight{caller: caller, projectID: c.ProjectID, entries: map[uuid.UUID]bool{}}
	for _, entry := range about {
		sees.entries[entry.ID] = false
	}
	for _, entry := range known.seenAmong(caller, c.ProjectID, about) {
		sees.entries[entry.ID] = true
	}
	return sees, decisions, nil
}

func (s sight) everyone(values) bool { return true }

// entry: an entry the entries screens show the caller (seenAmong), whose id an entry's line and its parts' name as their record; one deleted
// since, only to whoever recorded it, since a deleted entry is a draft or was never approved, and nothing else says whose capital it moved.
func (s sight) entry(record values) bool {
	if seen, kept := s.entries[record.id("Id")]; kept {
		return seen
	}
	return record.id("CreatedByUserId") == s.caller.UserID
}

// partner: a partner's lines, and its login's, which name the partner as their own record, for whoever sees its table (BR-31, #184).
func (s sight) partner(record values) bool {
	return s.caller.Access.Sees(s.projectID, record.id("Id"))
}

func (s sight) managingUsers(values) bool {
	return s.caller.Access.Holds(s.projectID, access.ManageUsers)
}

func (s sight) reports(values) bool { return s.caller.Access.Holds(s.projectID, access.SeeReports) }

// requestOf is the request that wrote row: its trace id; for a line written before History kept one (D3), the moment and the person, which one
// request's lines share and the next request's never do, a moment being kept to the ten-millionth of a second.
func requestOf(row store.History) string {
	if row.TraceID == "" {
		return row.At.String() + " " + row.UserID.String()
	}
	return row.TraceID
}

// shown keeps of rows the lines that stand for an action (R2): a line goes when the request that wrote it also wrote a line of one of its
// owners, which stands for it.
func shown(rows []store.History) []store.History {
	wrote := map[string]map[string]bool{}
	for _, row := range rows {
		request := requestOf(row)
		if wrote[request] == nil {
			wrote[request] = map[string]bool{"": true}
		}
		wrote[request][row.TableName] = true
	}
	var kept []store.History
	for _, row := range rows {
		kind, isThing := things[row.TableName]
		if isThing && !slices.ContainsFunc(kind.owners, func(owner string) bool { return wrote[requestOf(row)][owner] }) {
			kept = append(kept, row)
		}
	}
	return kept
}

// ProjectLine is a line of «سجل المشروع», as the app's and the web's project history say it (UC-069, redix-api #172).
type ProjectLine struct {
	ID      int64         `json:"id"`
	At      moment.Moment `json:"at"`
	By      string        `json:"by"`
	Area    named         `json:"area"`
	Action  named         `json:"action"`
	Thing   named         `json:"thing"`
	Name    string        `json:"name"`
	About   string        `json:"about"`
	NameWas string        `json:"nameWas"`
	From    string        `json:"from"`
	To      string        `json:"to"`
	Amount  fixed.Number  `json:"amount"`
}

func (l ProjectLine) holds(text string) bool {
	return spelling.Holds(text, l.Amount, l.By, l.Name, l.About, l.NameWas, l.From, l.To)
}

// projectHistory is a page of «سجل المشروع» (UC-069 R1-R5): every action in the project, one line per request, newest first, each only for
// someone who may see its record; area keeps one kind of record, any other text every kind.
func (s Routes) projectHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := ProjectHistoryOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query())
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, lines)
}

// ProjectHistoryOf is a page of projectID's «سجل المشروع» as caller may see it, as projectHistory answers it, paged and narrowed by query's area,
// by, before and text: the rule both doors call, the app's route and the web's (redix-api #172). The error is the database's.
func ProjectHistoryOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values) ([]ProjectLine, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID}
	area, areaErr := areas.Parse(query.Get("area"))
	known, err := namesOf(c)
	if err != nil {
		return nil, err
	}
	return page(query, wholeRequests(c, projectLines(c)), func(batch []store.History) ([]ProjectLine, error) {
		rows, err := shownOf(c, batch)
		if err != nil {
			return nil, err
		}
		records, err := knownAbout(c, rows, known.authors)
		if err != nil {
			return nil, err
		}
		owns := make([]values, len(rows))
		for i, row := range rows {
			owns[i] = records.ownValues(row)
		}
		sees, decisions, err := sightOf(c, caller, known, rows, owns)
		if err != nil {
			return nil, err
		}
		var made []ProjectLine
		for i, row := range rows {
			kind := things[row.TableName]
			if kind.seen(sees, owns[i]) && (areaErr != nil || kind.area == areas[area]) {
				made = append(made, projectLineOf(row, owns[i], records, decisions))
			}
		}
		return made, nil
	})
}

// projectLineOf is the line of «سجل المشروع» row stands for, described from its own values and what History knows of its records (UC-069 R1-R4).
func projectLineOf(row store.History, own values, records knowledge, decisions []store.EntryDecision) ProjectLine {
	kind := things[row.TableName]
	action := actionOf[row.Action]
	if said, saidSo := kind.saidAs[row.Action]; saidSo {
		action = said
	}
	var said described
	kind.describe(&said, own, records)
	if row.Action == "Update" {
		said.nameWas = valuesIn(row.Before).text("Name")
	}
	if row.Action == "Reject" {
		said.about = reasonOf(decisions, row.RecordID, row.At)
	}
	if row.Action == "Retrieve" {
		said.about = valuesIn(row.After).text("ArchivedAt")
	}
	return ProjectLine{ID: row.ID, At: row.At, By: records.people[row.UserID], Area: one(areas, kind.area), Action: one(actions, action),
		Thing: one(thingNames, kind.name), Name: said.name, About: said.about, NameWas: said.nameWas, From: said.from, To: said.to, Amount: said.amount}
}

// wholeRequests reads as read does, each full batch read on to the end of its last request: a request's lines sit together, and one can hold
// thousands, as a project file's load writes, so no request is split between two batches (#87).
func wholeRequests(c changes.Change, read historyLines) historyLines {
	return func(before, take int64) ([]store.History, error) {
		batch, err := read(before, take)
		if err != nil || int64(len(batch)) < take {
			return batch, err
		}
		rest, err := restOfRequest(c, batch[len(batch)-1], false)
		return append(batch, rest...), err
	}
}

// shownOf is shown over a batch, the newer lines of its first request read first: a page that begins after a line can begin inside a request
// (#87). Only the batch's own rows come back.
func shownOf(c changes.Change, batch []store.History) ([]store.History, error) {
	if len(batch) == 0 {
		return nil, nil
	}
	newer, err := restOfRequest(c, batch[0], true)
	if err != nil {
		return nil, err
	}
	inBatch := map[int64]bool{}
	for _, row := range batch {
		inBatch[row.ID] = true
	}
	return slices.DeleteFunc(shown(append(newer, batch...)), func(row store.History) bool { return !inBatch[row.ID] }), nil
}

// restOfRequest is the lines of row's request beyond it, the newer ones when newer and the older ones otherwise, read until the request ends: a
// page's worth first, since most requests write a few lines, then twice as many each time, as a page reads its batches (#87).
func restOfRequest(c changes.Change, row store.History, newer bool) ([]store.History, error) {
	request := requestOf(row)
	var rest []store.History
	for from, take := row.ID, int64(PageSize); ; take = min(2*take, historyBatch) {
		var lines []store.History
		var err error
		if newer {
			lines, err = c.Q.HistoryAfter(c.Ctx, store.HistoryAfterParams{ProjectID: c.ProjectID, After: from, Take: take})
		} else {
			lines, err = c.Q.HistoryBefore(c.Ctx, store.HistoryBeforeParams{ProjectID: c.ProjectID, Before: from, Take: take})
		}
		if err != nil {
			return nil, err
		}
		for _, line := range lines {
			if requestOf(line) != request {
				return rest, nil
			}
			rest = append(rest, line)
		}
		if int64(len(lines)) < take {
			return rest, nil
		}
		from = lines[len(lines)-1].ID
	}
}

// naming are the tables a line's description can name a record of by an id its values keep: an entry, a supplier, an attachment, an account,
// a partner, an item, a contract or a group (the describe functions above).
var naming = []string{"Entries", "Suppliers", "Attachments", "Accounts", "Partners", "Items", "Contracts", "Subgroups"}

// knownAbout is what History knows of rows' records and of the records their values name, two steps on (a group's sight line names a contract, a
// contract its supplier): every line of each, read through the index on table and record, where every line of the project was read (#87). A
// record's knowledge comes from its own lines alone, so reading a few records more changes no line.
func knownAbout(c changes.Change, rows []store.History, people map[uuid.UUID]string) (knowledge, error) {
	known := knowledge{records: map[record]values{}, people: people}
	asked := map[record]bool{}
	var fresh []record
	ask := func(one record) {
		if !asked[one] {
			asked[one] = true
			fresh = append(fresh, one)
		}
	}
	for _, row := range rows {
		ask(record{row.TableName, row.RecordID})
	}
	for step := 0; step < 3 && len(fresh) > 0; step++ {
		pairs := make([][2]string, 0, len(fresh))
		for _, one := range fresh {
			pairs = append(pairs, [2]string{one.table, one.id.String()})
		}
		lines, err := c.Q.HistoryOfRecords(c.Ctx, store.HistoryOfRecordsParams{Records: recordList(pairs), ProjectID: c.ProjectID})
		if err != nil {
			return knowledge{}, err
		}
		learnt := knowledgeOf(lines, people).records
		maps.Copy(known.records, learnt)
		fresh = nil
		for _, kept := range learnt {
			for name := range kept {
				if id := kept.id(name); id != uuid.Nil {
					for _, table := range naming {
						ask(record{table, id})
					}
				}
			}
		}
	}
	return known, nil
}

// reasonOf is the reason entryID was rejected with at: the decision of that moment.
func reasonOf(decisions []store.EntryDecision, entryID uuid.UUID, at moment.Moment) string {
	for _, decision := range decisions {
		if decision.EntryID == entryID && decision.Action == rejectedBy && decision.At.Equal(at.Time) {
			return decision.Reason
		}
	}
	return ""
}

// loginKind is what a line of a login says happened to it, and the kind of one's history it is filtered under.
type loginKind struct{ kind, area string }

var loginKindOf = map[string]loginKind{"SignIn": {"signIn", "signIn"}, "SignOut": {"signOut", "signIn"}, "SignInFailed": {"signInFailed", "signIn"},
	"AccountLocked": {"locked", "signIn"}, "ChangePassword": {"passwordChanged", "password"}, "ResetPassword": {"passwordReset", "password"},
	"TurnOnBiometrics": {"biometricsOn", "biometrics"}, "TurnOffBiometrics": {"biometricsOff", "biometrics"}, "Create": {"created", "details"},
	"Update": {"changed", "details"}}

// LoginLine is a line of «سجلي», as the app's and the web's My history say it (UC-069 R6, redix-api #172).
type LoginLine struct {
	ID    int64         `json:"id"`
	At    moment.Moment `json:"at"`
	By    string        `json:"by"`
	Area  named         `json:"area"`
	Kind  named         `json:"kind"`
	About string        `json:"about"`
}

func (l LoginLine) holds(text string) bool { return spelling.Holds(text, 0, l.By, l.About) }

// myHistory is a page of «سجلي» (UC-069 R6): every line of the caller's own login, whoever wrote it, newest first; what a change set shows
// only as the name, username, mobile and email it gave, never a hash, a code or a token. area keeps one kind, any other text every kind.
func (s Routes) myHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := MyHistoryOf(r.Context(), s.database.Queries(), caller, r.URL.Query())
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, lines)
}

// MyHistoryOf is a page of caller's «سجلي», as myHistory answers it, paged and narrowed by query's area, before and text: the rule both doors
// call, the app's route and the web's (redix-api #172). The error is the database's.
func MyHistoryOf(ctx context.Context, q *store.Queries, caller access.Caller, query url.Values) ([]LoginLine, error) {
	area, areaErr := areas.Parse(query.Get("area"))
	rows, err := q.HistoryOfLogin(ctx, caller.UserID)
	people, peopleErr := q.UserNames(ctx)
	if err := errors.Join(err, peopleErr); err != nil {
		return nil, err
	}
	names := map[uuid.UUID]string{}
	for _, person := range people {
		names[person.ID] = person.DisplayName
	}
	keep := func(row store.History) bool {
		kind, known := loginKindOf[row.Action]
		return known && (areaErr != nil || kind.area == areas[area])
	}
	// One login's lines are few, so they are read whole and handed to the pager as one batch.
	mine := func(before, _ int64) ([]store.History, error) {
		return slices.DeleteFunc(slices.Clone(rows), func(row store.History) bool { return row.ID >= before }), nil
	}
	return page(query, mine, each(keep, func(row store.History) LoginLine {
		kind, gave := loginKindOf[row.Action], valuesIn(row.After)
		var about []string
		for _, field := range []string{"DisplayName", "Username", "Mobile", "Email"} {
			if text := gave.text(field); text != "" && row.Action == "Update" {
				about = append(about, text)
			}
		}
		return LoginLine{ID: row.ID, At: row.At, By: names[row.UserID], Area: one(areas, kind.area), Kind: one(loginKinds, kind.kind),
			About: strings.Join(about, " · ")}
	}))
}
