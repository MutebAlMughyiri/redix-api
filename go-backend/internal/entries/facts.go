// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// facts holds what a list of a project's entries shows of each, read at once (EntryFacts): the one owner of joining an entry to its names, its
// invoice, its file and what its account holds.
type facts struct {
	// places is the table each entry is in, and whether outside its contract; tables and items are the project's, by their id.
	places         map[uuid.UUID]store.EntryTable
	tables         map[uuid.UUID]structure.Table
	items          map[uuid.UUID]structure.Item
	files          map[uuid.UUID][]store.EntryFilesOfRow
	accounts       map[uuid.UUID]string
	paymentMethods map[uuid.UUID]string
	suppliers      map[uuid.UUID]store.Supplier
	contractors    map[uuid.UUID]uuid.UUID
	authors        map[uuid.UUID]string
	balances       map[uuid.UUID]fixed.Total
	waitingOut     map[uuid.UUID]fixed.Total
	// accountOf, methodOf and supplierIDs are each entry's account, payment method and supplier; an entry without one is not there (R8).
	accountOf   map[uuid.UUID]uuid.UUID
	methodOf    map[uuid.UUID]uuid.UUID
	supplierIDs map[uuid.UUID]uuid.UUID
}

// factsOf reads the facts of entries with what every entry's facts share (#87).
func factsOf(c changes.Change, entries []store.Entry) (facts, error) {
	f, err := sharedFactsOf(c)
	if err != nil {
		return f, err
	}
	return f, f.readEntries(c, entries)
}

// sharedFactsOf reads what every entry's facts share: the project's names, its accounts' balances, and the money waiting to leave each account,
// whose entries' own facts it reads too. A list reads it once, then each batch's own (#87).
func sharedFactsOf(c changes.Change) (facts, error) {
	f, err := namesOf(c)
	if err != nil {
		return f, err
	}
	waiting, err := c.Q.PendingEntriesOf(c.Ctx, c.ProjectID)
	if err != nil {
		return f, err
	}
	if err := f.readEntries(c, waiting); err != nil {
		return f, err
	}
	if f.balances, err = accounts.Balances(c.Ctx, c.Q, c.ProjectID, c.Access.Unseen(c.ProjectID)); err != nil {
		return f, err
	}
	for _, entry := range waiting {
		account, moves := f.accountOf[entry.ID]
		if moved := ledger.Signed(entry.Kind, fixed.Counted(entry.Amount)); moves && moved.Number() < 0 && f.tableSeen(c.Access, c.ProjectID, entry.ID) {
			f.waitingOut[account] = f.waitingOut[account].Minus(moved)
		}
	}
	return f, nil
}

// namesOf reads the names an entry's facts give - the project's items and tables, accounts, payment methods, suppliers and contracts' contractors,
// and every person's - with no money and no entry's own facts yet: what a history screen reads once, then the entries of each batch (#87).
func namesOf(c changes.Change) (facts, error) {
	q, ctx, projectID := c.Q, c.Ctx, c.ProjectID
	f := linkedFacts()
	f.places, f.files = map[uuid.UUID]store.EntryTable{}, map[uuid.UUID][]store.EntryFilesOfRow{}
	f.tables, f.items = map[uuid.UUID]structure.Table{}, map[uuid.UUID]structure.Item{}
	f.accounts, f.paymentMethods, f.suppliers = map[uuid.UUID]string{}, map[uuid.UUID]string{}, map[uuid.UUID]store.Supplier{}
	f.contractors, f.authors = map[uuid.UUID]uuid.UUID{}, map[uuid.UUID]string{}
	f.waitingOut = map[uuid.UUID]fixed.Total{}
	items, err := structure.ItemsOf(ctx, q, projectID)
	if err != nil {
		return f, err
	}
	for _, item := range items {
		f.items[item.ID] = item
		for _, table := range item.Tables {
			f.tables[table.ID] = table
		}
	}
	accountRows, err := q.AccountsOf(ctx, projectID)
	if err != nil {
		return f, err
	}
	for _, row := range accountRows {
		f.accounts[row.ID] = row.Name
	}
	methods, err := q.PaymentMethodsOf(ctx, projectID)
	if err != nil {
		return f, err
	}
	for _, row := range methods {
		f.paymentMethods[row.ID] = row.Name
	}
	suppliers, err := q.ProjectSuppliers(ctx, projectID)
	if err != nil {
		return f, err
	}
	for _, row := range suppliers {
		f.suppliers[row.ID] = row
	}
	contracts, err := q.ContractsOf(ctx, projectID)
	if err != nil {
		return f, err
	}
	for _, row := range contracts {
		f.contractors[row.Contract.ID] = row.Contract.SupplierID
	}
	names, err := q.UserNames(ctx)
	if err != nil {
		return f, err
	}
	for _, row := range names {
		f.authors[row.ID] = row.DisplayName
	}
	return f, nil
}

