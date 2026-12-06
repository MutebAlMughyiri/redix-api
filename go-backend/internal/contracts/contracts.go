// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package contracts keeps what each contractor was promised in a project, for an item (UC-020, FR-07), to follow what is paid and what remains
// (BR-04), and an item with its tables, any of which may be a contract's (redix-api #193 R24). A contract a payment names is never deleted, and every
// change is in History, because its remaining is money (ContractsEndpoints, redix-api #140).
package contracts

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// NotesMaxLength is the longest notes a contract keeps (Contract.NotesMaxLength): the API's check, and the number the web's field holds the
// browser to and the app reads (redix-api #107 R8).
const NotesMaxLength = 1000

// documentView is a document as the app shows it (AttachmentView).
type documentView struct {
	ID          uuid.UUID `json:"id"`
	FileName    string    `json:"fileName"`
	ContentType string    `json:"contentType"`
	SizeBytes   int64     `json:"sizeBytes"`
}

// View is a contract as its list shows it, with its value, paid and remaining (ContractView, BR-04), and what will remain once what waits
// for approval is approved. It says the word of how it stands too (findings row 297).
type View struct {
	ID                     uuid.UUID      `json:"id"`
	ItemID                 uuid.UUID      `json:"itemId"`
	SupplierName           string         `json:"supplierName"`
	ItemName               string         `json:"itemName"`
	Value                  fixed.Number   `json:"value"`
	IsOpenValue            bool           `json:"isOpenValue"`
	UnitPrice              fixed.Number   `json:"unitPrice"`
	Quantity               fixed.Number   `json:"quantity"`
	Notes                  string         `json:"notes"`
	Paid                   fixed.Total    `json:"paid"`
	Pending                fixed.Total    `json:"pending"`
	Remaining              fixed.Total    `json:"remaining"`
	RemainingAfterApproval fixed.Total    `json:"remainingAfterApproval"`
	IsOverrun              bool           `json:"isOverrun"`
	StandingWordKey        string         `json:"standingWordKey"`
	IsActive               bool           `json:"isActive"`
	SupplierID             uuid.UUID      `json:"supplierId"`
	HasPayments            bool           `json:"hasPayments"`
	Documents              []documentView `json:"documents"`
}

// List is every contract of the project, disabled ones included, in the order they were added, each with its value, paid and remaining (BR-04,
// ContractsEndpoints.List): the one owner of the contracts screen and the contracts report.
func List(ctx context.Context, q *store.Queries, projectID uuid.UUID) ([]View, error) {
	rows, err := q.ContractsOf(ctx, projectID)
	documents, documentsErr := q.ContractDocuments(ctx, projectID)
	money, moneyErr := MoneyOf(ctx, q, projectID, uuid.Nil)
	withPayments, paymentsErr := q.ContractsWithPayments(ctx, projectID)
	if err := errors.Join(err, documentsErr, moneyErr, paymentsErr); err != nil {
		return nil, err
	}
	var views []View
	for _, row := range rows {
		contract := row.Contract
		held := money[contract.ID]
		view := View{ID: contract.ID, ItemID: row.ItemTable.ItemID, SupplierName: row.SupplierName, ItemName: row.ItemName,
			Value: contract.Value, IsOpenValue: contract.IsOpenValue, UnitPrice: contract.UnitPrice, Quantity: contract.Quantity, Notes: contract.Notes, Paid: held.Paid, Pending: held.Pending, Remaining: Remaining(contract, held.Paid),
			RemainingAfterApproval: StandingOf(contract, held, fixed.Total{}).RemainingAfter, IsOverrun: Overrun(contract, held.Paid),
			StandingWordKey: standingWordKeyOf(contract, held.Paid), IsActive: contract.IsActive, SupplierID: contract.SupplierID,
			HasPayments: slices.Contains(withPayments, contract.ID), Documents: []documentView{}}
		for _, document := range documents {
			if document.ContractID == contract.ID {
				view.Documents = append(view.Documents, documentView{ID: document.ID, FileName: document.FileName, ContentType: document.ContentType, SizeBytes: document.SizeBytes})
			}
		}
		views = append(views, view)
	}
	return views, nil
}

