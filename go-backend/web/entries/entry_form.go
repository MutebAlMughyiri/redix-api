// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// entryForm is Add entry as the app's screen offers it (UC-022, redix-api #166): the tables the caller may enter into and the one chosen, the
// columns it asks in order (redix-api #193 D7), the payment methods, the accounts and the suppliers it may use, what was typed, and what the last
// save said.
type entryForm struct {
	editing   entries.Row
	scope     EntryScope
	tables    []entries.OfferedLine
	item      entries.OfferedItem
	table     entries.OfferedTable
	columns   []structure.Column
	methods   []paymentmethods.PaymentMethod
	method    uuid.UUID
	accounts  []accounts.View
	usesAny   bool
	suppliers []suppliers.View
	contract  store.Contract
	standing  contracts.Standing
	typed     url.Values
	said      shell.Said
	refused   string
	file      store.Attachment
	days      shell.Datable
}

// title is the form's title: Add entry, or the change of the entry it edits - Fix for a rejected one - as the app's screen is titled.
func (f entryForm) title() string {
	switch {
	case f.editing.ID == uuid.Nil:
		return translations.EntriesNew
	case f.editing.Status == ledger.Rejected:
		return translations.EntriesFix
	}
	return translations.EntriesEdit
}

// tab is the tab the form lives in, which draws it again as it changes: Add entry's, or Change's.
func (f entryForm) tab() string {
	if f.editing.ID == uuid.Nil {
		return "/tab/addEntry"
	}
	return "/tab/changeEntry"
}

// action is where the form is saved: a new entry, or the entry it edits.
func (f entryForm) action() string {
	if f.editing.ID == uuid.Nil {
		return "/entry"
	}
	return "/entry/" + f.editing.ID.String()
}

// asksContract says whether the chosen table is a contract's, which asks whether a payment is inside it (FR-13).
func (f entryForm) asksContract() bool { return f.table.Kind == structure.ContractTable }

// asked is the column of the form that holds what, and whether one does (redix-api #193 R15).
func (f entryForm) asked(what structure.Holds) (structure.Column, bool) {
	return structure.Held(f.columns, what)
}

// asks says whether a column of the form holds what.
func (f entryForm) asks(what structure.Holds) bool {
	_, asks := f.asked(what)
	return asks
}

// requires says whether a column of the form holds what and must be given.
func (f entryForm) requires(what structure.Holds) bool {
	column, asks := f.asked(what)
	return asks && column.IsRequired
}

// tableValue is how a table is named in the form: its item's id and its own (findings row 386).
func tableValue(itemID, tableID uuid.UUID) string { return itemID.String() + ":" + tableID.String() }

// tableLabel is a table as the app's picker names it (EntryTable.labelIn), as every list does (redix-api #193 R38), its item named as the API
// names it to p's caller (findings row 662).
func tableLabel(p shell.Page, item entries.OfferedItem, table entries.OfferedTable) string {
	return structure.TableName(table.Name, item.Name)
}

