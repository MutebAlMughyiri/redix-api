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

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// contractFilter is one of Contracts' filters, as the app's ContractFilter keeps contracts.
type contractFilter struct {
	name, word string
	keeps      func(contract contracts.View) bool
}

// contractFilters are Contracts' filters, in the app's order: every contract, those overrun, those with no value.
var contractFilters = []contractFilter{
	{"all", "contracts.filterAll", func(contracts.View) bool { return true }},
	{"overrun", "contracts.filterOverrun", func(contract contracts.View) bool { return contract.IsOverrun }},
	{"noValue", "contracts.filterNoValue", func(contract contracts.View) bool { return contract.HasNoValue }},
}

// stateFilter is Contracts' filter as the approved design draws it (redix-api #183): every contract, those past their value and those with no value
// ones, each with how many, the one chosen.
func (s contractsShown) stateFilter(p page) filter {
	states := filter{id: "contracts.filterChoice", label: "common.filter"}
	for _, state := range contractFilters {
		states.choices = append(states.choices, filterChoice{id: "contracts.filter." + state.name, name: "filter", value: state.name,
			word: parts(p.words.Of(state.word), strconv.Itoa(s.count(state))), chosen: state.name == s.filter.name})
	}
	return states
}

// contractsShown is Contracts as the app's screen shows it (UC-020): every contract, disabled ones included, in the order added, the filter
// chosen and the search typed.
type contractsShown struct {
	all    []contracts.View
	filter contractFilter
	text   string
}

// shown is what the filter and the search keep: as the app's, the search finds a contract's name, item, notes and value.
func (s contractsShown) shown() []contracts.View {
	return slices.DeleteFunc(slices.Clone(s.all), func(contract contracts.View) bool {
		return !s.filter.keeps(contract) || !searchHolds(s.text, contract.Name, contract.ItemName, contract.Notes, contract.Value.Plain(),
			statement.Money(contract.Value))
	})
}

// count is how many contracts filter keeps, as the app's filter says beside its name.
func (s contractsShown) count(filter contractFilter) int {
	count := 0
	for _, contract := range s.all {
		if filter.keeps(contract) {
			count++
		}
	}
	return count
}

// contractOf is the contract contractID, and whether the project holds one.
func (s contractsShown) contractOf(contractID uuid.UUID) (contracts.View, bool) {
	return found(s.all, contractID, func(contract contracts.View) uuid.UUID { return contract.ID })
}

// contractValue is a contract's value as the app's card writes it: not set for a contract with no value.
func contractValue(p page, contract contracts.View) string {
	if contract.HasNoValue {
		return p.words.Of("contracts.valueNotSet")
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
		return money(contract.UnitPrice) + " × " + statement.Number(contract.Quantity)
	case contract.UnitPrice > 0:
		return money(contract.UnitPrice)
	}
	return ""
}

// contractWaiting is the app's line under a contract with payments waiting for approval: what waits and, but for a contract with no value, what
// will remain once it is approved, as the contract's answer says it (findings row 297).
func contractWaiting(p page, contract contracts.View) string {
	waiting := p.words.Of("contracts.pending") + " " + money(contract.Pending)
	if contract.HasNoValue {
		return waiting
	}
	return parts(waiting, money(contract.RemainingAfterApproval)+" "+p.words.Of("contracts.afterApproval"))
}

// contractsOf is Contracts as p's caller sees it with what query chose, through the rule the app's route answers (contracts.Seen, findings row
// 650). The error is the database's.
func (s site) contractsOf(ctx context.Context, p page, query url.Values) (contractsShown, error) {
	all, err := contracts.Seen(ctx, s.Database.Queries(), p.project.ID, p.caller.Access)
	shown := contractsShown{all: all, filter: contractFilters[0], text: strings.TrimSpace(query.Get("text"))}
	for _, filter := range contractFilters {
		if filter.name == query.Get("filter") {
			shown.filter = filter
		}
	}
	return shown, err
}

// contractsTab is Contracts in its tab (UC-020, redix-api #170): everyone in the project reads the contracts, with their value, paid and
// remaining; each of adding, amending, disabling and enabling them is its own permission (redix-api #208 R3).
func (s site) contractsTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.contractsOf(r.Context(), p, r.URL.Query())
	return contractsList(p, shown), err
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
	}{{typed.value, "contracts.invalidValue", &terms.Value}, {typed.unitPrice, "contracts.invalidUnitPrice", &terms.UnitPrice},
		{typed.quantity, "contracts.invalidQuantity", &terms.Quantity}}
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
		forbidden(w)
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
		refusal = "projects.projectFinished"
	}
	return typed, terms, refusal, nil
}

// carriedDocuments are the documents a refused contract form carries, kept already and still to be added, as the app's dialog holds those it
// added; the error is the database's.
func (s site) carriedDocuments(r *http.Request, p page) ([]store.Attachment, error) {
	var carried []store.Attachment
	for _, id := range r.PostForm["document"] {
		attachmentID, _ := uuid.Parse(id)
		document, err := changes.Found(s.Database.Queries().AttachmentOf(r.Context(), store.AttachmentOfParams{ID: attachmentID, ProjectID: p.project.ID}))
		switch {
		case err == nil:
			carried = append(carried, document)
		case !errors.Is(err, changes.NotFound):
			return nil, err
		}
	}
	return carried, nil
}

// keepContractDocuments keeps each file the form sent as a document, for whoever attaches contract documents, through the rule the app's POST
// /projects/{id}/attachments/document runs (attachments.Written.Keep), in a change of their own before the contract's, as the app keeps each once
// chosen: the documents the contract is to add - those carried, then those kept - and why a file was refused (fileTooLarge); the error is the
// database's.
func (s site) keepContractDocuments(r *http.Request, p page, carried []store.Attachment) ([]store.Attachment, string, error) {
	files, err := attachments.FormFiles(r)
	if err != nil || !p.may(access.AttachContractDocuments) {
		return carried, "", nil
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
