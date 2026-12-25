// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// An account's type, a bank account or a cash custody, written and read by name (FR-22, redix-api #148).

// The account types: a bank account, and cash a custodian holds (AccountType, FR-21, FR-22).
const (
	Bank AccountType = iota
	CashCustody
)

var accountTypes = web.Enum{"bank", "cashCustody"}

// AccountType is what an account is: a Bank account, or cash a custodian holds (FR-21).
type AccountType int64

// MarshalJSON writes the account type by its name.
func (t AccountType) MarshalJSON() ([]byte, error) { return accountTypes.Write(int64(t)) }

// Name is the type's name, as the API writes it: bank or cashCustody.
func (t AccountType) Name() string { return accountTypes[t] }

// TypeNamed is the account type named name, as the API reads it: a bank, the type's zero, and false for a name no type has.
func TypeNamed(name string) (AccountType, bool) {
	value, err := accountTypes.Parse(name)
	return AccountType(value), err == nil
}

// Word is the key of the type's word: accounts.typeBank.
func (t AccountType) Word() string { return accountTypes.Word("accounts.type", int64(t)) }

// UnmarshalJSON reads the account type by its name or its number.
func (t *AccountType) UnmarshalJSON(data []byte) error {
	value, err := accountTypes.Read(data)
	*t = AccountType(value)
	return err
}