// readEntries adds to f the own facts of entries - their tables, their links and files - named in one JSON list (#87). An entry read again
// is read whole again.
func (f facts) readEntries(c changes.Change, entries []store.Entry) error {
	q, ctx := c.Q, c.Ctx
	named := entriesNamed(entries)
	for _, entry := range entries {
		delete(f.files, entry.ID)
	}
	tables, err := q.EntryTablesOf(ctx, named)
	if err != nil {
		return err
	}
	for _, row := range tables {
		f.places[row.EntryID] = row
	}
	if err := f.readLinks(c, named); err != nil {
		return err
	}
	files, err := q.EntryFilesOf(ctx, named)
	if err != nil {
		return err
	}
	for _, row := range files {
		f.files[row.EntryID] = append(f.files[row.EntryID], row)
	}
	return nil
}

// linkedFacts is facts holding no account, method or supplier yet.
func linkedFacts() facts {
	return facts{accountOf: map[uuid.UUID]uuid.UUID{}, methodOf: map[uuid.UUID]uuid.UUID{}, supplierIDs: map[uuid.UUID]uuid.UUID{}}
}

// readLinks adds to f the account, payment method and supplier of the entries named, one JSON list of ids.
func (f facts) readLinks(c changes.Change, named string) error {
	accounts, err := c.Q.EntryAccountsOf(c.Ctx, named)
	methods, methodsErr := c.Q.EntryPaymentMethodsOf(c.Ctx, named)
	suppliers, suppliersErr := c.Q.EntrySuppliersOf(c.Ctx, named)
	for _, row := range accounts {
		f.accountOf[row.EntryID] = row.AccountID
	}
	for _, row := range methods {
		f.methodOf[row.EntryID] = row.PaymentMethodID
	}
	for _, row := range suppliers {
		f.supplierIDs[row.EntryID] = row.SupplierID
	}
	return errors.Join(err, methodsErr, suppliersErr)
}

// given is entry as the request that would record it as it stands: every fact and value it keeps. The error is of values that are not JSON.
func (f facts) given(entry store.Entry) (Request, error) {
	amount, _ := fixed.TypedIn(max(entry.Amount, -entry.Amount).String())
	given := Request{ID: entry.ID, ItemID: f.itemOf(entry).ID, TableID: f.tableOf(entry).ID, Date: entry.EntryDate, Amount: amount, Movement: structure.MovementOf(entry.Amount), AccountID: f.accountOf[entry.ID],
		PaymentMethodID: f.methodOf[entry.ID], Description: entry.Description, AttachmentID: f.firstFile(entry).AttachmentID,
		SupplierID: f.supplierIDs[entry.ID], IsOutsideContract: f.places[entry.ID].IsOutsideContract}
	return given, given.ColumnValues.UnmarshalJSON([]byte(entry.ColumnValues))
}

// entriesNamed is the ids of entries as the JSON list the per-entry queries read (#87).
func entriesNamed(entries []store.Entry) string {
	ids := make([]uuid.UUID, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}
	return db.IDList(ids)
}

