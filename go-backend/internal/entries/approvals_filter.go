// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/url"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// ApprovalsFilter is one of Approvals' filters (redix-api #183, #235 D7): everything that waits, the purchases, or the contractor payments.
type ApprovalsFilter int64

// The filters, in the app's order.
const (
	ApprovalsAll ApprovalsFilter = iota
	ApprovalsPurchases
	ApprovalsContractorPayments
)

var approvalsFilters = web.Enum{"all", "purchases", "contractorPayments"}

// approvalsFilterFacts is each filter's word, and the one kind it keeps unless it keeps every kind.
var approvalsFilterFacts = [...]struct {
	word       string
	kind       ledger.Kind
	keepsEvery bool
}{
	ApprovalsAll:                {word: translations.ApprovalsAll, keepsEvery: true},
	ApprovalsPurchases:          {word: translations.ApprovalsPurchases, kind: ledger.Purchase},
	ApprovalsContractorPayments: {word: translations.ApprovalsContractorPayments, kind: ledger.ContractorPayment},
}

// ApprovalsFilters are Approvals' filters, in the app's order.
var ApprovalsFilters = []ApprovalsFilter{ApprovalsAll, ApprovalsPurchases, ApprovalsContractorPayments}

// Name is the filter by its name, as a query and the counts name it: "purchases".
func (f ApprovalsFilter) Name() string { return approvalsFilters[f] }

// Word is the key of the filter's word.
func (f ApprovalsFilter) Word() string { return approvalsFilterFacts[f].word }

// Kind is the one kind the filter keeps; the approval history's filter offers the filters that keep one.
func (f ApprovalsFilter) Kind() ledger.Kind { return approvalsFilterFacts[f].kind }

// keeps says whether the filter keeps an entry of kind.
func (f ApprovalsFilter) keeps(kind ledger.Kind) bool {
	return approvalsFilterFacts[f].keepsEvery || approvalsFilterFacts[f].kind == kind
}

// ApprovalsFilterIn is the filter query names, everything for none or one it does not name.
func ApprovalsFilterIn(query url.Values) ApprovalsFilter {
	filter, err := approvalsFilters.Parse(query.Get("filter"))
	if err != nil {
		return ApprovalsAll
	}
	return ApprovalsFilter(filter)
}
