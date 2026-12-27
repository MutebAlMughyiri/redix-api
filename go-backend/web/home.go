// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// homeTab is the home of p's project (UC-049, redix-api #165): its summary and the custody p's caller holds; open draws the project list while
// they choose a project. Every figure comes from the owner the app's routes call. The error is the database's.
func (s site) homeTab(r *http.Request, p page) (templ.Component, error) {
	read, projectID := s.Database.Queries(), p.project.ID
	summary, err := reports.SummaryOf(r.Context(), read, projectID, p.caller)
	listed, accountsErr := accounts.ListOf(r.Context(), read, projectID, p.caller, accounts.EveryAccount)
	if err := errors.Join(err, accountsErr); err != nil {
		return nil, err
	}
	var custody []accounts.View
	for _, account := range listed {
		if account.IsMine && account.IsActive {
			custody = append(custody, account)
		}
	}
	return home(p, summary, custody), nil
}

// entryButton is an «إضافة قيد»: the Add entry it opens, or why it stands gray.
type entryButton struct{ address, refusal string }

// newEntry is the home's Add entry and Entries' New entry: Add entry on its first table, or gray, the project finished, or p's caller holding
// neither RecordEntries, RecordRevenue nor RecordPartnersEquity (redix-api #208 D16, #226 D9).
func (p page) newEntry() entryButton {
	if p.finished() {
		return entryButton{refusal: p.words.Of("projects.projectFinished")}
	}
	return entryButton{address: "/tab/addEntry", refusal: p.tabRefusal("addEntry")}
}

// addEntryOn is a report page's «إضافة قيد», at its top (redix-api #228): Add entry on the first table entries.Offered gives c's caller that
// holds counts as the page's, in the report's order, the list whole; or gray, the project finished, the permission of the page's side lacking, or
// every table of the page stopped. The error is the database's.
func (p page) addEntryOn(c changes.Change, side structure.Side, holds func(item entries.OfferedItem, table entries.OfferedTable) bool) (entryButton, error) {
	if p.finished() {
		return entryButton{refusal: p.words.Of("projects.projectFinished")}, nil
	}
	lines, err := entries.Offered(c)
	for _, line := range lines {
		for _, item := range line.Items {
			for _, table := range item.Tables {
				if holds(item, table) {
					return entryButton{address: "/tab/addEntry?" + url.Values{"table": {tableValue(item.ID, table.ID)}}.Encode()}, err
				}
			}
		}
	}
	return entryButton{refusal: cmp.Or(p.lacking(entries.RecordedOn(side)), p.words.Of("categories.disabled"))}, err
}

// waitsForMe says whether the summary shows what waits for p's caller's approval: something waits, and they may approve it, as the app's
// summary card shows it.
func (p page) waitsForMe(summary reports.Summary) bool {
	return summary.Waiting.Count() > 0 && p.may(access.SeeApprovals)
}
