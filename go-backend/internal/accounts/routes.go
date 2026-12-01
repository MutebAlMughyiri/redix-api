// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package accounts

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/settings"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
)

// CashCustody is cash a custodian holds (AccountType, FR-22); 0, the first of accountTypes, is a bank account, which nothing asks for by name.
const CashCustody AccountType = 1

var accountTypes = web.Enum{"bank", "cashCustody"}

// AccountType is what an account is: a Bank account, or cash a custodian holds (FR-21).
type AccountType int64

// MarshalJSON writes the account type by its name.
func (t AccountType) MarshalJSON() ([]byte, error) { return accountTypes.Write(int64(t)) }

// Name is the type's name, as the API writes it: bank or cashCustody.
func (t AccountType) Name() string { return accountTypes[t] }

// UnmarshalJSON reads the account type by its name or its number.
func (t *AccountType) UnmarshalJSON(data []byte) error {
	value, err := accountTypes.Read(data)
	*t = AccountType(value)
	return err
}

// NotesMaxLength is the longest notes a transfer keeps (Transfer.NotesMaxLength): the API's check, and the number the web's field holds the
// browser to and the app reads (redix-api #107 R8).
const NotesMaxLength = 1000

// Routes keeps a project's accounts.
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the accounts: reading them for whoever reads the project (BR-31), changing them for whoever holds ManageSettings, and moving money
// and checking it for whoever holds MoveMoney, in a project not finished (AC-04.1).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	const project = "/projects/{projectId:guid}"
	keeps := func(handler access.Handler) http.HandlerFunc { return gate.Changes(access.ManageSettings, handler) }
	router.Handle("GET", project+"/accounts", gate.Needs(access.ReadProject, s.list(EveryAccount)))
	router.Handle("GET", project+"/accounts/offered", gate.Needs(access.ReadProject, s.list(ForExpense)))
	router.Handle("POST", project+"/accounts", keeps(s.add))
	router.Handle("PUT", project+"/accounts/{accountId:guid}", keeps(s.edit))
	router.Handle("POST", project+"/accounts/{accountId:guid}/disable", keeps(s.activate(false)))
	router.Handle("POST", project+"/accounts/{accountId:guid}/enable", keeps(s.activate(true)))
	router.Handle("DELETE", project+"/accounts/{accountId:guid}", keeps(s.delete))
	router.Handle("POST", project+"/transfers", gate.Changes(access.MoveMoney, s.transfer))
	router.Handle("GET", project+"/reconciliations/latest", gate.Needs(access.ReadProject, s.latest))
	router.Handle("POST", project+"/reconciliations", gate.Changes(access.MoveMoney, access.Whole(s.enter)))
}

// View is an account as the lists show it, on the phone and on the web (AccountView).
type View struct {
	ID            uuid.UUID   `json:"id"`
	Type          AccountType `json:"type"`
	Name          string      `json:"name"`
	Balance       fixed.Total `json:"balance"`
	CustodianID   string      `json:"custodianId"`
	CustodianName string      `json:"custodianName"`
	IsMine        bool        `json:"isMine"`
	IsActive      bool        `json:"isActive"`
	IsUsed        bool        `json:"isUsed"`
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

// Offered says whether an entry actor records may name the account, active or not and held by custodian (BRS open question 4): an active one
// they hold, any active one while they may charge any account, and any active one for revenue, which any account may receive. The one owner of
// the rule the picker offers by and an entry is recorded by (findings row 357).
func Offered(isActive bool, custodian, actor uuid.UUID, chargesAny bool, offering Offering) bool {
	return isActive && (offering == ForRevenue || chargesAny || (custodian == actor && custodian != uuid.Nil))
}

// list is the project's accounts, banks first and then in the order they were added (AC-22.1): every one, or those an expense may be paid from
// (Offered).
func (s Routes) list(offering Offering) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, offering)
		if err != nil {
			problem.Status(w, r, http.StatusInternalServerError)
			return
		}
		web.JSON(w, r, http.StatusOK, views)
	}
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

// refusalOf is why an account named name, of its type, held by custodianID, cannot be kept in c's project (Account.RefusalOf): invalidName,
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

