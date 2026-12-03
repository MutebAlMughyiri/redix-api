// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"errors"
	"slices"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// attachmentWord is what a file's cell says when the entry carries one, as the approved workbook writes it (ReportColumns.AttachmentWord).
const attachmentWord = "فتح المرفق"

// Everything spent on one item (UC-050, FR-30): its purchases by subgroup, then each contract's payments; for a revenue item, its revenue by
// subgroup; for a capital item, each partner's money in and out, a table each (ItemReportEndpoints, redix-api #109).

// ReportChoice is a choice of a list column in a report, with the sign it gives the amount (ReportChoiceView).
type ReportChoice struct {
	Name string         `json:"name"`
	Sign structure.Sign `json:"sign"`
}

// ReportColumn is a column of a table in a report, as the report keeps it (ReportColumnView, redix-api #129).
type ReportColumn struct {
	Name       string          `json:"name"`
	Holds      structure.Holds `json:"holds"`
	IsRequired bool            `json:"isRequired"`
	Choices    []ReportChoice  `json:"choices"`
}

// ReportRow is one entry in an item's report, in its table's columns (ItemEntryRow, R1); Number is 0 in a report issued before entries had one (G6).
type ReportRow struct {
	EntryID           uuid.UUID    `json:"entryId"`
	Date              moment.Date  `json:"date"`
	Amount            fixed.Number `json:"amount"`
	IsOutsideContract bool         `json:"isOutsideContract"`
	Values            []string     `json:"values"`
	IsNew             bool         `json:"isNew"`
	Number            int64        `json:"number"`
}

// TableReport is one table's rows: a subgroup's purchases or revenue, or a partner's money in and out (SubgroupReportView).
type TableReport struct {
	ID         uuid.UUID      `json:"id"`
	Name       string         `json:"name"`
	Total      fixed.Total    `json:"total"`
	Rows       []ReportRow    `json:"rows"`
	SortOrder  int64          `json:"sortOrder"`
	Columns    []ReportColumn `json:"columns"`
	AmountName string         `json:"amountName"`
}

// ContractReport is one contract with its payments (ContractReportView).
type ContractReport struct {
	ID             uuid.UUID      `json:"id"`
	ContractorName string         `json:"contractorName"`
	Value          fixed.Number   `json:"value"`
	IsOpenValue    bool           `json:"isOpenValue"`
	Paid           fixed.Total    `json:"paid"`
	Remaining      fixed.Total    `json:"remaining"`
	IsOverrun      bool           `json:"isOverrun"`
	PaymentsTotal  fixed.Total    `json:"paymentsTotal"`
	Payments       []ReportRow    `json:"payments"`
	SortOrder      int64          `json:"sortOrder"`
	Columns        []ReportColumn `json:"columns"`
	AmountName     string         `json:"amountName"`
}

// ItemReport is everything spent on one item, as its screen, its files and a periodic report show it (ItemReportView).
type ItemReport struct {
	ItemID                uuid.UUID          `json:"itemId"`
	ItemName              string             `json:"itemName"`
	CategoryName          string             `json:"categoryName"`
	Total                 fixed.Total        `json:"total"`
	Subgroups             []TableReport      `json:"subgroups"`
	Contracts             []ContractReport   `json:"contracts"`
	ShowsTablePercentages bool               `json:"showsTablePercentages"`
	Type                  structure.ItemType `json:"type"`
	ShowsEveryTable       bool               `json:"showsEveryTable"`
}

// printedOf is those of columns a table prints, in their order (ReportColumns.PrintedOf, R1): those that print in the reports, but its amount, the
// table's last column.
func printedOf(columns []structure.Column) []structure.Column {
	return slices.DeleteFunc(without(columns, structure.EntryAmount), func(column structure.Column) bool { return !column.ShowInReports })
}

// amountNameOf is the name of the amount of columns, the header of a table's last column (ReportColumns.AmountNameOf).
func amountNameOf(columns []structure.Column) string {
	amount, _ := structure.Held(columns, structure.EntryAmount)
	return amount.Name
}

// registers is what a report's list columns choose from (ReportColumns): the project's suppliers, accounts and payment methods, and a contract's
// two places.
type registers struct {
	names  map[structure.Holds][]string
	places [2]string
}

func (g registers) viewsOf(columns []structure.Column) []ReportColumn {
	var views []ReportColumn
	for _, column := range columns {
		view := ReportColumn{Name: column.Name, Holds: column.Holds, IsRequired: column.IsRequired}
		for _, name := range g.names[column.Holds] {
			view.Choices = append(view.Choices, ReportChoice{Name: name})
		}
		for _, choice := range column.Choices {
			view.Choices = append(view.Choices, ReportChoice{Name: choice.Name, Sign: choice.Sign})
		}
		views = append(views, view)
	}
	return views
}

