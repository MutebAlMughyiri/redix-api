// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package suppliers keeps a project's register of suppliers (UC-017, FR-06), the search of it (UC-018, FR-43), and a supplier added from the
// field (UC-019, FR-44). There is no delete: what is no longer wanted is disabled (BR-15). (redix-api #140.)
package suppliers

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

// Where a supplier stands: anyone may pick an approved one; one added from the field waits for whoever approves suppliers.
const (
	approved int64 = iota
	pendingApproval
)

var statuses = web.Enum{"approved", "pendingApproval"}

const (
	// generalCashName is the supplier every register starts with, for paying cash to no one in particular.
	generalCashName = "مورد نقدي عام"
	// VatNumberMaxLength is the most digits a VAT number has (BR-16): the API's check, and the number the web's field holds the browser to and
	// the app reads (redix-api #107 R8).
	VatNumberMaxLength = 20
	searchMinLength    = 3
	searchLimit        = 20
)

// AddGeneralCash starts projectID's register with the general cash supplier, added in the name of createdBy. Like
// the structure it comes with, it has no History line of its own: the approval's line is the record.
func AddGeneralCash(ctx context.Context, q *store.Queries, projectID, createdBy uuid.UUID) error {
	return q.SaveSupplier(ctx, store.SaveSupplierParams{ID: uuid.Must(uuid.NewV7()), ProjectID: projectID, Name: generalCashName,
		NormalizedName: spelling.Normalize(generalCashName), Status: approved, IsActive: true, IsGeneralCash: true, CreatedByUserID: createdBy})
}

// Routes keeps a project's register.
type Routes struct {
	database db.DB
	writer   changes.Writer
	paging   config.Paging
}

// Map routes the register, each action for whoever holds its own permission (redix-api #208 R3), a change in a project not finished (AC-04.1);
// searching it for whoever reads the project, as Add entry's picker does.
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock, paging config.Paging) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}, paging: paging}
	const suppliers = "/projects/{projectId:guid}/suppliers"
	// Lists the project's suppliers by name, disabled ones included, a page at a time after the supplier before names, take of them; text keeps those
	// whose name, VAT number or mobile holds it.
	router.Handle("GET", suppliers, gate.Needs(access.SeeSuppliers, s.list))
	// Finds the suppliers the caller's entry may pick whose name or VAT number holds text, at most twenty, those on most of the caller's purchases
	// first. Fewer than three letters narrow nothing.
	router.Handle("GET", suppliers+"/search", gate.Needs(access.ReadProject, s.search))
	// Adds a supplier to the project.
	router.Handle("POST", suppliers, gate.Changes(access.AddSupplier, s.add))
	// Changes a supplier's name, VAT number and mobile.
	router.Handle("PUT", suppliers+"/{supplierId:guid}", gate.Changes(access.EditSuppliers, s.edit))
	// Disables a supplier: it leaves entry and stays in the reports; the general cash supplier cannot be disabled.
	router.Handle("POST", suppliers+"/{supplierId:guid}/disable", gate.Changes(access.DisableSuppliers, s.activate(false)))
	// Enables a disabled supplier again.
	router.Handle("POST", suppliers+"/{supplierId:guid}/enable", gate.Changes(access.DisableSuppliers, s.activate(true)))
}

// View is a supplier as the app shows it; timesUsed counts the caller's purchases naming it, in a search.
type View struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	VatNumber string    `json:"vatNumber"`
	Mobile    string    `json:"mobile"`
	Status    status    `json:"status"`
	IsActive  bool      `json:"isActive"`
	TimesUsed int64     `json:"timesUsed"`
}

// Key names a supplier on a page, as the next page's before names it (redix-api #235 R2).
func (v View) Key() string { return v.ID.String() }

type status int64

// MarshalJSON writes the status by its name.
func (s status) MarshalJSON() ([]byte, error) { return statuses.Write(int64(s)) }

func viewOf(row store.SuppliersOfRow, counted bool) View {
	view := View{ID: row.ID, Name: row.Name, VatNumber: row.VatNumber, Mobile: row.Mobile, Status: status(row.Status), IsActive: row.IsActive}
	if counted {
		view.TimesUsed = row.TimesUsed
	}
	return view
}