// tableOf is the table entry is in, and itemOf that table's item.
func (f facts) tableOf(entry store.Entry) structure.Table {
	return f.tables[f.places[entry.ID].TableID]
}

func (f facts) itemOf(entry store.Entry) structure.Item { return f.items[f.tableOf(entry).ItemID] }

// tableNameOf is entry as every list names it, by the table it is in (redix-api #193 R38).
func (f facts) tableNameOf(entry store.Entry) string {
	return structure.TableName(f.tableOf(entry).Title, f.itemOf(entry).Name)
}

// supplierOf is the entry's supplier, or its contract's contractor; an empty one when it has none.
func (f facts) supplierOf(entry store.Entry) store.Supplier {
	if contractor, paid := f.contractors[f.tableOf(entry).ID]; paid {
		return f.suppliers[contractor]
	}
	return f.suppliers[f.supplierIDs[entry.ID]]
}

// accountWaitingOf is what waits to leave the entry's account: every entry taking money out of it that waits for approval, and the entry itself
// while it is a draft (the owner, 10 Nov 2026); nothing for an entry that moves no account.
func (f facts) accountWaitingOf(entry store.Entry) fixed.Total {
	account, moves := f.accountOf[entry.ID]
	if !moves {
		return fixed.Total{}
	}
	waiting := f.waitingOut[account]
	if moved := ledger.Signed(entry.Kind, fixed.Counted(entry.Amount)); entry.Status == ledger.Draft && moved.Number() < 0 {
		return waiting.Minus(moved)
	}
	return waiting
}

// accountShortByOf is how much more what waits to leave the entry's account takes than it holds, for an entry taking money out not yet decided;
// nothing for any other (R5, R6, D4, D6).
func (f facts) accountShortByOf(entry store.Entry) fixed.Total {
	takesOut := ledger.Signed(entry.Kind, fixed.Counted(entry.Amount)).Number() < 0
	if _, moves := f.accountOf[entry.ID]; !moves || !takesOut || (entry.Status != ledger.Draft && entry.Status != ledger.PendingApproval) {
		return fixed.Total{}
	}
	short := f.accountWaitingOf(entry).Minus(f.balances[f.accountOf[entry.ID]])
	if short.Number() > 0 {
		return short
	}
	return fixed.Total{}
}

func (f facts) firstFile(entry store.Entry) store.EntryFilesOfRow {
	if files := f.files[entry.ID]; len(files) > 0 {
		return files[0]
	}
	return store.EntryFilesOfRow{}
}

// Row is an entry on a list (EntryRowView), the app's and the web's.
type Row struct {
	ID                uuid.UUID    `json:"id"`
	Number            int64        `json:"number"`
	Kind              named        `json:"kind"`
	Status            named        `json:"status"`
	RejectionReason   string       `json:"rejectionReason"`
	EntryDate         moment.Date  `json:"entryDate"`
	Amount            fixed.Number `json:"amount"`
	TableName         string       `json:"tableName"`
	SupplierName      string       `json:"supplierName"`
	AuthorName        string       `json:"authorName"`
	IsMine            bool         `json:"isMine"`
	Description       string       `json:"description"`
	AccountName       string       `json:"accountName"`
	PaymentMethodName string       `json:"paymentMethodName"`
	AccountShortBy    fixed.Total  `json:"accountShortBy"`
	// ChangeRefusal is the code a change of the entry by the caller would be refused with now (changeRefusal), empty while they may change it:
	// whether Edit is offered and the reason under it when gray, the app's and the web's, decided here once (the owner, 24 Nov 2026, findings
	// row 398).
	ChangeRefusal string `json:"changeRefusal"`
	// EnteredAt is the moment the entry was entered, «وقت الإدخال» in the lists and an entry's details, the app's and the web's (the owner,
	// 24 Nov 2026, findings row 416).
	EnteredAt moment.Moment `json:"enteredAt"`
	// Removable says whether the caller may take the entry away as refusalOfRemove decides it (findings row 376); the app's answer does not
	// carry it.
	Removable bool `json:"-"`
	// Files are the entry's files, each by its role, its name and its attachment, for the web's panel to hand them over (redix-api #175 D3); the
	// app's answer does not carry them.
	Files []File `json:"-"`
}

