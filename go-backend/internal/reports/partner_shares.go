// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// PartnerShare is what a partner's table in «توزيعات الأرباح» shows under its total (redix-api #226): the capital of the table in «رأس المال» it is
// for, that capital's share of the whole capital, the project's one profit rate, the partner's profit and what is due to them, and what remains
// once what they took is taken off, marked below zero as a contract's overrun is (D3). CapitalTableID names that table, so a workbook's lines read
// its total (the owner, 28 Dec 2026).
type PartnerShare struct {
	CapitalTableID uuid.UUID    `json:"capitalTableId"`
	Capital        fixed.Number `json:"capital"`
	Share          fixed.Share  `json:"share"`
	Rate           fixed.Share  `json:"rate"`
	Profit         fixed.Number `json:"profit"`
	Due            fixed.Number `json:"due"`
	Remaining      fixed.Number `json:"remaining"`
	IsOverdrawn    bool         `json:"isOverdrawn"`
}

// partners is what every partner's lines are worked out from, the whole project's whoever reads them (redix-api #226 D12): each capital table's
// total, the whole capital and the net profit.
type partners struct {
	capitalOf map[uuid.UUID]fixed.Number
	capital   fixed.Number
	netProfit fixed.Number
}

// shareOf is what a partner's table taken, the total of what they took, a payout above zero and one that came back below, shows for capitalTableID
// (UC-040): the profit is their capital × the net profit ÷ the whole capital, rounded once to the halala (D14), and what remains is what is due less
// what they took (the owner, 27 Dec 2026). Capital, profit and what they took are all in halalas, so what remains, and whether it is below zero, is
// to the halala too: taking what is due as it shows leaves nothing (the owner, 28 Dec 2026).
func (p partners) shareOf(capitalTableID uuid.UUID, taken fixed.Number) PartnerShare {
	capital := p.capitalOf[capitalTableID]
	rate := fixed.ShareOf(p.netProfit, p.capital)
	profit := rate.Of(capital)
	due := capital + profit
	return PartnerShare{CapitalTableID: capitalTableID, Capital: capital, Share: fixed.ShareOf(capital, p.capital), Rate: rate, Profit: profit, Due: due,
		Remaining: due - taken, IsOverdrawn: due-taken < 0}
}

// partnersOf is lines' partners: what is approved in each table of «رأس المال», summed in the database rather than from every entry of the project
// (redix-api #240 S2), and the project's figures.
func partnersOf(c changes.Change, lines []structure.Line, figures accounts.Figures) (partners, error) {
	var items []structure.Item
	for _, line := range lines {
		items = append(items, line.Items...)
	}
	var capitalTables []uuid.UUID
	for _, table := range structure.BuiltInItem(items, structure.Capital).Tables {
		capitalTables = append(capitalTables, table.ID)
	}
	totals, err := c.Q.ApprovedTotalsOfTables(c.Ctx, store.ApprovedTotalsOfTablesParams{Tables: db.IDList(capitalTables), Approved: ledger.Approved})
	shares := partners{capitalOf: map[uuid.UUID]fixed.Number{}, netProfit: figures.NetProfit()}
	for _, row := range totals {
		shares.capitalOf[row.TableID] = fixed.Number(row.Total)
		shares.capital += fixed.Number(row.Total)
	}
	return shares, err
}
