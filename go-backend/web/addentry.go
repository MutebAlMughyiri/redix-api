// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// entryForm is Add entry as the app's screen offers it (UC-022, redix-api #166): the tables the caller may enter into and the one chosen, the
// columns it asks in order (redix-api #193 D7), the payment methods, the accounts and the suppliers it may use, what was typed, and what the last
// save said.
type entryForm struct {
	editing   entries.Row
	scope     entryScope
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
	said      said
	refused   string
	file      store.Attachment
	days      datable
}

// title is the form's title: Add entry, or the change of the entry it edits - Fix for a rejected one - as the app's screen is titled.
func (f entryForm) title() string {
	switch {
	case f.editing.ID == uuid.Nil:
		return "entries.new"
	case f.editing.Status == ledger.Rejected:
		return "entries.fix"
	}
	return "entries.edit"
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

// entryScope is the tables a report page's «إضافة قيد» keeps Add entry to (redix-api #228, the owner 28 Dec 2026): its side's, but a built-in
// item's, which its own page keeps (#229 G14); its item's; or the one table it shows, carried in the query and the form as scope.side, scope.item and scope.table. A scope naming none keeps every table, as
// the home's and Entries' Add entry does.
type entryScope struct {
	side        string
	item, table uuid.UUID
}

// scopeOf is the scope typed carries.
func scopeOf(typed url.Values) entryScope {
	item, _ := uuid.Parse(typed.Get("scope.item"))
	table, _ := uuid.Parse(typed.Get("scope.table"))
	return entryScope{side: typed.Get("scope.side"), item: item, table: table}
}

// holds says whether the scope keeps the table of item: an item's scope that item's, the one table it names or any; a side's the side's items
// but the built-in ones.
func (s entryScope) holds(item entries.OfferedItem, table entries.OfferedTable) bool {
	if s.item != uuid.Nil {
		return s.item == item.ID && (s.table == uuid.Nil || s.table == table.ID)
	}
	return s.side == "" || (s.side == item.Side.Name() && item.BuiltIn == structure.NotBuiltIn)
}

// within is lines holding only the tables the scope keeps, an item or a line left with none taken out.
func (s entryScope) within(lines []entries.OfferedLine) []entries.OfferedLine {
	var kept []entries.OfferedLine
	for _, line := range lines {
		var items []entries.OfferedItem
		for _, item := range line.Items {
			item.Tables = slices.DeleteFunc(slices.Clone(item.Tables), func(table entries.OfferedTable) bool { return !s.holds(item, table) })
			if len(item.Tables) > 0 {
				items = append(items, item)
			}
		}
		if line.Items = items; len(items) > 0 {
			kept = append(kept, line)
		}
	}
	return kept
}

// values is the scope as Add entry's address carries it.
func (s entryScope) values() url.Values {
	values := url.Values{"scope.side": {s.side}}
	if s.item != uuid.Nil {
		values.Set("scope.item", s.item.String())
	}
	if s.table != uuid.Nil {
		values.Set("scope.table", s.table.String())
	}
	return values
}

// tableLabel is a table as the app's picker names it (EntryTable.labelIn), as every list does (redix-api #193 R38), its item named as the API
// names it to p's caller (findings row 662).
func (p page) tableLabel(item entries.OfferedItem, table entries.OfferedTable) string {
	return structure.TableName(table.Name, item.Name)
}

// entryFormOf is Add entry for p's caller in their project with what typed holds, the first table offered when it names none, and no table when
// it names one no longer offered, so saving is refused rather than kept in another table (findings row 682): the tables, as far
// as typed's scope keeps them, columns, methods, accounts and suppliers come from the rules the app's routes answer with. The error is the
// database's.
func (s site) entryFormOf(ctx context.Context, p page, typed url.Values) (entryForm, error) {
	read := s.Database.Queries()
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: p.project.ID, Actor: p.caller.UserID, Access: p.caller.Access, Language: p.caller.Language}
	form := entryForm{typed: typed, scope: scopeOf(typed), days: s.datableOf(p)}
	if attachmentID, _ := uuid.Parse(typed.Get("attachment")); attachmentID != uuid.Nil {
		file, err := changes.Found(read.AttachmentOf(ctx, store.AttachmentOfParams{ID: attachmentID, ProjectID: p.project.ID}))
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
	named := typed.Get("table")
	for _, line := range form.tables {
		for _, item := range line.Items {
			for _, table := range item.Tables {
				if (named == "" && form.table.ID == uuid.Nil) || tableValue(item.ID, table.ID) == named {
					form.item, form.table = item, table
				}
			}
		}
	}
	if form.table.ID == uuid.Nil {
		return form, nil
	}
	if form.columns, err = recorder.AskedColumns(form.item.ID, form.table.ID); err != nil {
		return form, err
	}
	offering := accounts.ForRevenue
	if form.item.Side == structure.Expenses {
		offering = accounts.ForExpense
	}
	held, err := accounts.ListOf(ctx, read, p.project.ID, p.caller, offering)
	if err != nil {
		return form, err
	}
	chosen := paymentmethods.PaymentMethod{}
	if form.asks(structure.PaymentMethod) {
		if form.methods, err = paymentmethods.MethodsOf(ctx, read, p.project.ID, true); err != nil {
			return form, err
		}
		for _, method := range form.methods {
			if method.ID.String() == typed.Get("method") || (chosen.ID == uuid.Nil && form.requires(structure.PaymentMethod)) {
				chosen = method
			}
		}
		form.method = chosen.ID
	}
	form.usesAny = len(held) > 0
	for _, account := range held {
		if chosen.ID == uuid.Nil || slices.Contains(chosen.AccountIDs, account.ID) {
			form.accounts = append(form.accounts, account)
		}
	}
	if form.asks(structure.Supplier) {
		supplier, _ := uuid.Parse(typed.Get("supplier"))
		form.suppliers, err = suppliers.Search(ctx, read, p.project.ID, p.caller, typed.Get("supplierText"), supplier)
	}
	if form.asksContract() && err == nil {
		leftOut, _ := uuid.Parse(typed.Get("entry"))
		form.contract, form.standing, err = contracts.StandingIn(ctx, read, p.project.ID, form.table.ID, leftOut, form.request(leftOut, false).ContractPayment(form.columns))
	}
	return form, err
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

// entryFigures is a contract payment's figures as the form now stands: the contract's value, what is paid, what remains after this payment, what
// waits, and whether it goes beyond the value (BR-04, redix-api #166).
func (s site) entryFigures(w http.ResponseWriter, r *http.Request, p page) {
	form, err := s.entryFormOf(r.Context(), p, r.URL.Query())
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, contractFigures(p, form))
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
	amount, _ := typedIn(typed.Get("amount"))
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
			values.Set(column.Key, westernDigits(value))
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
		if _, isNumber := typedIn(typed); !isNumber {
			return "expenses.invalidAmount"
		}
	}
	if f.usesAny && len(f.accounts) == 0 {
		return "expenses.accountNotOffered"
	}
	return ""
}

