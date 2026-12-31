// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// Row is an entry on a list, the app's and the web's.
type Row struct {
	ID                uuid.UUID     `json:"id"`
	Number            int64         `json:"number"`
	Kind              ledger.Kind   `json:"kind"`
	Status            ledger.Status `json:"status"`
	RejectionReason   string        `json:"rejectionReason"`
	EntryDate         moment.Date   `json:"entryDate"`
	Amount            fixed.Number  `json:"amount"`
	TableName         string        `json:"tableName"`
	SupplierName      string        `json:"supplierName"`
	AuthorName        string        `json:"authorName"`
	IsMine            bool          `json:"isMine"`
	Description       string        `json:"description"`
	AccountName       string        `json:"accountName"`
	PaymentMethodName string        `json:"paymentMethodName"`
	AccountShortBy    fixed.Number  `json:"accountShortBy"`
	// ChangeRefusal is the code a change of the entry by the caller would be refused with now (changeRefusal), empty while they may change it:
	// whether Edit is offered and the reason under it when gray, the app's and the web's, decided here once (the owner, 24 Nov 2026, findings
	// row 398).
	ChangeRefusal string `json:"changeRefusal"`
	// EnteredAt is the moment the entry was entered, «وقت الإدخال» in the lists and an entry's details, the app's and the web's (the owner,
	// 24 Nov 2026, findings row 416).
	EnteredAt moment.Moment `json:"enteredAt"`
	// DescribeRefusal is the code a change of the entry's description by the caller would be refused with beyond DescribeEntries and a finished
	// project (describeRefusal); RemovedWith is the permission taking it away asks (removedWith), and RemoveRefusal the code that would be
	// refused with beyond it (removeRefusal). Each is empty while they may; the app and the web say the permission and the project through their
	// own refusal, then the code's word, decided here once (findings row 376, redix-api #208 R1, #225 row 595).
	DescribeRefusal string            `json:"describeRefusal"`
	RemovedWith     access.Permission `json:"removedWith"`
	RemoveRefusal   string            `json:"removeRefusal"`
	// Files are the entry's files, each by its role, its name and its attachment, for the web's panel to hand them over (redix-api #175 D3); the
	// app's answer does not carry them.
	Files []File `json:"-"`
}

// Key names an entry on a page, as the next page's before names it (redix-api #235 R2).
func (r Row) Key() string { return r.ID.String() }

// File is one of an entry's files as the web's panel shows it: its role - invoice, receipt, other -, its name, its type and its attachment.
type File struct {
	Role              ledger.FileRole
	Name, ContentType string
	AttachmentID      uuid.UUID
}

func (f Facts) row(entry store.Entry, userID uuid.UUID) Row {
	supplier := f.SupplierOf(entry)
	return Row{ID: entry.ID, Number: entry.Number, Kind: entry.Kind, Status: entry.Status, EntryDate: entry.EntryDate, EnteredAt: entry.CreatedAt, Amount: entry.Amount,
		TableName: f.TableNameOf(entry), SupplierName: supplier.Name,
		AuthorName: f.Authors[entry.CreatedByUserID], IsMine: entry.CreatedByUserID == userID,
		Description: entry.Description, AccountName: f.Accounts[f.AccountOf[entry.ID]], PaymentMethodName: f.PaymentMethods[f.methodOf[entry.ID]],
		AccountShortBy: f.accountShortByOf(entry)}
}

// searched is entry as a search reads it, from what the count under the filters reads of each (findings row 337).
func (f Facts) searched(entry store.EntriesToCountRow, userID uuid.UUID) searched {
	return searched{entry.Number, entry.Kind, entry.Status, entry.EntryDate, entry.Amount,
		f.tableName(entry.TableID), f.suppliers[entry.SupplierID].Name, f.Authors[entry.CreatedByUserID], entry.CreatedByUserID == userID}
}

// Pending is an entry in Finance's inbox, as the app's Approvals and the web's list it (redix-api #167).
type Pending struct {
	ID             uuid.UUID    `json:"id"`
	Number         int64        `json:"number"`
	Kind           ledger.Kind  `json:"kind"`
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
	AccountBalance fixed.Number `json:"accountBalance"`
	AccountWaiting fixed.Number `json:"accountWaiting"`
	AccountShortBy fixed.Number `json:"accountShortBy"`
}

// Key names an entry waiting on a page, as the next page's before names it (redix-api #235 R2).
func (p Pending) Key() string { return p.ID.String() }

func (f Facts) pending(entry store.Entry) Pending {
	file := f.firstFile(entry)
	view := Pending{ID: entry.ID, Number: entry.Number, Kind: entry.Kind, EntryDate: entry.EntryDate, Amount: entry.Amount, TableName: f.TableNameOf(entry),
		SupplierName: f.SupplierOf(entry).Name, AccountName: f.Accounts[f.AccountOf[entry.ID]], Description: entry.Description,
		ContentType: file.ContentType, FileName: file.FileName, AuthorName: f.Authors[entry.CreatedByUserID],
		AccountBalance: f.balances[f.AccountOf[entry.ID]], AccountWaiting: f.accountWaitingOf(entry), AccountShortBy: f.accountShortByOf(entry)}
	if file.AttachmentID != uuid.Nil {
		view.AttachmentID = file.AttachmentID.String()
	}
	return view
}

