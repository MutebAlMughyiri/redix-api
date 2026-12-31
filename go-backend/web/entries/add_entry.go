// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"cmp"
	"errors"
	"net/http"
	"strconv"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// entryFigures is a contract payment's figures as the form now stands: the contract's value, what is paid, what remains after this payment, what
// waits, and whether it goes beyond the value (BR-04, redix-api #166).
func (s site) entryFigures(w http.ResponseWriter, r *http.Request, p shell.Page) {
	form, err := s.entryFormOf(r.Context(), p, r.URL.Query())
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, contractFigures(p, form))
}

// refusedColumn is the column a refusal of an entry names (entries' columnKey), "" for one naming none.
func refusedColumn(refused changes.Refusal) string {
	column, _ := refused.Detail.(string)
	if refused.Name != "columnKey" {
		return ""
	}
	return column
}

// addEntryTab is Add entry in its own tab, drawn again with what was typed whenever the table, the payment method or the supplier search
// changes, so what it offers always follows the API's rules (redix-api #166).
func (s site) addEntryTab(r *http.Request, p shell.Page) (templ.Component, error) {
	typed := r.URL.Query()
	if typed.Get("date") == "" {
		typed.Set("date", s.Today(p))
	}
	form, err := s.entryFormOf(r.Context(), p, typed)
	return addEntry(p, form), err
}

