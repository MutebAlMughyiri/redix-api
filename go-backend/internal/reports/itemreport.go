// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"errors"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations/wordkey"
)

// attachmentWord is what a file's cell says when the entry carries one, as the approved workbook writes it.
const attachmentWord = "فتح المرفق"

// Everything in one item (UC-050, FR-30), a table each in its sheet's order: what was spent or came in, or a contract's payments
// (redix-api #109, #193).

// ReportChoice is a choice of a list column in a report.
type ReportChoice struct {
	Name string `json:"name"`
}

// ReportColumn is a column of a table in a report, as the report keeps it (redix-api #129).
type ReportColumn struct {
	Name       string          `json:"name"`
	Holds      structure.Holds `json:"holds"`
	IsRequired bool            `json:"isRequired"`
	Choices    []ReportChoice  `json:"choices"`
}

// ReportRow is one entry in an item's report, in its table's columns (R1); Number is 0 in a report issued before entries had one (G6).
type ReportRow struct {
	EntryID           uuid.UUID    `json:"entryId"`
	Date              moment.Date  `json:"date"`
	Amount            fixed.Number `json:"amount"`
	IsOutsideContract bool         `json:"isOutsideContract"`
	Values            []string     `json:"values"`
	IsNew             bool         `json:"isNew"`
	Number            int64        `json:"number"`
}

// TableReport is one table's rows: what was spent or came in, or a contract's payments (ContractReportView). A capital table of «رأس المال» has its
// share of the whole capital (redix-api #226 D12), a partner's table of «توزيعات الأرباح» the lines under its total (UC-040), every figure for one
// door as fixed.Share reckons it (redix-api #225 row 606). A contract's has its value, what is paid inside it and what remains (R32); open when it
// has none.
type TableReport struct {
	ID         uuid.UUID           `json:"id"`
	Kind       structure.TableKind `json:"kind"`
	Name       string              `json:"name"`
	Columns    []ReportColumn      `json:"columns"`
	AmountName string              `json:"amountName"`
	Rows       []ReportRow         `json:"rows"`
	Total      fixed.Number        `json:"total"`
	Share      fixed.Share         `json:"share"`
	Partner    PartnerShare        `json:"partner,omitzero"`
	Value      fixed.Number        `json:"value"`
	HasNoValue bool                `json:"hasNoValue"`
	Paid       fixed.Number        `json:"paid"`
	Remaining  fixed.Number        `json:"remaining"`
	IsOverrun  bool                `json:"isOverrun"`
}

// ItemReport is everything in one item, as its screen, its files and a periodic report show it. CategoryHoldsOthers says whether
// its category holds other items too: one holding this item alone is this item, and its screen names no category (UC-050, the owner 8 Dec 2026).
// ShowsTablePercentages says whether its tables show their shares, as the built-in «رأس المال» does, and as a report issued before it was built in
// reads back (BR-26); BuiltIn which built-in item it is (redix-api #226 D11).
type ItemReport struct {
	ItemID                uuid.UUID         `json:"itemId"`
	ItemName              string            `json:"itemName"`
	CategoryName          string            `json:"categoryName"`
	CategoryHoldsOthers   bool              `json:"categoryHoldsOthers"`
	Total                 fixed.Number      `json:"total"`
	Tables                []TableReport     `json:"tables"`
	ShowsTablePercentages bool              `json:"showsTablePercentages"`
	Side                  structure.Side    `json:"side"`
	BuiltIn               structure.BuiltIn `json:"builtIn"`
}

// ItemReports is what every item report of a project reads alike: the entries the reader sees with their facts, oldest first, what was approved
// since the latest periodic report, the contracts, the registers' names and the contracts' money. It is read once for as many items as a periodic
// report issues, rather than once each (findings row 347).
type ItemReports struct {
	c                   changes.Change
	known               entries.Facts
	approvedOldestFirst []store.Entry
	newSince            moment.Moment
	lines               []structure.Line
	columns             structure.Columns
	contracts           map[uuid.UUID]store.Contract
	registers           registers
	money               map[uuid.UUID]contracts.Money
	partners            partners
}

// ItemReportsOf reads what the item reports of c's project share, over every approved entry: what a periodic report issues for every item.
func ItemReportsOf(c changes.Change, words translations.Book) (ItemReports, error) {
	return itemReportsReading(c, words, func([]structure.Line) ([]store.Entry, error) {
		return c.Q.ApprovedEntriesOf(c.Ctx, store.ApprovedEntriesOfParams{ProjectID: c.ProjectID, Approved: ledger.Approved})
	})
}

