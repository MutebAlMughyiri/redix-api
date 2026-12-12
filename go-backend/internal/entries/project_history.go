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
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/stored"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// «سجل المشروع» and «سجلي» (UC-069, redix-api #86): every action in a project, one line per request, each shown only to whoever may see its
// record; and every line of one's own login.

// What a line of the project history is filtered under (R5), then what a line of one's own history is.
var areas = web.Enum{"entries", "accounts", "suppliers", "structure", "project", "people", "signIn", "biometrics", "details"}

// What a line of the project history says was done (D5).
var actions = web.Enum{"created", "changed", "deleted", "disabled", "enabled", "drafted", "sent", "approved", "rejected", "restored", "registered",
	"closed", "attached", "given", "taken", "issued", "archived", "retrieved"}

// What a line of the project history says it was done to (D5).
var thingNames = web.Enum{"entry", "invoice", "file", "account", "custody", "transfer", "reconciliation", "paymentMethod", "supplier",
	"contract", "contractDocument", "category", "item", "table", "column", "columnSet", "list", "listChoice", "columnChoice", "project", "projectLocation", "unit", "timeZone", "document",
	"periodicReport", "permission", "person", "roleName", "permissionRequest", "tableSight", "joinRequest"}

// What a line of one's own history says happened to one's login (R6).
var loginKinds = web.Enum{"signIn", "fingerprint", "google", "signOut", "biometricsOn", "biometricsOff", "created", "changed"}

// one is the value of enum named name.
func one(enum web.Enum, name string) named { return named{int64(slices.Index(enum, name)), enum} }

