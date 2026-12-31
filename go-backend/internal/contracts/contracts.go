// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package contracts keeps what each contract of a project promises, for an item (UC-020, FR-07), to follow what is paid and what remains (BR-04),
// and an item with its tables, any of which may be a contract's (redix-api #193 R24): a contract is named by its table, and asks no contractor
// (redix-api #197). A contract a payment names is never deleted, and every
// change is in History, because its remaining is money (redix-api #140).
package contracts

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// NotesMaxLength is the longest notes a contract keeps: the API's check, and the number the web's field holds the
// browser to and the app reads (redix-api #107 R8).
const NotesMaxLength = 1000

// documentView is a document as the app shows it.
type documentView struct {
	ID          uuid.UUID `json:"id"`
	FileName    string    `json:"fileName"`
	ContentType string    `json:"contentType"`
	SizeBytes   int64     `json:"sizeBytes"`
}

// View is a contract as its list shows it, with its value, paid and remaining (BR-04), and what will remain once what waits
// for approval is approved. It says the word of how it stands too (findings row 297).
type View struct {
	ID                     uuid.UUID      `json:"id"`
	ItemID                 uuid.UUID      `json:"itemId"`
	Name                   string         `json:"name"`
	ItemName               string         `json:"itemName"`
	Value                  fixed.Number   `json:"value"`
	HasNoValue             bool           `json:"hasNoValue"`
	UnitPrice              fixed.Number   `json:"unitPrice"`
	Quantity               fixed.Number   `json:"quantity"`
	Notes                  string         `json:"notes"`
	Paid                   fixed.Number   `json:"paid"`
	Pending                fixed.Number   `json:"pending"`
	Remaining              fixed.Number   `json:"remaining"`
	RemainingAfterApproval fixed.Number   `json:"remainingAfterApproval"`
	IsOverrun              bool           `json:"isOverrun"`
	StandingWordKey        string         `json:"standingWordKey"`
	IsActive               bool           `json:"isActive"`
	Documents              []documentView `json:"documents"`
}

// Key names a contract on a page, as the next page's before names it (redix-api #235 R2).
func (v View) Key() string { return v.ID.String() }

// List is every contract of the project, disabled ones included, in the order they were added, each with its value, paid and remaining (BR-04):
// the one owner of the contracts screen and the contracts report.
func List(ctx context.Context, q *store.Queries, projectID uuid.UUID) ([]View, error) {
	rows, err := q.ContractsOf(ctx, projectID)
	documents, documentsErr := q.ContractDocuments(ctx, projectID)
	if err := errors.Join(err, documentsErr); err != nil {
		return nil, err
	}
	money, err := MoneyOf(ctx, q, IDsOf(rows), uuid.Nil)
	if err != nil {
		return nil, err
	}
	var views []View
	for _, row := range rows {
		contract := row.Contract
		held := money[contract.ID]
		view := View{ID: contract.ID, ItemID: row.ItemTable.ItemID, Name: row.Name, ItemName: row.ItemName,
			Value: contract.Value, HasNoValue: HasNoValue(contract), UnitPrice: contract.UnitPrice, Quantity: contract.Quantity, Notes: contract.Notes, Paid: held.Paid, Pending: held.Pending, Remaining: Remaining(contract, held.Paid),
			RemainingAfterApproval: StandingOf(contract, held, 0).RemainingAfter, IsOverrun: Overrun(contract, held.Paid),
			StandingWordKey: standingWordKeyOf(contract, held.Paid), IsActive: contract.IsActive, Documents: []documentView{}}
		for _, document := range documents {
			if document.ContractID == contract.ID {
				view.Documents = append(view.Documents, documentView{ID: document.ID, FileName: document.FileName, ContentType: document.ContentType, SizeBytes: document.SizeBytes})
			}
		}
		views = append(views, view)
	}
	return views, nil
}

// IDsOf is the id of each contract of rows, which MoneyOf reads the money of.
func IDsOf(rows []store.ContractsOfRow) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.Contract.ID)
	}
	return ids
}