// entryView is an entry, the item and table it is in, and its files.
type entryView struct {
	Entry struct {
		ID              uuid.UUID              `json:"id"`
		ProjectID       uuid.UUID              `json:"projectId"`
		Number          int64                  `json:"number"`
		Kind            ledger.Kind            `json:"kind"`
		Status          ledger.Status          `json:"status"`
		EntryDate       moment.Date            `json:"entryDate"`
		Amount          fixed.Number           `json:"amount"`
		Movement        structure.MovementType `json:"movement"`
		AccountID       uuid.UUID              `json:"accountId,omitzero"`
		PaymentMethodID uuid.UUID              `json:"paymentMethodId,omitzero"`
		SupplierID      uuid.UUID              `json:"supplierId,omitzero"`
		Description     string                 `json:"description"`
		ColumnValues    string                 `json:"columnValues"`
		CreatedByUserID uuid.UUID              `json:"createdByUserId"`
		CreatedAt       moment.Moment          `json:"createdAt"`
		ApprovedAt      moment.Moment          `json:"approvedAt"`
	} `json:"entry"`
	ItemID            uuid.UUID  `json:"itemId"`
	TableID           uuid.UUID  `json:"tableId"`
	IsOutsideContract bool       `json:"isOutsideContract"`
	Attachments       []fileView `json:"attachments"`
	// LastChange is the entry's last change (LastChangeOf), which a change of it sends back (the owner, 28 Dec 2026).
	LastChange int64 `json:"lastChange"`
}

// fileView is a file an entry carries (redix-app #115).
type fileView struct {
	AttachmentID uuid.UUID       `json:"attachmentId"`
	Role         ledger.FileRole `json:"role"`
	FileName     string          `json:"fileName"`
	ContentType  string          `json:"contentType"`
	UploadedAt   moment.Moment   `json:"uploadedAt"`
}

func (f Facts) view(entry store.Entry) entryView {
	var view entryView
	view.Entry.ID, view.Entry.ProjectID, view.Entry.Number, view.Entry.Kind, view.Entry.Status = entry.ID, entry.ProjectID, entry.Number, entry.Kind, entry.Status
	view.Entry.EntryDate, view.Entry.Amount, view.Entry.Movement, view.Entry.Description = entry.EntryDate, entry.Amount, structure.MovementType(entry.Movement),
		entry.Description
	view.Entry.AccountID, view.Entry.PaymentMethodID, view.Entry.SupplierID = f.AccountOf[entry.ID], f.methodOf[entry.ID], f.supplierIDs[entry.ID]
	view.Entry.ColumnValues, view.Entry.CreatedByUserID, view.Entry.CreatedAt, view.Entry.ApprovedAt = entry.ColumnValues, entry.CreatedByUserID, entry.CreatedAt, entry.ApprovedAt
	view.ItemID, view.TableID, view.IsOutsideContract = f.ItemOf(entry).ID, f.TableOf(entry).ID, f.Places[entry.ID].IsOutsideContract
	for _, file := range f.Files[entry.ID] {
		view.Attachments = append(view.Attachments, fileView{AttachmentID: file.AttachmentID, Role: file.Role, FileName: file.FileName,
			ContentType: file.ContentType, UploadedAt: file.UploadedAt})
	}
	return view
}

// search is what narrows the list of entries (redix-app #104): text, the caller's own, kinds, statuses, a day range and a number.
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
// number. An empty one narrows nothing; 400 for a from or a to not written as 2026-01-31, or a number that is no whole number, as the VAT
// period refuses a day written wrong, so a request written wrong is refused rather than answered with every entry (the owner, 31 Dec 2026,
// findings row 748).
func searchOf(query url.Values) (search, error) {
	s := search{text: strings.TrimSpace(query.Get("text")), mine: strings.EqualFold(query.Get("mine"), "true"), kinds: query["kinds"], statuses: query["statuses"]}
	var fromErr, toErr, numberErr error
	if from := query.Get("from"); from != "" {
		s.from, fromErr = time.Parse(time.DateOnly, from)
	}
	if to := query.Get("to"); to != "" {
		s.to, toErr = time.Parse(time.DateOnly, to)
	}
	if number := query.Get("number"); number != "" {
		s.number, numberErr = strconv.ParseInt(number, 10, 64)
	}
	if fromErr != nil || toErr != nil || numberErr != nil {
		return s, changes.Refuse(http.StatusBadRequest, "badRequest")
	}
	s.narrowsNothing = s.text == "" && !s.mine && len(s.kinds) == 0 && len(s.statuses) == 0 && s.from.IsZero() && s.to.IsZero() && s.number == 0
	return s, nil
}

// searched is what a search asks of an entry, and all it may ask. The list and the count under its filters each give every part of it, by its
// place, so a part one of them leaves out does not build and the two keep the same entries (findings row 337).
type searched struct {
	number                              int64
	kind                                ledger.Kind
	status                              ledger.Status
	entryDate                           moment.Date
	amount                              fixed.Number
	tableName, supplierName, authorName string
	isMine                              bool
}

// keeps says whether the search keeps entry, in the list and in the count under its filters alike (redix-app #104, findings row 337).
func (s search) keeps(entry searched) bool {
	if s.narrowsNothing {
		return true
	}
	return (!s.mine || entry.isMine) && (s.number == 0 || entry.number == s.number) && (len(s.kinds) == 0 || slices.Contains(s.kinds, entry.kind.Name())) &&
		(len(s.statuses) == 0 || slices.Contains(s.statuses, entry.status.Name())) && !entry.entryDate.Before(s.from) &&
		(s.to.IsZero() || !entry.entryDate.After(s.to)) &&
		spelling.Holds(s.text, entry.amount, entry.tableName, entry.supplierName, entry.authorName)
}

// shows says whether the search keeps row, an entry of the list (redix-app #104).
func (s search) shows(row Row) bool {
	return s.keeps(searched{row.Number, row.Kind, row.Status, row.EntryDate, row.Amount, row.TableName, row.SupplierName, row.AuthorName, row.IsMine})
}