// itemReportsReading reads what the item reports of c's project share over the approved entries approvedIn reads from the project's lines, the
// tables c.Access sees alone counting (#106 R6), their choices named in words' Arabic, as a report prints (redix-api #226 D0). The error is the
// database's.
func itemReportsReading(c changes.Change, words translations.Book, approvedIn func([]structure.Line) ([]store.Entry, error)) (ItemReports, error) {
	q, ctx, projectID := c.Q, c.Ctx, c.ProjectID
	lines, err := structure.Lines(ctx, q, projectID, c.Language)
	if err != nil {
		return ItemReports{}, err
	}
	approved, err := approvedIn(lines)
	if err != nil {
		return ItemReports{}, err
	}
	known, err := entries.FactsOf(c, approved)
	figures, figuresErr := accounts.FiguresOf(ctx, q, projectID, access.Everything)
	if err := errors.Join(err, figuresErr); err != nil {
		return ItemReports{}, err
	}
	shares, err := partnersOf(c, lines, figures)
	if err != nil {
		return ItemReports{}, err
	}
	approved = slices.DeleteFunc(approved, func(entry store.Entry) bool { return !known.TableSeen(c.Access, projectID, entry.ID) })
	latest, err := q.LatestPeriodicReport(ctx, projectID)
	if err != nil {
		return ItemReports{}, err
	}
	newSince := entries.NotApproved
	for _, report := range latest {
		newSince = report.IssuedAt
	}
	columns, columnsErr := structure.ColumnsOf(ctx, q, projectID)
	contractRows, err := q.ContractsOf(ctx, projectID)
	choices, choicesErr := registersOf(c, words)
	if err := errors.Join(err, columnsErr, choicesErr); err != nil {
		return ItemReports{}, err
	}
	money, err := contracts.MoneyOf(ctx, q, contracts.IDsOf(contractRows), uuid.Nil)
	if err != nil {
		return ItemReports{}, err
	}
	contractOf := map[uuid.UUID]store.Contract{}
	for _, row := range contractRows {
		contractOf[row.Contract.ID] = row.Contract
	}
	return ItemReports{c: c, known: known, approvedOldestFirst: approved, newSince: newSince, lines: lines, columns: columns, contracts: contractOf, registers: choices,
		money: money, partners: shares}, nil
}

// registersOf is the names a report prints for each register of c's project - its suppliers, accounts and payment methods - and for whether a
// payment is inside its contract, a movement and a ticked box, in words' Arabic (redix-api #226 D0).
func registersOf(c changes.Change, words translations.Book) (registers, error) {
	names, err := c.Q.RegisterNames(c.Ctx, store.RegisterNamesParams{Supplier: int64(structure.Supplier), ProjectID: c.ProjectID, Account: int64(structure.Account),
		PaymentMethod: int64(structure.PaymentMethod)})
	says := words.In("ar")
	plus, minus := says[structure.Plus.Word()], says[structure.Minus.Word()]
	choices := registers{names: map[structure.Holds][]string{structure.Agreement: {says[wordkey.ContractorPaymentsInside], says[wordkey.ContractorPaymentsOutside]},
		structure.Movement: {plus, minus}}, movements: map[structure.MovementType]string{structure.Plus: plus, structure.Minus: minus}, on: says[wordkey.ToggleOn]}
	for _, row := range names {
		choices.names[structure.Holds(row.Register)] = append(choices.names[structure.Holds(row.Register)], row.Name)
	}
	return choices, err
}

// approvedInTables reads c's project's approved entries in tables, oldest first (redix-api #240 S1, S2).
func approvedInTables(c changes.Change, tables []uuid.UUID) ([]store.Entry, error) {
	return c.Q.ApprovedEntriesInTables(c.Ctx, store.ApprovedEntriesInTablesParams{Tables: db.IDList(tables), ProjectID: c.ProjectID, Approved: ledger.Approved})
}

// Of is the report of itemID from what r read, what was approved since the latest periodic report marked new (BR-26), each table it shows holding a
// row, a value or a partner's capital: changes.NotFound for an item the project does not hold.
func (r ItemReports) Of(itemID uuid.UUID) (ItemReport, error) {
	return r.holding(itemID, func(structure.Table) bool { return true }, func(table TableReport) bool {
		return len(table.Rows) > 0 || table.Value > 0 || table.Partner.Capital != 0
	})
}

