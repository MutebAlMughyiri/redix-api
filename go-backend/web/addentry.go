// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/settings"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// entryForm is Add entry as the app's screen offers it (UC-022, redix-api #166): the tables the caller may enter into and the one chosen, the
// columns it asks in order (redix-api #193 D7), the payment methods, the accounts and the suppliers it may use, what was typed, and what the last
// save said.
type entryForm struct {
	editing   entries.Row
	tables    []entries.OfferedLine
	item      entries.OfferedItem
	table     entries.OfferedTable
	columns   []structure.Column
	methods   []settings.PaymentMethod
	method    uuid.UUID
	accounts  []accounts.View
	suppliers []suppliers.View
	contract  store.Contract
	standing  contracts.Standing
	typed     url.Values
	said      said
	refused   string
	file      store.Attachment
	days      datable
	// limits are how large the file may be, read with the form where its table asks for one, for the field's hint (redix-api #218 P3).
	limits config.FileLimits
}

// title is the form's title: Add entry, or the change of the entry it edits - Fix for a rejected one - as the app's screen is titled.
func (f entryForm) title() string {
	switch {
	case f.editing.ID == uuid.Nil:
		return "entries.new"
	case f.editing.Status.Name() == "rejected":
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

// megabytes is a size in bytes as the file hint writes it, in megabytes of a million bytes: 1000000 is 1, 2500000 is 2.5 (redix-api #218 P3).
func megabytes(bytes int64) string {
	return strconv.FormatFloat(float64(bytes)/1_000_000, 'f', -1, 64)
}

// tableValue is how a table is named in the form: its item's id and its own (findings row 386).
func tableValue(itemID, tableID uuid.UUID) string { return itemID.String() + ":" + tableID.String() }

// tableLabel is a table as the app's picker names it (EntryTable.label), as every list does (redix-api #193 R38).
func tableLabel(item entries.OfferedItem, table entries.OfferedTable) string {
	return structure.TableName(table.Name, item.Name)
}

// entryFormOf is Add entry for p's caller in their project with what typed holds, the first table offered when it names none: the tables, columns,
// methods, accounts and suppliers come from the rules the app's routes answer with. The error is the database's.
func (s site) entryFormOf(ctx context.Context, p page, typed url.Values) (entryForm, error) {
	read := s.Database.Queries()
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: p.project.ID, Actor: p.caller.UserID, Access: p.caller.Access}
	form := entryForm{typed: typed, days: s.datableOf(p)}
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
	form.tables = recorder.Lines()
	for _, line := range form.tables {
		for _, item := range line.Items {
			for _, table := range item.Tables {
				if form.table.ID == uuid.Nil || tableValue(item.ID, table.ID) == typed.Get("table") {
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
	if form.asks(structure.File) {
		if form.limits, err = config.FileLimitsOf(ctx, read); err != nil {
			return form, err
		}
	}
	offering := accounts.ForExpense
	if form.item.IsRevenue {
		offering = accounts.ForRevenue
	}
	held, err := accounts.ListOf(ctx, read, p.project.ID, p.caller, offering)
	if err != nil {
		return form, err
	}
	chosen := settings.PaymentMethod{}
	if form.asks(structure.PaymentMethod) {
		if form.methods, err = settings.MethodsOf(ctx, read, p.project.ID, true); err != nil {
			return form, err
		}
		for _, method := range form.methods {
			if method.ID.String() == typed.Get("method") || (chosen.ID == uuid.Nil && form.requires(structure.PaymentMethod)) {
				chosen = method
			}
		}
		form.method = chosen.ID
	}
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

// progress is how far the contract is reached with this payment, as a percent from 0 to 100, as the app's bar draws it: full for a contract of
// no value.
func (f entryForm) progress() string {
	if f.contract.Value <= 0 {
		return "100"
	}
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
func (s site) entryFigures(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	form, err := s.entryFormOf(r.Context(), p, r.URL.Query())
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, contractFigures(p, form))
}

// account is the account the form pays from: the one typed when the form still offers it; otherwise the first offered.
func (f entryForm) account() uuid.UUID {
	for _, account := range f.accounts {
		if account.ID.String() == f.typed.Get("account") {
			return account.ID
		}
	}
	if len(f.accounts) == 0 {
		return uuid.Nil
	}
	return f.accounts[0].ID
}

// request is what the form's typed values ask the API to record as entryID, as the app's screen sends it (AddEntryScreen._body): its table, and
// what each column of the form holds, in the set's order; sent for approval when send is true.
func (f entryForm) request(entryID uuid.UUID, send bool) entries.Request {
	typed := f.typed
	date, _ := time.Parse(time.DateOnly, typed.Get("date"))
	amount, _ := typedIn(typed.Get("amount"))
	values := web.Ordered{Values: map[string]string{}}
	request := entries.Request{ID: entryID, ItemID: f.item.ID, TableID: f.table.ID, Date: moment.Date{Time: date}, Amount: amount, Submit: send,
		AccountID: f.account()}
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

// whatIsWrong is the word of what stops the form being saved before it reaches the API, as the app's screen checks it (_whatIsWrong): an amount
// that is no number, or no account offered; "" when nothing does.
func (f entryForm) whatIsWrong() string {
	if typed := strings.TrimSpace(f.typed.Get("amount")); typed != "" {
		if _, isNumber := typedIn(typed); !isNumber {
			return "expenses.invalidAmount"
		}
	}
	if len(f.accounts) == 0 {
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

// valuesOf is an entry's request as the form's fields hold it.
func valuesOf(saved entries.Request) url.Values {
	values := url.Values{"table": {tableValue(saved.ItemID, saved.TableID)}, "description": {saved.Description},
		"date": {saved.Date.Format(time.DateOnly)}, "amount": {saved.Amount.Plain()}, "movement": {saved.Movement.Name()}, "method": {saved.PaymentMethodID.String()}, "account": {saved.AccountID.String()},
		"supplier": {saved.SupplierID.String()}, "outside": {strconv.FormatBool(saved.IsOutsideContract)}}
	for _, key := range saved.ColumnValues.Keys {
		values.Set("column."+key, saved.ColumnValues.Values[key])
	}
	return values
}

// changeEntry changes the entry the path names to the form, through the checks the app's route makes (entries.Change), as a draft or sent for
// approval as the button pressed says (UC-033, redix-api #166).
func (s site) changeEntry(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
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
func (s site) recordEntry(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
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
// saying it was kept, with the entry in the details panel - a new entry's form empty but for its table, method, account and date; or the form
// as typed, saying why not and marking the column refused. A finished project saves nothing, as the app's route refuses it at its gate (AC-04.1).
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
	err = s.change(r, p, func(c changes.Change) error {
		return keep(c, form.request(entryID, send))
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
		kept := url.Values{"table": {r.PostForm.Get("table")}, "method": {r.PostForm.Get("method")}, "account": {r.PostForm.Get("account")}, "date": {r.PostForm.Get("date")}}
		if form, err = s.entryFormOf(r.Context(), p, kept); err != nil {
			failed(w)
			return
		}
	} else {
		form.editing = row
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
// or in a finished project, as the app hides the button there (AC-04.1).
func (s site) quickAddSupplier(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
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
// (attachments.Keep), in a change of its own before the entry's, as the app keeps it first: the file the entry is to hold - the one kept, or
// carried when none was sent - and the word of why it was refused (invalidFileType, imageTooLarge); the error is the database's.
func (s site) keepEntryFile(r *http.Request, p page, carried store.Attachment) (store.Attachment, string, error) {
	content, fileName, err := attachments.FormFile(r)
	if err != nil || len(content) == 0 || !p.may(access.AttachInvoices) {
		return carried, "", nil
	}
	err = s.change(r, p, func(c changes.Change) (err error) {
		carried, _, err = attachments.Keep(c, s.AttachmentsFolder, content, fileName, false)
		return err
	})
	refusal, err := refusalOf("attachments", err)
	return carried, refusal, err
}
