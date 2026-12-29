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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// export hands over the project's tables as Export writes them.
func (s Routes) export(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	content, projectName, err := Export(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.SendFile(w, r, "application/json", projectName+".json", content)
	}
}

// exportWorkbook hands over the project's tables as ExportWorkbook writes them (redix-api #199 R6).
func (s Routes) exportWorkbook(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	content, projectName, err := ExportWorkbook(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.SendFile(w, r, statement.WorkbookType, projectName+".xlsx", content)
	}
}

// Export is projectID's tables as a project file, and the project's name (R13).
func Export(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]byte, string, error) {
	exported, err := exportedOf(ctx, read, projectID)
	if err != nil {
		return nil, "", err
	}
	content, err := encode.Indented(exported, " ")
	return content, exported.Project, err
}

// ExportWorkbook is projectID's tables as a project workbook, and the project's name (redix-api #199 R6, R7): the template to fill, which a
// workbook that came out of REDIX goes back in as; the rule both doors call.
func ExportWorkbook(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]byte, string, error) {
	exported, err := exportedOf(ctx, read, projectID)
	says, wordsErr := translations.Words(ctx, read, "ar")
	if err := errors.Join(err, wordsErr); err != nil {
		return nil, "", err
	}
	content, err := writeWorkbook(exported, says)
	return content, exported.Project, err
}

// exportedOf is projectID's tables as a project file holds them: its columns, lines with their items and tables, its bank accounts, payment
// methods and approved suppliers, the disabled ones too, each saying so (T19). No entry, contract, person, permission, balance or report is in it
// (D11).
func exportedOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) (file, error) {
	project, projectErr := read.ProjectWithID(ctx, projectID)
	columns, columnsErr := structure.ProjectColumnsOf(ctx, read, projectID)
	lines, linesErr := structure.ListOf(ctx, read, projectID, "")
	accountRows, accountsErr := read.AccountsOf(ctx, projectID)
	methods, methodsErr := paymentmethods.MethodsOf(ctx, read, projectID, false)
	supplierRows, suppliersErr := read.SuppliersOf(ctx, store.SuppliersOfParams{ProjectID: projectID})
	if err := errors.Join(projectErr, columnsErr, linesErr, accountsErr, methodsErr, suppliersErr); err != nil {
		return file{}, err
	}
	exported := file{Format: formatName, Version: version, Project: project.Name}
	names := map[uuid.UUID]string{}
	for _, column := range columns {
		names[column.ID] = column.Name
		one := fileColumn{Name: column.Name, Holds: column.Holds, ShowInReports: column.ShowInReports}
		for _, choice := range column.Choices {
			one.Choices = append(one.Choices, fileChoice{Name: choice.Name, IsDisabled: !choice.IsOffered})
		}
		exported.Columns = append(exported.Columns, one)
	}
	categoryOf := map[uuid.UUID]string{}
	for _, line := range lines {
		one := fileCategory{Name: line.Name, IsRevenue: line.Side == structure.Revenue, IsDisabled: !line.IsActive}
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
		exported.Suppliers = append(exported.Suppliers, fileSupplier{Name: row.Name, VatNumber: row.VatNumber, Mobile: row.Mobile, IsDisabled: !row.IsActive})
	}
	return exported, nil
}

// fileItemOf is item as a file writes it: its named tables alone (D11), with each column they tick and the capital table a partner's table is for
// written by its name in names, «رأس المال» written before «توزيعات الأرباح» as every project orders them (redix-api #226 G8).
func fileItemOf(item structure.ItemView, names map[uuid.UUID]string) fileItem {
	one := fileItem{Name: item.Name, Side: item.Side, IsDisabled: !item.IsActive}
	for _, table := range item.Tables {
		if table.Kind != structure.NamedTable {
			continue
		}
		names[table.ID] = table.Name
		written := fileTable{Name: table.Name, Columns: []fileTick{}, CapitalTable: names[table.CapitalTableID]}
		for _, tick := range table.Columns {
			written.Columns = append(written.Columns, fileTick{Name: names[tick.ColumnID], IsRequired: tick.IsRequired})
		}
		one.Tables = append(one.Tables, written)
	}
	return one
}
