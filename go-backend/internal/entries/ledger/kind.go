// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package ledger

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations/wordkey"
)

// Kind is what an entry is (EntryKind): an expense, a purchase or a contractor payment; revenue; the partners' own money, capital paid in or a
// payout of «توزيعات الأرباح» taken out, which is never revenue (redix-api #226 R4); or a sale of «المبيعات», never revenue either (#229 D2). Like an expense, a payout is kept as typed and its kind takes it
// out: below zero only when it came back, «مرتجع» (the owner, 27 Dec 2026).
type Kind int64

// The kinds, in the order the database keeps them.
const (
	Purchase Kind = iota
	ContractorPayment
	Revenue
	PartnersEquity
	Distribution
	Sale
)

// kinds is what each kind does: the role its own file takes, the sign it moves its account's money by, whether it is an expense, the kind the
// API writes it as, and its word, as the app's chips name it (redix-app #104): a payout and a sale by their sides' (redix-api #229).
var kinds = [...]struct {
	fileRole FileRole
	sign     int64
	expense  bool
	sentAs   Kind
	word     string
}{
	Purchase:          {fileRole: Invoice, sign: -1, expense: true, sentAs: Purchase, word: wordkey.EntriesPurchases},
	ContractorPayment: {fileRole: Receipt, sign: -1, expense: true, sentAs: ContractorPayment, word: wordkey.EntriesContractorPayments},
	Revenue:           {fileRole: OtherFile, sign: 1, sentAs: Revenue, word: wordkey.CategoriesSideRevenue},
	PartnersEquity:    {fileRole: OtherFile, sign: 1, sentAs: PartnersEquity, word: wordkey.CategoriesSidePartnersEquity},
	Distribution:      {fileRole: OtherFile, sign: -1, sentAs: PartnersEquity, word: wordkey.CategoriesSidePartnersEquity},
	Sale:              {fileRole: OtherFile, sign: 1, sentAs: Revenue, word: wordkey.CategoriesSideRevenue},
}

// Kinds names the kinds as the API writes and reads them: a payout and a sale by their sides, the partners' equity and the revenue, as the app
// knows them.
var Kinds = web.Enum{"purchase", "contractorPayment", "revenue", "partnersEquity", "partnersEquity", "revenue"}

// Name is the kind's name, as the API writes it and the web's words key it.
func (k Kind) Name() string { return Kinds[k] }

// MarshalJSON writes the kind by its name.
func (k Kind) MarshalJSON() ([]byte, error) { return Kinds.Write(int64(k)) }

// Word is the key of the kind's word, as the Entries filters offer the kind and an account's history names an entry by it (findings row 778).
func (k Kind) Word() string { return kinds[k].word }

// FileRole is what an entry of the kind's own file is: an invoice, a receipt or another file.
func (k Kind) FileRole() FileRole { return kinds[k].fileRole }

// SentAs is the kind the API writes the kind as, and a filter by kind finds it under: a payout as the partners' equity, a sale as revenue.
func (k Kind) SentAs() Kind { return kinds[k].sentAs }

// IsExpense says whether an entry of the kind is an expense: a purchase or a contractor payment, neither revenue nor the partners' (BR-07).
func (k Kind) IsExpense() bool { return kinds[k].expense }

// Signed is amount as an entry of the kind moves its account: revenue and capital bring money in, an expense and a payout take it out, and an
// amount below zero the other way (BR-10, redix-api #193 R36).
func (k Kind) Signed(amount fixed.Number) fixed.Number { return amount * fixed.Number(kinds[k].sign) }
