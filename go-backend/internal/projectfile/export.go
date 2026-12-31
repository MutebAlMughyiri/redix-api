// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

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
// workbook that came out of REDIX goes back in as, in words' Arabic; the rule both doors call.
func ExportWorkbook(ctx context.Context, read *store.Queries, words translations.Book, projectID uuid.UUID) ([]byte, string, error) {
	exported, err := exportedOf(ctx, read, projectID)
	if err != nil {
		return nil, "", err
	}
	content, err := writeWorkbook(exported, words.In("ar"))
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
	supplierRows, suppliersErr := read.SuppliersIn(ctx, projectID)
	if err := errors.Join(projectErr, columnsErr, linesErr, accountsErr, methodsErr, suppliersErr); err != nil {
		return file{}, err
	}
	exported := file{Format: formatName, Version: version, Project: project.Name}
	names := map[uuid.UUID]string{}
	exported.Columns = fileColumnsOf(columns, names)
	exported.Categories = fileCategoriesOf(lines, names)
	exported.Accounts = fileAccountsOf(accountRows, names)
	exported.PaymentMethods = fileMethodsOf(methods, names)
	exported.Suppliers = fileSuppliersOf(supplierRows)
	return exported, nil
}

// fileColumnsOf is the project's columns as a file writes them, each list column with its choices; each column's name goes into names by its id.
func fileColumnsOf(columns []structure.Column, names map[uuid.UUID]string) []fileColumn {
	var fileColumns []fileColumn
	for _, column := range columns {
		names[column.ID] = column.Name
		one := fileColumn{Name: column.Name, Holds: column.Holds, ShowInReports: column.ShowInReports}
		for _, choice := range column.Choices {
			one.Choices = append(one.Choices, fileChoice{Name: choice.Name, IsDisabled: !choice.IsOffered})
		}
		fileColumns = append(fileColumns, one)
	}
	return fileColumns
}

// fileCategoriesOf is the project's lines as a file writes them, an item standing alone in a category with no name, each with its items; each item's name goes into names by its id.
func fileCategoriesOf(lines []structure.LineView, names map[uuid.UUID]string) []fileCategory {
	var fileCategories []fileCategory
	for _, line := range lines {
		one := fileCategory{Name: line.Name, IsRevenue: line.Side == structure.Revenue, IsDisabled: !line.IsActive}
		if line.StandsAlone {
			one.Name, one.IsDisabled = "", false
		}
		for _, item := range line.Items {
			names[item.ID] = item.Name
			one.Items = append(one.Items, fileItemOf(item, names))
		}
		fileCategories = append(fileCategories, one)
	}
	return fileCategories
}

// fileAccountsOf is the project's bank accounts as a file writes them, never a cash custody; each one's name goes into names by its id.
func fileAccountsOf(accountRows []store.AccountsOfRow, names map[uuid.UUID]string) []fileAccount {
	var fileAccounts []fileAccount
	for _, account := range accountRows {
		if accounts.AccountType(account.Type) != accounts.CashCustody {
			names[account.ID] = account.Name
			fileAccounts = append(fileAccounts, fileAccount{Name: account.Name, Type: accounts.AccountType(account.Type), IsDisabled: !account.IsActive})
		}
	}
	return fileAccounts
}

// fileMethodsOf is the project's payment methods as a file writes them, each with the accounts in names it pays from, by their names.
func fileMethodsOf(methods []paymentmethods.PaymentMethod, names map[uuid.UUID]string) []filePaymentMethod {
	var fileMethods []filePaymentMethod
	for _, method := range methods {
		one := filePaymentMethod{Name: method.Name, IsDisabled: !method.IsActive}
		for _, account := range method.AccountIDs {
			if name, held := names[account]; held {
				one.PaysFrom = append(one.PaysFrom, name)
			}
		}
		fileMethods = append(fileMethods, one)
	}
	return fileMethods
}

// fileSuppliersOf is the project's approved suppliers as a file writes them, never the general cash supplier.
func fileSuppliersOf(supplierRows []store.Supplier) []fileSupplier {
	var fileSuppliers []fileSupplier
	for _, row := range supplierRows {
		if row.IsGeneralCash || !suppliers.IsApproved(row.Status) {
			continue
		}
		fileSuppliers = append(fileSuppliers, fileSupplier{Name: row.Name, VatNumber: row.VatNumber, Mobile: row.Mobile, IsDisabled: !row.IsActive})
	}
	return fileSuppliers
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
