// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// stateFilter is Contracts' filter as the approved design draws it (redix-api #183): every contract, those past their value and those with no value
// ones, each with how many, the one chosen.
func (s contractsShown) stateFilter(p shell.Page) shell.Filter {
	states := shell.Filter{Id: "contracts.filterChoice", Label: translations.CommonFilter}
	for _, state := range contracts.Filters {
		name := state.Name()
		states.Choices = append(states.Choices, shell.FilterChoice{Id: "contracts.filter." + name, Name: "filter", Value: name,
			Word: shell.PartsLine(p.Words.Of(state.Word()), strconv.Itoa(s.counted[name])), Chosen: state == s.filter})
	}
	return states
}

// contractsShown is Contracts as the app's screen shows it (UC-020): every contract, disabled ones included, in the order added, the filter
// chosen by its name, how many each filter keeps, the search typed, and the page of what they keep that is drawn, with the mark that asks the
// next (redix-api #235).
type contractsShown struct {
	all     []contracts.View
	filter  contracts.ContractFilter
	counted map[string]int
	text    string
	page    []contracts.View
	next    shell.NextMark
}

// contractOf is the contract contractID, and whether the project holds one.
func (s contractsShown) contractOf(contractID uuid.UUID) (contracts.View, bool) {
	return shell.Found(s.all, contractID, func(contract contracts.View) uuid.UUID { return contract.ID })
}

// contractValue is a contract's value as the app's card writes it: not set for a contract with no value.
func contractValue(p shell.Page, contract contracts.View) string {
	if contract.HasNoValue {
		return p.Words.Of(translations.ContractsValueNotSet)
	}
	return statement.Money(contract.Value)
}

// contractTerms is a contract's unit price and quantity as the app's card writes them, each with two decimals (the owner, 28 Dec 2026): price ×
// quantity, or the price alone.
func contractTerms(contract contracts.View) string {
	switch {
	case contract.UnitPrice > 0 && contract.Quantity > 0:
		return shell.Money(contract.UnitPrice) + " × " + contract.Quantity.Grouped()
	case contract.UnitPrice > 0:
		return shell.Money(contract.UnitPrice)
	}
	return ""
}

// contractWaiting is the app's line under a contract with payments waiting for approval: what waits and, but for a contract with no value, what
// will remain once it is approved, as the contract's answer says it (findings row 297).
func contractWaiting(p shell.Page, contract contracts.View) string {
	waiting := p.Words.Of(translations.ContractsPending) + " " + shell.Money(contract.Pending)
	if contract.HasNoValue {
		return waiting
	}
	return shell.PartsLine(waiting, shell.Money(contract.RemainingAfterApproval)+" "+p.Words.Of(translations.ContractsAfterApproval))
}

// contractsOf is Contracts as p's caller sees it with what query chose, and the page it asks, through the rules the app's routes answer
// (contracts.Seen, findings row 650; contracts.Kept and contracts.Counted, redix-api #235 D7). The error is shell.ErrListChanged, or the database's.
func (s site) contractsOf(ctx context.Context, p shell.Page, query url.Values) (contractsShown, error) {
	all, err := contracts.Seen(ctx, s.Database.Queries(), p.Project.ID, p.Caller.Access)
	if err != nil {
		return contractsShown{}, err
	}
	shown := contractsShown{all: all, filter: contracts.FilterIn(query), counted: contracts.Counted(all), text: strings.TrimSpace(query.Get("text"))}
	shown.page, shown.next, err = shell.PageIn(p.Caller.Paging, contracts.Kept(all, query), "contracts", query)
	return shown, err
}

// contractsTab is Contracts in its tab (UC-020, redix-api #170): everyone in the project reads the contracts, with their value, paid and
// remaining; each of adding, amending, disabling and enabling them is its own permission (redix-api #208 R3).
func (s site) contractsTab(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.contractsOf(r.Context(), p, r.URL.Query())
	return contractsList(p, shown), err
}

// contractsNext is Contracts' page after the contract the request's before names, with the filter chosen and the search typed (redix-api #235
// R5).
func (s site) contractsNext(r *http.Request, p shell.Page) (templ.Component, error) {
	shown, err := s.contractsOf(r.Context(), p, r.URL.Query())
	return templ.Join(contractRows(p, shown.page), shell.NextPageMark(shown.next, true)), err
}

// contractDetails is a contract in the details panel, or Edit's form for ?asking=edit; 404 for one the project does not hold.
func (s site) contractDetails(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shown, err := s.contractsOf(r.Context(), p, nil)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	contractID, _ := uuid.Parse(r.PathValue("id"))
	contract, found := shown.contractOf(contractID)
	if !found || !p.InProject() {
		http.NotFound(w, r)
		return
	}
	if r.URL.Query().Get("asking") == "edit" && p.Refusal(access.EditContracts) == "" {
		s.contractFormOf(w, r, p, contract, contractTypedIn(r.URL.Query(), contract), "")
		return
	}
	shell.Draw(w, r, http.StatusOK, contractPanel(p, contract, ""))
}
