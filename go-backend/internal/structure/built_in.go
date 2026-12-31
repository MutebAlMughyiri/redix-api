// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// BuiltIn is which of the items built into every project an item is: «رأس المال», whose tables are the partners' capital, or «توزيعات الأرباح»,
// each of whose tables is what one partner took (redix-api #226 D0); «المبيعات», whose entries are sales, never revenue (#229 D1); NotBuiltIn for
// every item the owner adds.
type BuiltIn int64

// The built-in items, as the database keeps them.
const (
	NotBuiltIn BuiltIn = iota
	Capital
	Distributions
	Sales
)

var builtIns = web.Enum{"none", "capital", "distributions", "sales"}

// BuiltIns are the items built into every project, in their order: capital first.
var BuiltIns = []BuiltIn{Capital, Distributions, Sales}

// Side is the side the built-in item stands on: «المبيعات» the revenue's, the other two the partners' equity (#229 D1).
func (b BuiltIn) Side() Side {
	if b == Sales {
		return Revenue
	}
	return PartnersEquity
}

// MarshalJSON writes which built-in item it is by its name.
func (b BuiltIn) MarshalJSON() ([]byte, error) { return builtIns.Write(int64(b)) }

// UnmarshalJSON reads which built-in item it is by its name or its number.
func (b *BuiltIn) UnmarshalJSON(data []byte) error {
	value, err := builtIns.Read(data)
	*b = BuiltIn(value)
	return err
}

// Name is the built-in item's name, as JSON and the web's tabs write it: capital.
func (b BuiltIn) Name() string { return builtIns[b] }

// Word is the key of the word a built-in item is named by: items.capital.
func (b BuiltIn) Word() string { return "items." + b.Name() }