// Seen is the contracts of projectID that sight sees, in List's order: a contract in a table its reader was unticked from is not listed, its
// documents' names with it. The one owner of what Contracts shows, the app's route, the web's tab and the standing ones (the owner, 27 Dec
// 2026: "Hide it", findings row 650).
func Seen(ctx context.Context, q *store.Queries, projectID uuid.UUID, sight access.Access) ([]View, error) {
	views, err := List(ctx, q, projectID)
	seen := []View{}
	for _, view := range views {
		if sight.Sees(projectID, view.ID) {
			seen = append(seen, view)
		}
	}
	return seen, err
}

// ContractFilter is one of Contracts' filters (UC-020, redix-api #235 D7): every contract, those past their value, or those with none.
type ContractFilter int64

// The filters, in the app's order.
const (
	FilterAll ContractFilter = iota
	FilterOverrun
	FilterNoValue
)

var filters = web.Enum{"all", "overrun", "noValue"}

// filterFacts is each filter's word, and whether it keeps a contract.
var filterFacts = [...]struct {
	word  string
	keeps func(View) bool
}{
	FilterAll:     {translations.ContractsFilterAll, func(View) bool { return true }},
	FilterOverrun: {translations.ContractsFilterOverrun, func(view View) bool { return view.IsOverrun }},
	FilterNoValue: {translations.ContractsFilterNoValue, func(view View) bool { return view.HasNoValue }},
}

// Filters are Contracts' filters, in the app's order.
var Filters = []ContractFilter{FilterAll, FilterOverrun, FilterNoValue}

// Name is the filter by its name, as a query and the counts name it: "overrun".
func (f ContractFilter) Name() string { return filters[f] }

// Word is the key of the filter's word.
func (f ContractFilter) Word() string { return filterFacts[f].word }

// FilterIn is the filter query names, every contract for none or one it does not name.
func FilterIn(query url.Values) ContractFilter {
	filter, err := filters.Parse(query.Get("filter"))
	if err != nil {
		return FilterAll
	}
	return ContractFilter(filter)
}

// Kept is what Contracts' filter and search keep of views, in their order (UC-020, redix-api #235 D7): the query's filter, and its text, a
// contract's name, item, notes or value holding it as spelling reads it (FR-43). The rule both doors call, the app's route and the web's Contracts.
func Kept(views []View, query url.Values) []View {
	return kept(views, FilterIn(query), query.Get("text"))
}

func kept(views []View, filter ContractFilter, text string) []View {
	return slices.DeleteFunc(slices.Clone(views), func(view View) bool {
		return !filterFacts[filter].keeps(view) || !spelling.Holds(text, view.Value, view.Name, view.ItemName, view.Notes)
	})
}

// Counted is how many of views each of Contracts' filters keeps, by its name: all of them, those overrun and those with noValue (redix-api #235
// D7). The rule both doors call, the app's count and the web's filter.
func Counted(views []View) map[string]int {
	counted := map[string]int{}
	for _, filter := range Filters {
		counted[filter.Name()] = len(kept(views, filter, ""))
	}
	return counted
}

// Terms is what can change on a contract, which is what the app sends to amend it: its name, its table's, "" for its item's own
// (R30), and its value, 0 while none is set (redix-api #197).
type Terms struct {
	Name          string       `json:"name,omitzero"`
	Value         fixed.Number `json:"value,omitzero" refuse:"invalidValue"`
	UnitPrice     fixed.Number `json:"unitPrice,omitzero" refuse:"invalidUnitPrice"`
	Quantity      fixed.Number `json:"quantity,omitzero" refuse:"invalidQuantity"`
	Notes         string       `json:"notes,omitzero"`
	AttachmentIDs []uuid.UUID  `json:"attachmentIds,omitzero"`
}

// refusal is why a contract cannot have these terms: invalidValue, invalidUnitPrice or invalidQuantity below zero or with more
// than two decimals, a value of 0 being none set yet (redix-api #197), invalidNotes past 1,000 characters; "" when it can.
func (t Terms) refusal() string {
	switch {
	case t.Value < 0 || !t.Value.IsAcceptableMoney():
		return "invalidValue"
	case t.UnitPrice < 0 || !t.UnitPrice.IsAcceptableMoney():
		return "invalidUnitPrice"
	case t.Quantity < 0 || !t.Quantity.IsAcceptableMoney():
		return "invalidQuantity"
	case utf8.RuneCountInString(strings.TrimSpace(t.Notes)) > NotesMaxLength:
		return "invalidNotes"
	}
	return ""
}