// changeEntryTab is Change or Fix in its own tab: Add entry filled with the entry the query names as it stands (entries.Typed), then drawn
// again with what was typed as it changes, as Add entry is (redix-api #166). An entry that is gone, or one the caller may not change, says so.
func (s site) changeEntryTab(r *http.Request, p shell.Page) (templ.Component, error) {
	typed := r.URL.Query()
	entryID, _ := uuid.Parse(typed.Get("entry"))
	row, found, err := entries.RowOf(r.Context(), s.Database.Queries(), p.Project.ID, p.Caller, entryID)
	if err != nil || !found || changeRefusal(p, row) != "" {
		return entryNotChangeable(p), err
	}
	if typed.Get("table") == "" {
		c := changes.Change{Ctx: r.Context(), Q: s.Database.Queries(), ProjectID: p.Project.ID, Actor: p.Caller.UserID, Access: p.Caller.Access}
		saved, err := entries.Typed(c, p.Caller, entryID)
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

// changeEntry changes the entry the path names to the form, through the checks the app's route makes (entries.Change), as a draft or sent for
// approval as the button pressed says (UC-033, redix-api #166).
func (s site) changeEntry(w http.ResponseWriter, r *http.Request, p shell.Page) {
	entryID, _ := uuid.Parse(r.PathValue("id"))
	row, found, err := entries.RowOf(r.Context(), s.Database.Queries(), p.Project.ID, p.Caller, entryID)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if !found || !p.InProject() || shell.ParsedForm(r) != nil {
		http.NotFound(w, r)
		return
	}
	s.save(w, r, p, row, func(c changes.Change, typed entries.Request) error {
		_, err := entries.Change(c, p.Caller, entryID, typed)
		return err
	})
}

// recordEntry records the form as a new entry through the rule the app's route and a project file's load run (entries.Record), as a draft or
// sent for approval as the button pressed says: the form again, empty but for its table, method, account and date, saying it was kept, with the
// new entry in the details panel; or the form as typed, saying why not and marking the column refused (UC-022, redix-api #166). A finished
// project records nothing, as the app's route refuses it at its gate (AC-04.1).
func (s site) recordEntry(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() || shell.ParsedForm(r) != nil {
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
func (s site) save(w http.ResponseWriter, r *http.Request, p shell.Page, editing entries.Row, keep func(changes.Change, entries.Request) error) {
	form, err := s.entryFormOf(r.Context(), p, r.PostForm)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	form.editing = editing
	if form.said.Refusal = form.whatIsWrong(); p.Finished() {
		form.said.Refusal = shell.ProjectFinished
	}
	if form.said.Refusal == "" {
		form.file, form.said.Refusal, err = s.keepEntryFile(r, p, form.file)
	}
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if form.said.Refusal != "" {
		shell.Draw(w, r, http.StatusOK, addEntry(p, form))
		return
	}
	send, entryID := r.PostForm.Get("submit") == "send", editing.ID
	if entryID == uuid.Nil {
		entryID = uuid.Must(uuid.NewV7())
	}
	lastChange, err := s.keepEntry(r, p, &form, keep, entryID, send)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if form.said.Refusal != "" {
		shell.Draw(w, r, http.StatusOK, addEntry(p, form))
		return
	}
	row, _, err := entries.RowOf(r.Context(), s.Database.Queries(), p.Project.ID, p.Caller, entryID)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if form, err = s.savedForm(r, p, form, row, lastChange, send); err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, addEntry(p, form), panelBeside(p, row))
}

// keepEntry keeps the entry the form asks, as entryID, sent for approval when send, through keep in one change, and answers the entry's last
// change once an edit is kept; a refusal is the form's to say, marking the column it names.
func (s site) keepEntry(r *http.Request, p shell.Page, form *entryForm, keep func(changes.Change, entries.Request) error, entryID uuid.UUID, send bool) (int64, error) {
	var lastChange int64
	err := s.Change(r, p, func(c changes.Change) error {
		err := keep(c, form.request(entryID, send))
		if err == nil && form.editing.ID != uuid.Nil {
			lastChange, err = entries.LastChangeOf(c, entryID)
		}
		return err
	})
	if refused, isRefusal := errors.AsType[changes.Refusal](err); isRefusal {
		form.refused = refusedColumn(refused)
	}
	form.said.Refusal, err = shell.RefusalOf("expenses", err)
	return lastChange, err
}

// savedForm is the form once its entry is kept, saying so: a new entry's form empty but for its table, method, account and date; an edit's
// carrying the entry as row shows it and its last change, so the form saves again as its own (entries.Change).
func (s site) savedForm(r *http.Request, p shell.Page, form entryForm, row entries.Row, lastChange int64, send bool) (entryForm, error) {
	overrun := form.standing.IsOverrun
	if form.editing.ID == uuid.Nil {
		kept := form.scope.values()
		for _, key := range []string{"table", "method", "account", "date"} {
			kept.Set(key, r.PostForm.Get(key))
		}
		var err error
		if form, err = s.entryFormOf(r.Context(), p, kept); err != nil {
			return form, err
		}
	} else {
		form.editing = row
		form.typed.Set("lastChange", strconv.FormatInt(lastChange, 10))
	}
	form.said = shell.Said{Notice: translations.ExpensesSaved}
	if send {
		form.said.Notice = translations.ExpensesSent
	}
	if overrun {
		form.said.Notice = translations.ContractorPaymentsSavedOverrun
	}
	return form, nil
}

// keepEntryFile keeps the file the form sent, for whoever attaches invoices, through the rule the app's POST /projects/{id}/attachments runs
// (attachments.Written.Keep), in a change of its own before the entry's, as the app keeps it first: the file the entry is to hold - the one kept, or
// carried when none was sent - and the word of why it was refused (invalidFileType, imageTooLarge); the error is the database's, or a file sent
// that could not be read, so the entry is never saved without it (findings row 690).
func (s site) keepEntryFile(r *http.Request, p shell.Page, carried store.Attachment) (store.Attachment, string, error) {
	content, fileName, err := web.FormFile(r)
	if shell.NoFileSent(err) || !p.May(access.AttachInvoices) {
		return carried, "", nil
	}
	if err != nil || len(content) == 0 {
		return carried, "", err
	}
	written, err := attachments.Write(s.AttachmentsFolder, p.Project.ID, content, fileName)
	defer written.Forget()
	err = cmp.Or(err, s.Change(r, p, func(c changes.Change) (err error) {
		carried, _, err = written.Keep(c, false)
		return err
	}))
	refusal, err := shell.RefusalOf("attachments", err)
	return carried, refusal, err
}

// EntryButton is an «إضافة قيد»: the Add entry it opens, or why it stands gray.
type EntryButton struct{ address, refusal string }

// NewEntry is the home's Add entry and Entries' New entry: Add entry on its first table, or gray, the project finished, or p's caller holding
// neither RecordEntries, RecordRevenue nor RecordPartnersEquity (redix-api #208 D16, #226 D9).
func NewEntry(p shell.Page) EntryButton {
	if p.Finished() {
		return EntryButton{refusal: p.Words.Of(shell.ProjectFinished)}
	}
	return EntryButton{address: "/tab/addEntry", refusal: p.TabRefusal("addEntry")}
}

// AddEntryOn is a report page's «إضافة قيد», at its top (redix-api #228): Add entry kept to the page's scope, starting on its first table
// entries.Offered gives c's caller; or gray, the project finished, the permission of the page's side lacking, or every table of the page stopped.
// The error is the database's.
func AddEntryOn(p shell.Page, c changes.Change, scope EntryScope) (EntryButton, error) {
	if p.Finished() {
		return EntryButton{refusal: p.Words.Of(shell.ProjectFinished)}, nil
	}
	lines, err := entries.Offered(c)
	if len(scope.within(lines)) > 0 {
		return EntryButton{address: "/tab/addEntry?" + scope.values().Encode()}, err
	}
	refusal := p.Lacking(entries.RecordedOn(structure.Expenses))
	for _, side := range scope.Sides {
		refusal = p.Lacking(entries.RecordedOn(side))
	}
	return EntryButton{refusal: cmp.Or(refusal, p.Words.Of(translations.CategoriesDisabled))}, err
}
