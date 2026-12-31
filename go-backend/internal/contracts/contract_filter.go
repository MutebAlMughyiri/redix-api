// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package contracts

import (
	"net/url"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// ContractFilter is one of Contracts' filters (UC-020, redix-api #235 D7): every contract, those past their value, or those with none.
type ContractFilter int64

// The filters, in the app's order.
const (
	FilterAll ContractFilter = iota
	FilterOverrun
	FilterNoValue
)

var filters = web.Enum{"all", "overrun", "noValue"}

// filterFacts is each filter's word, and whether it keeps a contract.
var filterFacts = [...]struct {
	word  string
	keeps func(View) bool
}{
	FilterAll:     {translations.ContractsFilterAll, func(View) bool { return true }},
	FilterOverrun: {translations.ContractsFilterOverrun, func(view View) bool { return view.IsOverrun }},
	FilterNoValue: {translations.ContractsFilterNoValue, func(view View) bool { return view.HasNoValue }},
}

// Filters are Contracts' filters, in the app's order.
var Filters = []ContractFilter{FilterAll, FilterOverrun, FilterNoValue}

// Name is the filter by its name, as a query and the counts name it: "overrun".
func (f ContractFilter) Name() string { return filters[f] }

// Word is the key of the filter's word.
func (f ContractFilter) Word() string { return filterFacts[f].word }

// FilterIn is the filter query names, every contract for none or one it does not name.
func FilterIn(query url.Values) ContractFilter {
	filter, err := filters.Parse(query.Get("filter"))
	if err != nil {
		return FilterAll
	}
	return ContractFilter(filter)
}
