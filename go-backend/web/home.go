// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"errors"
	"net/http"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
)

// homeTab is the home of p's project (UC-049, redix-api #165): its summary and the custody p's caller holds; open draws the project list while
// they choose a project. Every figure comes from the owner the app's routes call. The error is the database's.
func (s site) homeTab(r *http.Request, p page) (templ.Component, error) {
	read, projectID := s.Database.Queries(), p.project.ID
	summary, err := reports.SummaryOf(r.Context(), read, projectID, p.caller.Access)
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

// addEntryRefusal is why p's caller may not record an entry here now, "" while they may: the project finished, or holding neither
// RecordEntries, RecordRevenue nor RecordPartnersEquity (redix-api #208 D16, #226 D9); the home's Add entry and Entries' New entry both ask it.
func (p page) addEntryRefusal() string {
	if p.finished() {
		return p.words.Of("projects.projectFinished")
	}
	return p.tabRefusal("addEntry")
}

// waitsForMe says whether the summary shows what waits for p's caller's approval: something waits, and they may approve it, as the app's
// summary card shows it.
func (p page) waitsForMe(summary reports.Summary) bool {
	return summary.Waiting.Count() > 0 && p.may(access.SeeApprovals)
}
