// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
)

// VatRow is one expense on the VAT statement: its entry's number and day, its party with the party's VAT number, what it was for, its total, and
// its files, the oldest first.
type VatRow struct {
	Number                        int64
	Date                          moment.Date
	Party, VatNumber, Description string
	Total                         fixed.Number
	Files                         []store.EntryFilesOfRow
}

// VatStatement is the كشف الضريبة of a period, from its first day to its last, both included: the one owner of what the VAT refund lists, adds
// up, writes in its workbook and hands out as its files, so none of them holds an entry another leaves out (the owner, 28 Dec 2026, redix-app
// #113).
type VatStatement struct {
	First, Last time.Time
	Expenses    []VatRow
}

// VatQuarter is one quarter of the statement, from its first day to its last, with its expenses.
type VatQuarter struct {
	Start, End time.Time
	Expenses   []VatRow
}

// VatStatementOf is c's project's VAT statement from first to last (UC-056): the approved expenses, purchases and contractor payments, dated
// inside it, oldest first, each a total with its party's VAT number; nothing waiting, a draft, rejected or removed, nor revenue, a sale or the
// partners' money (the owner, 28 Dec 2026, redix-app #113). A credit note, a purchase kept below zero, takes its amount off by itself (UC-026),
// and an expense not described says its item, each read with only the facts it prints (redix-api #240 S3). REDIX keeps no VAT: the workbook works
// it out of each total at the configured rate (D19).
func VatStatementOf(c changes.Change, first, last time.Time) (VatStatement, error) {
	expenses, err := c.Q.ApprovedExpensesBetween(c.Ctx, store.ApprovedExpensesBetweenParams{ProjectID: c.ProjectID, Approved: ledger.Approved,
		Purchase: ledger.Purchase, ContractorPayment: ledger.ContractorPayment, First: moment.Date{Time: first}, Last: moment.Date{Time: last}})
	if err != nil {
		return VatStatement{}, err
	}
	known, err := entries.SupplierFactsOf(c, expenses)
	if err != nil {
		return VatStatement{}, err
	}
	statement := VatStatement{First: first, Last: last}
	for _, entry := range expenses {
		supplier, description := known.SupplierOf(entry), entry.Description
		if description == "" {
			description = known.ItemOf(entry).Name
		}
		statement.Expenses = append(statement.Expenses, VatRow{Number: entry.Number, Date: entry.EntryDate, Party: supplier.Name, VatNumber: supplier.VatNumber,
			Description: description, Total: entry.Amount, Files: known.Files[entry.ID]})
	}
	return statement, nil
}

// Total is what the statement's expenses add up to, its credit notes taken off.
func (s VatStatement) Total() fixed.Number {
	var total fixed.Number
	for _, expense := range s.Expenses {
		total += expense.Total
	}
	return total
}

// WithoutFiles is how many of the statement's expenses have no file.
func (s VatStatement) WithoutFiles() int {
	count := 0
	for _, expense := range s.Expenses {
		if len(expense.Files) == 0 {
			count++
		}
	}
	return count
}

// Quarters is the statement quarter by quarter, from the one holding its first day to the one holding its last, each with its expenses: the
// workbook's sheets (AC-32.2).
func (s VatStatement) Quarters() []VatQuarter {
	var quarters []VatQuarter
	for start := time.Date(s.First.Year(), (s.First.Month()-1)/3*3+1, 1, 0, 0, 0, 0, time.UTC); !start.After(s.Last); start = start.AddDate(0, 3, 0) {
		quarter := VatQuarter{Start: start, End: start.AddDate(0, 3, -1)}
		for _, expense := range s.Expenses {
			if !expense.Date.Before(quarter.Start) && !expense.Date.After(quarter.End) {
				quarter.Expenses = append(quarter.Expenses, expense)
			}
		}
		quarters = append(quarters, quarter)
	}
	return quarters
}
