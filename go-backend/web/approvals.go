// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// approvalFilter is one of Approvals' filters, as the app's: its name, its word, and the kind of entry it keeps, every kind for "".
type approvalFilter struct{ name, word, kind string }

// approvalFilters are Approvals' filters, in the app's order: everything, purchases, contractor payments.
var approvalFilters = []approvalFilter{{"all", translations.ApprovalsAll, ""}, {"purchases", translations.ApprovalsPurchases, ledger.Purchase.Name()},
	{"contractorPayments", translations.ApprovalsContractorPayments, ledger.ContractorPayment.Name()}}

// kindFilter is Approvals' kind filter as the approved design draws it (redix-api #183): everything, purchases and contractor payments, each
// with how many wait, as entries.PendingCounted counts them for the app too (redix-api #235 D7), the one chosen.
func (a approvals) kindFilter(p page) filter {
	kinds := filter{id: "approvals.filterChoice", label: translations.EntriesKind}
	for _, kind := range approvalFilters {
		kinds.choices = append(kinds.choices, filterChoice{id: "approvals." + kind.name, name: "filter", value: kind.name,
			word: parts(p.words.Of(kind.word), strconv.Itoa(a.counted[kind.name])), chosen: kind == a.filter})
	}
	return kinds
}

// approvalKindFilter is the approval history's kind filter as the approved design draws it (redix-api #183): everything, purchases and
// contractor payments, the one query holds chosen.
func approvalKindFilter(p page, shown history) filter {
	kinds := filter{id: "approvalHistory.kindChoice", label: translations.EntriesKind, choices: []filterChoice{{id: "approvalHistory.all", name: "kind", word: p.words.Of(translations.HistoryAll),
		chosen: shown.query.Get("kind") == ""}}}
	for _, kind := range approvalFilters[1:] {
		kinds.choices = append(kinds.choices, filterChoice{id: "approvalHistory.kind." + kind.kind, name: "kind", value: kind.kind, word: p.words.Of(kind.word),
			chosen: shown.query.Get("kind") == kind.kind})
	}
	return kinds
}

// approvals holds what Approvals shows: the filter and the search chosen, how many wait that each filter keeps, and the page of what the filter
// and the search keep that is drawn, oldest first, with the mark that asks the next (redix-api #235).
type approvals struct {
	filter  approvalFilter
	text    string
	counted map[string]int
	page    []entries.Pending
	next    nextMark
}

// approvalsOf is Approvals for p's caller with what query chose, and the page it asks, through the rules the app's routes answer
// (entries.PendingOf, entries.PendingKept, entries.PendingCounted). The error is errListChanged, or the database's.
func (s site) approvalsOf(ctx context.Context, p page, query url.Values) (approvals, error) {
	waiting, err := entries.PendingOf(ctx, s.Database.Queries(), p.project.ID, p.caller)
	if err != nil {
		return approvals{}, err
	}
	shown := approvals{filter: approvalFilters[0], text: strings.TrimSpace(query.Get("text")), counted: entries.PendingCounted(waiting)}
	for _, filter := range approvalFilters {
		if filter.name == query.Get("filter") {
			shown.filter = filter
		}
	}
	shown.page, shown.next, err = pageIn(p.caller.Paging, entries.PendingKept(waiting, query), "approvals", query)
	return shown, err
}

// approvalsTab is Approvals in its tab (UC-032, redix-api #167): what waits, filtered and searched as the app's, each a row that opens in the
// details panel, with a tick for Approve selected.
func (s site) approvalsTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.approvalsOf(r.Context(), p, r.URL.Query())
	return approvalsList(p, shown), err
}

// approvalsNext is Approvals' page after the entry the request's before names, with the filter chosen and the search typed (redix-api #235
// R5).
func (s site) approvalsNext(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.approvalsOf(r.Context(), p, r.URL.Query())
	return templ.Join(approvalRows(p, shown.page), nextPageMark(shown.next, true)), err
}

// approveSelected approves the entries ticked, entryIds as the app's route names them, each on its own, through the rule that route runs
// (entries.ApproveEach, FR-19, AC-19.2), in one change: Approvals again, without those approved; one that could not be is no longer waiting
// or not the caller's to see, so Approvals does not list it either. 403 without ApproveEntries, as the route's gate refuses it; a finished
// project approves nothing (AC-04.1).
func (s site) approveSelected(w http.ResponseWriter, r *http.Request, p page) {
	if p.refusal(access.ApproveEntries) != "" {
		s.forbidden(w, r, p, access.ApproveEntries)
		return
	}
	var ticked []uuid.UUID
	for _, value := range r.PostForm["entryIds"] {
		if id, err := uuid.Parse(value); err == nil {
			ticked = append(ticked, id)
		}
	}
	err := s.change(r, p, func(c changes.Change) error {
		_, _, err := entries.ApproveEach(c, p.caller, ticked)
		return err
	})
	if err != nil {
		failed(w, r, err)
		return
	}
	shown, err := s.approvalsOf(r.Context(), p, r.PostForm)
	if err != nil {
		failed(w, r, err)
		return
	}
	draw(w, r, http.StatusOK, approvalsList(p, shown))
}

// rejectionReason is the reason a rejection gives: what was typed, or the quick reason chosen when nothing was (the app's ReasonSheet).
func rejectionReason(r *http.Request) string {
	if typed := strings.TrimSpace(r.PostFormValue("reason")); typed != "" {
		return typed
	}
	return r.PostFormValue("quick")
}

// approvalHistoryTab is the approval history in its tab (the owner, 12 Nov 2026; redix-api #167): what was approved and rejected, by whom and
// when, newest first, searched and narrowed by kind and person as the app's.
func (s site) approvalHistoryTab(r *http.Request, p page) (templ.Component, error) {
	history, err := s.approvalHistoryOf(r.Context(), p, r.URL.Query())
	return approvalHistoryPage(p, history), err
}
