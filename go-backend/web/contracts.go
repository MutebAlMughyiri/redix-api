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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// contractFilter is one of Contracts' filters, by the name contracts.Kept keeps by, and its word.
type contractFilter struct {
	name, word string
}

// contractFilters are Contracts' filters, in the app's order: every contract, those overrun, those with no value.
var contractFilters = []contractFilter{{"all", translations.ContractsFilterAll}, {"overrun", translations.ContractsFilterOverrun}, {"noValue", translations.ContractsFilterNoValue}}

// stateFilter is Contracts' filter as the approved design draws it (redix-api #183): every contract, those past their value and those with no value
// ones, each with how many, the one chosen.
func (s contractsShown) stateFilter(p page) filter {
	states := filter{id: "contracts.filterChoice", label: translations.CommonFilter}
	for _, state := range contractFilters {
		states.choices = append(states.choices, filterChoice{id: "contracts.filter." + state.name, name: "filter", value: state.name,
			word: parts(p.words.Of(state.word), strconv.Itoa(s.counted[state.name])), chosen: state.name == s.filter})
	}
	return states
}

// contractsShown is Contracts as the app's screen shows it (UC-020): every contract, disabled ones included, in the order added, the filter
// chosen by its name, how many each filter keeps, the search typed, and the page of what they keep that is drawn, with the mark that asks the
// next (redix-api #235).
type contractsShown struct {
	all     []contracts.View
	filter  string
	counted map[string]int
	text    string
	page    []contracts.View
	next    nextMark
}

// contractOf is the contract contractID, and whether the project holds one.
func (s contractsShown) contractOf(contractID uuid.UUID) (contracts.View, bool) {
	return found(s.all, contractID, func(contract contracts.View) uuid.UUID { return contract.ID })
}

// contractValue is a contract's value as the app's card writes it: not set for a contract with no value.
func contractValue(p page, contract contracts.View) string {
	if contract.HasNoValue {
		return p.words.Of(translations.ContractsValueNotSet)
	}
	return statement.Money(contract.Value)
}

// contractRemaining is what remains of a contract as the app's card writes it: nothing for a contract with no value.
func contractRemaining(contract contracts.View) string {
	if contract.HasNoValue {
		return "—"
	}
	return money(contract.Remaining)
}

// contractTerms is a contract's unit price and quantity as the app's card writes them, each with two decimals (the owner, 28 Dec 2026): price ×
// quantity, or the price alone.
func contractTerms(contract contracts.View) string {
	switch {
	case contract.UnitPrice > 0 && contract.Quantity > 0:
		return money(contract.UnitPrice) + " × " + contract.Quantity.Grouped()
	case contract.UnitPrice > 0:
		return money(contract.UnitPrice)
	}
	return ""
}

// contractWaiting is the app's line under a contract with payments waiting for approval: what waits and, but for a contract with no value, what
// will remain once it is approved, as the contract's answer says it (findings row 297).
func contractWaiting(p page, contract contracts.View) string {
	waiting := p.words.Of(translations.ContractsPending) + " " + money(contract.Pending)
	if contract.HasNoValue {
		return waiting
	}
	return parts(waiting, money(contract.RemainingAfterApproval)+" "+p.words.Of(translations.ContractsAfterApproval))
}

// contractsOf is Contracts as p's caller sees it with what query chose, and the page it asks, through the rules the app's routes answer
// (contracts.Seen, findings row 650; contracts.Kept and contracts.Counted, redix-api #235 D7). The error is errListChanged, or the database's.
func (s site) contractsOf(ctx context.Context, p page, query url.Values) (contractsShown, error) {
	all, err := contracts.Seen(ctx, s.Database.Queries(), p.project.ID, p.caller.Access)
	if err != nil {
		return contractsShown{}, err
	}
	shown := contractsShown{all: all, filter: contractFilters[0].name, counted: contracts.Counted(all), text: strings.TrimSpace(query.Get("text"))}
	for _, filter := range contractFilters {
		if filter.name == query.Get("filter") {
			shown.filter = filter.name
		}
	}
	shown.page, shown.next, err = pageIn(p.caller.Paging, contracts.Kept(all, query), "contracts", query)
	return shown, err
}

// contractsTab is Contracts in its tab (UC-020, redix-api #170): everyone in the project reads the contracts, with their value, paid and
// remaining; each of adding, amending, disabling and enabling them is its own permission (redix-api #208 R3).
func (s site) contractsTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.contractsOf(r.Context(), p, r.URL.Query())
	return contractsList(p, shown), err
}

