// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// printedOf is those of columns a table prints, in their order (R1): those that print in the reports, but its amount, the
// table's last column.
func printedOf(columns []structure.Column) []structure.Column {
	return slices.DeleteFunc(entries.Without(columns, structure.EntryAmount), func(column structure.Column) bool { return !column.ShowInReports })
}

// amountNameOf is the name of the amount of columns, the header of a table's last column.
func amountNameOf(columns []structure.Column) string {
	amount, _ := structure.Held(columns, structure.EntryAmount)
	return amount.Name
}

// registers is what a report's list columns choose from: the project's suppliers, accounts and payment methods, a contract's two
// places, inside then outside, and the two movement types by their own names.
type registers struct {
	names     map[structure.Holds][]string
	movements map[structure.MovementType]string
	// on is what a toggle that is on prints, «نعم»; off, it prints nothing (redix-api #211 D9).
	on string
}

func (g registers) viewsOf(columns []structure.Column) []ReportColumn {
	var views []ReportColumn
	for _, column := range columns {
		view := ReportColumn{Name: column.Name, Holds: column.Holds, IsRequired: column.IsRequired}
		for _, name := range g.names[column.Holds] {
			view.Choices = append(view.Choices, ReportChoice{Name: name})
		}
		for _, choice := range column.Choices {
			view.Choices = append(view.Choices, ReportChoice{Name: choice.Name})
		}
		views = append(views, view)
	}
	return views
}

// valuesOf is what entry shows under each of columns, as text: a date as yyyy-MM-dd, a number as it was kept, a list's
// choice by its name.
func (g registers) valuesOf(columns []structure.Column, entry store.Entry, known entries.Facts) ([]string, error) {
	given, err := known.Given(entry)
	if err != nil {
		return nil, err
	}
	var values []string
	for _, column := range columns {
		values = append(values, g.valueOf(column, entry, known, given))
	}
	return values, nil
}

func (g registers) valueOf(column structure.Column, entry store.Entry, known entries.Facts, given entries.Request) string {
	switch column.Holds {
	case structure.Description:
		return given.Description
	case structure.EntryDate:
		return given.Date.Format(time.DateOnly)
	case structure.Supplier:
		return known.SupplierOf(entry).Name
	case structure.Account:
		return known.Accounts[given.AccountID]
	case structure.PaymentMethod:
		return known.PaymentMethods[given.PaymentMethodID]
	case structure.Agreement:
		if given.IsOutsideContract {
			return g.names[structure.Agreement][1]
		}
		return g.names[structure.Agreement][0]
	case structure.Movement:
		return g.movements[given.Movement]
	case structure.Toggle:
		if given.ColumnValues.Values[column.Key] == structure.On {
			return g.on
		}
		return ""
	case structure.File:
		if given.AttachmentID != uuid.Nil {
			return attachmentWord
		}
		return ""
	case structure.List:
		return column.Choice(given.ColumnValues.Values[column.Key]).Name
	default:
		return given.ColumnValues.Values[column.Key]
	}
}