// refusedColumn is the column a refusal of an entry names (entries' columnKey), "" for one naming none.
func refusedColumn(refused changes.Refusal) string {
	column, _ := refused.Detail.(string)
	if refused.Name != "columnKey" {
		return ""
	}
	return column
}

// today is the day it is in the project's time zone, Add entry's first date (BR-12).
func (s site) today(p page) string {
	return zones.Today(p.project.TimeZone, s.Clock.Now()).Format(time.DateOnly)
}

// datable is the first and the last day an entry or a transfer may be dated, the project's start and its today (BR-12, zones.MayDate), which
// their date fields hold the browser to (redix-api #107).
type datable struct{ first, last string }

// datableOf is the days an entry or a transfer of p's project may be dated.
func (s site) datableOf(p page) datable {
	return datable{first: p.project.StartDate.Format(time.DateOnly), last: s.today(p)}
}

// addEntryTab is Add entry in its own tab, drawn again with what was typed whenever the table, the payment method or the supplier search
// changes, so what it offers always follows the API's rules (redix-api #166).
func (s site) addEntryTab(r *http.Request, p page) (templ.Component, error) {
	typed := r.URL.Query()
	if typed.Get("date") == "" {
		typed.Set("date", s.today(p))
	}
	form, err := s.entryFormOf(r.Context(), p, typed)
	return addEntry(p, form), err
}