// custodianFields is who holds an account as History keeps it: the account, the row's key, is the line's record and not among its values, as
// HistoryRecord.Of left the key out.
func custodianFields(userID uuid.UUID) map[string]any { return map[string]any{"UserId": userID} }

// addAccountRequest is the body POST /projects/{projectId}/accounts (UC-015) reads.
type addAccountRequest struct {
	Name        string      `json:"name"`
	Type        AccountType `json:"type"`
	CustodianID uuid.UUID   `json:"custodianId,omitzero"`
}

// add adds an account, which holds nothing until an entry or a transfer moves money into it; its custodian is recorded under its line, as .NET
// recorded it.
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request addAccountRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		_, err := Add(c, request.Name, request.Type, request.CustodianID)
		return err
	})
}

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
	if err := settings.TickOnEveryMethod(c, account.ID); err != nil {
		return uuid.Nil, err
	}
	return account.ID, c.Record(history.Create, "Accounts", account.ID, nil, accountFields(account))
}

// editAccountRequest is the body PUT /projects/{projectId}/accounts/{accountId} reads (UC-015).
type editAccountRequest struct {
	Name        string    `json:"name"`
	CustodianID uuid.UUID `json:"custodianId,omitzero"`
}

// edit changes an account's name and who holds it; its type never changes. It answers as add does; each change is in History as .NET's
// AddHistoryOfChanges wrote it, the custodian's under an update whatever became of its row.
func (s Routes) edit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request editAccountRequest
	if !web.Read(w, r, &request) {
		return
	}
	accountID := web.ID(r, "accountId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Edit(c, accountID, request.Name, request.CustodianID) })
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

// handTo makes userID the one who holds the account, uuid.Nil nobody (Account.HandTo).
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

// activate disables an account, so it leaves entry and every account picker and stays in the reports (BR-15), or brings it back. Its line is
// written even when nothing changed, as .NET wrote it, since the account history shows it.
func (s Routes) activate(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		accountID := web.ID(r, "accountId")
		s.writer.Done(w, r, caller, func(c changes.Change) error { return Activate(c, accountID, active) })
	}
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
	if err := c.Q.SaveAccount(c.Ctx, store.SaveAccountParams(after)); err != nil {
		return err
	}
	was, is := history.Changed(accountFields(before), accountFields(after))
	return c.Record(action, "Accounts", after.ID, was, is)
}

// delete deletes an account nothing names: accountInUse (409) for one an entry in any status, a check or a transfer names, which is disabled
// instead (BR-15). Its history stays.
func (s Routes) delete(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	accountID := web.ID(r, "accountId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Delete(c, accountID) })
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

// TransferRequest is the body POST /projects/{projectId}/transfers reads (FR-23), and what the web's Transfer sends (redix-api #168).
type TransferRequest struct {
	FromAccountID uuid.UUID    `json:"fromAccountId"`
	ToAccountID   uuid.UUID    `json:"toAccountId"`
	Amount        fixed.Number `json:"amount" refuse:"invalidAmount"`
	Date          moment.Date  `json:"date"`
	Notes         string       `json:"notes"`
}

// transfer moves an amount from one account of the project to another (FR-23), which counts at once in both balances: unknownAccount for an
// account not in the project, then sameAccount, accountDisabled, invalidAmount for none or more than two decimals, invalidNotes past 1,000
// characters, insufficientBalance for more than the first account holds (400).
func (s Routes) transfer(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request TransferRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Transfer(c, request) })
}