// contractsNext is Contracts' page after the contract the request's before names, with the filter chosen and the search typed (redix-api #235
// R5).
func (s site) contractsNext(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.contractsOf(r.Context(), p, r.URL.Query())
	return templ.Join(contractRows(p, shown.page), nextPageMark(shown.next, true)), err
}

// contractTyped is a contract as its form types it, with the documents it adds; an empty item keeps the contract's own.
type contractTyped struct {
	item                                    uuid.UUID
	name, value, unitPrice, quantity, notes string
	documents                               []store.Attachment
}

// contractTypedIn is the contract form's fields in form, or editing's own terms when the form was not drawn yet.
func contractTypedIn(form url.Values, editing contracts.View) contractTyped {
	if !form.Has("value") {
		return contractTyped{name: editing.Name, notes: editing.Notes, value: typedFigure(editing.Value), unitPrice: typedFigure(editing.UnitPrice),
			quantity: typedFigure(editing.Quantity)}
	}
	item, _ := uuid.Parse(form.Get("item"))
	return contractTyped{item: item, name: form.Get("name"), value: form.Get("value"), unitPrice: form.Get("unitPrice"), quantity: form.Get("quantity"),
		notes: form.Get("notes")}
}

// typedFigure is number as the app's dialog starts its field: blank for nothing.
func typedFigure(number fixed.Number) string {
	if number == 0 {
		return ""
	}
	return number.Plain()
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
		number, isNumber := typedIn(figure.text)
		switch {
		case isNumber:
			*figure.into = number
		case strings.TrimSpace(figure.text) != "":
			return terms, figure.refusal
		}
	}
	return terms, ""
}

// contractFormOf answers the details panel with New contract's form - or Edit's, for editing - as typed: the expense items, which a contract is in
// (redix-api #193 R24), and why it could not be kept; a new one ticks the columns of the last contract's table (redix-api #196 G10).
func (s site) contractFormOf(w http.ResponseWriter, r *http.Request, p page, editing contracts.View, typed contractTyped, refusal string) {
	items, err := structure.OfferedOf(r.Context(), s.Database.Queries(), p.project.ID, structure.Expenses)
	if err != nil {
		failed(w, r, err)
		return
	}
	draw(w, r, http.StatusOK, contractForm(p, editing, typed, items, refusal))
}