// into is contract with these terms.
func (t Terms) into(contract store.Contract) store.Contract {
	contract.Value, contract.UnitPrice, contract.Quantity, contract.Notes = t.Value, t.UnitPrice, t.Quantity, strings.TrimSpace(t.Notes)
	return contract
}

// refusalOfItem is itemNotOffered for an item a contract cannot be of, one that is not an active one of expenses (R24).
func refusalOfItem(c changes.Change, itemID uuid.UUID) error {
	offered, err := structure.Offers(c.Ctx, c.Q, c.ProjectID, itemID, structure.Expenses)
	if err != nil || !offered {
		return orRefused(err, "itemNotOffered")
	}
	return nil
}

// refusalOfDocuments is unknownAttachment for a document that is no file of the project.
func refusalOfDocuments(c changes.Change, attachmentIDs []uuid.UUID) error {
	kept, err := c.Q.AttachmentsInProject(c.Ctx, store.AttachmentsInProjectParams{Attachments: db.IDList(attachmentIDs), ProjectID: c.ProjectID})
	if err != nil || !db.AllFound(attachmentIDs, kept) {
		return orRefused(err, "unknownAttachment")
	}
	return nil
}

// orRefused is the error given, when there is one, and the refusal code (400) otherwise.
func orRefused(err error, code string) error {
	if err != nil {
		return err
	}
	return changes.Refuse(http.StatusBadRequest, code)
}

// fields are a contract's, its table's among them, as History keeps them.
func fields(row store.ContractOfRow) map[string]any {
	return map[string]any{"ProjectId": row.Contract.ProjectID, "ItemId": row.ItemTable.ItemID, "SortOrder": row.ItemTable.SortOrder,
		"Name": row.ItemTable.Name, "Value": row.Contract.Value, "UnitPrice": row.Contract.UnitPrice,
		"Quantity": row.Contract.Quantity, "Notes": row.Contract.Notes, "IsActive": row.Contract.IsActive}
}

// keep writes the contract with its table and its line of action when something changed, then attaches what it does not carry yet of
// attachmentIDs, each with its line.
func keep(c changes.Change, action history.Action, before, after store.ContractOfRow, attachmentIDs []uuid.UUID) error {
	if err := c.SaveAs(action, "Contracts", after.Contract.ID, fields(before), fields(after), func() error {
		return errors.Join(c.Q.SaveTable(c.Ctx, store.SaveTableParams(after.ItemTable)), c.Q.SaveContract(c.Ctx, store.SaveContractParams(after.Contract)))
	}); err != nil {
		return err
	}
	held, err := c.Q.DocumentsOfContract(c.Ctx, after.Contract.ID)
	if err != nil {
		return err
	}
	for _, id := range attachmentIDs {
		if slices.Contains(held, id) {
			continue
		}
		held = append(held, id)
		if err := c.Q.AddContractDocument(c.Ctx, store.AddContractDocumentParams{ContractID: after.Contract.ID, AttachmentID: id}); err != nil {
			return err
		}
		if err := c.Record(history.Attach, "ContractAttachments", after.Contract.ID, nil, map[string]any{"AttachmentId": id}); err != nil {
			return err
		}
	}
	return nil
}

// contractIn is contractID of the change's project with its table, or changes.NotFound.
func contractIn(c changes.Change, contractID uuid.UUID) (store.ContractOfRow, error) {
	return changes.Found(c.Q.ContractOf(c.Ctx, store.ContractOfParams{ID: contractID, ProjectID: c.ProjectID}))
}

// Add adds the contract for the item on terms, its table named and with the columns ticked, last among the item's tables (redix-api #193 D25,
// redix-api #196 R3, #197), refused as refusalOfItem, structure.NextTable, Terms.refusal, refusalOfDocuments and structure.TableColumns say: the one
// way a contract is added, by hand or by a project file's load.
func Add(c changes.Change, itemID uuid.UUID, ticked []structure.Ticked, terms Terms) (uuid.UUID, error) {
	if err := refusalOfItem(c, itemID); err != nil {
		return uuid.Nil, err
	}
	item, err := structure.ItemIn(c, itemID)
	if err != nil {
		return uuid.Nil, err
	}
	table, err := structure.NextTable(item, terms.Name)
	if err != nil {
		return uuid.Nil, err
	}
	if err := begin(c, table, terms); err != nil {
		return uuid.Nil, err
	}
	return table.ID, structure.TickNewContract(c, table.ID, ticked)
}