// list is a page of the project's suppliers, disabled ones included, by name, those the search keeps (redix-api #235).
func (s Routes) list(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	config.AnswerPage(w, r, s.paging, Searched(views, r.URL.Query().Get("text")), err)
}

// Searched is what Suppliers' search keeps of views, in their order: those whose name, VAT number or mobile holds text as spelling reads it
// (FR-43), every one while nothing is typed. The rule both doors call, the app's route and the web's Suppliers (redix-api #235 D7).
func Searched(views []View, text string) []View {
	return slices.DeleteFunc(slices.Clone(views), func(view View) bool { return !spelling.Holds(text, 0, view.Name, view.VatNumber, view.Mobile) })
}

// ListOf is every supplier of projectID, disabled ones included, by name, as list answers them: the rule both doors call, the app's route and
// the web's Suppliers (redix-api #170). The error is the database's.
func ListOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]View, error) {
	rows, err := read.SuppliersOf(ctx, store.SuppliersOfParams{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	var views []View
	for _, row := range rows {
		views = append(views, viewOf(row, false))
	}
	return views, nil
}

// Pending says whether the supplier waits for whoever approves suppliers: added from the field, until the first expense on it is approved.
func (v View) Pending() bool { return int64(v.Status) == pendingApproval }

// search is what the caller's entry may pick (AC-43.1): the active suppliers that are approved, that they added, or any waiting one for whoever
// approves suppliers, whose name - read as spelling reads it - or VAT number holds text; those on most of the caller's purchases first, then by
// name, at most twenty. Fewer than three letters narrow nothing down. The supplier the query's supplier names comes first whatever text holds, so
// an entry being changed keeps the supplier it holds, as the web's Add entry keeps it (findings row 637).
func (s Routes) search(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	chosen, _ := uuid.Parse(r.URL.Query().Get("supplier"))
	views, err := Search(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query().Get("text"), chosen)
	web.Reply(w, r, views, err)
}

// offered says whether a supplier, active or not, of status, added by addedBy, may be named in a purchase by actor (BR-19): one approved, one they
// added themselves, or any while they hold ApproveSuppliers (redix-api #208 D9). The one owner of the rule Search offers by and a purchase is
// recorded by (findings row 356).
func offered(isActive bool, status int64, addedBy, actor uuid.UUID, approves bool) bool {
	return isActive && (status == approved || addedBy == actor || approves)
}

// MayName says whether actor, with the permissions in held, may name the supplier supplierID in a purchase of projectID, as Search offers it (BR-19);
// one the project does not hold may not be named. The error is the database's.
func MayName(ctx context.Context, read *store.Queries, projectID, supplierID, actor uuid.UUID, held access.Access) (bool, error) {
	supplier, err := read.SupplierOf(ctx, store.SupplierOfParams{ID: supplierID, ProjectID: projectID})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return offered(supplier.IsActive, supplier.Status, supplier.CreatedByUserID, actor, held.Holds(projectID, access.ApproveSuppliers)), nil
}

// Search is the suppliers caller may name in projectID's purchase whose name or VAT number holds text, as search answers them, after the one
// chosen names whatever text holds, so a form drawn again keeps the supplier it holds: a changed entry's, though it is not among the twenty
// offered. The chosen one is answered only when caller may name it or an entry they see holds it, so its id alone shows nobody a pending or
// disabled supplier (the owner, 27 Dec 2026, findings row 652). The rule both doors call, the app's route and the web's Add entry (redix-api
// #166). The error is the database's.
func Search(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, text string, chosen uuid.UUID) ([]View, error) {
	rows, err := read.SuppliersOf(ctx, store.SuppliersOfParams{ProjectID: projectID, UserID: caller.UserID})
	if err != nil {
		return nil, err
	}
	keepsChosen, err := heldBySeenEntry(ctx, read, projectID, caller, chosen)
	if err != nil {
		return nil, err
	}
	approves := caller.Access.Holds(projectID, access.ApproveSuppliers)
	typed := strings.TrimSpace(text)
	normalized := strings.ToLower(spelling.Normalize(typed))
	narrowsNothing := utf8.RuneCountInString(normalized) < searchMinLength
	var found []store.SuppliersOfRow
	var views []View
	for _, row := range rows {
		mayName := offered(row.IsActive, row.Status, row.CreatedByUserID, caller.UserID, approves)
		if row.ID == chosen && (mayName || keepsChosen) {
			views = append(views, viewOf(row, true))
			continue
		}
		holds := narrowsNothing || strings.Contains(strings.ToLower(row.NormalizedName), normalized) || strings.Contains(row.VatNumber, typed)
		if mayName && holds {
			found = append(found, row)
		}
	}
	slices.SortStableFunc(found, func(a, b store.SuppliersOfRow) int { return int(b.TimesUsed - a.TimesUsed) })
	for _, row := range found[:min(len(found), searchLimit)] {
		views = append(views, viewOf(row, true))
	}
	return views, nil
}

// heldBySeenEntry says whether an entry of projectID that caller sees holds supplierID (access.Caller.SeesEntry); false for none chosen.
func heldBySeenEntry(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, supplierID uuid.UUID) (bool, error) {
	if supplierID == uuid.Nil {
		return false, nil
	}
	holding, err := read.EntriesHoldingSupplier(ctx, store.EntriesHoldingSupplierParams{SupplierID: supplierID, ProjectID: projectID, Removed: ledger.Removed})
	return slices.ContainsFunc(holding, func(entry store.EntriesHoldingSupplierRow) bool {
		return caller.SeesEntry(projectID, entry.TableID, entry.CreatedByUserID, entry.Status == ledger.Draft)
	}), err
}

// Request is a supplier as a person types it.
type Request struct {
	Name      string `json:"name"`
	VatNumber string `json:"vatNumber,omitzero"`
	Mobile    string `json:"mobile,omitzero"`
}

// refusalOf is why typed cannot be a supplier; nil when it can: invalidName, invalidVatNumber for anything but at most
// twenty digits (BR-16), and invalidMobile (400). Two suppliers may share a VAT number (the owner, 24 Nov 2026, redix-api #107 D1).
func refusalOf(typed Request) error {
	_, named := naming.Named(typed.Name)
	vatNumber := strings.TrimSpace(typed.VatNumber)
	switch {
	case !named:
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	case len(vatNumber) > VatNumberMaxLength || strings.IndexFunc(vatNumber, func(c rune) bool { return c < '0' || c > '9' }) >= 0:
		return changes.Refuse(http.StatusBadRequest, "invalidVatNumber")
	case !users.IsAcceptableMobile(strings.TrimSpace(typed.Mobile)):
		return changes.Refuse(http.StatusBadRequest, "invalidMobile")
	}
	return nil
}

func fields(row store.Supplier) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "Name": row.Name, "NormalizedName": row.NormalizedName, "VatNumber": row.VatNumber,
		"Mobile": row.Mobile, "Status": row.Status, "IsActive": row.IsActive, "IsGeneralCash": row.IsGeneralCash, "CreatedByUserId": row.CreatedByUserID}
}