// Transfer moves request's amount between two accounts of c's project, as transfer answers it (FR-23): the rule both doors call, the app's
// route and the web's Transfer (redix-api #168). Its refusals are transfer's.
func Transfer(c changes.Change, request TransferRequest) error {
	from, err := c.Q.AccountOf(c.Ctx, store.AccountOfParams{ID: request.FromAccountID, ProjectID: c.ProjectID})
	to, toErr := c.Q.AccountOf(c.Ctx, store.AccountOfParams{ID: request.ToAccountID, ProjectID: c.ProjectID})
	if err := changes.Unknown(errors.Join(err, toErr), "unknownAccount"); err != nil {
		return err
	}
	balances, err := Balances(c.Ctx, c.Q, c.ProjectID, access.Everything)
	dated, datedErr := zones.MayDate(c.Ctx, c.Q, c.ProjectID, request.Date.Time, c.Now.Time)
	if err := errors.Join(err, datedErr); err != nil {
		return err
	}
	notes := strings.TrimSpace(request.Notes)
	switch {
	case from.ID == to.ID:
		return changes.Refuse(http.StatusBadRequest, "sameAccount")
	case !from.IsActive || !to.IsActive:
		return changes.Refuse(http.StatusBadRequest, "accountDisabled")
	case request.Amount <= 0 || !request.Amount.IsAcceptableMoney():
		return changes.Refuse(http.StatusBadRequest, "invalidAmount")
	case !dated:
		return changes.Refuse(http.StatusBadRequest, "invalidDate")
	case utf8.RuneCountInString(notes) > NotesMaxLength:
		return changes.Refuse(http.StatusBadRequest, "invalidNotes")
	case request.Amount > balances[from.ID].Number():
		return changes.Refuse(http.StatusBadRequest, "insufficientBalance")
	}
	transfer := store.AddTransferParams{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, FromAccountID: from.ID, ToAccountID: to.ID, Amount: request.Amount,
		Date: request.Date, Notes: notes, CreatedByUserID: c.Actor, CreatedAt: c.Now}
	if err := c.Q.AddTransfer(c.Ctx, transfer); err != nil {
		return err
	}
	return c.Record(history.Create, "Transfers", transfer.ID, nil, map[string]any{"ProjectId": transfer.ProjectID, "FromAccountId": transfer.FromAccountID,
		"ToAccountId": transfer.ToAccountID, "Amount": transfer.Amount, "Date": transfer.Date, "Notes": transfer.Notes,
		"CreatedByUserId": transfer.CreatedByUserID, "CreatedAt": transfer.CreatedAt})
}

// Reconciliation is the accounts against the books (ReconciliationView).
type Reconciliation struct {
	At          moment.Moment    `json:"at"`
	Surplus     fixed.Total      `json:"surplus"`
	ActualTotal fixed.Total      `json:"actualTotal"`
	Difference  fixed.Total      `json:"difference"`
	Balances    []AccountBalance `json:"balances"`
}

// AccountBalance is one account in a reconciliation: what the books say it holds, and what it really held.
type AccountBalance struct {
	AccountID     uuid.UUID   `json:"accountId"`
	AccountName   string      `json:"accountName"`
	Type          AccountType `json:"type"`
	BooksBalance  fixed.Total `json:"booksBalance"`
	ActualBalance fixed.Total `json:"actualBalance"`
	WasChecked    bool        `json:"wasChecked"`
}

// LatestOf is the surplus now, the latest check's balances and the difference; with no check yet the balances are empty and the difference is
// what the surplus says is missing (UC-041, BR-08). typed are the balances of a check just entered, as they were typed, which .NET's answer
// carried; nil for one read back.
func LatestOf(ctx context.Context, q *store.Queries, projectID uuid.UUID, typed map[uuid.UUID]fixed.Total) (Reconciliation, error) {
	view, actual, err := latestActual(ctx, q, projectID, typed)
	if err != nil {
		return view, err
	}
	figures, err := FiguresOf(ctx, q, projectID, access.Everything)
	if err != nil {
		return view, err
	}
	accounts, err := q.AccountsOf(ctx, projectID)
	moved, movedErr := Balances(ctx, q, projectID, access.Everything)
	for _, account := range accounts {
		held, checked := actual[account.ID]
		if account.IsActive || checked {
			view.Balances = append(view.Balances, AccountBalance{AccountID: account.ID, AccountName: account.Name, Type: AccountType(account.Type),
				BooksBalance: moved[account.ID], ActualBalance: held, WasChecked: checked})
		}
	}
	view.Surplus = figures.Surplus()
	view.Difference = view.ActualTotal.Minus(view.Surplus)
	return view, errors.Join(err, movedErr)
}

// latest is the project's latest reconciliation: the surplus, the latest balances and their difference (UC-040).
func (s Routes) latest(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	view, err := LatestOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), nil)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, view)
}

// Actual is what an account really held, as it was typed (ActualBalanceRequest).
type Actual struct {
	AccountID     uuid.UUID   `json:"accountId"`
	ActualBalance fixed.Typed `json:"actualBalance"`
}

