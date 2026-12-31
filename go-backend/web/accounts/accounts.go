// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// accountGroup is a type of account as Accounts groups them, its name and its word the type's own, with the word of its group.
type accountGroup struct {
	accounts.AccountType
	heading string
}

// accountGroups are the types of account in the order the app groups them, each at its type: banks, then cash custodies.
var accountGroups = [...]accountGroup{accounts.Bank: {accounts.Bank, translations.AccountsBanks}, accounts.CashCustody: {accounts.CashCustody, translations.AccountsCustodies}}

// groupOf is the group of account's type.
func groupOf(account accounts.View) accountGroup { return accountGroups[account.Type] }

// accountsShown is what Accounts shows: the project's accounts as the caller sees them, and the last count of their actual balances.
type accountsShown struct {
	accounts []accounts.View
	latest   accounts.Reconciliation
	location *time.Location
}

// in is the accounts of group, in the order the API lists them.
func (a accountsShown) in(group accountGroup) []accounts.View {
	var kept []accounts.View
	for _, account := range a.accounts {
		if account.Type == group.AccountType {
			kept = append(kept, account)
		}
	}
	return kept
}

// details is account's line as the app's row says it: an active one's type, custodian and what the last count found in it; a disabled one says
// so beside that count.
func (a accountsShown) details(p shell.Page, account accounts.View) string {
	counted := ""
	for _, balance := range a.latest.Balances {
		if balance.AccountID == account.ID && balance.WasChecked {
			counted = p.Words.Of(translations.AccountsCounted, shell.Money(balance.ActualBalance))
		}
	}
	if !account.IsActive {
		return shell.PartsLine(p.Words.Of(translations.AccountsDisabled), counted)
	}
	return shell.PartsLine(p.Words.Of(groupOf(account).Word()), account.CustodianName, counted)
}

// accountsOf is Accounts for p's caller, through the rules the app's routes answer (accounts.ListOf, accounts.LatestOf). The error is the
// database's.
func (s site) accountsOf(ctx context.Context, p shell.Page) (accountsShown, error) {
	read := s.Database.Queries()
	listed, err := accounts.ListOf(ctx, read, p.Project.ID, p.Caller, accounts.EveryAccount)
	latest, latestErr := accounts.LatestOf(ctx, read, p.Project.ID)
	return accountsShown{accounts: listed, latest: latest, location: p.Location()}, errors.Join(err, latestErr)
}

// accountsTab is Accounts in its tab (UC-015, redix-api #168): the last count's figures, then the accounts, banks first, each opening in the
// details panel.
func (s site) accountsTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.accountsOf(r.Context(), p)
	return accountsList(p, shown), err
}

// accountOf is the account accountID among shown, and whether it is one.
func (a accountsShown) accountOf(accountID uuid.UUID) (accounts.View, bool) {
	for _, account := range a.accounts {
		if account.ID == accountID {
			return account, true
		}
	}
	return accounts.View{}, false
}

// accountDetails is an account in the details panel: its type, custodian, balance and last count, with Disable or Enable and Delete, each gray
// without its permission (redix-api #208 R1), Delete asked first and gray with its reason for an account in use (#168). 404 for one not in the
// list.
func (s site) accountDetails(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shown, err := s.accountsOf(r.Context(), p)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	accountID, _ := uuid.Parse(r.PathValue("id"))
	account, found := shown.accountOf(accountID)
	if !found || !p.InProject() {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("asking") == "edit" && p.Refusal(access.EditAccounts) == "" {
		s.accountFormOf(w, r, p, account, accountTyped{name: account.Name, kind: account.Type.Name(), custodian: custodianOf(account)}, "")
		return
	}
	shell.Draw(w, r, http.StatusOK, accountPanel(p, shown, account, shell.Said{Asking: r.URL.Query().Get("asking")}))
}

// panelAction is one of an account's actions in the details panel, on a route of its own: the rule the app's route runs, the permission its
// gate asks, and what the panel says once it is done (findings row 776).
type panelAction struct {
	path   string
	needs  access.Permission
	act    func(c changes.Change, accountID uuid.UUID) error
	notice string
}

// panelActions are an account's actions in the details panel.
var panelActions = []panelAction{
	{"disable", access.DisableAccounts, func(c changes.Change, accountID uuid.UUID) error { return accounts.Activate(c, accountID, false) }, ""},
	{"enable", access.DisableAccounts, func(c changes.Change, accountID uuid.UUID) error { return accounts.Activate(c, accountID, true) }, ""},
	{"delete", access.DeleteAccounts, accounts.Delete, translations.AccountsDeleted},
}

// accountAction disables, enables or deletes the account the path names, through the rule the app's route runs, behind its gate - 403 without
// the action's permission - in one change: the panel again saying what it did or why not, the account's row beside it; a deleted account leaves the
// list. A finished project changes nothing (AC-04.1).
func (s site) accountAction(action panelAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !p.InProject() {
			http.NotFound(w, r)
			return
		}
		if !p.May(action.needs) {
			s.Forbidden(w, r, p, action.needs)
			return
		}
		accountID, _ := uuid.Parse(r.PathValue("id"))
		shown := shell.Said{}
		err := s.Change(r, p, func(c changes.Change) error { return action.act(c, accountID) })
		var refused changes.Refusal
		if errors.As(err, &refused) && refused.Status == http.StatusNotFound {
			http.NotFound(w, r)
			return
		}
		if shown.Refusal, err = shell.RefusalOf("accounts", err); err != nil {
			shell.Failed(w, r, err)
			return
		}
		if shown.Refusal == "" {
			shown.Notice = action.notice
		}
		listed, err := s.accountsOf(r.Context(), p)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		account, found := listed.accountOf(accountID)
		if !found {
			shell.Draw(w, r, http.StatusOK, accountGone(p, accountID, shown))
			return
		}
		shell.Draw(w, r, http.StatusOK, accountPanel(p, listed, account, shown), accountBeside(p, listed, account))
	}
}

