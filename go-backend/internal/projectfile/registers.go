// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"encoding/json"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/google/uuid"
)

// The registers of a project as an import adds them: its bank accounts, payment methods and suppliers, each found in the project by its name and
// left as it is, or added through its owner (redix-api #193 R13, R16), and what the file says its accounts really held.

// addAccounts adds the bank accounts of the file the project lacks; a cash custody is never added, for the person holding it is not in the file
// (D12).
//
//apidoc:gathers
func (i *importing) addAccounts() error {
	i.accounts = map[string]uuid.UUID{}
	rows, err := i.c.Q.AccountsOf(i.c.Ctx, i.c.ProjectID)
	if err != nil {
		return err
	}
	for _, account := range rows {
		if _, seen := i.accounts[account.Name]; !seen {
			i.accounts[account.Name] = account.ID
		}
	}
	for _, wanted := range i.file.Accounts {
		name := strings.TrimSpace(wanted.Name)
		if _, held := i.accounts[name]; held || wanted.Type == accounts.CashCustody {
			continue
		}
		id, err := accounts.Add(i.c, name, wanted.Type, uuid.Nil)
		if err == nil && wanted.IsDisabled {
			err = accounts.Activate(i.c, id, false)
		}
		took, err := i.took("accounts", Refusal{Owner: OwnerAccount, Value: name}, err)
		if err != nil {
			return err
		}
		if took {
			i.accounts[name] = id
		}
	}
	return nil
}

// addMethods adds the payment methods of the file the project lacks, each paying from the accounts it names that the project has (D13), or from
// every account when it has none of them.
//
//apidoc:gathers
func (i *importing) addMethods() error {
	i.methods = map[string]uuid.UUID{}
	rows, err := i.c.Q.PaymentMethodsOf(i.c.Ctx, i.c.ProjectID)
	if err != nil {
		return err
	}
	for _, method := range rows {
		if _, seen := i.methods[method.Name]; !seen {
			i.methods[method.Name] = method.ID
		}
	}
	for _, wanted := range i.file.PaymentMethods {
		name := strings.TrimSpace(wanted.Name)
		if _, held := i.methods[name]; held {
			continue
		}
		var ids []uuid.UUID
		for _, account := range wanted.PaysFrom {
			if id, held := i.accounts[strings.TrimSpace(account)]; held {
				ids = append(ids, id)
			}
		}
		from := paymentmethods.EveryAccount
		if len(ids) > 0 {
			from = paymentmethods.PaysFromAccounts(ids)
		}
		id, err := paymentmethods.CreatePaymentMethod(i.c, name, from)
		if err == nil && wanted.IsDisabled {
			err = paymentmethods.ActivatePaymentMethod(i.c, id, false)
		}
		took, err := i.took("paymentMethods", Refusal{Owner: OwnerPaymentMethod, Value: name}, err)
		if err != nil {
			return err
		}
		if took {
			i.methods[name] = id
		}
	}
	return nil
}

// addSuppliers adds the suppliers of the file the project lacks.
//
//apidoc:gathers
func (i *importing) addSuppliers() error {
	i.suppliers = map[string]uuid.UUID{}
	rows, err := i.c.Q.SuppliersOf(i.c.Ctx, store.SuppliersOfParams{ProjectID: i.c.ProjectID})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if _, seen := i.suppliers[row.Name]; !seen {
			i.suppliers[row.Name] = row.ID
		}
	}
	for _, wanted := range i.file.Suppliers {
		if err := i.addSupplier(suppliers.Request{Name: wanted.Name, VatNumber: wanted.VatNumber, Mobile: wanted.Mobile}, wanted.IsDisabled); err != nil {
			return err
		}
	}
	return nil
}

// addSupplier adds the supplier typed, stopped when isDisabled, unless the project has one of its name.
//
//apidoc:gathers
func (i *importing) addSupplier(typed suppliers.Request, isDisabled bool) error {
	if _, held := i.suppliers[strings.TrimSpace(typed.Name)]; held {
		return nil
	}
	added, err := suppliers.Add(i.c, typed)
	if err == nil && isDisabled {
		err = suppliers.Activate(i.c, added.ID, false)
	}
	took, err := i.took("suppliers", Refusal{Owner: OwnerSupplier, Value: typed.Name}, err)
	if took {
		i.suppliers[added.Name] = added.ID
	}
	return err
}

// balances is what each account of the file that says so really held, by the project's account of its name (D8); an account the project lacks is
// listed as accountNotInProject (D6), and a balance that is no amount of at most two decimals as invalidAmount, naming its account.
//
//apidoc:gathers
func (i *importing) balances() []accounts.Actual {
	var balances []accounts.Actual
	for _, account := range i.file.Accounts {
		if len(account.ActualBalance) == 0 {
			continue
		}
		accountID, found := i.accounts[strings.TrimSpace(account.Name)]
		if !found {
			i.refused = append(i.refused, Refusal{Owner: OwnerFile, Code: "accountNotInProject", Value: account.Name})
			continue
		}
		var held fixed.Number
		if json.Unmarshal(account.ActualBalance, &held) != nil || !held.IsAcceptableMoney() {
			i.refused = append(i.refused, Refusal{Owner: OwnerReconciliation, Code: "invalidAmount", Value: account.Name})
			continue
		}
		balances = append(balances, accounts.Actual{AccountID: accountID, ActualBalance: held})
	}
	return balances
}