func save(c changes.Change, before, after store.Supplier) error {
	return c.Save("Suppliers", after.ID, before.ID == uuid.Nil, fields(before), fields(after),
		func() error { return c.Q.SaveSupplier(c.Ctx, store.SaveSupplierParams(after)) })
}

// typedInto is supplier as typed changes it: its name, kept with its search form, VAT number and mobile, each trimmed.
func typedInto(supplier store.Supplier, typed Request) store.Supplier {
	supplier.Name, _ = naming.Named(typed.Name)
	supplier.NormalizedName = spelling.Normalize(supplier.Name)
	supplier.VatNumber, supplier.Mobile = strings.TrimSpace(typed.VatNumber), strings.TrimSpace(typed.Mobile)
	return supplier
}

// ApproveWaiting approves the supplier supplierID of the change's project while it waits, with its History line, as approving an entry that
// names it does (AC-44.1); nothing for one approved already.
func ApproveWaiting(c changes.Change, supplierID uuid.UUID) error {
	after, err := c.Q.SupplierOf(c.Ctx, store.SupplierOfParams{ID: supplierID, ProjectID: c.ProjectID})
	if err != nil || after.Status != pendingApproval {
		return err
	}
	before := after
	after.Status = approved
	if err := c.Q.SaveSupplier(c.Ctx, store.SaveSupplierParams(after)); err != nil {
		return err
	}
	return c.Record(history.Update, "Suppliers", after.ID, map[string]any{"Status": before.Status}, map[string]any{"Status": after.Status})
}

