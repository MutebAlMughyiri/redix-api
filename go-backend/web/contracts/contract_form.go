// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// contractTyped is a contract as its form types it, with the documents it adds; an empty item keeps the contract's own.
type contractTyped struct {
	item                                    uuid.UUID
	name, value, unitPrice, quantity, notes string
	documents                               []store.Attachment
}

// terms is what typed asks of the contract, or the refusal word of a figure that is no number, as the app's dialog refuses it before sending; an
// empty value is none set yet (redix-api #197).
func (typed contractTyped) terms() (contracts.Terms, string) {
	terms := contracts.Terms{Name: typed.name, Notes: typed.notes}
	for _, document := range typed.documents {
		terms.AttachmentIDs = append(terms.AttachmentIDs, document.ID)
	}
	figures := []struct {
		text, refusal string
		into          *fixed.Number
	}{{typed.value, translations.ContractsInvalidValue, &terms.Value}, {typed.unitPrice, translations.ContractsInvalidUnitPrice, &terms.UnitPrice},
		{typed.quantity, translations.ContractsInvalidQuantity, &terms.Quantity}}
	for _, figure := range figures {
		number, isNumber := shell.TypedIn(figure.text)
		switch {
		case isNumber:
			*figure.into = number
		case strings.TrimSpace(figure.text) != "":
			return terms, figure.refusal
		}
	}
	return terms, ""
}

// contractTypedIn is the contract form's fields in form, or editing's own terms when the form was not drawn yet.
func contractTypedIn(form url.Values, editing contracts.View) contractTyped {
	if !form.Has("value") {
		return contractTyped{name: editing.Name, notes: editing.Notes, value: shell.TypedFigure(editing.Value), unitPrice: shell.TypedFigure(editing.UnitPrice),
			quantity: shell.TypedFigure(editing.Quantity)}
	}
	item, _ := uuid.Parse(form.Get("item"))
	return contractTyped{item: item, name: form.Get("name"), value: form.Get("value"), unitPrice: form.Get("unitPrice"), quantity: form.Get("quantity"),
		notes: form.Get("notes")}
}

// contractFormOf answers the details panel with New contract's form - or Edit's, for editing - as typed: the expense items, which a contract is in
// (redix-api #193 R24), and why it could not be kept; a new one ticks the columns of the last contract's table (redix-api #196 G10).
func (s site) contractFormOf(w http.ResponseWriter, r *http.Request, p shell.Page, editing contracts.View, typed contractTyped, refusal string) {
	items, err := structure.OfferedOf(r.Context(), s.Database.Queries(), p.Project.ID, structure.Expenses)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, contractForm(p, editing, typed, items, refusal))
}

// newContractForm is New contract in the details panel, for whoever adds contracts (UC-020, redix-api #170, #208 R3).
func (s site) newContractForm(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() || p.Refusal(access.AddContracts) != "" {
		http.NotFound(w, r)
		return
	}
	s.contractFormOf(w, r, p, contracts.View{}, contractTypedIn(r.URL.Query(), contracts.View{}), "")
}

// contractChange is one change the form makes to a contract, with what was typed and the terms read from it.
type contractChange func(c changes.Change, contractID uuid.UUID, typed contractTyped, terms contracts.Terms) error

// contractAction is what New contract, Edit, Disable or Enable posts, on a route of its own: the permission it asks (redix-api #208 R3), the
// change it makes to the contract the path names, none for New contract, which adds one, and whether it posts the form (findings row 776).
type contractAction struct {
	path  string
	needs access.Permission
	act   contractChange
	form  bool
}

// newContract is what New contract posts.
var newContract = contractAction{needs: access.AddContracts, form: true}

// contractActions are what the details panel does to a contract the path names, each the rule the app's route runs.
var contractActions = []contractAction{
	{"edit", access.EditContracts, func(c changes.Change, contractID uuid.UUID, typed contractTyped, terms contracts.Terms) error {
		return contracts.Amend(c, contractID, typed.item, terms)
	}, true},
	{"disable", access.DisableContracts, func(c changes.Change, contractID uuid.UUID, _ contractTyped, _ contracts.Terms) error {
		return contracts.Activate(c, contractID, false)
	}, false},
	{"enable", access.DisableContracts, func(c changes.Change, contractID uuid.UUID, _ contractTyped, _ contracts.Terms) error {
		return contracts.Activate(c, contractID, true)
	}, false},
}

