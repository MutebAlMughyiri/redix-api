// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Update the actual balances: each account's counted balance against what it should hold (UC-040, redix-api #148).

// count is Update the actual balances as typed: the last count, each account's balance as typed - as last counted when nothing was typed -,
// and why it could not be kept.
type count struct {
	latest  accounts.Reconciliation
	typed   map[uuid.UUID]string
	refusal string
}

// countOf is the count query holds over the project's last one, as the app's screen fills its fields from it. The error is the database's.
func (s site) countOf(r *http.Request, p page, query url.Values) (count, error) {
	latest, err := accounts.LatestOf(r.Context(), s.Database.Queries(), p.project.ID)
	if err != nil {
		return count{}, err
	}
	shown := count{latest: latest, typed: map[uuid.UUID]string{}}
	for _, balance := range latest.Balances {
		key := "balance." + balance.AccountID.String()
		switch {
		case query.Has(key):
			shown.typed[balance.AccountID] = query.Get(key)
		case balance.WasChecked:
			shown.typed[balance.AccountID] = balance.ActualBalance.Plain()
		}
	}
	return shown, nil
}

// counted is each account typed at its figure; what is no number counts as left out.
func (c count) counted() map[uuid.UUID]fixed.Number {
	counted := map[uuid.UUID]fixed.Number{}
	for accountID, text := range c.typed {
		if typed, isNumber := typedIn(text); isNumber {
			counted[accountID] = typed
		}
	}
	return counted
}

// total is the count as typed, worked out as a kept count is (accounts.Reconciliation.CountedTotal): every account not typed at its books balance.
func (c count) total() fixed.Number { return c.latest.CountedTotal(c.counted()) }

// difference is the count as typed less the surplus the books make, from the API's one owner of it (findings row 605).
func (c count) difference() fixed.Number { return c.latest.DifferenceOf(c.counted()) }

// countTab is Update the actual balances in its tab (FR-24, redix-api #168), for whoever may update them.
func (s site) countTab(r *http.Request, p page) (templ.Component, error) {
	if reason := p.wholeRefusal(access.ReconcileAccounts); reason != "" {
		return refusedTab(p, reason), nil
	}
	shown, err := s.countOf(r, p, r.URL.Query())
	return countPage(p, shown), err
}

// countFigures is the count's total and difference as typed, drawn again as a balance changes.
func (s site) countFigures(w http.ResponseWriter, r *http.Request, p page) {
	if !p.inProject() || p.wholeRefusal(access.ReconcileAccounts) != "" {
		http.NotFound(w, r)
		return
	}
	shown, err := s.countOf(r, p, r.URL.Query())
	if err != nil {
		failed(w, r, err)
		return
	}
	draw(w, r, http.StatusOK, countFiguresOf(p, shown))
}

// keepCount keeps the balances typed as one check, through the rule the app's route runs (accounts.Enter, FR-24): the count's tab closes and
// Accounts comes to the front with the new figures; a balance left empty or refused, the page again says why in the app's words. 403 for
// whoever may not update them.
func (s site) keepCount(w http.ResponseWriter, r *http.Request, p page) {
	if p.wholeRefusal(access.ReconcileAccounts) != "" {
		s.forbidden(w, r, p, access.ReconcileAccounts)
		return
	}
	shown, err := s.countOf(r, p, r.PostForm)
	if err != nil {
		failed(w, r, err)
		return
	}
	var balances []accounts.Actual
	for _, balance := range shown.latest.Balances {
		text := strings.TrimSpace(shown.typed[balance.AccountID])
		if text == "" {
			continue
		}
		typed, isNumber := typedIn(text)
		if !isNumber {
			shown.refusal = translations.ReconciliationsInvalidAmount
			draw(w, r, http.StatusOK, countPage(p, shown))
			return
		}
		balances = append(balances, accounts.Actual{AccountID: balance.AccountID, ActualBalance: typed})
	}
	err = s.change(r, p, func(c changes.Change) error { return accounts.Enter(c, balances) })
	if shown.refusal, err = refusalOf("reconciliations", err); err != nil {
		failed(w, r, err)
		return
	}
	if shown.refusal != "" {
		draw(w, r, http.StatusOK, countPage(p, shown))
		return
	}
	s.turnFrom(w, r, p, func(v view) view { return v.closing("reconcile").opening("accounts") }, said{})
}
