// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// The history screens beside one another (redix-app #101): the accounts' and the approvals', each read from the History table by
// its project alone (D11), newest first and a page at a time.

// historyLine is a line of a history, which knows what a search finds it by.
type historyLine interface {
	holds(text string) bool
}

// historyBatch is the most History lines a screen reads at a time, newest first, until its page is full (#87): a page reads the batches it needs
// where it read every line of the project (the project history on a project ten times qa's size: 1.6 s to 0.5 s), its first batch as many lines
// as the page holds and each after it twice the one before, so a page reads about what it shows, and one whose lines are rare
// reads the project's History in few batches.
const historyBatch = 4000

// historyLines reads a batch of a history screen's lines, up to take older than before, newest first; none once they have run out.
type historyLines func(before, take int64) ([]store.History, error)

// projectLines are the project's History lines, a batch at a time, only the project's (D11).
func projectLines(c changes.Change) historyLines {
	return func(before, take int64) ([]store.History, error) {
		return c.Q.HistoryBefore(c.Ctx, store.HistoryBeforeParams{ProjectID: c.ProjectID, Before: before, Take: take})
	}
}

// recordList is records, [table, id] pairs, as the JSON list a query reads row by row. A list of strings always encodes.
func recordList(records [][2]string) string {
	named, _ := encode.JSON(records)
	return string(named)
}

// page is a page of a history screen, size lines, the caller's number of rows (redix-api #212 R1, R7, #235 R9): its lines read newest first a batch at a
// time, after the line before (0 for the newest), linesOf keeping the ones the screen shows and making them; only those the person by wrote when
// one is named (UC-069 R5) and, once something was typed, only those that hold it, until the page is full or the lines run out (#87).
func page[T historyLine](size int, query url.Values, read historyLines, linesOf func(batch []store.History) ([]T, error)) ([]T, error) {
	by, _ := uuid.Parse(query.Get("by"))
	before, _ := strconv.ParseInt(query.Get("before"), 10, 64)
	if before <= 0 {
		before = math.MaxInt64
	}
	text := query.Get("text")
	var lines []T
	for take := int64(size); ; take = min(2*take, historyBatch) {
		batch, err := read(before, take)
		if err != nil || len(batch) == 0 {
			return lines, err
		}
		before = batch[len(batch)-1].ID
		if by != uuid.Nil {
			batch = slices.DeleteFunc(batch, func(row store.History) bool { return row.UserID != by })
		}
		made, err := linesOf(batch)
		if err != nil {
			return nil, err
		}
		for _, line := range made {
			if strings.TrimSpace(text) != "" && !line.holds(text) {
				continue
			}
			lines = append(lines, line)
			if len(lines) == size {
				return lines, nil
			}
		}
	}
}

// entriesIn is the project's entries ids name, but those removed, their own facts read into known: what a history screen reads for the entries
// a batch of its lines is about, rather than every entry of the project (#87).
func entriesIn(c changes.Change, known facts, ids []uuid.UUID) ([]store.Entry, error) {
	about, err := c.Q.EntriesNamed(c.Ctx, store.EntriesNamedParams{Entries: db.IDList(ids), ProjectID: c.ProjectID, Removed: ledger.Removed})
	if err != nil {
		return nil, err
	}
	return about, known.readEntries(c, about)
}

// eachAbout is each for a screen whose lines are about entries: before keep sees a batch, the entries its Entries lines are about, with their
// own facts, are read into known and given to add (#87).
func eachAbout[T historyLine](c changes.Change, known facts, add func([]store.Entry) error, keep func(store.History) bool, lineOf func(store.History) T) func([]store.History) ([]T, error) {
	lines := each(keep, lineOf)
	return func(batch []store.History) ([]T, error) {
		var ids []uuid.UUID
		for _, row := range batch {
			if row.TableName == "Entries" {
				ids = append(ids, row.RecordID)
			}
		}
		about, err := entriesIn(c, known, ids)
		if err != nil {
			return nil, err
		}
		if err := add(about); err != nil {
			return nil, err
		}
		return lines(batch)
	}
}