// entryFormOf is Add entry for p's caller in their project with what typed holds, the first table offered when it names none, and no table when
// it names one no longer offered, so saving is refused rather than kept in another table (findings row 682): the tables, as far
// as typed's scope keeps them, columns, methods, accounts and suppliers come from the rules the app's routes answer with. The error is the
// database's.
func (s site) entryFormOf(ctx context.Context, p shell.Page, typed url.Values) (entryForm, error) {
	read := s.Database.Queries()
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: p.Project.ID, Actor: p.Caller.UserID, Access: p.Caller.Access, Language: p.Caller.Language}
	form := entryForm{typed: typed, scope: scopeOf(typed), days: s.DatableOf(p)}
	if attachmentID, _ := uuid.Parse(typed.Get("attachment")); attachmentID != uuid.Nil {
		file, err := changes.Found(attachments.Seen(ctx, read, p.Caller.Access, p.Project.ID, attachmentID))
		if err != nil && !errors.Is(err, changes.NotFound) {
			return form, err
		}
		form.file = file
	}
	recorder, err := entries.RecorderOf(c)
	if err != nil {
		return form, err
	}
	form.tables = form.scope.within(recorder.Lines())
	form.choose(typed.Get("table"))
	if form.table.ID == uuid.Nil {
		return form, nil
	}
	if form.columns, err = recorder.AskedColumns(form.item.ID, form.table.ID); err != nil {
		return form, err
	}
	if err = form.offerPayment(ctx, read, p, typed); err != nil {
		return form, err
	}
	if form.asks(structure.Supplier) {
		supplier, _ := uuid.Parse(typed.Get("supplier"))
		form.suppliers, err = suppliers.Search(ctx, read, p.Project.ID, p.Caller, typed.Get("supplierText"), supplier)
	}
	if form.asksContract() && err == nil {
		leftOut, _ := uuid.Parse(typed.Get("entry"))
		form.contract, form.standing, err = contracts.StandingIn(ctx, read, p.Project.ID, form.table.ID, leftOut, form.request(leftOut, false).ContractPayment(form.columns))
	}
	return form, err
}

// choose picks the form's item and table: the one named, as tableValue writes it, or the first offered when none is named.
func (f *entryForm) choose(named string) {
	for _, line := range f.tables {
		for _, item := range line.Items {
			for _, table := range item.Tables {
				if (named == "" && f.table.ID == uuid.Nil) || tableValue(item.ID, table.ID) == named {
					f.item, f.table = item, table
				}
			}
		}
	}
}

// offerPayment fills what the form offers to pay with: the payment methods when it asks one, and the one chosen, the one typed or the first
// where one is required; and the accounts on the item's side the caller holds that the chosen method pays from.
func (f *entryForm) offerPayment(ctx context.Context, read *store.Queries, p shell.Page, typed url.Values) error {
	held, err := accounts.ListOf(ctx, read, p.Project.ID, p.Caller, accounts.OfferingOn(f.item.Side))
	if err != nil {
		return err
	}
	chosen := paymentmethods.PaymentMethod{}
	if f.asks(structure.PaymentMethod) {
		if f.methods, err = paymentmethods.MethodsOf(ctx, read, p.Project.ID, true); err != nil {
			return err
		}
		for _, method := range f.methods {
			if method.ID.String() == typed.Get("method") || (chosen.ID == uuid.Nil && f.requires(structure.PaymentMethod)) {
				chosen = method
			}
		}
		f.method = chosen.ID
	}
	f.usesAny = len(held) > 0
	for _, account := range held {
		if chosen.ID == uuid.Nil || slices.Contains(chosen.AccountIDs, account.ID) {
			f.accounts = append(f.accounts, account)
		}
	}
	return nil
}

// progress is how far the contract is reached with this payment, as a percent from 0 to 100, as the app's bar draws it; only a contract with a
// value draws one.
func (f entryForm) progress() string {
	reached := f.contract.Value - f.standing.RemainingAfter
	return strconv.FormatInt(min(max(int64(reached)*100/int64(f.contract.Value), 0), 100), 10)
}

// figuresFollow makes a contract payment's field draw the contract's figures again as it changes, as the app's figures follow what is typed. A
// Send pressed while they load cancels them rather than being dropped, since leaving the amount is what asks for them (findings row 534).
func (f entryForm) figuresFollow() templ.Attributes {
	if !f.asksContract() {
		return templ.Attributes{}
	}
	return templ.Attributes{"hx-get": "/entry-figures", "hx-include": "closest form", "hx-trigger": "change", "hx-target": "[id='addEntry.figures']", "hx-swap": "outerHTML",
		"hx-sync": "closest form:abort"}
}