// actionOf is what a line of action says was done; a Create is said as its thing says it (an entry's is a draft, a report's is issued).
var actionOf = map[string]string{"Create": "created", "Update": "changed", "Delete": "deleted", "Disable": "disabled", "Enable": "enabled",
	"Submit": "sent", "Approve": "approved", "Reject": "rejected", "Restore": "restored", "RegisterProject": "registered",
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

// things lists every History table a project's lines are of; a table missing here shows nothing.
var things = map[string]thing{
	"Entries":             {name: "entry", area: "entries", saidAs: map[string]string{"Create": "drafted"}, seen: sight.entry, describe: entry},
	"EntryTables":         {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntryAccounts":       {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntryPaymentMethods": {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"EntrySuppliers":      {name: "entry", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: entryOfPart},
	"Invoices":            {name: "invoice", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: invoice},
	"EntryAttachments":    {name: "file", area: "entries", owners: []string{"Entries"}, seen: sight.entry, describe: fileOfEntry},
	"Attachments":         {name: "file", area: "entries", owners: always, seen: sight.everyone, describe: nameIn("FileName")},
	"Accounts":            {name: "account", area: "accounts", seen: sight.everyone, describe: nameIn("Name")},
	"AccountCustodians":   {name: "custody", area: "accounts", owners: []string{"Accounts"}, seen: sight.everyone, describe: custody},
	"Transfers":           {name: "transfer", area: "accounts", seen: sight.everyone, describe: transfer},
	"Reconciliations":     {name: "reconciliation", area: "accounts", seen: sight.everyone, describe: nothing},
	"PaymentMethods":      {name: "paymentMethod", area: "accounts", seen: sight.everyone, describe: nameIn("Name")},
	"Partners":            {name: "table", area: "structure", seen: sight.table, describe: nameIn("Name")},
	"Suppliers":           {name: "supplier", area: "suppliers", seen: sight.everyone, describe: nameIn("Name")},
	"SupplierDefaultItems": {name: "supplier", area: "suppliers", owners: []string{"Suppliers"},
		saidAs: map[string]string{"Create": "changed", "Update": "changed", "Delete": "changed"}, seen: sight.everyone, describe: supplierOfItem},
	"Contracts":           {name: "contract", area: "suppliers", seen: sight.everyone, describe: contract},
	"ContractAttachments": {name: "contractDocument", area: "suppliers", owners: []string{"Contracts"}, seen: sight.everyone, describe: contractDocument},
	"Categories":          {name: "category", area: "structure", seen: sight.everyone, describe: nameIn("Name")},
	"Items":               {name: "item", area: "structure", owners: []string{"Projects"}, seen: sight.everyone, describe: nameIn("Name")},
	"ItemTables":          {name: "table", area: "structure", owners: []string{"Items"}, seen: sight.table, describe: itemTable},
	"ColumnSets":          {name: "columnSet", area: "structure", owners: []string{"Projects"}, seen: sight.everyone, describe: nameIn("Name")},
	"SetColumns":          {name: "column", area: "structure", owners: []string{"ColumnSets"}, seen: sight.everyone, describe: partOf("ColumnSets", "SetId")},
	"Lists":               {name: "list", area: "structure", owners: []string{"Projects"}, seen: sight.everyone, describe: nameIn("Name")},
	"ListChoices":         {name: "listChoice", area: "structure", owners: []string{"Lists"}, seen: sight.everyone, describe: partOf("Lists", "ListId")},
	"ProjectColumns":      {name: "column", area: "structure", owners: []string{"Projects"}, seen: sight.everyone, describe: nameIn("Name")},
	"ColumnChoices": {name: "columnChoice", area: "structure", owners: []string{"ProjectColumns"}, seen: sight.everyone,
		describe: partOf("ProjectColumns", "ColumnId")},
	"Projects":         {name: "project", area: "project", seen: sight.everyone, describe: nameIn("Name")},
	"Units":            {name: "unit", area: "project", seen: sight.everyone, describe: nameIn("Name")},
	"ProjectTimeZones": {name: "timeZone", area: "project", seen: sight.everyone, describe: nameIn("TimeZone")},
	"Documents":        {name: "document", area: "project", seen: sight.everyone, describe: nameIn("Name")},
	"PeriodicReports": {name: "periodicReport", area: "project", saidAs: map[string]string{"Create": "issued"}, seen: sight.reports,
		describe: periodicReport},
	"ProjectPermissions": {name: "permission", area: "people", owners: []string{"Projects"}, seen: sight.seesUsers, describe: permission},
	"InactiveMembers":    {name: "person", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: person},
	"ProjectRoleNames":   {name: "roleName", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: roleName},
	"ChosenPartners":     {name: "tableSight", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: partnerSight},
	"UntickedTables":     {name: "tableSight", area: "people", owners: []string{"ProjectPermissions"}, seen: sight.seesUsers, describe: tableSight},
	"PermissionRequests": {name: "permissionRequest", area: "people", saidAs: map[string]string{"Create": "sent"}, seen: sight.seesUsers,
		describe: person},
	"JoinRequests": {name: "joinRequest", area: "people", saidAs: map[string]string{"Create": "sent"}, seen: sight.seesUsers, describe: person},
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

// knowledge is what the lines of a project say of every record, the names of everyone, and the project's tables as they are now.
type knowledge struct {
	records map[record]values
	people  map[uuid.UUID]string
	tables  map[uuid.UUID]structure.Table
}

func (k knowledge) of(table string, id uuid.UUID) values { return k.records[record{table, id}] }

func (k knowledge) nameOf(table string, id uuid.UUID) string { return k.of(table, id).text("Name") }

// recordsOf is what rows, oldest first, say of each record: every value a line kept before or after it, the newest winning.
func recordsOf(rows []store.History) map[record]values {
	records := map[record]values{}
	for _, row := range rows {
		key := record{row.TableName, row.RecordID}
		if records[key] == nil {
			records[key] = values{}
		}
		records[key].add(row)
	}
	return records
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

// tableNameOf names a table as it shows now, one removed since by the name it had.
func (k knowledge) tableNameOf(id uuid.UUID) string {
	return cmp.Or(k.tables[id].Title, k.nameOf("ItemTables", id))
}

// itemTable names a table and the item it is of, whose name one without a name shows.
func itemTable(d *described, record values, known knowledge) {
	d.about = known.nameOf("Items", record.id("ItemId"))
	d.name = cmp.Or(known.tableNameOf(record.id("Id")), d.about)
}

// tableSight names the table a sight line is of, and the person (#106).
func tableSight(d *described, record values, known knowledge) {
	d.name, d.about = known.tableNameOf(record.id("TableId")), known.people[record.id("UserId")]
}

// requestOf is the request that wrote row: its trace id; for a line written before History kept one (D3), the moment and the person, which one
// request's lines share and the next request's never do, a moment being kept to the ten-millionth of a second.
func requestOf(row store.History) string {
	if row.TraceID == "" {
		return row.At.String() + " " + row.UserID.String()
	}
	return row.TraceID
}

// shown keeps of rows the lines that stand for an action (R2): a line goes when the request that wrote it also wrote a line of one of its
// owners, which stands for it, or added the record of its table it was only moved for, as a set's amount is for a new column (redix-api #193 R54).
func shown(rows []store.History) []store.History {
	wrote := map[string]map[string]bool{}
	for _, row := range rows {
		request := requestOf(row)
		if wrote[request] == nil {
			wrote[request] = map[string]bool{"": true}
		}
		wrote[request][row.TableName] = true
		wrote[request][row.TableName+added] = wrote[request][row.TableName+added] || row.Action == "Create"
	}
	var kept []store.History
	for _, row := range rows {
		kind, isThing := things[row.TableName]
		madeRoom := wrote[requestOf(row)][row.TableName+added] && isMoved(row)
		if isThing && !madeRoom && !slices.ContainsFunc(kind.owners, func(owner string) bool { return wrote[requestOf(row)][owner] }) {
			kept = append(kept, row)
		}
	}
	return kept
}

// added marks, beside a table's name, that a request added a record of it.
const added = " added"

// isMoved says whether row changed the place of its record and nothing else.
func isMoved(row store.History) bool {
	changed := valuesIn(row.After)
	return row.Action == "Update" && len(changed) == 1 && changed["SortOrder"] != nil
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

// ProjectHistoryOf is a page of projectID's «سجل المشروع» as caller may see it, as projectHistory answers it, paged and narrowed by query's area,
// by, before and text, pageSize lines: the rule both doors call, the app's route and the web's (redix-api #172, #212). The error is the database's.
func ProjectHistoryOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values, pageSize int) ([]ProjectLine, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID}
	area, areaErr := areas.Parse(query.Get("area"))
	known, err := namesOf(c)
	if err != nil {
		return nil, err
	}
	return page(pageSize, query, wholeRequests(c, projectLines(c)), func(batch []store.History) ([]ProjectLine, error) {
		rows, err := shownOf(c, batch)
		if err != nil {
			return nil, err
		}
		records, err := knownAbout(c, rows, known)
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

// projectLineOf is the line of «سجل المشروع» row stands for, described from its own values and what History knows of its records (UC-069 R1-R4):
// a change says the name it had, the items a moved record went from and to, and a project's location is a kind of its own (findings row 523).
func projectLineOf(row store.History, own values, records knowledge, decisions []store.EntryDecision) ProjectLine {
	kind := things[row.TableName]
	action := actionOf[row.Action]
	if said, saidSo := kind.saidAs[row.Action]; saidSo {
		action = said
	}
	var said described
	kind.describe(&said, own, records)
	thing := kind.name
	if row.Action == "Update" {
		before, after := valuesIn(row.Before), valuesIn(row.After)
		if _, located := after["Location"]; located && row.TableName == "Projects" {
			thing = "projectLocation"
		}
		said.nameWas = before.text("Name")
		if movedFrom := before.id("ItemId"); movedFrom != uuid.Nil {
			said.from, said.to = records.nameOf("Items", movedFrom), records.nameOf("Items", after.id("ItemId"))
		}
	}
	if row.Action == "Reject" {
		said.about = reasonOf(decisions, row.RecordID, row.At)
	}
	if row.Action == "Retrieve" {
		said.about = valuesIn(row.After).text("ArchivedAt")
	}
	return ProjectLine{ID: row.ID, At: row.At, By: records.people[row.UserID], Area: one(areas, kind.area), Action: one(actions, action),
		Thing: one(thingNames, thing), Name: said.name, About: said.about, NameWas: said.nameWas, From: said.from, To: said.to, Amount: said.amount}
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

// requestBatch is how many lines restOfRequest reads first: most requests write a few.
const requestBatch = 50

// restOfRequest is the lines of row's request beyond it, the newer ones when newer and the older ones otherwise, read until the request ends:
// requestBatch first, then twice as many each time, as a page reads its batches (#87).
func restOfRequest(c changes.Change, row store.History, newer bool) ([]store.History, error) {
	request := requestOf(row)
	var rest []store.History
	for from, take := row.ID, int64(requestBatch); ; take = min(2*take, historyBatch) {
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

// namedTables are the tables a line's description can name a record of by an id its values keep: an entry, a supplier, an attachment, an account,
// a partner, an item, a contract, a table, a column set, a list or a column (the describe functions above).
var namedTables = []string{"Entries", "Suppliers", "Attachments", "Accounts", "Partners", "Items", "Contracts", "ItemTables", "ColumnSets",
	"Lists", "ProjectColumns"}

// knownAbout is what History knows of rows' records and of the records their values name, two steps on (a contract's document names its contract, a
// contract its supplier): every line of each, read through the index on table and record, where every line of the project was read (#87). A
// record's knowledge comes from its own lines alone, so reading a few records more changes no line.
func knownAbout(c changes.Change, rows []store.History, names facts) (knowledge, error) {
	known := knowledge{records: map[record]values{}, people: names.authors, tables: names.tables}
	asked := map[record]bool{}
	var fresh []record
	ask := func(one record) {
		if !asked[one] {
			asked[one] = true
			fresh = append(fresh, one)
		}
	}
	askNamed := func(kept values) {
		for name := range kept {
			if id := kept.id(name); id != uuid.Nil {
				for _, table := range namedTables {
					ask(record{table, id})
				}
			}
		}
	}
	for _, row := range rows {
		ask(record{row.TableName, row.RecordID})
		askNamed(valuesIn(row.Before))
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
		learnt := recordsOf(lines)
		maps.Copy(known.records, learnt)
		fresh = nil
		for _, kept := range learnt {
			askNamed(kept)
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

var loginKindOf = map[string]loginKind{"SignIn": {"signIn", "signIn"}, "SignInByFingerprint": {"fingerprint", "signIn"},
	"SignInByGoogle": {"google", "signIn"}, "SignOut": {"signOut", "signIn"},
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

// peopleNames is everyone's name by their id: an entry's author, and who did each line of «سجلي».
func peopleNames(ctx context.Context, q *store.Queries) (map[uuid.UUID]string, error) {
	people, err := q.UserNames(ctx)
	names := make(map[uuid.UUID]string, len(people))
	for _, person := range people {
		names[person.ID] = person.DisplayName
	}
	return names, err
}

// MyHistoryOf is a page of caller's «سجلي», as myHistory answers it, paged and narrowed by query's area, before and text, pageSize lines: the
// rule both doors call, the app's route and the web's (redix-api #172, #212). The error is the database's.
func MyHistoryOf(ctx context.Context, q *store.Queries, caller access.Caller, query url.Values, pageSize int) ([]LoginLine, error) {
	area, areaErr := areas.Parse(query.Get("area"))
	rows, err := q.HistoryOfLogin(ctx, caller.UserID)
	names, namesErr := peopleNames(ctx, q)
	if err := errors.Join(err, namesErr); err != nil {
		return nil, err
	}
	keep := func(row store.History) bool {
		kind, known := loginKindOf[row.Action]
		return known && (areaErr != nil || kind.area == areas[area])
	}
	// One login's lines are few, so they are read whole and handed to the pager as one batch.
	mine := func(before, _ int64) ([]store.History, error) {
		return slices.DeleteFunc(slices.Clone(rows), func(row store.History) bool { return row.ID >= before }), nil
	}
	return page(pageSize, query, mine, each(keep, func(row store.History) LoginLine {
		kind, gave := loginKindOf[row.Action], valuesIn(row.After)
		var about []string
		for _, field := range []string{"DisplayName", "Mobile", "Email"} {
			if text := gave.text(field); text != "" && row.Action == "Update" {
				about = append(about, text)
			}
		}
		return LoginLine{ID: row.ID, At: row.At, By: names[row.UserID], Area: one(areas, kind.area), Kind: one(loginKinds, kind.kind),
			About: strings.Join(about, " · ")}
	}))
}