// accountAsked is the account the route's id names, or an empty one when the route adds one; false when the id names none of those shown.
func (s accountsShown) accountAsked(r *http.Request) (accounts.View, bool) {
	if r.PathValue("id") == "" {
		return accounts.View{}, true
	}
	accountID, _ := uuid.Parse(r.PathValue("id"))
	return s.accountOf(accountID)
}

// changeAccount edits the account as typed, or adds it when editing is none, and answers its id and the refusal of a change the accounts
// refuse.
func (s site) changeAccount(r *http.Request, p shell.Page, editing accounts.View, typed accountTyped) (uuid.UUID, string, error) {
	accountID := editing.ID
	err := s.Change(r, p, func(c changes.Change) error {
		if editing.ID != uuid.Nil {
			return accounts.Edit(c, editing.ID, typed.name, typed.custodian)
		}
		var err error
		accountID, err = accounts.Add(c, typed.name, accountTypeOf(typed.kind), typed.custodian)
		return err
	})
	refusal, err := shell.RefusalOf("accounts", err)
	return accountID, refusal, err
}

// accountTyped is New account's or Edit's form as typed: the name, the type - bank or cashCustody, chosen only for a new one - and who holds it.
type accountTyped struct {
	name, kind string
	custodian  uuid.UUID
}

// accountTypedOf is the form r posted.
func accountTypedOf(r *http.Request) accountTyped {
	custodian, _ := uuid.Parse(r.PostFormValue("custodian"))
	return accountTyped{name: r.PostFormValue("name"), kind: r.PostFormValue("type"), custodian: custodian}
}

// accountTypeOf is the type a form names, read by its name as the API reads it; a bank, the type's zero, for a name no type has.
func accountTypeOf(kind string) accounts.AccountType {
	read, _ := accounts.TypeNamed(kind)
	return read
}

// custodianOf is who holds account, none for a bank.
func custodianOf(account accounts.View) uuid.UUID {
	custodian, _ := uuid.Parse(account.CustodianID)
	return custodian
}

// accountFormOf answers the details panel with New account's form - or Edit's, for editing - as typed, with the project's members to hand it to
// and why it could not be kept.
func (s site) accountFormOf(w http.ResponseWriter, r *http.Request, p shell.Page, editing accounts.View, typed accountTyped, refusal string) {
	members, err := s.Database.Queries().Members(r.Context(), p.Project.ID)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, accountForm(p, editing, typed, members, refusal))
}

// newAccountForm is New account in the details panel, for whoever adds accounts (UC-015, redix-api #168, #208 R3).
func (s site) newAccountForm(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() || p.Refusal(access.AddAccounts) != "" {
		http.NotFound(w, r)
		return
	}
	s.accountFormOf(w, r, p, accounts.View{}, accountTyped{kind: "bank"}, "")
}

// keepAccount keeps the form posted: a new account through accounts.Add, or the account the path names through accounts.Edit - the rules the
// app's routes run - in one change. Kept, the panel shows the account and the list beside it holds it; refused, the form again says why in the
// app's words. 403 without AddAccounts for a new one or EditAccounts for one kept; a finished project keeps nothing (AC-04.1).
func (s site) keepAccount(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	shown, err := s.accountsOf(r.Context(), p)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	typed := accountTypedOf(r)
	editing, found := shown.accountAsked(r)
	if !found {
		http.NotFound(w, r)
		return
	}
	needs := access.AddAccounts
	if editing.ID != uuid.Nil {
		needs = access.EditAccounts
	}
	if !p.May(needs) {
		s.Forbidden(w, r, p, needs)
		return
	}
	accountID, refusal, err := s.changeAccount(r, p, editing, typed)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if refusal != "" {
		s.accountFormOf(w, r, p, editing, typed, refusal)
		return
	}
	if shown, err = s.accountsOf(r.Context(), p); err != nil {
		shell.Failed(w, r, err)
		return
	}
	account, _ := shown.accountOf(accountID)
	shell.Draw(w, r, http.StatusOK, accountPanel(p, shown, account, shell.Said{}), shell.ContentBeside(p, "accounts", accountsList(p, shown)))
}

// active is the accounts money may move between: the active ones.
func (a accountsShown) active() []accounts.View {
	var kept []accounts.View
	for _, account := range a.accounts {
		if account.IsActive {
			kept = append(kept, account)
		}
	}
	return kept
}