// valuesOf is what entry shows under each of columns, as text (ReportColumns.ValuesOf): a date as yyyy-MM-dd, a number as it was kept, a list's
// choice by its name.
func (g registers) valuesOf(columns []structure.Column, entry store.Entry, known facts) ([]string, error) {
	given, err := known.given(entry)
	if err != nil {
		return nil, err
	}
	var values []string
	for _, column := range columns {
		values = append(values, g.valueOf(column, entry, known, given))
	}
	return values, nil
}

func (g registers) valueOf(column structure.Column, entry store.Entry, known facts, given Request) string {
	switch column.Holds {
	case structure.Description:
		return given.Description
	case structure.EntryDate:
		return given.Date.Format(time.DateOnly)
	case structure.Supplier:
		return known.supplierOf(entry).Name
	case structure.Account:
		return known.accounts[given.AccountID]
	case structure.PaymentMethod:
		return known.paymentMethods[given.PaymentMethodID]
	case structure.Agreement:
		if given.IsOutsideContract {
			return g.places[1]
		}
		return g.places[0]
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

// itemReportOf is the report of the item, from what is approved, in date order, what was approved since the latest periodic report marked new
// (BR-26); of a capital item's partners only those shows keeps have their table, its total staying the whole capital (BR-31). Only the tables
// c.Access sees are in it, and only their entries count (#106 R6).
func itemReportOf(c changes.Change, itemID uuid.UUID, shows func(uuid.UUID) bool) (ItemReport, error) {
	reports, err := ItemReportsOf(c)
	if err != nil {
		return ItemReport{}, err
	}
	return reports.Of(itemID, shows)
}

// ItemReports is what every item report of a project reads alike: the entries the reader sees with their facts, oldest first, what was approved
// since the latest periodic report, the contracts, the registers' names and the contracts' money. It is read once for as many items as a periodic
// report issues, rather than once each (findings row 347).
type ItemReports struct {
	c                   changes.Change
	known               facts
	approvedOldestFirst []store.Entry
	newSince            moment.Moment
	lines               []structure.Line
	columns             structure.Columns
	contractRows        []store.ContractsOfRow
	g                   registers
	money               map[uuid.UUID]contracts.Money
}

// ItemReportsOf reads what the item reports of c's project share, the tables c.Access sees alone counting (#106 R6). The error is the database's.
func ItemReportsOf(c changes.Change) (ItemReports, error) {
	q, ctx, projectID := c.Q, c.Ctx, c.ProjectID
	all, err := q.EntriesOf(ctx, projectID)
	if err != nil {
		return ItemReports{}, err
	}
	known, err := factsOf(c, all)
	if err != nil {
		return ItemReports{}, err
	}
	all = slices.DeleteFunc(all, func(entry store.Entry) bool { return !known.tableSeen(c.Access, projectID, entry.ID) })
	latest, err := q.LatestPeriodicReport(ctx, projectID)
	if err != nil {
		return ItemReports{}, err
	}
	newSince := notApproved
	for _, report := range latest {
		newSince = report.IssuedAt
	}
	lines, linesErr := structure.Lines(ctx, q, projectID)
	columns, columnsErr := structure.ColumnsOf(ctx, q, projectID)
	contractRows, err := q.ContractsOf(ctx, projectID)
	names, namesErr := q.RegisterNames(ctx, projectID)
	inside, insideErr := q.ArabicWord(ctx, "contractorPayments.inside")
	outside, outsideErr := q.ArabicWord(ctx, "contractorPayments.outside")
	money, moneyErr := contracts.MoneyOf(ctx, q, projectID, uuid.Nil)
	if err := errors.Join(err, linesErr, columnsErr, namesErr, insideErr, outsideErr, moneyErr); err != nil {
		return ItemReports{}, err
	}
	g := registers{names: map[structure.Holds][]string{structure.Agreement: {inside, outside}}, places: [2]string{inside, outside}}
	for _, row := range names {
		g.names[structure.Holds(row.Register)] = append(g.names[structure.Holds(row.Register)], row.Name)
	}
	approvedOldestFirst := slices.Clone(all)
	slices.SortStableFunc(approvedOldestFirst, func(a, b store.Entry) int {
		if !a.EntryDate.Equal(b.EntryDate.Time) {
			return a.EntryDate.Compare(b.EntryDate.Time)
		}
		return int(a.Number - b.Number)
	})
	return ItemReports{c: c, known: known, approvedOldestFirst: approvedOldestFirst, newSince: newSince, lines: lines, columns: columns,
		contractRows: contractRows, g: g, money: money}, nil
}

// Of is the report of itemID from what r read, as itemReportOf says it: changes.NotFound for an item the project does not hold.
func (r ItemReports) Of(itemID uuid.UUID, shows func(uuid.UUID) bool) (ItemReport, error) {
	_, item, found := structure.LineOfItem(r.lines, itemID)
	if !found {
		return ItemReport{}, changes.NotFound
	}
	c, known, g, money, contractRows, approvedOldestFirst, newSince := r.c, r.known, r.g, r.money, r.contractRows, r.approvedOldestFirst, r.newSince
	q, ctx, projectID := c.Q, c.Ctx, c.ProjectID
	subgroups, err := q.SubgroupsOfItem(ctx, item.ID)
	partners, partnersErr := q.PartnersInItem(ctx, item.ID)
	if err := errors.Join(err, partnersErr); err != nil {
		return ItemReport{}, err
	}
	rowOf := func(entry store.Entry, printed []structure.Column, amount fixed.Number) (ReportRow, error) {
		values, err := g.valuesOf(printed, entry, known)
		return ReportRow{EntryID: entry.ID, Date: entry.EntryDate, Amount: amount, IsOutsideContract: known.payments[entry.ID].IsOutsideContract, Values: values,
			IsNew: entry.ApprovedAt.After(newSince.Time), Number: entry.Number}, err
	}
	report := ItemReport{ItemID: item.ID, ItemName: item.Name, CategoryName: structure.CategoryName(r.lines, item.ID),
		ShowsTablePercentages: item.ShowsTablePercentages, Type: structure.ItemType(item.Type), ShowsEveryTable: true}
	for _, entry := range approvedOldestFirst {
		if entry.Status != ledger.Approved {
			continue
		}
		expense, isExpense := known.expenses[entry.ID]
		revenueRow, isRevenue := known.revenues[entry.ID]
		partner, isCapital := known.capital[entry.ID]
		inItem := (isExpense && expense.ItemID == item.ID) || (isRevenue && revenueRow.ItemID == item.ID) ||
			(isCapital && slices.ContainsFunc(partners, func(row store.Partner) bool { return row.ID == partner }))
		if inItem {
			report.Total = report.Total.Plus(signedFor(entry))
		}
	}
	ofTables, ofContracts := shownIn(r.columns, item, ledger.Purchase), shownIn(r.columns, item, ledger.ContractorPayment)
	tableColumns, paymentColumns := printedOf(ofTables), printedOf(ofContracts)
	for _, subgroup := range subgroups {
		table := TableReport{ID: subgroup.ID, Name: subgroup.Name, SortOrder: subgroup.SortOrder, Columns: g.viewsOf(tableColumns), AmountName: amountNameOf(ofTables)}
		for _, entry := range approvedOldestFirst {
			expense, isExpense := known.expenses[entry.ID]
			revenueRow, isRevenue := known.revenues[entry.ID]
			ofGroup := (isExpense && entry.Kind == ledger.Purchase && expense.ItemID == item.ID && expense.SubgroupID == subgroup.ID) ||
				(isRevenue && revenueRow.ItemID == item.ID && revenueRow.SubgroupID == subgroup.ID)
			if entry.Status == ledger.Approved && ofGroup {
				row, err := rowOf(entry, tableColumns, entry.Amount)
				if err != nil {
					return ItemReport{}, err
				}
				table.Rows = append(table.Rows, row)
				table.Total = table.Total.Plus(fixed.Counted(entry.Amount))
			}
		}
		if len(table.Rows) > 0 {
			report.Subgroups = append(report.Subgroups, table)
		}
	}
	var itemContracts []store.ContractsOfRow
	for _, row := range contractRows {
		if row.ItemID == item.ID {
			itemContracts = append(itemContracts, row)
		}
	}
	slices.SortStableFunc(itemContracts, func(a, b store.ContractsOfRow) int { return int(a.SortOrder - b.SortOrder) })
	for _, row := range itemContracts {
		contract := store.Contract{ID: row.ID, Value: row.Value, IsOpenValue: row.IsOpenValue}
		paid := money[row.ID].Paid
		view := ContractReport{ID: row.ID, ContractorName: row.SupplierName, Value: row.Value, IsOpenValue: row.IsOpenValue, Paid: paid,
			Remaining: contracts.Remaining(contract, paid), IsOverrun: contracts.Overrun(contract, paid), SortOrder: row.SortOrder,
			Columns: g.viewsOf(paymentColumns), AmountName: amountNameOf(ofContracts)}
		for _, entry := range approvedOldestFirst {
			payment, isPayment := known.payments[entry.ID]
			if entry.Status == ledger.Approved && entry.Kind == ledger.ContractorPayment && isPayment && payment.ContractID == row.ID && known.expenses[entry.ID].ItemID == item.ID {
				payment, err := rowOf(entry, paymentColumns, entry.Amount)
				if err != nil {
					return ItemReport{}, err
				}
				view.Payments = append(view.Payments, payment)
				view.PaymentsTotal = view.PaymentsTotal.Plus(fixed.Counted(entry.Amount))
			}
		}
		if len(view.Payments) > 0 || row.Value > 0 {
			report.Contracts = append(report.Contracts, view)
		}
	}
	slices.SortStableFunc(partners, func(a, b store.Partner) int { return int(a.SortOrder - b.SortOrder) })
	shown := 0
	for _, partner := range partners {
		if !shows(partner.ID) {
			continue
		}
		shown++
		table := TableReport{ID: partner.ID, Name: partner.Name, SortOrder: partner.SortOrder, Columns: g.viewsOf(tableColumns), AmountName: amountNameOf(ofTables)}
		for _, entry := range approvedOldestFirst {
			if mover, isCapital := known.capital[entry.ID]; entry.Status == ledger.Approved && isCapital && mover == partner.ID {
				amount := signedFor(entry)
				row, err := rowOf(entry, tableColumns, amount.Number())
				if err != nil {
					return ItemReport{}, err
				}
				table.Rows = append(table.Rows, row)
				table.Total = table.Total.Plus(amount)
			}
		}
		if len(table.Rows) > 0 {
			report.Subgroups = append(report.Subgroups, table)
		}
	}
	report.ShowsEveryTable = shown == len(partners)
	report.Subgroups = slices.DeleteFunc(report.Subgroups, func(table TableReport) bool { return !c.Access.Sees(projectID, table.ID) })
	report.Contracts = slices.DeleteFunc(report.Contracts, func(contract ContractReport) bool { return !c.Access.Sees(projectID, contract.ID) })
	return report, nil
}

// signedFor is what an entry adds to its item's total: its amount, taken away for capital taken out.
func signedFor(entry store.Entry) fixed.Total {
	if entry.Kind == ledger.CapitalOut {
		return fixed.Total{}.Minus(fixed.Counted(entry.Amount))
	}
	return fixed.Counted(entry.Amount)
}

// ItemReportIn is the report of the item itemID of c's project as c.Access sees it, each partner's table for whoever sees that partner's
// capital, as itemReportRoute answers it: the rule both doors call, the app's route and the web's item report (redix-api #171). NotFound for an
// item of another project.
func ItemReportIn(c changes.Change, itemID uuid.UUID) (ItemReport, error) {
	return itemReportOf(c, itemID, func(partnerID uuid.UUID) bool { return c.Access.Sees(c.ProjectID, partnerID) })
}

// ContractReportOf is the report of the contract contractID (ItemReportEndpoints.OfContractAsync), for its screen and its files: its item's report
// holding that contract's table alone; NotFound for a contract of another project, or one c.Access does not see (#106 R9).
func ContractReportOf(c changes.Change, contractID uuid.UUID) (ItemReport, error) {
	contract, err := changes.Found(c.Q.ContractOf(c.Ctx, store.ContractOfParams{ID: contractID, ProjectID: c.ProjectID}))
	if err == nil && !c.Access.Sees(c.ProjectID, contractID) {
		err = changes.NotFound
	}
	if err != nil {
		return ItemReport{}, err
	}
	report, err := itemReportOf(c, contract.ItemID, func(uuid.UUID) bool { return false })
	if err != nil {
		return ItemReport{}, err
	}
	report.Subgroups = nil
	var kept []ContractReport
	for _, one := range report.Contracts {
		if one.ID == contract.ID {
			kept = append(kept, one)
		}
	}
	report.Contracts = kept
	return report, nil
}

// WithTablesOf is the same report holding only the tables shows keeps, the partners' of رأس المال a reader may see; its total stays the whole (BR-31).
func (r ItemReport) WithTablesOf(shows func(uuid.UUID) bool) ItemReport {
	var kept []TableReport
	for _, table := range r.Subgroups {
		if shows(table.ID) {
			kept = append(kept, table)
		}
	}
	if len(kept) < len(r.Subgroups) {
		r.Subgroups, r.ShowsEveryTable = kept, false
	}
	return r
}

// EntryIDs is the entries the report's tables show, every row and payment.
func (r ItemReport) EntryIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, table := range r.Subgroups {
		for _, row := range table.Rows {
			ids = append(ids, row.EntryID)
		}
	}
	for _, table := range r.Contracts {
		for _, row := range table.Payments {
			ids = append(ids, row.EntryID)
		}
	}
	return ids
}
