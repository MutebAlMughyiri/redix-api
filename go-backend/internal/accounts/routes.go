// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Routes keeps a project's accounts.
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the accounts: reading them for whoever reads the project (BR-31), changing them for whoever holds ManageSettings, and moving money
// and checking it for whoever holds MoveMoney, in a project not finished (AC-04.1).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	const project = "/projects/{projectId:guid}"
	keeps := func(handler access.Handler) http.HandlerFunc { return gate.Changes(access.ManageSettings, handler) }
	// Lists the project's accounts, banks first, then in the order they were added.
	router.Handle("GET", project+"/accounts", gate.Needs(access.ReadProject, s.list(EveryAccount)))
	// Lists the active accounts an expense may be paid from, banks first.
	router.Handle("GET", project+"/accounts/offered", gate.Needs(access.ReadProject, s.list(ForExpense)))
	// Adds an account to the project; it holds nothing until an entry or a transfer moves money into it.
	router.Handle("POST", project+"/accounts", keeps(s.add))
	// Changes an account's name and who holds it; its type never changes.
	router.Handle("PUT", project+"/accounts/{accountId:guid}", keeps(s.edit))
	// Disables an account: it leaves entry and every choice of account, and stays in the reports.
	router.Handle("POST", project+"/accounts/{accountId:guid}/disable", keeps(s.activate(false)))
	// Enables a disabled account again.
	router.Handle("POST", project+"/accounts/{accountId:guid}/enable", keeps(s.activate(true)))
	// Deletes an account nothing names; one an entry, a check or a transfer names is refused, and can be disabled instead.
	router.Handle("DELETE", project+"/accounts/{accountId:guid}", keeps(s.delete))
	// Moves an amount from one account of the project to another, counted at once in both balances.
	router.Handle("POST", project+"/transfers", gate.Changes(access.MoveMoney, s.transfer))
	// Reads the project's latest reconciliation: the surplus, the latest balances and their difference.
	router.Handle("GET", project+"/reconciliations/latest", gate.Needs(access.ReadProject, s.latest))
	// Records a reconciliation, and answers each account's balance as typed against the books.
	router.Handle("POST", project+"/reconciliations", gate.Changes(access.MoveMoney, access.Whole(s.enter)))
}

// list is the project's accounts, banks first and then in the order they were added (AC-22.1): every one, or those an expense may be paid from
// (Offered).
func (s Routes) list(offering Offering) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, offering)
		if err != nil {
			problem.Status(w, r, http.StatusInternalServerError)
			return
		}
		web.JSON(w, r, http.StatusOK, views)
	}
}

// addAccountRequest is the body POST /projects/{projectId}/accounts (UC-015) reads.
type addAccountRequest struct {
	Name        string      `json:"name"`
	Type        AccountType `json:"type"`
	CustodianID uuid.UUID   `json:"custodianId,omitzero"`
}

// add adds an account, which holds nothing until an entry or a transfer moves money into it; its custodian is recorded under its line, as .NET
// recorded it.
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request addAccountRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		_, err := Add(c, request.Name, request.Type, request.CustodianID)
		return err
	})
}

// editAccountRequest is the body PUT /projects/{projectId}/accounts/{accountId} reads (UC-015).
type editAccountRequest struct {
	Name        string    `json:"name"`
	CustodianID uuid.UUID `json:"custodianId,omitzero"`
}

// edit changes an account's name and who holds it; its type never changes. It answers as add does; each change is in History as .NET's
// AddHistoryOfChanges wrote it, the custodian's under an update whatever became of its row.
func (s Routes) edit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request editAccountRequest
	if !web.Read(w, r, &request) {
		return
	}
	accountID := web.ID(r, "accountId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Edit(c, accountID, request.Name, request.CustodianID) })
}

// activate disables an account, so it leaves entry and every account picker and stays in the reports (BR-15), or brings it back. Its line is
// written even when nothing changed, as .NET wrote it, since the account history shows it.
func (s Routes) activate(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		accountID := web.ID(r, "accountId")
		s.writer.Done(w, r, caller, func(c changes.Change) error { return Activate(c, accountID, active) })
	}
}

// delete deletes an account nothing names: accountInUse (409) for one an entry in any status, a check or a transfer names, which is disabled
// instead (BR-15). Its history stays.
func (s Routes) delete(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	accountID := web.ID(r, "accountId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Delete(c, accountID) })
}

// transfer moves an amount from one account of the project to another (FR-23), which counts at once in both balances: unknownAccount for an
// account not in the project, then sameAccount, accountDisabled, invalidAmount for none or more than two decimals, invalidNotes past 1,000
// characters, insufficientBalance for more than the first account holds (400).
func (s Routes) transfer(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request TransferRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Transfer(c, request) })
}

// latest is the project's latest reconciliation: the surplus, the latest balances and their difference (UC-040).
func (s Routes) latest(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	view, err := LatestOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), nil)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, view)
}

// reconciliationRequest is the body POST /projects/{projectId}/reconciliations reads (UC-040).
type reconciliationRequest struct {
	Balances []Actual `json:"balances" refuse:"invalidAmount"`
}

// enter keeps a check as Enter does, and answers the accounts against the books, each balance as it was typed.
func (s Routes) enter(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reconciliationRequest
	if !web.Read(w, r, &request) {
		return
	}
	entered := s.writer.Write(w, r, caller, func(c changes.Change) error { return Enter(c, request.Balances) })
	if !entered {
		return
	}
	typed := map[uuid.UUID]fixed.Total{}
	for _, row := range request.Balances {
		typed[row.AccountID] = row.ActualBalance.Total()
	}
	view, err := LatestOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), typed)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, view)
}