// account is the account the form pays from, as the app's chosenAccountIn chooses it: the one typed while the form still offers it, the only one
// when it offers one and none was typed, so an entry changed by someone who cannot see its account is never moved into theirs (findings row 686),
// and none otherwise, so a person paying from two or more always picks one (redix-api #225 row 592).
func (f entryForm) account() uuid.UUID {
	for _, account := range f.accounts {
		if account.ID.String() == f.typed.Get("account") {
			return account.ID
		}
	}
	if f.typed.Get("account") == "" && len(f.accounts) == 1 {
		return f.accounts[0].ID
	}
	return uuid.Nil
}

// request is what the form's typed values ask the API to record as entryID, as the app's screen sends it (AddEntryScreen._body): its table, and
// what each column of the form holds, in the set's order; sent for approval when send is true.
func (f entryForm) request(entryID uuid.UUID, send bool) entries.Request {
	typed := f.typed
	date, _ := time.Parse(time.DateOnly, typed.Get("date"))
	amount, _ := shell.TypedIn(typed.Get("amount"))
	lastChange, _ := strconv.ParseInt(typed.Get("lastChange"), 10, 64)
	values := web.Ordered{Values: map[string]string{}}
	request := entries.Request{ID: entryID, ItemID: f.item.ID, TableID: f.table.ID, Date: moment.Date{Time: date}, Amount: amount, Submit: send,
		AccountID: f.account(), LastChange: lastChange}
	for _, column := range f.columns {
		value := typed.Get("column." + column.Key)
		switch column.Holds {
		case structure.Description:
			request.Description = typed.Get("description")
		case structure.PaymentMethod:
			request.PaymentMethodID = f.method
		case structure.Supplier:
			request.SupplierID, _ = uuid.Parse(typed.Get("supplier"))
		case structure.Agreement:
			request.IsOutsideContract = typed.Get("outside") == "true"
		case structure.File:
			request.AttachmentID = f.file.ID
		case structure.Number, structure.Money:
			values.Set(column.Key, spelling.WesternDigits(value))
		case structure.Text, structure.Date, structure.List, structure.Toggle:
			values.Set(column.Key, value)
		case structure.Movement:
			request.Movement = structure.MovementNamed(typed.Get("movement"))
		case structure.EntryDate, structure.EntryAmount, structure.Account:
		}
	}
	request.ColumnValues = values
	return request
}

// whatIsWrong is the word of what stops the form being saved that the API does not refuse itself, as the app's screen checks it (_whatIsWrong):
// an amount that is no number, or a payment method paying from none of the accounts the person may use, while they may use one (R8, redix-api
// #225 row 591); "" when nothing does. Every other check is the API's, in its order, and the browser's, as each required field says.
func (f entryForm) whatIsWrong() string {
	if typed := strings.TrimSpace(f.typed.Get("amount")); typed != "" {
		if _, isNumber := shell.TypedIn(typed); !isNumber {
			return translations.ExpensesInvalidAmount
		}
	}
	if f.usesAny && len(f.accounts) == 0 {
		return translations.ExpensesAccountNotOffered
	}
	return ""
}

// valuesOf is an entry's request as the form's fields hold it, its last change among them, which the form sends back (entries.Change).
func valuesOf(saved entries.Request) url.Values {
	values := url.Values{"lastChange": {strconv.FormatInt(saved.LastChange, 10)}, "table": {tableValue(saved.ItemID, saved.TableID)}, "description": {saved.Description},
		"date": {saved.Date.Format(time.DateOnly)}, "amount": {saved.Amount.Plain()}, "movement": {saved.Movement.Name()}, "method": {saved.PaymentMethodID.String()}, "account": {saved.AccountID.String()},
		"supplier": {saved.SupplierID.String()}, "outside": {strconv.FormatBool(saved.IsOutsideContract)}}
	for _, key := range saved.ColumnValues.Keys {
		values.Set("column."+key, saved.ColumnValues.Values[key])
	}
	return values
}
