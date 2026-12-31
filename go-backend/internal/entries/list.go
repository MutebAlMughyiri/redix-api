// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// The entries a person sees: one, a list read a batch at a time, a count, a row and what waits for approval (redix-api #87,
// #106, #148).

// liveEntry is the entry entryID of c's project: changes.NotFound for one removed, which leaves every list and is not found by its id (redix-api #119 D1),
// or none.
func liveEntry(c changes.Change, entryID uuid.UUID) (store.Entry, error) {
	entry, err := changes.Found(c.Q.EntryOf(c.Ctx, store.EntryOfParams{ID: entryID, ProjectID: c.ProjectID}))
	if err == nil && entry.Status == ledger.Removed {
		err = changes.NotFound
	}
	return entry, err
}

// seenEntry is the entry entryID of c's project when caller sees it: changes.NotFound for one removed, one of a table they do not see (#106 R9),
// or none.
func seenEntry(c changes.Change, caller access.Caller, entryID uuid.UUID) (store.Entry, error) {
	entry, err := liveEntry(c, entryID)
	if err == nil {
		err = seen(c.Ctx, c.Q, caller.Access, entry)
	}
	return entry, err
}

// seen is NotFound for an entry of a table held does not see (#106 R9, BR-31).
func seen(ctx context.Context, q *store.Queries, held access.Access, entry store.Entry) error {
	table, err := q.TableOfEntry(ctx, entry.ID)
	if err == nil && !held.Sees(entry.ProjectID, table) {
		return changes.NotFound
	}
	return err
}

// seenAmong is those of entries caller may see, in their order (access.Caller.SeesEntry).
func (f facts) seenAmong(caller access.Caller, projectID uuid.UUID, entries []store.Entry) []store.Entry {
	var seen []store.Entry
	for _, entry := range entries {
		if caller.SeesEntry(projectID, f.places[entry.ID].TableID, entry.CreatedByUserID, entry.Status == ledger.Draft) {
			seen = append(seen, entry)
		}
	}
	return seen
}

// entryBatch is how many entries a list reads at a time, newest first, with their facts, until it holds what it shows; its first batch is as
// many as it shows, so a page whose entries are all seen and kept reads no more (#87).
const entryBatch = 500

// newest is a moment after every entry's, where a list begins.
var newest = moment.Of(time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC))

// Listed is the entries of projectID that caller sees and query's search keeps - kinds, statuses, text, mine, from, to, number, as the app's
// list sends them - newest first from where its before begins, take of them, every one when take is 0: the list both doors show (UC-028,
// redix-app #104, redix-api #166). listChanged (409) for a before the project does not hold, as every list a page at a time answers it
// (redix-api #235 D6); the error is the database's otherwise.
func Listed(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values, take int) ([]Row, error) {
	search, err := searchOf(query)
	if err != nil {
		return nil, err
	}
	start, err := startOf(ctx, read, projectID, query)
	if err != nil {
		return nil, err
	}
	return rowsOf(ctx, read, start, caller, func(store.Entry, facts) bool { return true }, search.shows, take)
}

// first is where a list of projectID's entries begins: before every one of them.
func first(projectID uuid.UUID) store.EntriesBeforeParams {
	return store.EntriesBeforeParams{ProjectID: projectID, Removed: ledger.Removed, CreatedAt: newest, Number: math.MaxInt64}
}

// startOf is where query's list begins: after the entry its before names, so the next page is read alone (findings row 383), or first;
// listChanged (409) for an entry projectID does not hold (redix-api #235 D6). The error is the database's otherwise.
func startOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, query url.Values) (store.EntriesBeforeParams, error) {
	start := first(projectID)
	if query.Get("before") == "" {
		return start, nil
	}
	id, _ := uuid.Parse(query.Get("before"))
	entry, err := read.EntryOf(ctx, store.EntryOfParams{ID: id, ProjectID: projectID})
	if errors.Is(err, sql.ErrNoRows) {
		return start, changes.Refuse(http.StatusConflict, "listChanged")
	}
	if err != nil {
		return start, err
	}
	start.CreatedAt, start.Number = entry.CreatedAt, entry.Number
	return start, nil
}