// each makes a line of every row of a batch keep keeps: a screen whose lines need nothing beyond their own row and what it read before.
func each[T historyLine](keep func(store.History) bool, lineOf func(store.History) T) func([]store.History) ([]T, error) {
	return func(batch []store.History) ([]T, error) {
		var lines []T
		for _, row := range batch {
			if keep(row) {
				lines = append(lines, lineOf(row))
			}
		}
		return lines, nil
	}
}

// AccountHistoryKind is what a line of the account history says was done (redix-api #168).
type AccountHistoryKind int64

// The kinds, in the order the API names them.
const (
	AccountCreated AccountHistoryKind = iota
	AccountChanged
	AccountDisabled
	AccountEnabled
	AccountDeleted
	AccountCustodianChanged
	AccountTransfer
	AccountEntryIn
	AccountEntryOut
	AccountCheck
)

var accountKinds = web.Enum{"accountCreated", "accountChanged", "accountDisabled", "accountEnabled", "accountDeleted", "custodianChanged", "transfer", "entryIn", "entryOut", "check"}

// MarshalJSON writes the kind by its name.
func (k AccountHistoryKind) MarshalJSON() ([]byte, error) { return accountKinds.Write(int64(k)) }

// Name is the kind by its name, as the API writes it and the web's words key it: "accountCreated".
func (k AccountHistoryKind) Name() string { return accountKinds[k] }

// AccountLine is a line of the account history, as the app's and the web's list it (redix-api #168).
type AccountLine struct {
	ID           int64              `json:"id"`
	At           moment.Moment      `json:"at"`
	By           string             `json:"by"`
	Kind         AccountHistoryKind `json:"kind"`
	Account      string             `json:"account"`
	OtherAccount string             `json:"otherAccount"`
	Amount       fixed.Number       `json:"amount"`
	EntryKind    ledger.Kind        `json:"-"`
	NameWas      string             `json:"nameWas"`
	Custodian    string             `json:"custodian"`
}

// IsEntry says whether the line is an entry's, money it brought into the account or took out of it: a transfer, a count or an account's change is
// no entry's (findings row 727 of redix-api #225).
func (l AccountLine) IsEntry() bool {
	return l.Kind == AccountEntryIn || l.Kind == AccountEntryOut
}

// MarshalJSON writes the line with its entry's kind on an entry's line alone: a transfer, a count or an account's change is no entry and has no
// kind (findings row 727 of redix-api #225; the owner, 29 Dec 2026).
func (l AccountLine) MarshalJSON() ([]byte, error) {
	type written AccountLine
	if !l.IsEntry() {
		return encode.JSON(written(l))
	}
	return encode.JSON(struct {
		written
		EntryKind ledger.Kind `json:"entryKind"`
	}{written(l), l.EntryKind})
}

func (l AccountLine) holds(text string) bool {
	return spelling.Holds(text, l.Amount, l.By, l.Account, l.OtherAccount, l.NameWas, l.Custodian)
}

// AccountHistoryOf is a page of projectID's account history as caller sees it, as accountHistory answers it, paged and narrowed by query's
// account, by, before and text, caller's number of rows of lines: the rule both doors call, the app's route and the web's (redix-api #168, #212). unknownAccount
// (400) for an account not in the project; otherwise the error is the database's.
func AccountHistoryOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values) ([]AccountLine, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Language: caller.Language}
	accountID, _ := uuid.Parse(query.Get("account"))
	accounts, err := c.Q.AccountsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return nil, err
	}
	if accountID != uuid.Nil && !slices.ContainsFunc(accounts, func(account store.AccountsOfRow) bool { return account.ID == accountID }) {
		return nil, changes.Refuse(http.StatusBadRequest, "unknownAccount")
	}
	known, records, err := accountRecordsOf(c)
	if err != nil {
		return nil, err
	}
	entryOf := map[uuid.UUID]store.Entry{}
	seenOf := func(about []store.Entry) error {
		for _, entry := range known.seenAmong(caller, c.ProjectID, about) {
			entryOf[entry.ID] = entry
		}
		return nil
	}
	keep := func(row store.History) bool {
		_, isSeen := entryOf[row.RecordID]
		isAccounts := slices.Contains([]string{"Accounts", "AccountCustodians", "Transfers", "Reconciliations"}, row.TableName)
		if !isAccounts && !(row.TableName == "Entries" && history.Action(row.Action) == history.Approve && isSeen) {
			return false
		}
		if accountID == uuid.Nil {
			return true
		}
		transfer, isTransfer := records.transfers[row.RecordID]
		entry, isEntry := entryOf[row.RecordID]
		return row.RecordID == accountID || (isTransfer && (transfer.FromAccountID == accountID || transfer.ToAccountID == accountID)) ||
			(isEntry && known.accountOf[entry.ID] == accountID) || slices.Contains(records.checks[row.RecordID], accountID)
	}
	return page(caller.Paging.Size, query, projectLines(c), eachAbout(c, known, seenOf, keep, func(row store.History) AccountLine {
		return records.lineOf(row, known, entryOf)
	}))
}