// File is one of an entry's files as the web's panel shows it: its role - invoice, receipt, other -, its name, its type and its attachment.
type File struct {
	Role, Name, ContentType string
	AttachmentID            uuid.UUID
}

func (f facts) row(entry store.Entry, userID uuid.UUID) Row {
	supplier := f.supplierOf(entry)
	return Row{ID: entry.ID, Number: entry.Number, Kind: kindOf(entry.Kind), Status: statusOf(entry.Status), EntryDate: entry.EntryDate, EnteredAt: entry.CreatedAt, Amount: entry.Amount,
		TableName: f.tableNameOf(entry), SupplierName: supplier.Name,
		AuthorName: f.authors[entry.CreatedByUserID], IsMine: entry.CreatedByUserID == userID,
		Description: entry.Description, AccountName: f.accounts[f.accountOf[entry.ID]], PaymentMethodName: f.paymentMethods[f.methodOf[entry.ID]],
		AccountShortBy: f.accountShortByOf(entry)}
}

// Pending is an entry in Finance's inbox (PendingEntryView), as the app's Approvals and the web's list it (redix-api #167).
type Pending struct {
	ID             uuid.UUID    `json:"id"`
	Number         int64        `json:"number"`
	Kind           named        `json:"kind"`
	EntryDate      moment.Date  `json:"entryDate"`
	Amount         fixed.Number `json:"amount"`
	TableName      string       `json:"tableName"`
	SupplierName   string       `json:"supplierName"`
	AccountName    string       `json:"accountName"`
	Description    string       `json:"description"`
	AttachmentID   string       `json:"attachmentId"`
	ContentType    string       `json:"contentType"`
	FileName       string       `json:"fileName"`
	AuthorName     string       `json:"authorName"`
	AccountBalance fixed.Total  `json:"accountBalance"`
	AccountWaiting fixed.Total  `json:"accountWaiting"`
	AccountShortBy fixed.Total  `json:"accountShortBy"`
}

func (f facts) pending(entry store.Entry) Pending {
	file := f.firstFile(entry)
	view := Pending{ID: entry.ID, Number: entry.Number, Kind: kindOf(entry.Kind), EntryDate: entry.EntryDate, Amount: entry.Amount, TableName: f.tableNameOf(entry),
		SupplierName: f.supplierOf(entry).Name, AccountName: f.accounts[f.accountOf[entry.ID]], Description: entry.Description,
		ContentType: file.ContentType, FileName: file.FileName, AuthorName: f.authors[entry.CreatedByUserID],
		AccountBalance: f.balances[f.accountOf[entry.ID]], AccountWaiting: f.accountWaitingOf(entry), AccountShortBy: f.accountShortByOf(entry)}
	if file.AttachmentID != uuid.Nil {
		view.AttachmentID = file.AttachmentID.String()
	}
	return view
}

// entryView is an entry, the item and table it is in, and its files (EntryView).
type entryView struct {
	Entry struct {
		ID              uuid.UUID     `json:"id"`
		ProjectID       uuid.UUID     `json:"projectId"`
		Number          int64         `json:"number"`
		Kind            named         `json:"kind"`
		Status          named         `json:"status"`
		EntryDate       moment.Date   `json:"entryDate"`
		Amount          fixed.Number  `json:"amount"`
		AccountID       uuid.UUID     `json:"accountId,omitzero"`
		PaymentMethodID uuid.UUID     `json:"paymentMethodId,omitzero"`
		SupplierID      uuid.UUID     `json:"supplierId,omitzero"`
		Description     string        `json:"description"`
		ColumnValues    string        `json:"columnValues"`
		CreatedByUserID uuid.UUID     `json:"createdByUserId"`
		CreatedAt       moment.Moment `json:"createdAt"`
		ApprovedAt      moment.Moment `json:"approvedAt"`
	} `json:"entry"`
	ItemID            uuid.UUID  `json:"itemId"`
	TableID           uuid.UUID  `json:"tableId"`
	IsOutsideContract bool       `json:"isOutsideContract"`
	Attachments       []fileView `json:"attachments"`
}

