// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

import (
	"context"
	"errors"
	"net/url"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
)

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