// accountRecords are what the account history reads of the project's accounts beside its History lines (redix-api #168): each account's name,
// a deleted one's as it was, each transfer, and each count's actual balances added up with the accounts it counted.
type accountRecords struct {
	names     map[uuid.UUID]string
	transfers map[uuid.UUID]store.Transfer
	checked   map[uuid.UUID]fixed.Number
	checks    map[uuid.UUID][]uuid.UUID
}

// accountRecordsOf is the project's names (namesOf) and its accountRecords, for c's project; the error is the database's.
func accountRecordsOf(c changes.Change) (facts, accountRecords, error) {
	known, err := namesOf(c)
	deleted, deletedErr := c.Q.DeletedAccountsOf(c.Ctx, c.ProjectID)
	transfers, transfersErr := c.Q.TransfersOf(c.Ctx, c.ProjectID)
	balances, balancesErr := c.Q.ReconciliationBalancesOf(c.Ctx, c.ProjectID)
	if err := errors.Join(err, deletedErr, transfersErr, balancesErr); err != nil {
		return known, accountRecords{}, err
	}
	records := accountRecords{names: known.accounts, transfers: map[uuid.UUID]store.Transfer{}, checked: map[uuid.UUID]fixed.Number{},
		checks: map[uuid.UUID][]uuid.UUID{}}
	for _, row := range deleted {
		records.names[row.RecordID] = valuesIn(row.Before).text("Name")
	}
	for _, transfer := range transfers {
		records.transfers[transfer.ID] = transfer
	}
	for _, balance := range balances {
		records.checked[balance.ReconciliationID] = records.checked[balance.ReconciliationID] + balance.ActualBalance
		records.checks[balance.ReconciliationID] = append(records.checks[balance.ReconciliationID], balance.AccountID)
	}
	return known, records, nil
}

// lineOf is the account history's line of row, with what records and known say of its account, its custodian, its transfer, its count or the
// entry it approved, among entryOf.
func (records accountRecords) lineOf(row store.History, known facts, entryOf map[uuid.UUID]store.Entry) AccountLine {
	line := AccountLine{ID: row.ID, At: row.At, By: known.authors[row.UserID]}
	switch row.TableName {
	case "Accounts":
		kinds := map[history.Action]AccountHistoryKind{history.Create: AccountCreated, history.Disable: AccountDisabled, history.Enable: AccountEnabled,
			history.Delete: AccountDeleted}
		kind, found := kinds[history.Action(row.Action)]
		if !found {
			kind = AccountChanged
		}
		line.Kind, line.Account = kind, records.names[row.RecordID]
		if history.Action(row.Action) == history.Update {
			line.NameWas = valuesIn(row.Before).text("Name")
		}
	case "AccountCustodians":
		line.Kind, line.Account, line.Custodian = AccountCustodianChanged, records.names[row.RecordID], known.authors[valuesIn(row.After).id("UserId")]
	case "Transfers":
		transfer := records.transfers[row.RecordID]
		line.Kind, line.Account, line.OtherAccount, line.Amount = AccountTransfer, records.names[transfer.FromAccountID], records.names[transfer.ToAccountID], transfer.Amount
	case "Reconciliations":
		line.Kind, line.Amount = AccountCheck, records.checked[row.RecordID]
	default:
		entry := entryOf[row.RecordID]
		line.Kind = AccountEntryIn
		if entry.Kind.Signed(entry.Amount) < 0 {
			line.Kind = AccountEntryOut
		}
		line.Account, line.Amount, line.EntryKind = records.names[known.accountOf[entry.ID]], max(entry.Amount, -entry.Amount), entry.Kind
	}
	return line
}

