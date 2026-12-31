// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// AccountHistoryKind is what a line of the account history says was done (redix-api #168).
type AccountHistoryKind int64

// The kinds, in the order the API names them.
const (
	AccountCreated AccountHistoryKind = iota
	AccountChanged
	AccountDisabled
	AccountEnabled
	AccountDeleted
	AccountCustodianChanged
	AccountTransfer
	AccountEntryIn
	AccountEntryOut
	AccountCheck
)

var accountKinds = web.Enum{"accountCreated", "accountChanged", "accountDisabled", "accountEnabled", "accountDeleted", "custodianChanged", "transfer", "entryIn", "entryOut", "check"}

// MarshalJSON writes the kind by its name.
func (k AccountHistoryKind) MarshalJSON() ([]byte, error) { return accountKinds.Write(int64(k)) }

// Name is the kind by its name, as the API writes it and the web's words key it: "accountCreated".
func (k AccountHistoryKind) Name() string { return accountKinds[k] }