// changeEntryTab is Change or Fix in its own tab: Add entry filled with the entry the query names as it stands (entries.Typed), then drawn
// again with what was typed as it changes, as Add entry is (redix-api #166). An entry that is gone, or one the caller may not change, says so.
func (s site) changeEntryTab(r *http.Request, p page) (templ.Component, error) {
	typed := r.URL.Query()
	entryID, _ := uuid.Parse(typed.Get("entry"))
	row, found, err := entries.RowOf(r.Context(), s.Database.Queries(), p.project.ID, p.caller, entryID)
	if err != nil || !found || p.changeRefusal(row) != "" {
		return entryNotChangeable(p), err
	}
	if typed.Get("table") == "" {
		c := changes.Change{Ctx: r.Context(), Q: s.Database.Queries(), ProjectID: p.project.ID, Actor: p.caller.UserID, Access: p.caller.Access}
		saved, err := entries.Typed(c, p.caller, entryID)
		if err != nil {
			return nil, err
		}
		typed = valuesOf(saved)
		typed.Set("entry", entryID.String())
	}
	form, err := s.entryFormOf(r.Context(), p, typed)
	if err != nil {
		return nil, err
	}
	form.editing = row
	return addEntry(p, form), nil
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

// changeEntry changes the entry the path names to the form, through the checks the app's route makes (entries.Change), as a draft or sent for
// approval as the button pressed says (UC-033, redix-api #166).
func (s site) changeEntry(w http.ResponseWriter, r *http.Request, p page) {
	entryID, _ := uuid.Parse(r.PathValue("id"))
	row, found, err := entries.RowOf(r.Context(), s.Database.Queries(), p.project.ID, p.caller, entryID)
	if err != nil {
		failed(w)
		return
	}
	if !found || !p.inProject() || parsedForm(r) != nil {
		http.NotFound(w, r)
		return
	}
	s.save(w, r, p, row, func(c changes.Change, typed entries.Request) error {
		_, err := entries.Change(c, p.caller, entryID, typed)
		return err
	})
}

// recordEntry records the form as a new entry through the rule the app's route and a project file's load run (entries.Record), as a draft or
// sent for approval as the button pressed says: the form again, empty but for its table, method, account and date, saying it was kept, with the
// new entry in the details panel; or the form as typed, saying why not and marking the column refused (UC-022, redix-api #166). A finished
// project records nothing, as the app's route refuses it at its gate (AC-04.1).
func (s site) recordEntry(w http.ResponseWriter, r *http.Request, p page) {
	if !p.inProject() || parsedForm(r) != nil {
		http.NotFound(w, r)
		return
	}
	s.save(w, r, p, entries.Row{}, func(c changes.Change, typed entries.Request) error {
		_, err := entries.Record(c, typed, true)
		return err
	})
}

// save saves the form posted to r through keep in one change, as the change of editing or as a new entry when editing is none: the form again
// saying it was kept, with the entry in the details panel - a new entry's form empty but for its table, method, account and date, a change's
// carrying the entry's last change as that change left it, so the form saves again as its own (entries.Change); or the form as typed, saying
// why not and marking the column refused. A finished project saves nothing, as the app's route refuses it at its gate (AC-04.1).
func (s site) save(w http.ResponseWriter, r *http.Request, p page, editing entries.Row, keep func(changes.Change, entries.Request) error) {
	form, err := s.entryFormOf(r.Context(), p, r.PostForm)
	if err != nil {
		failed(w)
		return
	}
	form.editing = editing
	if form.said.refusal = form.whatIsWrong(); p.finished() {
		form.said.refusal = "projects.projectFinished"
	}
	if form.said.refusal == "" {
		form.file, form.said.refusal, err = s.keepEntryFile(r, p, form.file)
	}
	if err != nil {
		failed(w)
		return
	}
	if form.said.refusal != "" {
		draw(w, r, http.StatusOK, addEntry(p, form))
		return
	}
	send, entryID := r.PostForm.Get("submit") == "send", editing.ID
	if entryID == uuid.Nil {
		entryID = uuid.Must(uuid.NewV7())
	}
	var lastChange int64
	err = s.change(r, p, func(c changes.Change) error {
		err := keep(c, form.request(entryID, send))
		if err == nil && editing.ID != uuid.Nil {
			lastChange, err = entries.LastChangeOf(c, entryID)
		}
		return err
	})
	if refused, isRefusal := errors.AsType[changes.Refusal](err); isRefusal {
		form.refused = refusedColumn(refused)
	}
	if form.said.refusal, err = refusalOf("expenses", err); err != nil {
		failed(w)
		return
	}
	if form.said.refusal != "" {
		draw(w, r, http.StatusOK, addEntry(p, form))
		return
	}
	row, _, err := entries.RowOf(r.Context(), s.Database.Queries(), p.project.ID, p.caller, entryID)
	if err != nil {
		failed(w)
		return
	}
	overrun := form.standing.IsOverrun
	if editing.ID == uuid.Nil {
		kept := form.scope.values()
		for _, key := range []string{"table", "method", "account", "date"} {
			kept.Set(key, r.PostForm.Get(key))
		}
		if form, err = s.entryFormOf(r.Context(), p, kept); err != nil {
			failed(w)
			return
		}
	} else {
		form.editing = row
		form.typed.Set("lastChange", strconv.FormatInt(lastChange, 10))
	}
	form.said = said{notice: "expenses.saved"}
	if send {
		form.said.notice = "expenses.sent"
	}
	if overrun {
		form.said.notice = "contractorPayments.savedOverrun"
	}
	draw(w, r, http.StatusOK, addEntry(p, form), panelBeside(p, row))
}

// quickAdding says whether the form shows Quick add: opened by its button, and kept open as the form is drawn again.
func (f entryForm) quickAdding() bool { return f.typed.Get("quickAdd") == "1" }

// searched is what the supplier search holds, trimmed, and whether it is all digits, which Quick add takes as a VAT number, as the app's dialog
// does.
func (f entryForm) searched() (string, bool) {
	text := strings.TrimSpace(f.typed.Get("supplierText"))
	return text, text != "" && !strings.ContainsFunc(text, func(letter rune) bool { return !unicode.IsDigit(letter) })
}

// quickAddName is the name Quick add starts from: what the search held, unless it is a VAT number.
func (f entryForm) quickAddName() string {
	if text, isNumber := f.searched(); !isNumber {
		return text
	}
	return ""
}

// quickAddVatNumber is the VAT number Quick add starts from: what the search held, when it is all digits.
func (f entryForm) quickAddVatNumber() string {
	if text, isNumber := f.searched(); isNumber {
		return text
	}
	return ""
}

// quickAddSupplier adds the supplier Quick add names through suppliers.Add, the rule the app's picker runs - waiting for approval unless the
// caller approves suppliers -, and picks it: Add entry, or Change, drawn again with what was typed and the supplier chosen. Refused, Quick add
// says why in the app's words (UC-019). 403 without AddSupplier
// or in a finished project, where the app grays the button (AC-04.1, redix-api #208).
func (s site) quickAddSupplier(w http.ResponseWriter, r *http.Request, p page) {
	if !p.inProject() || parsedForm(r) != nil {
		http.NotFound(w, r)
		return
	}
	if p.refusal(access.AddSupplier) != "" {
		forbidden(w)
		return
	}
	typed, tab := r.PostForm, "addEntry"
	if typed.Has("entry") {
		tab = "changeEntry"
	}
	var added store.Supplier
	err := s.change(r, p, func(c changes.Change) (err error) {
		added, err = suppliers.Add(c, suppliers.Request{Name: typed.Get("quickAddName"), VatNumber: westernDigits(typed.Get("quickAddVatNumber"))})
		return err
	})
	refusal, err := refusalOf("suppliers", err)
	if err != nil {
		failed(w)
		return
	}
	if refusal != "" {
		draw(w, r, http.StatusOK, quickAddSupplier(p, "/tab/"+tab, typed.Get("quickAddName"), typed.Get("quickAddVatNumber"), refusal))
		return
	}
	for _, key := range []string{"quickAdd", "quickAddName", "quickAddVatNumber"} {
		typed.Del(key)
	}
	typed.Set("supplier", added.ID.String())
	typed.Set("supplierText", added.Name)
	front := r.Clone(r.Context())
	front.URL.RawQuery = typed.Encode()
	drawn, err := contents[tab](s, front, p)
	if err != nil {
		failed(w)
		return
	}
	w.Header().Set("HX-Retarget", "[id='addEntry.form']")
	w.Header().Set("HX-Reselect", "[id='addEntry.form']")
	draw(w, r, http.StatusOK, drawn)
}

// parsedForm reads the form r posted, a file among it or none, as Add entry sends it.
func parsedForm(r *http.Request) error {
	if err := r.ParseMultipartForm(32 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return err
	}
	return nil
}

// keepEntryFile keeps the file the form sent, for whoever attaches invoices, through the rule the app's POST /projects/{id}/attachments runs
// (attachments.Written.Keep), in a change of its own before the entry's, as the app keeps it first: the file the entry is to hold - the one kept, or
// carried when none was sent - and the word of why it was refused (invalidFileType, imageTooLarge); the error is the database's, or a file sent
// that could not be read, so the entry is never saved without it (findings row 690).
func (s site) keepEntryFile(r *http.Request, p page, carried store.Attachment) (store.Attachment, string, error) {
	content, fileName, err := attachments.FormFile(r)
	if noFileSent(err) || !p.may(access.AttachInvoices) {
		return carried, "", nil
	}
	if err != nil || len(content) == 0 {
		return carried, "", err
	}
	written, err := attachments.Write(s.AttachmentsFolder, p.project.ID, content, fileName)
	defer written.Forget()
	err = cmp.Or(err, s.change(r, p, func(c changes.Change) (err error) {
		carried, _, err = written.Keep(c, false)
		return err
	}))
	refusal, err := refusalOf("attachments", err)
	return carried, refusal, err
}