// ApprovalHistoryKind is what a line of the approval history says was decided (redix-api #167).
type ApprovalHistoryKind int64

// The decisions, in the order the API names them.
const (
	ApprovalApproved ApprovalHistoryKind = iota
	ApprovalRejected
)

var approvalKinds = web.Enum{"approved", "rejected"}

// MarshalJSON writes the decision by its name.
func (k ApprovalHistoryKind) MarshalJSON() ([]byte, error) { return approvalKinds.Write(int64(k)) }

// Name is the decision by its name, as the API writes it and the web's words key it: "approved".
func (k ApprovalHistoryKind) Name() string { return approvalKinds[k] }

// ApprovalLine is a decision in the approval history, as the app's and the web's list it (redix-api #167).
type ApprovalLine struct {
	ID     int64               `json:"id"`
	At     moment.Moment       `json:"at"`
	By     string              `json:"by"`
	Kind   ApprovalHistoryKind `json:"kind"`
	Table  string              `json:"table"`
	Party  string              `json:"party"`
	Amount fixed.Number        `json:"amount"`
	Reason string              `json:"reason"`
}

// IsApproved says whether the decision approved its entry, rather than rejecting it.
func (l ApprovalLine) IsApproved() bool { return l.Kind == ApprovalApproved }

func (l ApprovalLine) holds(text string) bool {
	return spelling.Holds(text, l.Amount, l.By, l.Table, l.Party, l.Reason)
}

// ApprovalHistoryOf is a page of projectID's approval history as caller sees it, as approvalHistory answers it, paged and narrowed by query's
// kind, by, before and text, caller's number of rows of lines: the rule both doors call, the app's route and the web's (redix-api #167, #212). The error is the
// database's.
func ApprovalHistoryOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values) ([]ApprovalLine, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Access: caller.Access, Language: caller.Language}
	chosen, chosenErr := ledger.Kinds.Parse(query.Get("kind"))
	known, err := namesOf(c)
	if err != nil {
		return nil, err
	}
	entryOf := map[uuid.UUID]store.Entry{}
	var decisions []store.EntryDecision
	decidedOf := func(about []store.Entry) error {
		for _, entry := range about {
			if (chosenErr != nil || entry.Kind.SentAs() == ledger.Kind(chosen).SentAs()) && known.tableSeen(caller.Access, c.ProjectID, entry.ID) {
				entryOf[entry.ID] = entry
			}
		}
		var err error
		decisions, err = c.Q.DecisionsOf(c.Ctx, store.DecisionsOfParams{Entries: entriesNamed(about), ProjectID: c.ProjectID})
		return err
	}
	keep := func(row store.History) bool {
		_, decided := entryOf[row.RecordID]
		return decided && row.TableName == "Entries" && (history.Action(row.Action) == history.Approve || history.Action(row.Action) == history.Reject)
	}
	return page(caller.Paging.Size, query, projectLines(c), eachAbout(c, known, decidedOf, keep, func(row store.History) ApprovalLine {
		entry := entryOf[row.RecordID]
		line := ApprovalLine{ID: row.ID, At: row.At, By: known.authors[row.UserID], Kind: ApprovalApproved, Table: known.tableNameOf(entry),
			Party: known.supplierOf(entry).Name, Amount: entry.Amount}
		if history.Action(row.Action) == history.Reject {
			line.Kind, line.Reason = ApprovalRejected, reasonOf(decisions, entry.ID, row.At)
		}
		return line
	}))
}