// listsOf says whether caller's lists of projectID hold an entry enteredBy entered: the caller's own, and others' only for whoever holds
// SeeOthersEntries (redix-api #208 D10).
func listsOf(caller access.Caller, projectID uuid.UUID) func(enteredBy uuid.UUID) bool {
	seesOthers := caller.Access.Holds(projectID, access.SeeOthersEntries)
	return func(enteredBy uuid.UUID) bool { return seesOthers || enteredBy == caller.UserID }
}

// rowsOf is the entries from after keep keeps of those caller sees, as the lists show them and show keeps, newest
// first: read a batch at a time with that batch's facts, until take are kept, every one when take is 0 (#87).
func rowsOf(ctx context.Context, read *store.Queries, after store.EntriesBeforeParams, caller access.Caller, keep func(store.Entry, facts) bool, show func(Row) bool, take int) ([]Row, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: after.ProjectID, Access: caller.Access, Language: caller.Language}
	known, err := sharedFactsOf(c)
	if err != nil {
		return nil, err
	}
	lists := listsOf(caller, after.ProjectID)
	listed := func(entry store.Entry, f facts) bool { return lists(entry.CreatedByUserID) && keep(entry, f) }
	var views []Row
	after.Take = entryBatch
	if take > 0 {
		after.Take = int64(min(take, entryBatch))
	}
	for {
		batch, err := c.Q.EntriesBefore(c.Ctx, after)
		if err != nil || len(batch) == 0 {
			return views, err
		}
		after.CreatedAt, after.Number, after.Take = batch[len(batch)-1].CreatedAt, batch[len(batch)-1].Number, entryBatch
		rows, err := known.rowsAmong(c, caller, batch, listed)
		if err != nil {
			return nil, err
		}
		for _, view := range rows {
			if !show(view) {
				continue
			}
			views = append(views, view)
			if len(views) == take {
				return views, nil
			}
		}
	}
}

// rowsAmong is each of entries caller may see and keep keeps, as the lists show it: what it is, whether caller may change it, its files and,
// rejected, the last reason; known reads the entries' own facts first.
func (f facts) rowsAmong(c changes.Change, caller access.Caller, entries []store.Entry, keep func(store.Entry, facts) bool) ([]Row, error) {
	if err := f.readEntries(c, entries); err != nil {
		return nil, err
	}
	finished, err := c.Q.ProjectIsFinished(c.Ctx, c.ProjectID)
	if err != nil {
		return nil, err
	}
	seen := f.seenAmong(caller, c.ProjectID, entries)
	rejections, err := c.Q.RejectionsOf(c.Ctx, store.RejectionsOfParams{Entries: entriesNamed(seen), RejectedBy: ledger.RejectedBy})
	if err != nil {
		return nil, err
	}
	lastReason := map[uuid.UUID]string{}
	for _, row := range rejections {
		lastReason[row.EntryID] = row.Reason
	}
	var rows []Row
	for _, entry := range seen {
		if !keep(entry, f) {
			continue
		}
		view := f.row(entry, caller.UserID)
		view.ChangeRefusal, view.DescribeRefusal, view.RemovedWith = changeRefusal(entry, caller, finished), describeRefusal(entry, caller), removedWith(entry)
		_, view.RemoveRefusal = removeRefusal(entry, caller)
		for _, file := range f.files[entry.ID] {
			view.Files = append(view.Files, File{Role: file.Role, Name: file.FileName, ContentType: file.ContentType, AttachmentID: file.AttachmentID})
		}
		if entry.Status == ledger.Rejected {
			view.RejectionReason = lastReason[entry.ID]
		}
		rows = append(rows, view)
	}
	return rows, nil
}

// RowOf is the entry entryID of projectID as the lists show it, when caller sees it (BR-31, BR-42): the row the app reads and the web's details
// panel shows (findings row 201, redix-api #166); false for one they do not see, or none. The error is the database's.
func RowOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, entryID uuid.UUID) (Row, bool, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Access: caller.Access, Language: caller.Language}
	entry, found, err := entrySeen(ctx, read, projectID, caller, entryID)
	if !found || err != nil {
		return Row{}, false, err
	}
	known, err := sharedFactsOf(c)
	if err != nil {
		return Row{}, false, err
	}
	rows, err := known.rowsAmong(c, caller, []store.Entry{entry}, func(store.Entry, facts) bool { return true })
	if err != nil || len(rows) == 0 {
		return Row{}, false, err
	}
	return rows[0], true, nil
}

