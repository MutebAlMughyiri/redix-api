// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"slices"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// PartsLine is the non-empty of values, each apart from the next by a middle dot, as the app's partsLine joins them.
func PartsLine(values ...string) string {
	return strings.Join(slices.DeleteFunc(values, func(value string) bool { return value == "" }), " · ")
}

// Labelled is label and the value it names, «الحالة: معتمد», the one way a line says what it shows, as the app's labelled writes it (findings
// rows 640 and 651).
func Labelled(label, value string) string { return label + ": " + value }

// Counted is label with how many it counts, «المصروفات المعلقة (3)», as the app's counted writes it (findings rows 640 and 651).
func Counted(label string, count int64) string {
	return label + " (" + strconv.FormatInt(count, 10) + ")"
}

// Money is an amount as the app and the report files write it (BR-13): 1,234.56, a negative in brackets.
func Money(total fixed.Number) string { return statement.Money(total) }

// Share is a share as a whole percent, for its bar.
func Share(of fixed.Share) int { return int(of.Float() * 100) }

// EmailBeside is the email shown beside a person's name: "" while it stands for the name (users.NameOf, redix-api #190 D12).
func EmailBeside(name, email string) string {
	if name == email {
		return ""
	}
	return email
}

// TypedFigure is number as the app's dialog starts its field: blank for nothing.
func TypedFigure(number fixed.Number) string {
	if number == 0 {
		return ""
	}
	return number.Plain()
}

// EntryKinds are the words of the ledger's kinds, as the app's chips name them (redix-app #104), a payout and a sale by their sides'
// (redix-api #229): the Entries filters offer the kinds by them, and an account's history names an entry by its kind's.
var EntryKinds = [...]string{ledger.Purchase: translations.EntriesPurchases, ledger.ContractorPayment: translations.EntriesContractorPayments, ledger.Revenue: translations.CategoriesSideRevenue,
	ledger.PartnersEquity: translations.CategoriesSidePartnersEquity, ledger.Distribution: translations.CategoriesSidePartnersEquity,
	ledger.Sale: translations.CategoriesSideRevenue}

// ContractRemaining is what remains of a contract as the app's card writes it: nothing for a contract with no value.
func ContractRemaining(contract contracts.View) string {
	if contract.HasNoValue {
		return "—"
	}
	return Money(contract.Remaining)
}
