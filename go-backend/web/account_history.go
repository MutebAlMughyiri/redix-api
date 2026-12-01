// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"

	"github.com/a-h/templ"
)

// Account history: every movement of an account, a page at a time (redix-app #89, redix-api #148).

// accountHistoryTab is the account history in its tab (redix-app #89, redix-api #168): accounts added, changed, disabled, enabled or deleted, a
// custodian handed on, transfers, approved entries and checks, newest first, searched and narrowed by account and person as the app's.
func (s site) accountHistoryTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.accountHistoryOf(r.Context(), p, r.URL.Query())
	if err != nil {
		return nil, err
	}
	listed, err := s.accountsOf(r.Context(), p)
	return accountHistoryPage(p, shown, listed), err
}

// accountHistoryMore is the next page of the account history, added after the last line.
func (s site) accountHistoryMore(w http.ResponseWriter, r *http.Request) {
	s.historyMore(w, r, "accountHistory", s.accountHistoryOf)
}
