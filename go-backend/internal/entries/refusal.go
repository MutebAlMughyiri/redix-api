// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"sync"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// refusedOver is a refusal of a recorded entry, which names the column it was refused over, "" for none.
func refusedOver(status int, code, column string) error {
	return changes.RefuseOver(status, code, "columnKey", column)
}

// projectFacts is what refusal checks an entry against in its project: its accounts, its payment methods and the days its money may be dated,
// each read the first time an entry asks it and kept for the entries after, so a project file's rows read them once, not once each (redix-api #240).
type projectFacts struct {
	accounts func() ([]store.AccountsOfRow, error)
	methods  func() ([]store.PaymentMethod, error)
	days     func() (zones.Days, error)
}

// projectFactsOf is the facts of c's project, read when first asked.
func projectFactsOf(c changes.Change) projectFacts {
	return projectFacts{
		accounts: sync.OnceValues(func() ([]store.AccountsOfRow, error) { return c.Q.AccountsOf(c.Ctx, c.ProjectID) }),
		methods:  sync.OnceValues(func() ([]store.PaymentMethod, error) { return c.Q.PaymentMethodsOf(c.Ctx, c.ProjectID) }),
		days:     sync.OnceValues(func() (zones.Days, error) { return zones.DaysOf(c.Ctx, c.Q, c.ProjectID) }),
	}
}

// refusal is why typed cannot go into t: the facts - unknownColumn for one its columns do not ask (R8, G10),
// unknownPaymentMethod, accountNotOffered, accountNotForMethod, unknownAttachment; what was typed - invalidDescription, invalidAmount for one
// not above zero (UC-013); the date, invalidDate (BR-12); unknownSupplier; the columns - unknownColumn, invalidColumnValue, requiredColumnMissing on sending
// (FR-41); and invoiceAlreadyAttached (409) for a file on another entry (BR-22). Each names its column, "" for none.
func refusal(c changes.Change, facts projectFacts, typed Request, t table, editing uuid.UUID) error {
	code, err := firstRefusal(c, facts, typed, t)
	if err != nil {
		return err
	}
	if code != "" {
		return refusedOver(http.StatusBadRequest, code, "")
	}
	if reason, column := refusalOfColumns(typed, t.columns); reason != "" {
		return refusedOver(http.StatusBadRequest, reason, column)
	}
	if typed.AttachmentID == uuid.Nil {
		return nil
	}
	onAnother, err := fileOnAnotherEntry(c, typed.AttachmentID, editing)
	if err != nil || !onAnother {
		return err
	}
	return refusedOver(http.StatusConflict, "invoiceAlreadyAttached", "")
}

// firstRefusal is the first of refusal's checks that refuses typed, in their order: the facts (refusalOfFacts), what was typed (refusalOfTyped),
// the date (refusalOfDate), then the supplier (refusalOfSupplier); "" when none does.
func firstRefusal(c changes.Change, facts projectFacts, typed Request, t table) (string, error) {
	if code, err := refusalOfFacts(c, facts, typed, t); code != "" || err != nil {
		return code, err
	}
	if code := refusalOfTyped(typed); code != "" {
		return code, nil
	}
	if code, err := refusalOfDate(c, facts, typed); code != "" || err != nil {
		return code, err
	}
	return refusalOfSupplier(c, typed)
}

// refusalOfDate is invalidDate for a day the project's money may not be dated, outside its first day to today in its time zone (BR-12).
func refusalOfDate(c changes.Change, facts projectFacts, typed Request) (string, error) {
	days, err := facts.days()
	if err != nil || days.Hold(typed.Date.Time, c.Now.Time) {
		return "", err
	}
	return "invalidDate", nil
}

// refusalOfFacts is why typed names what t or the project does not hold, the first of refusal's facts: unknownColumn for a column t does not ask
// (R8, G10), then the payment method's (refusalOfMethod), the account's (refusalOfAccount), and unknownAttachment for a file the project lacks.
func refusalOfFacts(c changes.Change, facts projectFacts, typed Request, t table) (string, error) {
	if typed.givesMoreThan(t.columns) {
		return "unknownColumn", nil
	}
	if code, err := refusalOfMethod(facts, typed); code != "" || err != nil {
		return code, err
	}
	if code, err := refusalOfAccount(c, facts, typed, t); code != "" || err != nil {
		return code, err
	}
	if typed.AttachmentID == uuid.Nil {
		return "", nil
	}
	if _, err := c.Q.AttachmentOf(c.Ctx, store.AttachmentOfParams{ID: typed.AttachmentID, ProjectID: c.ProjectID}); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "unknownAttachment", nil
		}
		return "", err
	}
	return "", nil
}

