// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"context"
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/settings"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/google/uuid"
)

// export hands over the project's tables as Export writes them.
func (s Routes) export(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	content, projectName, err := Export(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.SendFile(w, "application/json", projectName+".json", content)
	}
}

// Export is projectID's tables as a project file, and the project's name (R13): its lists, column sets, lines with their items and sub-tables, its
// bank accounts, payment methods and approved suppliers, the disabled ones too, each saying so (T19). No entry, contract, partner, person,
// permission, balance or report is in it (D11). The rule both doors call.
func Export(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]byte, string, error) {
	project, projectErr := read.ProjectWithID(ctx, projectID)
	lists, listsErr := structure.ListsOf(ctx, read, projectID)
	sets, setsErr := structure.SetsOf(ctx, read, projectID)
	columns, columnsErr := structure.ColumnsOf(ctx, read, projectID)
	lines, linesErr := structure.ListOf(ctx, read, projectID)
	accountRows, accountsErr := read.AccountsOf(ctx, projectID)
	methods, methodsErr := settings.MethodsOf(ctx, read, projectID, false)
	supplierRows, suppliersErr := read.SuppliersOf(ctx, store.SuppliersOfParams{ProjectID: projectID})
	if err := errors.Join(projectErr, listsErr, setsErr, columnsErr, linesErr, accountsErr, methodsErr, suppliersErr); err != nil {
		return nil, "", err
	}
	exported := file{Format: formatName, Version: version, Project: project.Name}
	names := map[uuid.UUID]string{}
	for _, list := range lists {
		names[list.ID] = list.Name
		one := fileList{Name: list.Name}
		for _, choice := range list.Choices {
			one.Choices = append(one.Choices, fileChoice{Name: choice.Name, Sign: choice.Sign, IsDisabled: !choice.IsOffered})
		}
		exported.Lists = append(exported.Lists, one)
	}
	for _, set := range sets {
		names[set.ID] = set.Name
		one := fileSet{Name: set.Name}
		for _, column := range columns[set.ID] {
			one.Columns = append(one.Columns, fileColumn{Name: column.Name, Holds: column.Holds, List: names[column.ListID], IsRequired: column.IsRequired,
				ShowInReports: column.ShowInReports})
		}
		exported.ColumnSets = append(exported.ColumnSets, one)
	}
	categoryOf := map[uuid.UUID]string{}
	for _, line := range lines {
		one := fileCategory{Name: line.Name, IsRevenue: line.IsRevenue, IsDisabled: !line.IsActive}
		if line.StandsAlone {
			one.Name, one.IsDisabled = "", false
		}
		for _, item := range line.Items {
			categoryOf[item.ID], names[item.ID] = one.Name, item.Name
			one.Items = append(one.Items, fileItemOf(item, names))
		}
		exported.Categories = append(exported.Categories, one)
	}
	for _, account := range accountRows {
		if accounts.AccountType(account.Type) != accounts.CashCustody {
			names[account.ID] = account.Name
			exported.Accounts = append(exported.Accounts, fileAccount{Name: account.Name, Type: accounts.AccountType(account.Type), IsDisabled: !account.IsActive})
		}
	}
	for _, method := range methods {
		one := filePaymentMethod{Name: method.Name, IsDisabled: !method.IsActive}
		for _, account := range method.AccountIDs {
			if name, held := names[account]; held {
				one.PaysFrom = append(one.PaysFrom, name)
			}
		}
		exported.PaymentMethods = append(exported.PaymentMethods, one)
	}
	for _, row := range supplierRows {
		if row.IsGeneralCash || !suppliers.IsApproved(row.Status) {
			continue
		}
		one := fileSupplier{Name: row.Name, VatNumber: row.VatNumber, Mobile: row.Mobile, IsDisabled: !row.IsActive}
		if row.DefaultItemID != uuid.Nil {
			one.DefaultItem = fileDefaultItem{Category: categoryOf[row.DefaultItemID], Name: names[row.DefaultItemID]}
		}
		exported.Suppliers = append(exported.Suppliers, one)
	}
	content, err := encode.Indented(exported, " ")
	return content, project.Name, err
}

// fileItemOf is item as a file writes it, its sets named as names says; its tables are its subgroups but the general one, which every item has.
func fileItemOf(item structure.ItemView, names map[uuid.UUID]string) fileItem {
	one := fileItem{Name: item.Name, Type: item.Type, IsDisabled: !item.IsActive, ColumnSet: names[item.SetID], ContractsColumnSet: names[item.ContractsSetID],
		ShowsTablePercentages: item.ShowsTablePercentages}
	for _, subgroup := range item.Subgroups {
		if subgroup.Name != "" {
			one.Tables = append(one.Tables, fileTable{Name: subgroup.Name})
		}
	}
	return one
}