// entrySeen is the entry entryID of projectID when caller sees it as the lists show it (BR-31, BR-42): false for one removed, one of a table they do
// not see, another person's draft, or none. What RowOf builds a row of and the read route answers, without the balances a row shows (redix-api
// #232, step 10a). The error is the database's.
func entrySeen(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, entryID uuid.UUID) (store.Entry, bool, error) {
	entry, err := liveEntry(changes.Change{Ctx: ctx, Q: read, ProjectID: projectID}, entryID)
	if errors.Is(err, changes.NotFound) {
		return entry, false, nil
	}
	if err != nil {
		return entry, false, err
	}
	table, err := read.TableOfEntry(ctx, entry.ID)
	return entry, err == nil && caller.SeesEntry(projectID, table, entry.CreatedByUserID, entry.Status == ledger.Draft), err
}

// Count is how many entries a search keeps of those a person sees, and how many they see: «عدد القيود: 12 من 48» (findings row 337).
type Count struct {
	Shown int `json:"shown"`
	Seen  int `json:"seen"`
}

// Counted is how many of projectID's entries caller sees query's search keeps - kinds, statuses, text, mine, from, to, number, as Listed reads
// them - and how many they see, in one read of what the search and the caller's sight ask of each entry (findings row 337, BR-31, BR-42). The
// error is the database's.
func Counted(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values) (Count, error) {
	search, err := searchOf(query)
	if err != nil {
		return Count{}, err
	}
	known, err := namesOf(changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Access: caller.Access, Language: caller.Language})
	if err != nil {
		return Count{}, err
	}
	entries, err := read.EntriesToCount(ctx, store.EntriesToCountParams{ProjectID: projectID, Removed: ledger.Removed})
	if err != nil {
		return Count{}, err
	}
	var counted Count
	lists, keeps := listsOf(caller, projectID), search.keeps
	for _, entry := range entries {
		if !lists(entry.CreatedByUserID) || !caller.SeesEntry(projectID, entry.TableID, entry.CreatedByUserID, entry.Status == ledger.Draft) {
			continue
		}
		counted.Seen++
		if keeps(known.searched(entry, caller.UserID)) {
			counted.Shown++
		}
	}
	return counted, nil
}

// PendingOf is what waits for a decision in projectID that caller sees, oldest first, as pending answers it (AC-18.1): the rule both doors
// call, the app's route and the web's Approvals (redix-api #167). The error is the database's.
func PendingOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller) ([]Pending, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Access: caller.Access, Language: caller.Language}
	waiting, err := c.Q.PendingEntriesOf(c.Ctx, store.PendingEntriesOfParams{ProjectID: c.ProjectID, PendingApproval: ledger.PendingApproval})
	if err != nil {
		return nil, err
	}
	known, err := sharedFactsOf(c)
	if err != nil {
		return nil, err
	}
	if err := known.readEntries(c, waiting); err != nil {
		return nil, err
	}
	var views []Pending
	for _, entry := range known.pendingSeen(caller.Access, c.ProjectID, waiting) {
		views = append(views, known.pending(entry))
	}
	return views, nil
}

// PendingCountOf is how many entries wait for a decision in projectID that caller sees, as PendingCounted counts them (redix-api #235 D7,
// AC-18.1): the app's count, read with only each entry's kind and table, not the names and balances PendingOf shows beside each (redix-api
// #232, step 10a). The error is the database's.
func PendingCountOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller) (map[string]int, error) {
	waiting, err := read.PendingEntriesOf(ctx, store.PendingEntriesOfParams{ProjectID: projectID, PendingApproval: ledger.PendingApproval})
	if err != nil {
		return nil, err
	}
	places, err := read.EntryTablesOf(ctx, entriesNamed(waiting))
	known := facts{places: map[uuid.UUID]store.EntryTable{}}
	for _, place := range places {
		known.places[place.EntryID] = place
	}
	var kinds []Pending
	for _, entry := range known.pendingSeen(caller.Access, projectID, waiting) {
		kinds = append(kinds, Pending{Kind: entry.Kind})
	}
	return PendingCounted(kinds), err
}