// keepContract keeps the form posted, a new contract through contracts.Add or the contract the path names through contracts.Amend, or disables
// or enables that contract through contracts.Activate - the rules the app's routes run -, in one change: the panel shows the contract and
// Contracts beside it follows; refused, the panel says why in the app's words. 403 without the action's own permission; a finished project
// changes nothing (AC-04.1).
func (s site) keepContract(action contractAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !p.InProject() || shell.ParsedForm(r) != nil {
			http.NotFound(w, r)
			return
		}
		if !p.May(action.needs) {
			s.Forbidden(w, r, p, action.needs)
			return
		}
		shown, err := s.contractsOf(r.Context(), p, nil)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		contract, found := shown.contractAsked(r, action.act == nil)
		if !found {
			http.NotFound(w, r)
			return
		}
		typed, terms, refusal, err := s.typedContract(r, p, contract, action.form)
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		if refusal == "" {
			if contract.ID, refusal, err = s.changeContract(r, p, action.act, contract.ID, typed, terms); err != nil {
				shell.Failed(w, r, err)
				return
			}
		}
		if refusal != "" && action.form {
			s.contractFormOf(w, r, p, contract, typed, refusal)
			return
		}
		if shown, err = s.contractsOf(r.Context(), p, nil); err != nil {
			shell.Failed(w, r, err)
			return
		}
		contract, _ = shown.contractOf(contract.ID)
		shell.Draw(w, r, http.StatusOK, contractPanel(p, contract, refusal), shell.ContentBeside(p, "contracts", contractsList(p, shown)))
	}
}

// changeContract makes the change the form asks of the contract, act, or adds it as its item's last table when act is nil, and answers the
// contract's id and the refusal of a change the contracts refuse.
func (s site) changeContract(r *http.Request, p shell.Page, act contractChange, contractID uuid.UUID, typed contractTyped, terms contracts.Terms) (uuid.UUID, string, error) {
	err := s.Change(r, p, func(c changes.Change) error {
		if act != nil {
			return act(c, contractID, typed, terms)
		}
		added, err := contracts.AddAsLast(c, typed.item, terms)
		contractID = added
		return err
	})
	refusal, err := shell.RefusalOf("contracts", err)
	return contractID, refusal, err
}

// contractAsked is the contract the route's id names, or an empty one when the route adds one; false when the id names none of those shown.
func (s contractsShown) contractAsked(r *http.Request, adding bool) (contracts.View, bool) {
	if adding {
		return contracts.View{}, true
	}
	contractID, _ := uuid.Parse(r.PathValue("id"))
	return s.contractOf(contractID)
}

// typedContract is what keepContract's form asks of contract, asked when it posts New contract or Edit: what was typed with the documents it
// carries and those it keeps, the terms it asks, and why it is refused before any change - a figure that is no number, a file refused, a
// finished project (AC-04.1); the error is the database's.
func (s site) typedContract(r *http.Request, p shell.Page, contract contracts.View, asked bool) (contractTyped, contracts.Terms, string, error) {
	typed, terms, refusal := contractTypedIn(r.PostForm, contract), contracts.Terms{}, ""
	var err error
	if typed.documents, err = s.carriedDocuments(r, p); err != nil {
		return typed, terms, "", err
	}
	if asked {
		terms, refusal = typed.terms()
	}
	if asked && refusal == "" && !p.Finished() {
		if typed.documents, refusal, err = s.keepContractDocuments(r, p, typed.documents); err != nil {
			return typed, terms, "", err
		}
		terms, _ = typed.terms()
	}
	if p.Finished() {
		refusal = shell.ProjectFinished
	}
	return typed, terms, refusal, nil
}

// carriedDocuments are the documents a refused contract form carries, kept already and still to be added, as the app's dialog holds those it
// added; the error is the database's.
func (s site) carriedDocuments(r *http.Request, p shell.Page) ([]store.Attachment, error) {
	var ids []uuid.UUID
	for _, id := range r.PostForm["document"] {
		attachmentID, _ := uuid.Parse(id)
		ids = append(ids, attachmentID)
	}
	return attachments.SeenAmong(r.Context(), s.Database.Queries(), p.Caller.Access, p.Project.ID, ids)
}

// keepContractDocuments keeps each file the form sent as a document, for whoever attaches contract documents, through the rule the app's POST
// /projects/{id}/attachments/document runs (attachments.Written.Keep), in a change of their own before the contract's, as the app keeps each once
// chosen: the documents the contract is to add - those carried, then those kept - and why a file was refused (fileTooLarge); the error is the
// database's, or a file sent that could not be read, so the contract is never saved without it, as Add entry's file (findings row 690).
func (s site) keepContractDocuments(r *http.Request, p shell.Page, carried []store.Attachment) ([]store.Attachment, string, error) {
	files, err := web.FormFiles(r)
	if shell.NoFileSent(err) || !p.May(access.AttachContractDocuments) {
		return carried, "", nil
	}
	if err != nil {
		return carried, "", err
	}
	var writtenFiles []attachments.Written
	defer func() {
		for _, written := range writtenFiles {
			written.Forget()
		}
	}()
	for _, file := range files {
		written, err := attachments.Write(s.AttachmentsFolder, p.Project.ID, file.Content, file.Name)
		writtenFiles = append(writtenFiles, written)
		if err != nil {
			return carried, "", err
		}
	}
	err = s.Change(r, p, func(c changes.Change) error {
		for _, written := range writtenFiles {
			kept, _, err := written.Keep(c, true)
			if err != nil {
				return err
			}
			carried = append(carried, kept)
		}
		return nil
	})
	refusal, err := shell.RefusalOf("attachments", err)
	return carried, refusal, err
}
