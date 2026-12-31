// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
)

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
		for _, entry := range known.SeenAmong(caller, c.ProjectID, about) {
			entryOf[entry.ID] = entry
		}
		return nil
	}
	keep := func(row store.History) bool {
		_, isSeen := entryOf[row.RecordID]
		isAccounts := slices.Contains([]string{"Accounts", "AccountCustodians", "Transfers", "Reconciliations"}, row.TableName)
		if !isAccounts && !(row.TableName == "Entries" && row.Action == historyaction.Approve && isSeen) {
			return false
		}
		if accountID == uuid.Nil {
			return true
		}
		transfer, isTransfer := records.transfers[row.RecordID]
		entry, isEntry := entryOf[row.RecordID]
		return row.RecordID == accountID || (isTransfer && (transfer.FromAccountID == accountID || transfer.ToAccountID == accountID)) ||
			(isEntry && known.AccountOf[entry.ID] == accountID) || slices.Contains(records.checks[row.RecordID], accountID)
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

// lineOf is the account history's line of row, with what records and known say of its account, its custodian, its transfer, its count or the
// entry it approved, among entryOf.
func (records accountRecords) lineOf(row store.History, known entries.Facts, entryOf map[uuid.UUID]store.Entry) AccountLine {
	line := AccountLine{ID: row.ID, At: row.At, By: known.Authors[row.UserID]}
	switch row.TableName {
	case "Accounts":
		kinds := map[historyaction.Action]AccountHistoryKind{historyaction.Create: AccountCreated, historyaction.Disable: AccountDisabled, historyaction.Enable: AccountEnabled,
			historyaction.Delete: AccountDeleted}
		kind, found := kinds[row.Action]
		if !found {
			kind = AccountChanged
		}
		line.Kind, line.Account = kind, records.names[row.RecordID]
		if row.Action == historyaction.Update {
			line.NameWas = valuesIn(row.Before).text("Name")
		}
	case "AccountCustodians":
		line.Kind, line.Account, line.Custodian = AccountCustodianChanged, records.names[row.RecordID], known.Authors[valuesIn(row.After).id("UserId")]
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
		line.Account, line.Amount, line.EntryKind = records.names[known.AccountOf[entry.ID]], max(entry.Amount, -entry.Amount), entry.Kind
	}
	return line
}

// accountRecordsOf is the project's names (entries.NamesOf) and its accountRecords, for c's project; the error is the database's.
func accountRecordsOf(c changes.Change) (entries.Facts, accountRecords, error) {
	known, err := entries.NamesOf(c)
	deleted, deletedErr := c.Q.DeletedAccountsOf(c.Ctx, c.ProjectID)
	transfers, transfersErr := c.Q.TransfersOf(c.Ctx, c.ProjectID)
	balances, balancesErr := c.Q.ReconciliationBalancesOf(c.Ctx, c.ProjectID)
	if err := errors.Join(err, deletedErr, transfersErr, balancesErr); err != nil {
		return known, accountRecords{}, err
	}
	records := accountRecords{names: known.Accounts, transfers: map[uuid.UUID]store.Transfer{}, checked: map[uuid.UUID]fixed.Number{},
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