// fileView is a file an entry carries (EntryAttachmentView, redix-app #115).
type fileView struct {
	AttachmentID uuid.UUID     `json:"attachmentId"`
	Role         named         `json:"role"`
	FileName     string        `json:"fileName"`
	ContentType  string        `json:"contentType"`
	UploadedAt   moment.Moment `json:"uploadedAt"`
}

func (f facts) view(entry store.Entry) entryView {
	var view entryView
	view.Entry.ID, view.Entry.ProjectID, view.Entry.Number, view.Entry.Kind, view.Entry.Status = entry.ID, entry.ProjectID, entry.Number, kindOf(entry.Kind), statusOf(entry.Status)
	view.Entry.EntryDate, view.Entry.Amount, view.Entry.Description = entry.EntryDate, entry.Amount, entry.Description
	view.Entry.AccountID, view.Entry.PaymentMethodID, view.Entry.SupplierID = f.accountOf[entry.ID], f.methodOf[entry.ID], f.supplierIDs[entry.ID]
	view.Entry.ColumnValues, view.Entry.CreatedByUserID, view.Entry.CreatedAt, view.Entry.ApprovedAt = entry.ColumnValues, entry.CreatedByUserID, entry.CreatedAt, entry.ApprovedAt
	view.ItemID, view.TableID, view.IsOutsideContract = f.itemOf(entry).ID, f.tableOf(entry).ID, f.places[entry.ID].IsOutsideContract
	for _, file := range f.files[entry.ID] {
		view.Attachments = append(view.Attachments, fileView{AttachmentID: file.AttachmentID, Role: named{file.Role, roles}, FileName: file.FileName,
			ContentType: file.ContentType, UploadedAt: file.UploadedAt})
	}
	return view
}

// search is what narrows the list of entries (EntrySearch, redix-app #104): text, the caller's own, kinds, statuses, a day range and a number.
type search struct {
	text           string
	mine           bool
	kinds          []string
	statuses       []string
	from, to       time.Time
	number         int64
	narrowsNothing bool
}

// searchOf is the search query asks for, by the names the app's list sends and the web's filters use: kinds, statuses, text, mine, from, to and
// number.
func searchOf(query url.Values) search {
	s := search{text: strings.TrimSpace(query.Get("text")), mine: strings.EqualFold(query.Get("mine"), "true"), kinds: query["kinds"], statuses: query["statuses"]}
	s.from, _ = time.Parse(time.DateOnly, query.Get("from"))
	s.to, _ = time.Parse(time.DateOnly, query.Get("to"))
	s.number, _ = strconv.ParseInt(query.Get("number"), 10, 64)
	s.narrowsNothing = s.text == "" && !s.mine && len(s.kinds) == 0 && len(s.statuses) == 0 && s.from.IsZero() && s.to.IsZero() && s.number == 0
	return s
}

func (s search) keeps(row Row) bool {
	if s.narrowsNothing {
		return true
	}
	return (!s.mine || row.IsMine) && (s.number == 0 || row.Number == s.number) && (len(s.kinds) == 0 || slices.Contains(s.kinds, row.Kind.Name())) &&
		(len(s.statuses) == 0 || slices.Contains(s.statuses, row.Status.Name())) && !row.EntryDate.Before(s.from) &&
		(s.to.IsZero() || !row.EntryDate.After(s.to)) &&
		spelling.Holds(s.text, row.Amount, row.TableName, row.SupplierName, row.AuthorName)
}

// tableSeen says whether held sees entryID's table in projectID (#106 R9, BR-31).
func (f facts) tableSeen(held access.Access, projectID, entryID uuid.UUID) bool {
	return held.Sees(projectID, f.places[entryID].TableID)
}