// Enter keeps what each account really holds as one check of the change's project (FR-24, ReconciliationsEndpoints.EnterAsync): unknownAccount
// for an account not in the project, invalidAmount for more than two decimals, nothingCounted when no account is (400). It may leave accounts
// out, each shown unchecked (the owner, 24 Nov 2026, redix-api #107 D1). The one way a check is kept, by hand or by a project file's load.
func Enter(c changes.Change, balances []Actual) error {
	accounts, err := c.Q.AccountsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	if len(balances) == 0 {
		return changes.Refuse(http.StatusBadRequest, "nothingCounted")
	}
	for _, row := range balances {
		if !slices.ContainsFunc(accounts, func(account store.AccountsOfRow) bool { return account.ID == row.AccountID }) {
			return changes.Refuse(http.StatusBadRequest, "unknownAccount")
		}
	}
	for _, row := range balances {
		if !row.ActualBalance.IsAcceptableMoney() {
			return changes.Refuse(http.StatusBadRequest, "invalidAmount")
		}
	}
	check := store.AddReconciliationParams{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, At: c.Now, UserID: c.Actor}
	if err := c.Q.AddReconciliation(c.Ctx, check); err != nil {
		return err
	}
	for _, row := range balances {
		if err := c.Q.AddReconciliationBalance(c.Ctx, store.AddReconciliationBalanceParams{ReconciliationID: check.ID, AccountID: row.AccountID,
			ActualBalance: row.ActualBalance.Number}); err != nil {
			return err
		}
	}
	return c.Record(history.Create, "Reconciliations", check.ID, nil, map[string]any{"ProjectId": check.ProjectID, "At": check.At, "UserId": check.UserID})
}

// reconciliationRequest is the body POST /projects/{projectId}/reconciliations reads (UC-040).
type reconciliationRequest struct {
	Balances []Actual `json:"balances" refuse:"invalidAmount"`
}

// enter keeps a check as Enter does, and answers the accounts against the books, each balance as it was typed.
func (s Routes) enter(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reconciliationRequest
	if !web.Read(w, r, &request) {
		return
	}
	entered := s.writer.Write(w, r, caller, func(c changes.Change) error { return Enter(c, request.Balances) })
	if !entered {
		return
	}
	typed := map[uuid.UUID]fixed.Total{}
	for _, row := range request.Balances {
		typed[row.AccountID] = row.ActualBalance.Total()
	}
	view, err := LatestOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), typed)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, view)
}

// Reconciled is when the project's latest check was made, the zero moment for none yet, and what it differs from the surplus (UC-041, BR-08): what
// the summary and the periodic report show of it.
func Reconciled(ctx context.Context, q *store.Queries, projectID uuid.UUID) (moment.Moment, fixed.Total, error) {
	view, _, err := latestActual(ctx, q, projectID, nil)
	if err != nil {
		return moment.Moment{}, fixed.Total{}, err
	}
	figures, err := FiguresOf(ctx, q, projectID, access.Everything)
	if err != nil {
		return moment.Moment{}, fixed.Total{}, err
	}
	return view.At, view.ActualTotal.Minus(figures.Surplus()), nil
}

// latestActual is the project's latest check, its moment and actual total in a Reconciliation, and each account's actual balance, typed's
// standing in for those just entered: what LatestOf and Reconciled share, Reconciled reading no account's books (findings row 354).
func latestActual(ctx context.Context, q *store.Queries, projectID uuid.UUID, typed map[uuid.UUID]fixed.Total) (Reconciliation, map[uuid.UUID]fixed.Total, error) {
	latest, err := q.LatestReconciliation(ctx, projectID)
	if err != nil {
		return Reconciliation{}, nil, err
	}
	view, actual := Reconciliation{}, map[uuid.UUID]fixed.Total{}
	for _, check := range latest {
		view.At = check.At
		balances, err := q.BalancesOf(ctx, check.ID)
		if err != nil {
			return view, actual, err
		}
		for _, row := range balances {
			actual[row.AccountID] = fixed.Counted(row.ActualBalance)
			if as, given := typed[row.AccountID]; given {
				actual[row.AccountID] = as
			}
			view.ActualTotal = view.ActualTotal.Plus(actual[row.AccountID])
		}
	}
	return view, actual, nil
}