// AddAsLast adds the contract as Add does, its table ticking what the last contract's ticks, the fixed columns alone before the first: a contract
// added on Contracts, which asks no columns (D25, redix-api #196 G10).
func AddAsLast(c changes.Change, itemID uuid.UUID, terms Terms) (uuid.UUID, error) {
	items, err := structure.ItemsOf(c.Ctx, c.Q, c.ProjectID, "")
	if err != nil {
		return uuid.Nil, err
	}
	return Add(c, itemID, structure.LastTicked(items, structure.Expenses, true), terms)
}

// begin makes table a contract on terms, refused as Terms.refusal and refusalOfDocuments say (400).
func begin(c changes.Change, table store.ItemTable, terms Terms) error {
	if refused := terms.refusal(); refused != "" {
		return changes.Refuse(http.StatusBadRequest, refused)
	}
	if err := refusalOfDocuments(c, terms.AttachmentIDs); err != nil {
		return err
	}
	contract := terms.into(store.Contract{ID: table.ID, ProjectID: c.ProjectID, IsActive: true})
	return keep(c, history.Create, store.ContractOfRow{}, store.ContractOfRow{Contract: contract, ItemTable: table}, terms.AttachmentIDs)
}

// Amend gives the contract contractID of the change's project terms, its name among them, adding to its documents, and itemID as its item -
// uuid.Nil keeping it -, its payments going with it (redix-api #200 D1), as amend does: the rule both doors call, the app's route and the web's
// Contracts (redix-api #170, #197); its columns are its table's, ticked on the item's Tables (redix-api #196 R3). Refused as Terms.refusal and
// refusalOfDocuments say (400), notFound (404) for a contract the project does not hold, then as refusalOfItem and structure.Placed say.
func Amend(c changes.Change, contractID, itemID uuid.UUID, terms Terms) error {
	if refused := terms.refusal(); refused != "" {
		return changes.Refuse(http.StatusBadRequest, refused)
	}
	if err := refusalOfDocuments(c, terms.AttachmentIDs); err != nil {
		return err
	}
	before, err := contractIn(c, contractID)
	if err != nil {
		return err
	}
	itemID = cmp.Or(itemID, before.ItemTable.ItemID)
	if itemID != before.ItemTable.ItemID {
		if err := refusalOfItem(c, itemID); err != nil {
			return err
		}
	}
	item, err := structure.ItemIn(c, itemID)
	if err != nil {
		return err
	}
	after := store.ContractOfRow{Contract: terms.into(before.Contract)}
	if after.ItemTable, err = structure.Placed(item, before.ItemTable, terms.Name); err != nil {
		return err
	}
	return keep(c, history.Update, before, after, terms.AttachmentIDs)
}

// Activate disables the contract contractID of the change's project, or brings it back, as activate does: the rule both doors call, the app's
// routes and the web's Contracts (redix-api #170). notFound (404) for a contract the project does not hold.
func Activate(c changes.Change, contractID uuid.UUID, active bool) error {
	action := history.Disable
	if active {
		action = history.Enable
	}
	before, err := contractIn(c, contractID)
	if err != nil {
		return err
	}
	after := before
	after.Contract.IsActive = active
	return keep(c, action, before, after, nil)
}

// end takes what makes contract one off its table, its documents with it: a table turned back, its payments becoming purchases (the owner, 7 Dec
// 2026), or removed while no entry is in it (G16).
func end(c changes.Change, contract store.ContractOfRow) error {
	held, err := c.Q.DocumentsOfContract(c.Ctx, contract.Contract.ID)
	if err != nil {
		return err
	}
	for _, id := range held {
		if err := c.Remove("ContractAttachments", contract.Contract.ID, map[string]any{"AttachmentId": id}, func() error {
			return c.Q.RemoveContractDocument(c.Ctx, store.RemoveContractDocumentParams{ContractID: contract.Contract.ID, AttachmentID: id})
		}); err != nil {
			return err
		}
	}
	return c.Remove("Contracts", contract.Contract.ID, fields(contract), func() error { return c.Q.RemoveContract(c.Ctx, contract.Contract.ID) })
}