// Terms is what can change on a contract, which is what the app sends to amend it (ContractTerms).
type Terms struct {
	Value         fixed.Number `json:"value" refuse:"invalidValue"`
	IsOpenValue   bool         `json:"isOpenValue"`
	UnitPrice     fixed.Number `json:"unitPrice,omitzero" refuse:"invalidUnitPrice"`
	Quantity      fixed.Number `json:"quantity,omitzero" refuse:"invalidQuantity"`
	Notes         string       `json:"notes,omitzero"`
	AttachmentIDs []uuid.UUID  `json:"attachmentIds,omitzero"`
}

// refusal is why a contract cannot have these terms (Contract.RefusalOf): invalidValue for a value not above zero unless the contract is of open
// value, invalidUnitPrice or invalidQuantity below zero, any amount with more than two decimals, invalidNotes past 1,000 characters; "" when it can.
func (t Terms) refusal() string {
	switch {
	case !t.IsOpenValue && (t.Value <= 0 || !t.Value.IsAcceptableMoney()):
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

// into is contract with these terms (Contract.SetTerms): an open-value contract keeps no value.
func (t Terms) into(contract store.Contract) store.Contract {
	contract.Value, contract.IsOpenValue, contract.UnitPrice, contract.Quantity, contract.Notes = t.Value, t.IsOpenValue, t.UnitPrice, t.Quantity, strings.TrimSpace(t.Notes)
	if t.IsOpenValue {
		contract.Value = 0
	}
	return contract
}

// refusalOfParties is why supplierID and itemID cannot be a contract's: unknownSupplier for a contractor who is not an active supplier of the
// project, itemNotOffered for an item that is not an active one of expenses (R24).
func refusalOfParties(c changes.Change, supplierID, itemID uuid.UUID) error {
	active, err := c.Q.ActiveSupplierExists(c.Ctx, store.ActiveSupplierExistsParams{ID: supplierID, ProjectID: c.ProjectID})
	if err != nil || !active {
		return orRefused(err, "unknownSupplier")
	}
	offered, err := structure.Offers(c.Ctx, c.Q, c.ProjectID, itemID, structure.Expenses)
	if err != nil || !offered {
		return orRefused(err, "itemNotOffered")
	}
	return nil
}

// refusalOfDocuments is unknownAttachment for a document that is no file of the project.
func refusalOfDocuments(c changes.Change, attachmentIDs []uuid.UUID) error {
	for _, id := range attachmentIDs {
		kept, err := c.Q.AttachmentExists(c.Ctx, store.AttachmentExistsParams{ID: id, ProjectID: c.ProjectID})
		if err != nil || !kept {
			return orRefused(err, "unknownAttachment")
		}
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
		"SupplierId": row.Contract.SupplierID, "Value": row.Contract.Value, "IsOpenValue": row.Contract.IsOpenValue, "UnitPrice": row.Contract.UnitPrice,
		"Quantity": row.Contract.Quantity, "Notes": row.Contract.Notes, "IsActive": row.Contract.IsActive}
}

// keep writes the contract with its table and its line of action, which .NET's AddHistory wrote even when nothing changed, then attaches what it does
// not carry yet of attachmentIDs, each with its line.
func keep(c changes.Change, action history.Action, before, after store.ContractOfRow, attachmentIDs []uuid.UUID) error {
	if err := errors.Join(c.Q.SaveTable(c.Ctx, store.SaveTableParams(after.ItemTable)), c.Q.SaveContract(c.Ctx, store.SaveContractParams(after.Contract))); err != nil {
		return err
	}
	var was map[string]any
	is := fields(after)
	if action != history.Create {
		was, is = history.Changed(fields(before), fields(after))
	}
	if err := c.Record(action, "Contracts", after.Contract.ID, was, is); err != nil {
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

// Add adds the contract of the supplier for the item on terms, its table ticking ticked, last among the item's tables (ContractsEndpoints.AddAsync,
// redix-api #193 D25, redix-api #196 R3), refused as refusalOfParties, Terms.refusal, refusalOfDocuments and structure.TableColumns say (400): the
// one way a contract is added, by hand or by a project file's load.
func Add(c changes.Change, supplierID, itemID uuid.UUID, ticked []structure.Ticked, terms Terms) (uuid.UUID, error) {
	if err := refusalOfParties(c, supplierID, itemID); err != nil {
		return uuid.Nil, err
	}
	item, err := structure.ItemIn(c, itemID)
	if err != nil {
		return uuid.Nil, err
	}
	table := structure.NextTable(item, "")
	if err := begin(c, supplierID, table, terms); err != nil {
		return uuid.Nil, err
	}
	return table.ID, structure.TickColumns(c, itemID, table.ID, ticked)
}

// AddAsLast adds the contract as Add does, its table ticking what the last contract's ticks, the fixed columns alone before the first: a contract
// added on Contracts, which asks no columns (D25, redix-api #196 G10).
func AddAsLast(c changes.Change, supplierID, itemID uuid.UUID, terms Terms) (uuid.UUID, error) {
	items, err := structure.ItemsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return uuid.Nil, err
	}
	return Add(c, supplierID, itemID, structure.LastTicked(items, structure.Expenses, true), terms)
}

// begin makes table the contract of the supplier on terms, refused as Terms.refusal and refusalOfDocuments say (400).
func begin(c changes.Change, supplierID uuid.UUID, table store.ItemTable, terms Terms) error {
	if refused := terms.refusal(); refused != "" {
		return changes.Refuse(http.StatusBadRequest, refused)
	}
	if err := refusalOfDocuments(c, terms.AttachmentIDs); err != nil {
		return err
	}
	contract := terms.into(store.Contract{ID: table.ID, ProjectID: c.ProjectID, SupplierID: supplierID, IsActive: true})
	return keep(c, history.Create, store.ContractOfRow{}, store.ContractOfRow{Contract: contract, ItemTable: table}, terms.AttachmentIDs)
}

// Amend gives the contract contractID of the change's project terms, adding to its documents, and supplierID as its contractor and itemID as its
// item - uuid.Nil keeping each -, as amend does: the rule both doors call, the app's route and the web's Contracts (redix-api #170); its columns are
// its table's, ticked on the item's Tables (redix-api #196 R3). Refused as Terms.refusal and refusalOfDocuments say (400), notFound (404) for a
// contract the project does not hold, contractHasPayments (409) for a new contractor or item once a payment names it, then as refusalOfParties says.
func Amend(c changes.Change, contractID, supplierID, itemID uuid.UUID, terms Terms) error {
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
	after := store.ContractOfRow{Contract: terms.into(before.Contract), ItemTable: before.ItemTable}
	after.Contract.SupplierID = cmp.Or(supplierID, before.Contract.SupplierID)
	after.ItemTable.ItemID = cmp.Or(itemID, before.ItemTable.ItemID)
	moves := after.ItemTable.ItemID != before.ItemTable.ItemID
	if moves || after.Contract.SupplierID != before.Contract.SupplierID {
		withPayments, err := c.Q.ContractsWithPayments(c.Ctx, c.ProjectID)
		if err != nil {
			return err
		}
		if slices.Contains(withPayments, contractID) {
			return changes.Refuse(http.StatusConflict, "contractHasPayments")
		}
		if err := refusalOfParties(c, after.Contract.SupplierID, after.ItemTable.ItemID); err != nil {
			return err
		}
	}
	item, err := structure.ItemIn(c, after.ItemTable.ItemID)
	if err != nil {
		return err
	}
	if moves {
		after.ItemTable.SortOrder = structure.NextTable(item, "").SortOrder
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

// end takes what makes contract one off its table, its documents with it: a table turned back, or removed, while no payment is in it (D30, G16).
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
