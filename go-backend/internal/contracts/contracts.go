// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package contracts keeps what each contractor was promised in a project, for an item (UC-020, FR-07), to follow what is paid and what remains
// (BR-04). There is no delete, and every change is in History, because the remaining of a contract is money (ContractsEndpoints, redix-api #140).
package contracts

import (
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
		contract := store.Contract{ID: row.ID, ProjectID: row.ProjectID, ItemID: row.ItemID, SortOrder: row.SortOrder, SupplierID: row.SupplierID, Value: row.Value,
			IsOpenValue: row.IsOpenValue, UnitPrice: row.UnitPrice, Quantity: row.Quantity, Notes: row.Notes, IsActive: row.IsActive}
		held := money[row.ID]
		view := View{ID: row.ID, ItemID: row.ItemID, SupplierName: row.SupplierName, ItemName: row.ItemName, Value: row.Value, IsOpenValue: row.IsOpenValue,
			UnitPrice: row.UnitPrice, Quantity: row.Quantity, Notes: row.Notes, Paid: held.Paid, Pending: held.Pending, Remaining: Remaining(contract, held.Paid),
			RemainingAfterApproval: StandingOf(contract, held, fixed.Total{}).RemainingAfter, IsOverrun: Overrun(contract, held.Paid),
			StandingWordKey: standingWordKeyOf(contract, held.Paid), IsActive: row.IsActive, SupplierID: row.SupplierID,
			HasPayments: slices.Contains(withPayments, row.ID), Documents: []documentView{}}
		for _, document := range documents {
			if document.ContractID == row.ID {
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
// project, itemNotOffered for an item that takes no contractor payments.
func refusalOfParties(c changes.Change, supplierID, itemID uuid.UUID) error {
	active, err := c.Q.ActiveSupplierExists(c.Ctx, store.ActiveSupplierExistsParams{ID: supplierID, ProjectID: c.ProjectID})
	if err != nil || !active {
		return orRefused(err, "unknownSupplier")
	}
	offered, err := structure.Offers(c.Ctx, c.Q, c.ProjectID, itemID, structure.ContractorPayments)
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

func fields(row store.Contract) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "ItemId": row.ItemID, "SortOrder": row.SortOrder, "SupplierId": row.SupplierID, "Value": row.Value,
		"IsOpenValue": row.IsOpenValue, "UnitPrice": row.UnitPrice, "Quantity": row.Quantity, "Notes": row.Notes, "IsActive": row.IsActive}
}

// keep writes the contract and its line of action, which .NET's AddHistory wrote even when nothing changed, then attaches what it does not
// carry yet of attachmentIDs, each with its line.
func keep(c changes.Change, action history.Action, before, after store.Contract, attachmentIDs []uuid.UUID) error {
	if err := c.Q.SaveContract(c.Ctx, store.SaveContractParams(after)); err != nil {
		return err
	}
	var was map[string]any
	is := fields(after)
	if action != history.Create {
		was, is = history.Changed(fields(before), fields(after))
	}
	if err := c.Record(action, "Contracts", after.ID, was, is); err != nil {
		return err
	}
	held, err := c.Q.DocumentsOfContract(c.Ctx, after.ID)
	if err != nil {
		return err
	}
	for _, id := range attachmentIDs {
		if slices.Contains(held, id) {
			continue
		}
		held = append(held, id)
		if err := c.Q.AddContractDocument(c.Ctx, store.AddContractDocumentParams{ContractID: after.ID, AttachmentID: id}); err != nil {
			return err
		}
		if err := c.Record(history.Attach, "ContractAttachments", after.ID, nil, map[string]any{"AttachmentId": id}); err != nil {
			return err
		}
	}
	return nil
}

// Add adds the contract of the supplier for the item on terms, last among the item's tables (ContractsEndpoints.AddAsync), refused as
// refusalOfParties, Terms.refusal and refusalOfDocuments say (400): the one way a contract is added, by hand or by a project file's load.
func Add(c changes.Change, supplierID, itemID uuid.UUID, terms Terms) (uuid.UUID, error) {
	if err := refusalOfParties(c, supplierID, itemID); err != nil {
		return uuid.Nil, err
	}
	if refused := terms.refusal(); refused != "" {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, refused)
	}
	if err := refusalOfDocuments(c, terms.AttachmentIDs); err != nil {
		return uuid.Nil, err
	}
	place, err := structure.NextTablePlace(c.Ctx, c.Q, itemID)
	if err != nil {
		return uuid.Nil, err
	}
	contract := terms.into(store.Contract{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, ItemID: itemID, SortOrder: place, SupplierID: supplierID,
		IsActive: true})
	return contract.ID, keep(c, history.Create, store.Contract{}, contract, terms.AttachmentIDs)
}

// Amend gives the contract contractID of the change's project terms, adding to its documents, and supplierID as its contractor and itemID as its
// item - uuid.Nil keeping either -, as amend does: the rule both doors call, the app's route and the web's Contracts (redix-api #170). Refused as
// Terms.refusal and refusalOfDocuments say (400), notFound (404) for a contract the project does not hold, contractHasPayments (409) for a new
// contractor or item once a payment names it, then as refusalOfParties says.
func Amend(c changes.Change, contractID, supplierID, itemID uuid.UUID, terms Terms) error {
	if refused := terms.refusal(); refused != "" {
		return changes.Refuse(http.StatusBadRequest, refused)
	}
	if err := refusalOfDocuments(c, terms.AttachmentIDs); err != nil {
		return err
	}
	before, err := changes.Found(c.Q.ContractOf(c.Ctx, store.ContractOfParams{ID: contractID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	after := terms.into(before)
	if supplierID != uuid.Nil {
		after.SupplierID = supplierID
	}
	if itemID != uuid.Nil {
		after.ItemID = itemID
	}
	if after.SupplierID != before.SupplierID || after.ItemID != before.ItemID {
		withPayments, err := c.Q.ContractsWithPayments(c.Ctx, c.ProjectID)
		if err != nil {
			return err
		}
		if slices.Contains(withPayments, before.ID) {
			return changes.Refuse(http.StatusConflict, "contractHasPayments")
		}
		if err := refusalOfParties(c, after.SupplierID, after.ItemID); err != nil {
			return err
		}
	}
	if after.ItemID != before.ItemID {
		if after.SortOrder, err = structure.NextTablePlace(c.Ctx, c.Q, after.ItemID); err != nil {
			return err
		}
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
	before, err := changes.Found(c.Q.ContractOf(c.Ctx, store.ContractOfParams{ID: contractID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	after := before
	after.IsActive = active
	return keep(c, action, before, after, nil)
}
