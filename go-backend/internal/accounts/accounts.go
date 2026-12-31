// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// A project's accounts: listing and offering them, adding, editing, handing a custody, enabling and deleting one (UC-015,
// redix-api #148).

// View is an account as the lists show it, on the phone and on the web.
type View struct {
	ID            uuid.UUID    `json:"id"`
	Type          AccountType  `json:"type"`
	Name          string       `json:"name"`
	Balance       fixed.Number `json:"balance"`
	CustodianID   string       `json:"custodianId"`
	CustodianName string       `json:"custodianName"`
	IsMine        bool         `json:"isMine"`
	IsActive      bool         `json:"isActive"`
	IsUsed        bool         `json:"isUsed"`
}

// Offering is which of a project's accounts a list holds: every one, or those an expense or a revenue entry may name (Offered).
type Offering int

const (
	// EveryAccount is every account, active or not.
	EveryAccount Offering = iota
	// ForExpense is those an expense may be paid from.
	ForExpense
	// ForRevenue is those revenue may come into.
	ForRevenue
)

// OfferingOn is the accounts an entry of an item on side may name: an expense's those it may be paid from, any other's - revenue and the
// partners' money - those money may come into (redix-api #208 R3, #226 G6). The one owner of which list Add entry offers and which an entry recorded is checked against.
func OfferingOn(side structure.Side) Offering {
	if side == structure.Expenses {
		return ForExpense
	}
	return ForRevenue
}

// Offered says whether an entry actor records may name the account, active or not and held by custodian (BRS open question 4): an active one
// they hold, any active one while they may charge any account, and any active one for revenue, which any account may receive. The one owner of
// the rule the picker offers by and an entry is recorded by (findings row 357).
func Offered(isActive bool, custodian, actor uuid.UUID, chargesAny bool, offering Offering) bool {
	return isActive && (offering == ForRevenue || chargesAny || (custodian == actor && custodian != uuid.Nil))
}

// ListOf is projectID's accounts as list answers them, for caller: the rule both doors call, the app's routes and the web's home, which shows
// the ones caller holds (redix-api #165, #80 D7). The error is the database's.
func ListOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, offering Offering) ([]View, error) {
	accounts, err := read.AccountsOf(ctx, projectID)
	balances, balancesErr := Balances(ctx, read, projectID, caller.Access.Unseen(projectID))
	used, usedErr := read.AccountsUsed(ctx, projectID)
	if err := errors.Join(err, balancesErr, usedErr); err != nil {
		return nil, err
	}
	chargesAny := caller.Access.Holds(projectID, access.ChargeAnyAccount)
	var views []View
	for _, account := range accounts {
		mine := account.CustodianID == caller.UserID && account.CustodianID != uuid.Nil
		if offering != EveryAccount && !Offered(account.IsActive, account.CustodianID, caller.UserID, chargesAny, offering) {
			continue
		}
		view := View{ID: account.ID, Type: AccountType(account.Type), Name: account.Name, Balance: balances[account.ID],
			CustodianName: account.CustodianName, IsMine: mine, IsActive: account.IsActive, IsUsed: slices.Contains(used, account.ID)}
		if account.CustodianID != uuid.Nil {
			view.CustodianID = account.CustodianID.String()
		}
		views = append(views, view)
	}
	return views, nil
}

// refusalOf is why an account named name, of its type, held by custodianID, cannot be kept in c's project: invalidName,
// custodianRequired for a cash custody nobody holds, unknownCustodian for a custodian not in the project (400); nil when it can.
func refusalOf(c changes.Change, name string, typeOf int64, custodianID uuid.UUID) error {
	refusal := ""
	if _, named := naming.Named(name); !named {
		refusal = naming.Invalid
	} else if AccountType(typeOf) == CashCustody && custodianID == uuid.Nil {
		refusal = "custodianRequired"
	} else if custodianID != uuid.Nil {
		member, err := c.Q.IsMember(c.Ctx, store.IsMemberParams{ProjectID: c.ProjectID, UserID: custodianID})
		if err != nil {
			return err
		}
		if !member {
			refusal = "unknownCustodian"
		}
	}
	if refusal != "" {
		return changes.Refuse(http.StatusBadRequest, refusal)
	}
	return nil
}

func accountFields(row store.Account) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "Type": row.Type, "Name": row.Name, "IsActive": row.IsActive}
}

// custodianFields is who holds an account as History keeps it: the account, the row's key, is the line's record and not among its values.
func custodianFields(userID uuid.UUID) map[string]any { return map[string]any{"UserId": userID} }