// pendingSeen is those of waiting, what waits for a decision in projectID, whose table held sees, in their order (AC-18.1, BR-31): the one
// choice PendingOf shows and PendingCountOf counts.
func (f facts) pendingSeen(held access.Access, projectID uuid.UUID, waiting []store.Entry) []store.Entry {
	return slices.DeleteFunc(slices.Clone(waiting), func(entry store.Entry) bool { return !f.tableSeen(held, projectID, entry.ID) })
}

// ApprovalsFilter is one of Approvals' filters (redix-api #183, #235 D7): everything that waits, the purchases, or the contractor payments.
type ApprovalsFilter int64

// The filters, in the app's order.
const (
	ApprovalsAll ApprovalsFilter = iota
	ApprovalsPurchases
	ApprovalsContractorPayments
)

var approvalsFilters = web.Enum{"all", "purchases", "contractorPayments"}

// approvalsFilterFacts is each filter's word, and the one kind it keeps unless it keeps every kind.
var approvalsFilterFacts = [...]struct {
	word       string
	kind       ledger.Kind
	keepsEvery bool
}{
	ApprovalsAll:                {word: translations.ApprovalsAll, keepsEvery: true},
	ApprovalsPurchases:          {word: translations.ApprovalsPurchases, kind: ledger.Purchase},
	ApprovalsContractorPayments: {word: translations.ApprovalsContractorPayments, kind: ledger.ContractorPayment},
}

// ApprovalsFilters are Approvals' filters, in the app's order.
var ApprovalsFilters = []ApprovalsFilter{ApprovalsAll, ApprovalsPurchases, ApprovalsContractorPayments}

// Name is the filter by its name, as a query and the counts name it: "purchases".
func (f ApprovalsFilter) Name() string { return approvalsFilters[f] }

// Word is the key of the filter's word.
func (f ApprovalsFilter) Word() string { return approvalsFilterFacts[f].word }

// Kind is the one kind the filter keeps; the approval history's filter offers the filters that keep one.
func (f ApprovalsFilter) Kind() ledger.Kind { return approvalsFilterFacts[f].kind }

// keeps says whether the filter keeps an entry of kind.
func (f ApprovalsFilter) keeps(kind ledger.Kind) bool {
	return approvalsFilterFacts[f].keepsEvery || approvalsFilterFacts[f].kind == kind
}

// ApprovalsFilterIn is the filter query names, everything for none or one it does not name.
func ApprovalsFilterIn(query url.Values) ApprovalsFilter {
	filter, err := approvalsFilters.Parse(query.Get("filter"))
	if err != nil {
		return ApprovalsAll
	}
	return ApprovalsFilter(filter)
}

// PendingKept is what Approvals' filter and search keep of views, in their order (redix-api #235 D7): the query's filter; its entry, the one
// entry a notification opens; and its text, an entry's number, table, supplier, author, account, description or amount holding it as spelling
// reads it (FR-43). The rule both doors call, the app's route and the web's Approvals.
func PendingKept(views []Pending, query url.Values) []Pending {
	filter := ApprovalsFilterIn(query)
	focus, text := query.Get("entry"), query.Get("text")
	return slices.DeleteFunc(slices.Clone(views), func(view Pending) bool {
		return !filter.keeps(view.Kind) || focus != "" && view.ID.String() != focus || !spelling.Holds(text, view.Amount,
			strconv.FormatInt(view.Number, 10), view.TableName, view.SupplierName, view.AuthorName, view.AccountName, view.Description)
	})
}

// PendingCounted is how many of views, what waits for a decision, each of Approvals' filters keeps, by its name: all of them, the purchases and
// the contractor payments (redix-api #235 D7). The rule both doors call, the app's count and the web's filter.
func PendingCounted(views []Pending) map[string]int {
	counted := map[string]int{}
	for _, filter := range ApprovalsFilters {
		counted[filter.Name()] = len(slices.DeleteFunc(slices.Clone(views), func(view Pending) bool { return !filter.keeps(view.Kind) }))
	}
	return counted
}