// holding is the report of itemID over the tables counts keeps, its total theirs, holding those of them r.c.Access sees and shows keeps.
func (r ItemReports) holding(itemID uuid.UUID, counts func(structure.Table) bool, shows func(TableReport) bool) (ItemReport, error) {
	line, item, found := structure.LineOfItem(r.lines, itemID)
	if !found {
		return ItemReport{}, changes.NotFound
	}
	builtIn := structure.BuiltIn(item.BuiltIn)
	report := ItemReport{ItemID: item.ID, ItemName: item.Name, CategoryName: structure.CategoryName(r.lines, item.ID),
		CategoryHoldsOthers: !line.StandsAlone && len(line.Items) > 1, ShowsTablePercentages: builtIn == structure.Capital, Side: structure.Side(item.Side),
		BuiltIn: builtIn}
	for _, table := range item.Tables {
		if !counts(table) {
			continue
		}
		one, err := r.tableOf(table)
		if err != nil {
			return ItemReport{}, err
		}
		switch builtIn {
		case structure.Capital:
			one.Share = fixed.ShareOf(one.Total, r.partners.capital)
		case structure.Distributions:
			one.Partner = r.partners.shareOf(table.CapitalTableID, one.Total)
		}
		report.Total = report.Total + one.Total
		if r.c.Access.Sees(r.c.ProjectID, table.ID) && shows(one) {
			report.Tables = append(report.Tables, one)
		}
	}
	return report, nil
}

// tableOf is table with what is approved in it.
func (r ItemReports) tableOf(table structure.Table) (TableReport, error) {
	columns := entries.ShownIn(r.columns, table)
	printed := printedOf(columns)
	contract, paid := r.contracts[table.ID], r.money[table.ID].Paid
	report := TableReport{ID: table.ID, Kind: table.Kind, Name: table.Title, Columns: r.registers.viewsOf(printed), AmountName: amountNameOf(columns),
		Value: contract.Value, HasNoValue: table.Kind == structure.ContractTable && contracts.HasNoValue(contract), Paid: paid, Remaining: contracts.Remaining(contract, paid),
		IsOverrun: contracts.Overrun(contract, paid)}
	for _, entry := range r.approvedOldestFirst {
		if r.known.TableOf(entry).ID != table.ID {
			continue
		}
		values, err := r.registers.valuesOf(printed, entry, r.known)
		if err != nil {
			return TableReport{}, err
		}
		amount := entry.Amount
		report.Rows = append(report.Rows, ReportRow{EntryID: entry.ID, Date: entry.EntryDate, Amount: amount,
			IsOutsideContract: r.known.Places[entry.ID].IsOutsideContract, Values: values, IsNew: entry.ApprovedAt.After(r.newSince.Time), Number: entry.Number})
		report.Total = report.Total + amount
	}
	return report, nil
}

// ItemReportIn is the report of the item itemID of c's project, from what is approved, in date order, only the tables c.Access sees in it and only their
// entries counting (#106 R6), read from its own tables' entries alone (redix-api #240 S2), as itemReportRoute answers it: the rule both doors call,
// the app's route and the web's item report (redix-api #171). NotFound for an item of another project.
func ItemReportIn(c changes.Change, words translations.Book, itemID uuid.UUID) (ItemReport, error) {
	reports, err := itemReportsReading(c, words, func(lines []structure.Line) ([]store.Entry, error) {
		var tables []uuid.UUID
		_, item, _ := structure.LineOfItem(lines, itemID)
		for _, table := range item.Tables {
			tables = append(tables, table.ID)
		}
		return approvedInTables(c, tables)
	})
	if err != nil {
		return ItemReport{}, err
	}
	return reports.Of(itemID)
}

// ContractReportOf is the report of the contract contractID, for its screen and its files: its item's report holding that contract's table alone,
// its total that table's own (the owner, 31 Dec 2026, redix-api #232 step 10a), a contract with no value and no payment yet included (findings
// row 568), read from that table's entries alone (redix-api #240 S1); NotFound for a contract of another project, or one c.Access does not see
// (#106 R9).
func ContractReportOf(c changes.Change, words translations.Book, contractID uuid.UUID) (ItemReport, error) {
	contract, err := changes.Found(c.Q.ContractOf(c.Ctx, store.ContractOfParams{ID: contractID, ProjectID: c.ProjectID}))
	if err == nil && !c.Access.Sees(c.ProjectID, contractID) {
		err = changes.NotFound
	}
	if err != nil {
		return ItemReport{}, err
	}
	reports, err := itemReportsReading(c, words, func([]structure.Line) ([]store.Entry, error) { return approvedInTables(c, []uuid.UUID{contractID}) })
	if err != nil {
		return ItemReport{}, err
	}
	return reports.holding(contract.ItemTable.ItemID, func(table structure.Table) bool { return table.ID == contractID }, func(TableReport) bool { return true })
}

// EntryIDs is the entries the report's tables show.
func (r ItemReport) EntryIDs() []uuid.UUID {
	var ids []uuid.UUID
	for _, table := range r.Tables {
		for _, row := range table.Rows {
			ids = append(ids, row.EntryID)
		}
	}
	return ids
}