// Add adds to c's project an account named name of type typeOf, held by custodianID - none for a bank -, as add answers it (UC-015): the rule
// both doors call, the app's route and the web's New account (redix-api #168). It is the new account's id; the refusals of refusalOf.
func Add(c changes.Change, name string, typeOf AccountType, custodianID uuid.UUID) (uuid.UUID, error) {
	if err := refusalOf(c, name, int64(typeOf), custodianID); err != nil {
		return uuid.Nil, err
	}
	named, _ := naming.Named(name)
	account := store.Account{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Type: int64(typeOf), Name: named, IsActive: true}
	if err := c.Q.SaveAccount(c.Ctx, store.SaveAccountParams(account)); err != nil {
		return uuid.Nil, err
	}
	if custodianID != uuid.Nil {
		if err := c.Q.SaveCustodian(c.Ctx, store.SaveCustodianParams{AccountID: account.ID, UserID: custodianID}); err != nil {
			return uuid.Nil, err
		}
	}
	if err := paymentmethods.TickOnEveryMethod(c, account.ID); err != nil {
		return uuid.Nil, err
	}
	return account.ID, c.Record(history.Create, "Accounts", account.ID, nil, accountFields(account))
}

// Edit names the account accountID of c's project name and hands it to custodianID, as edit answers it (UC-015): the rule both doors call,
// the app's route and the web's Edit (redix-api #168). changes.NotFound for an account not in the project; the refusals of refusalOf.
func Edit(c changes.Change, accountID uuid.UUID, name string, custodianID uuid.UUID) error {
	before, err := changes.Found(c.Q.AccountOf(c.Ctx, store.AccountOfParams{ID: accountID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	if err := refusalOf(c, name, before.Type, custodianID); err != nil {
		return err
	}
	after := before
	after.Name, _ = naming.Named(name)
	if err := c.Save("Accounts", after.ID, false, accountFields(before), accountFields(after),
		func() error { return c.Q.SaveAccount(c.Ctx, store.SaveAccountParams(after)) }); err != nil {
		return err
	}
	return handTo(c, before.ID, custodianID)
}

// handTo makes userID the one who holds the account, uuid.Nil nobody.
func handTo(c changes.Change, accountID, userID uuid.UUID) error {
	held, err := c.Q.CustodianOf(c.Ctx, accountID)
	switch {
	case err != nil:
		return err
	case len(held) == 0 && userID == uuid.Nil, len(held) > 0 && held[0].UserID == userID:
		return nil
	case userID == uuid.Nil:
		if err := c.Q.RemoveCustodian(c.Ctx, accountID); err != nil {
			return err
		}
		return c.Record(history.Update, "AccountCustodians", accountID, custodianFields(held[0].UserID), nil)
	}
	if err := c.Q.SaveCustodian(c.Ctx, store.SaveCustodianParams{AccountID: accountID, UserID: userID}); err != nil {
		return err
	}
	if len(held) == 0 {
		return c.Record(history.Update, "AccountCustodians", accountID, nil, custodianFields(userID))
	}
	return c.Record(history.Update, "AccountCustodians", accountID, map[string]any{"UserId": held[0].UserID}, map[string]any{"UserId": userID})
}

// Activate enables the account accountID of c's project, or disables it, as active says (UC-015): the rule both doors call, the app's routes and
// the web's details panel (redix-api #168). changes.NotFound for an account not in the project.
func Activate(c changes.Change, accountID uuid.UUID, active bool) error {
	before, err := changes.Found(c.Q.AccountOf(c.Ctx, store.AccountOfParams{ID: accountID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	action := history.Disable
	if active {
		action = history.Enable
	}
	after := before
	after.IsActive = active
	return c.SaveAs(action, "Accounts", after.ID, accountFields(before), accountFields(after), func() error {
		return c.Q.SaveAccount(c.Ctx, store.SaveAccountParams(after))
	})
}

// Delete deletes the account accountID of c's project, as delete answers it (BR-15): the rule both doors call, the app's route and the web's
// details panel (redix-api #168). changes.NotFound for an account not in the project; accountInUse (409) for one in use.
func Delete(c changes.Change, accountID uuid.UUID) error {
	account, err := changes.Found(c.Q.AccountOf(c.Ctx, store.AccountOfParams{ID: accountID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	used, err := c.Q.AccountsUsed(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	if slices.Contains(used, account.ID) {
		return changes.Refuse(http.StatusConflict, "accountInUse")
	}
	if err := c.Q.RemoveCustodian(c.Ctx, account.ID); err != nil {
		return err
	}
	if err := c.Q.RemoveAccountFromPaymentMethods(c.Ctx, account.ID); err != nil {
		return err
	}
	if err := c.Q.RemoveAccount(c.Ctx, account.ID); err != nil {
		return err
	}
	return c.Record(history.Delete, "Accounts", account.ID, accountFields(account), nil)
}
