// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package home

import (
	"errors"
	"net/http"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// homeTab is the home of p's project (UC-049, redix-api #165): its summary and the custody p's caller holds; open draws the project list while
// they choose a project. Every figure comes from the owner the app's routes call. The error is the database's.
func (s site) homeTab(r *http.Request, p shell.Page) (templ.Component, error) {
	read, projectID := s.Database.Queries(), p.Project.ID
	summary, err := reports.SummaryOf(r.Context(), read, projectID, p.Caller)
	listed, accountsErr := accounts.ListOf(r.Context(), read, projectID, p.Caller, accounts.EveryAccount)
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

// waitsForMe says whether the summary shows what waits for p's caller's approval: something waits, and they may approve it, as the app's
// summary card shows it.
func waitsForMe(p shell.Page, summary reports.Summary) bool {
	return summary.Waiting.Count() > 0 && p.May(access.SeeApprovals)
}