// refusalOfMethod is unknownPaymentMethod for a method named that is not one the project offers; naming none is no refusal (R8).
func refusalOfMethod(facts projectFacts, typed Request) (string, error) {
	if typed.PaymentMethodID == uuid.Nil {
		return "", nil
	}
	methods, err := facts.methods()
	if err != nil || slices.ContainsFunc(methods, func(method store.PaymentMethod) bool { return method.ID == typed.PaymentMethodID && method.IsActive }) {
		return "", err
	}
	return "unknownPaymentMethod", nil
}

// refusalOfAccount is accountNotOffered for an account named that the actor may not move money in, and accountNotForMethod for one the method named
// does not pay from; naming none is no refusal (R8).
func refusalOfAccount(c changes.Change, facts projectFacts, typed Request, t table) (string, error) {
	if typed.AccountID == uuid.Nil {
		return "", nil
	}
	listed, err := facts.accounts()
	if err != nil {
		return "", err
	}
	chargesAny, offering := c.Access.Holds(c.ProjectID, access.ChargeAnyAccount), accounts.OfferingOn(structure.Side(t.item.Side))
	if !slices.ContainsFunc(listed, func(account store.AccountsOfRow) bool {
		return account.ID == typed.AccountID && accounts.Offered(account.IsActive, account.CustodianID, c.Actor, chargesAny, offering)
	}) {
		return "accountNotOffered", nil
	}
	if typed.PaymentMethodID == uuid.Nil {
		return "", nil
	}
	paysFrom, err := c.Q.MethodPaysFrom(c.Ctx, store.MethodPaysFromParams{PaymentMethodID: typed.PaymentMethodID, AccountID: typed.AccountID})
	if err != nil || paysFrom {
		return "", err
	}
	return "accountNotForMethod", nil
}

// refusalOfSupplier is unknownSupplier for a supplier named that the caller may not use, as the suppliers' own rule says (suppliers.MayName, BR-19,
// findings row 356); naming none is no refusal (redix-api #129).
func refusalOfSupplier(c changes.Change, typed Request) (string, error) {
	if typed.SupplierID == uuid.Nil {
		return "", nil
	}
	mayName, err := suppliers.MayName(c.Ctx, c.Q, c.ProjectID, typed.SupplierID, c.Actor, c.Access)
	if err != nil || mayName {
		return "", err
	}
	return "unknownSupplier", nil
}

// refusalOfTyped is why what was typed cannot be kept, the second of refusal's checks: invalidDescription, and invalidAmount for one not above
// zero (UC-013). No sign asks a description, and a table that needs the movement type requires its column (redix-api #211 D2, D5).
func refusalOfTyped(typed Request) string {
	if tooLong(typed.description(), DescriptionMaxLength) {
		return "invalidDescription"
	}
	if !typed.Amount.IsAcceptableMoney() || typed.Amount <= 0 {
		return "invalidAmount"
	}
	return ""
}

// refusalOfColumns is why typed's column values do not fit columns, the ones its table asks, or, when sending, a required one is empty (FR-41), and
// the column's key; "" when they fit. Every column whose value the entry keeps is checked the same way, whatever it is (redix-api #129, R5).
func refusalOfColumns(typed Request, columns []structure.Column) (string, string) {
	values := typed.kept()
	for _, key := range values.Keys {
		column, asked := structure.Keyed(columns, key)
		if !asked {
			return "unknownColumn", key
		}
		if !column.Accepts(values.Values[key]) {
			return "invalidColumnValue", key
		}
	}
	if !typed.Submit {
		return "", ""
	}
	if missing := missingOf(typed, columns); len(missing) > 0 {
		return "requiredColumnMissing", missing[0]
	}
	return "", ""
}

// missingOf is the keys of the required columns typed gives nothing, in their order.
func missingOf(typed Request, columns []structure.Column) []string {
	var missing []string
	for _, column := range columns {
		if column.IsRequired && !typed.gives(column) {
			missing = append(missing, column.Key)
		}
	}
	return missing
}

// fileOnAnotherEntry says whether the file, or the same bytes, is on an entry of the project other than editing already (BR-22).
func fileOnAnotherEntry(c changes.Change, attachmentID, editing uuid.UUID) (bool, error) {
	attachment, err := c.Q.AttachmentOf(c.Ctx, store.AttachmentOfParams{ID: attachmentID, ProjectID: c.ProjectID})
	if err != nil {
		return false, err
	}
	return c.Q.FileOnAnotherEntry(c.Ctx, store.FileOnAnotherEntryParams{ProjectID: c.ProjectID, Sha256: attachment.Sha256, Editing: editing})
}