// IsApproved says whether a supplier of status is in its project's register, approved.
func IsApproved(status int64) bool { return status == approved }

// Add adds a supplier to the change's project, approved for whoever holds ApproveSuppliers and otherwise waiting for approval (FR-44, #208 D9), refused
// as refusalOf says: the one way a supplier is added, by hand or by a project file's load.
func Add(c changes.Change, request Request) (store.Supplier, error) {
	if err := refusalOf(request); err != nil {
		return store.Supplier{}, err
	}
	supplier := store.Supplier{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Status: pendingApproval, IsActive: true, CreatedByUserID: c.Actor}
	if c.Access.Holds(c.ProjectID, access.ApproveSuppliers) {
		supplier.Status = approved
	}
	supplier = typedInto(supplier, request)
	return supplier, save(c, store.Supplier{}, supplier)
}

// add adds a supplier as Add does; 201 with it.
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request Request
	if !web.Read(w, r, &request) {
		return
	}
	var supplier store.Supplier
	if !s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		supplier, err = Add(c, request)
		return err
	}) {
		return
	}
	projectID := web.ID(r, "projectId")
	rows, err := s.database.Queries().SuppliersOf(r.Context(), store.SuppliersOfParams{ProjectID: projectID})
	at := slices.IndexFunc(rows, func(row store.SuppliersOfRow) bool { return row.ID == supplier.ID })
	if err == nil && at < 0 {
		err = errors.New("the supplier just added is not in its project's list")
	}
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	w.Header().Set("Location", "/projects/"+projectID.String()+"/suppliers/"+supplier.ID.String())
	web.JSON(w, r, http.StatusCreated, viewOf(rows[at], false))
}

// edit changes a supplier's name, VAT number and mobile: 404 for one the project does not hold, refused as add is, a supplier
// keeping its own number.
func (s Routes) edit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request Request
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Edit(c, web.ID(r, "supplierId"), request) })
}

// Edit changes the supplier supplierID of the change's project as request types it, as edit does: the rule both doors call, the app's route
// and the web's Suppliers (redix-api #170). notFound (404) for one the project does not hold, refused as by Add.
func Edit(c changes.Change, supplierID uuid.UUID, request Request) error {
	before, err := changes.Found(c.Q.SupplierOf(c.Ctx, store.SupplierOfParams{ID: supplierID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	if err := refusalOf(request); err != nil {
		return err
	}
	return save(c, before, typedInto(before, request))
}

// activate disables a supplier, so it leaves entry and stays in the reports (BR-15), or brings it back: generalCashSupplier (409) for disabling
// the general cash supplier, which an expense with no supplier picks.
func (s Routes) activate(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return Activate(c, web.ID(r, "supplierId"), active) })
	}
}

// Activate disables the supplier supplierID of the change's project, or brings it back, as activate does: the rule both doors call, the app's
// routes and the web's Suppliers (redix-api #170). notFound (404) for one the project does not hold; generalCashSupplier (409) for disabling the
// general cash supplier.
func Activate(c changes.Change, supplierID uuid.UUID, active bool) error {
	before, err := changes.Found(c.Q.SupplierOf(c.Ctx, store.SupplierOfParams{ID: supplierID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	if before.IsGeneralCash && !active {
		return changes.Refuse(http.StatusConflict, "generalCashSupplier")
	}
	after := before
	after.IsActive = active
	return save(c, before, after)
}
