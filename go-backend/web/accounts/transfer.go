// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts

import (
	"cmp"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations/wordkey"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// Transfer: moving money between two of the project's accounts (UC-040, redix-api #148).

// transferRefusal is why p's caller may not move money between shown's accounts, as the app's Transfer button says it: TransferMoney's
// refusal first, a finished project among them, then two active accounts at least (findings row 598); "" when they may.
func transferRefusal(p shell.Page, shown accountsShown) string {
	if refusal := p.Refusal(access.TransferMoney); refusal != "" || len(shown.active()) > 1 {
		return refusal
	}
	return p.Words.Of(wordkey.TransfersNeedsTwoAccounts)
}

// transferTyped is Transfer's form as typed: the transfer's id, made when the form is first drawn so a second press lands once (findings row
// 685), from and to, the amount, the date and the notes.
type transferTyped struct {
	id, from, to        uuid.UUID
	amount, date, notes string
	days                shell.Datable
}

// transferTypedOf is the form query holds, a new transfer's id when it names none, from the first active account when it names none, dated today
// in the project's zone when it has no date.
func (s site) transferTypedOf(p shell.Page, shown accountsShown, query url.Values) transferTyped {
	id, _ := uuid.Parse(query.Get("id"))
	from, _ := uuid.Parse(query.Get("from"))
	to, _ := uuid.Parse(query.Get("to"))
	typed := transferTyped{id: cmp.Or(id, uuid.Must(uuid.NewV7())), from: from, to: to, amount: query.Get("amount"), date: query.Get("date"), notes: query.Get("notes"), days: s.DatableOf(p)}
	if _, found := shown.accountOf(typed.from); !found && len(shown.active()) > 0 {
		typed.from = shown.active()[0].ID
	}
	if typed.date == "" {
		typed.date = s.Today(p)
	}
	return typed
}

// transferDetails is Transfer in the details panel, drawn again with what was typed when the account it moves from changes (FR-23); 404 for
// whoever may not transfer.
func (s site) transferDetails(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shown, err := s.accountsOf(r.Context(), p)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if !p.InProject() || transferRefusal(p, shown) != "" {
		http.NotFound(w, r)
		return
	}
	shell.Draw(w, r, http.StatusOK, transferForm(p, shown, s.transferTypedOf(p, shown, r.URL.Query()), ""))
}

// transfer moves the amount the form names, through the rule the app's route runs (accounts.Transfer, FR-23), in one change: the panel closes
// and Accounts beside it shows the balances after; refused, the form again says why in the app's words, a finished project among them
// (AC-04.1). 403 without TransferMoney, as the route's gate refuses it.
func (s site) transfer(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.May(access.TransferMoney) {
		s.Forbidden(w, r, p, access.TransferMoney)
		return
	}
	id, _ := uuid.Parse(r.PostFormValue("id"))
	from, _ := uuid.Parse(r.PostFormValue("from"))
	to, _ := uuid.Parse(r.PostFormValue("to"))
	amount, _ := shell.TypedIn(r.PostFormValue("amount"))
	date, _ := time.Parse(time.DateOnly, r.PostFormValue("date"))
	request := accounts.TransferRequest{ID: id, FromAccountID: from, ToAccountID: to, Amount: amount, Date: moment.Date{Time: date}, Notes: r.PostFormValue("notes")}
	refusal, err := shell.RefusalOf("transfers", s.Change(r, p, func(c changes.Change) error { return accounts.Transfer(c, request) }))
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shown, err := s.accountsOf(r.Context(), p)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if refusal != "" {
		shell.Draw(w, r, http.StatusOK, transferForm(p, shown, s.transferTypedOf(p, shown, r.PostForm), refusal))
		return
	}
	shell.Draw(w, r, http.StatusOK, shell.ContentBeside(p, "accounts", accountsList(p, shown)))
}