// contractDetails is a contract in the details panel, or Edit's form for ?asking=edit; 404 for one the project does not hold.
func (s site) contractDetails(w http.ResponseWriter, r *http.Request, p page) {
	shown, err := s.contractsOf(r.Context(), p, nil)
	if err != nil {
		failed(w, r, err)
		return
	}
	contractID, _ := uuid.Parse(r.PathValue("id"))
	contract, found := shown.contractOf(contractID)
	if !found || !p.inProject() {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("asking") == "edit" && p.refusal(access.EditContracts) == "" {
		s.contractFormOf(w, r, p, contract, contractTypedIn(r.URL.Query(), contract), "")
		return
	}
	draw(w, r, http.StatusOK, contractPanel(p, contract, ""))
}

// newContractForm is New contract in the details panel, for whoever adds contracts (UC-020, redix-api #170, #208 R3).
func (s site) newContractForm(w http.ResponseWriter, r *http.Request, p page) {
	if !p.inProject() || p.refusal(access.AddContracts) != "" {
		http.NotFound(w, r)
		return
	}
	s.contractFormOf(w, r, p, contracts.View{}, contractTypedIn(r.URL.Query(), contracts.View{}), "")
}

// contractNeeds is the permission each of a contract's actions asks, "" naming New contract (redix-api #208 R3).
var contractNeeds = map[string]access.Permission{"": access.AddContracts, "edit": access.EditContracts, "disable": access.DisableContracts,
	"enable": access.DisableContracts}

// contractChanges are what the details panel does to a contract the path names, each the rule the app's route runs.
var contractChanges = map[string]func(c changes.Change, contractID uuid.UUID, typed contractTyped, terms contracts.Terms) error{
	"edit": func(c changes.Change, contractID uuid.UUID, typed contractTyped, terms contracts.Terms) error {
		return contracts.Amend(c, contractID, typed.item, terms)
	},
	"disable": func(c changes.Change, contractID uuid.UUID, _ contractTyped, _ contracts.Terms) error {
		return contracts.Activate(c, contractID, false)
	},
	"enable": func(c changes.Change, contractID uuid.UUID, _ contractTyped, _ contracts.Terms) error {
		return contracts.Activate(c, contractID, true)
	},
}

// keepContract keeps the form posted, a new contract through contracts.Add or the contract the path names through contracts.Amend, or disables
// or enables that contract through contracts.Activate - the rules the app's routes run -, in one change: the panel shows the contract and
// Contracts beside it follows; refused, the panel says why in the app's words. 403 without the action's own permission (contractNeeds); a
// finished project changes nothing
// (AC-04.1).
func (s site) keepContract(w http.ResponseWriter, r *http.Request, p page) {
	action := r.PathValue("action")
	act, known := contractChanges[action]
	if !p.inProject() || parsedForm(r) != nil || (action != "" && !known) {
		http.NotFound(w, r)
		return
	}
	if !p.may(contractNeeds[action]) {
		s.forbidden(w, r, p, contractNeeds[action])
		return
	}
	shown, err := s.contractsOf(r.Context(), p, nil)
	if err != nil {
		failed(w, r, err)
		return
	}
	contract := contracts.View{}
	if action != "" {
		contractID, _ := uuid.Parse(r.PathValue("id"))
		var found bool
		if contract, found = shown.contractOf(contractID); !found {
			http.NotFound(w, r)
			return
		}
	}
	asked := action == "" || action == "edit"
	typed, terms, refusal, err := s.typedContract(r, p, contract, asked)
	if err != nil {
		failed(w, r, err)
		return
	}
	if refusal == "" {
		contractID := contract.ID
		err = s.change(r, p, func(c changes.Change) error {
			if known {
				return act(c, contractID, typed, terms)
			}
			added, err := contracts.AddAsLast(c, typed.item, terms)
			contractID = added
			return err
		})
		if refusal, err = refusalOf("contracts", err); err != nil {
			failed(w, r, err)
			return
		}
		contract.ID = contractID
	}
	if refusal != "" && asked {
		s.contractFormOf(w, r, p, contract, typed, refusal)
		return
	}
	if shown, err = s.contractsOf(r.Context(), p, nil); err != nil {
		failed(w, r, err)
		return
	}
	contract, _ = shown.contractOf(contract.ID)
	draw(w, r, http.StatusOK, contractPanel(p, contract, refusal), contentBeside(p, "contracts", contractsList(p, shown)))
}

// typedContract is what keepContract's form asks of contract, asked when it posts New contract or Edit: what was typed with the documents it
// carries and those it keeps, the terms it asks, and why it is refused before any change - a figure that is no number, a file refused, a
// finished project (AC-04.1); the error is the database's.
func (s site) typedContract(r *http.Request, p page, contract contracts.View, asked bool) (contractTyped, contracts.Terms, string, error) {
	typed, terms, refusal := contractTypedIn(r.PostForm, contract), contracts.Terms{}, ""
	var err error
	if typed.documents, err = s.carriedDocuments(r, p); err != nil {
		return typed, terms, "", err
	}
	if asked {
		terms, refusal = typed.terms()
	}
	if asked && refusal == "" && !p.finished() {
		if typed.documents, refusal, err = s.keepContractDocuments(r, p, typed.documents); err != nil {
			return typed, terms, "", err
		}
		terms, _ = typed.terms()
	}
	if p.finished() {
		refusal = projectFinished
	}
	return typed, terms, refusal, nil
}

// carriedDocuments are the documents a refused contract form carries, kept already and still to be added, as the app's dialog holds those it
// added; the error is the database's.
func (s site) carriedDocuments(r *http.Request, p page) ([]store.Attachment, error) {
	var ids []uuid.UUID
	for _, id := range r.PostForm["document"] {
		attachmentID, _ := uuid.Parse(id)
		ids = append(ids, attachmentID)
	}
	return attachments.SeenAmong(r.Context(), s.Database.Queries(), p.caller.Access, p.project.ID, ids)
}

// keepContractDocuments keeps each file the form sent as a document, for whoever attaches contract documents, through the rule the app's POST
// /projects/{id}/attachments/document runs (attachments.Written.Keep), in a change of their own before the contract's, as the app keeps each once
// chosen: the documents the contract is to add - those carried, then those kept - and why a file was refused (fileTooLarge); the error is the
// database's, or a file sent that could not be read, so the contract is never saved without it, as Add entry's file (findings row 690).
func (s site) keepContractDocuments(r *http.Request, p page, carried []store.Attachment) ([]store.Attachment, string, error) {
	files, err := web.FormFiles(r)
	if noFileSent(err) || !p.may(access.AttachContractDocuments) {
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
		written, err := attachments.Write(s.AttachmentsFolder, p.project.ID, file.Content, file.Name)
		writtenFiles = append(writtenFiles, written)
		if err != nil {
			return carried, "", err
		}
	}
	err = s.change(r, p, func(c changes.Change) error {
		for _, written := range writtenFiles {
			kept, _, err := written.Keep(c, true)
			if err != nil {
				return err
			}
			carried = append(carried, kept)
		}
		return nil
	})
	refusal, err := refusalOf("attachments", err)
	return carried, refusal, err
}
