// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package partners keeps a project's partners (UC-016) and their capital (UC-042 to UC-044, FR-25 to FR-27): added as tables of the project's
// capital item (redix-api #109), read by whoever may see them (BR-31), deleted softly at zero capital (redix-api #100) (PartnersEndpoints,
// CapitalEndpoints; redix-api #140).
package partners

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// balances is each partner's capital from their approved movements (CapitalEndpoints.BalancesAsync, BR-05): in less out.
func balances(movements []store.CapitalMovementsRow) map[uuid.UUID]fixed.Total {
	held := map[uuid.UUID]fixed.Total{}
	for _, row := range movements {
		if row.Status != ledger.Approved {
			continue
		}
		held[row.PartnerID] = held[row.PartnerID].Plus(ledger.Signed(row.Kind, fixed.Counted(row.Amount)))
	}
	return held
}

// deletable is the kept partners the caller may delete (PartnersEndpoints.DeletableAsync): at zero capital, with nothing waiting or rejected naming
// them, and no draft of anyone else's - their own going with the partner, which only whoever deletes entries may do (findings rows 199, 202).
func deletable(partners []store.Partner, movements []store.CapitalMovementsRow, caller access.Caller, projectID uuid.UUID) map[uuid.UUID]bool {
	held := balances(movements)
	blocked := map[uuid.UUID]bool{}
	for _, row := range movements {
		othersDraft := row.Status == ledger.Draft && (row.CreatedByUserID != caller.UserID || !caller.Access.Holds(projectID, access.DeleteEntries))
		if row.Status == ledger.PendingApproval || row.Status == ledger.Rejected || othersDraft {
			blocked[row.PartnerID] = true
		}
	}
	may := map[uuid.UUID]bool{}
	for _, partner := range partners {
		may[partner.ID] = !partner.IsDeleted && held[partner.ID].Number() == 0 && !blocked[partner.ID]
	}
	return may
}

// Draft is part of what GET /projects/{projectId}/partners (UC-016) answers.
type Draft struct {
	EntryDate moment.Date  `json:"entryDate"`
	Amount    fixed.Number `json:"amount"`
}

// View is a partner as GET /projects/{projectId}/partners (UC-016) answers them, and as the web's Partners lists them (redix-api #169).
type View struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	UserID       string    `json:"userId"`
	UserName     string    `json:"userName"`
	MayDelete    bool      `json:"mayDelete"`
	OthersDrafts []string  `json:"othersDrafts"`
	MyDrafts     []Draft   `json:"myDrafts"`
}

// ListOf is projectID's partners caller sees, as list answers them: the rule both doors call, the app's route and the web's Partners (redix-api
// #169). The error is the database's.
func ListOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller) ([]View, error) {
	partners, err := read.PartnersOf(ctx, projectID)
	movements, movementsErr := read.CapitalMovements(ctx, projectID)
	logins, loginsErr := read.PartnerLogins(ctx, projectID)
	names, namesErr := read.UserNames(ctx)
	if err := errors.Join(err, movementsErr, loginsErr, namesErr); err != nil {
		return nil, err
	}
	nameOf := map[uuid.UUID]string{}
	for _, row := range names {
		nameOf[row.ID] = row.DisplayName
	}
	may := deletable(partners, movements, caller, projectID)
	var views []View
	for _, partner := range partners {
		if partner.IsDeleted || !caller.Access.Sees(projectID, partner.ID) {
			continue
		}
		one := View{ID: partner.ID, Name: partner.Name, MayDelete: may[partner.ID]}
		for _, login := range logins {
			if login.PartnerID == partner.ID {
				one.UserID, one.UserName = login.UserID.String(), nameOf[login.UserID]
			}
		}
		for _, row := range movements {
			if row.PartnerID != partner.ID || row.Status != ledger.Draft {
				continue
			}
			if row.CreatedByUserID == caller.UserID {
				one.MyDrafts = append(one.MyDrafts, Draft{EntryDate: row.EntryDate, Amount: row.Amount})
			} else if author := nameOf[row.CreatedByUserID]; caller.Access.Holds(projectID, access.ManageSettings) && !slices.Contains(one.OthersDrafts, author) {
				one.OthersDrafts = append(one.OthersDrafts, author)
			}
		}
		views = append(views, one)
	}
	return views, nil
}

func fields(partner store.Partner) map[string]any {
	return map[string]any{"ProjectId": partner.ProjectID, "Name": partner.Name, "SortOrder": partner.SortOrder, "IsDeleted": partner.IsDeleted}
}

// refusalOfLogin is why userID cannot be partnerID's own login (LoginRefusalAsync): unknownUser for someone not in the project, userTaken for
// another partner's login; "" for none.
func refusalOfLogin(c changes.Change, partnerID, userID uuid.UUID) (string, error) {
	if userID == uuid.Nil {
		return "", nil
	}
	member, err := c.Q.IsMember(c.Ctx, store.IsMemberParams{ProjectID: c.ProjectID, UserID: userID})
	if err != nil || !member {
		return "unknownUser", err
	}
	logins, err := c.Q.PartnerLogins(c.Ctx, c.ProjectID)
	if slices.ContainsFunc(logins, func(login store.PartnerUser) bool { return login.UserID == userID && login.PartnerID != partnerID }) {
		return "userTaken", err
	}
	return "", err
}

// Create adds the partner typed as name, with login as their own login unless it is uuid.Nil, as add answers it: invalidName for a name not 1 to
// 100 letters, then the refusals of Add. The rule both doors call, the app's route and the web's New partner (redix-api #169).
func Create(c changes.Change, name string, login uuid.UUID) (uuid.UUID, error) {
	named, ok := naming.Named(name)
	if !ok {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	return Add(c, named, login)
}

// Add adds the partner named name, with login as their own login unless it is uuid.Nil, as the last table of the change's project's capital item
// (PartnersEndpoints.AddAsync): itemNotOffered, unknownUser, userTaken (400). The one way a partner is added, by hand or by a project file's load.
func Add(c changes.Change, name string, login uuid.UUID) (uuid.UUID, error) {
	capitalItem, err := structure.CapitalItemOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return uuid.Nil, err
	}
	offered, err := structure.Offers(c.Ctx, c.Q, c.ProjectID, capitalItem, structure.Capital)
	if err != nil || !offered {
		return uuid.Nil, orRefused(err, "itemNotOffered")
	}
	if code, err := refusalOfLogin(c, uuid.Nil, login); err != nil || code != "" {
		return uuid.Nil, orRefused(err, code)
	}
	place, err := structure.NextTablePlace(c.Ctx, c.Q, capitalItem)
	if err != nil {
		return uuid.Nil, err
	}
	partnerID, err := Declare(c, name, place)
	if err != nil || login == uuid.Nil {
		return partnerID, err
	}
	if err := c.Q.SavePartnerLogin(c.Ctx, store.SavePartnerLoginParams{PartnerID: partnerID, ProjectID: c.ProjectID, UserID: login}); err != nil {
		return uuid.Nil, err
	}
	return partnerID, c.Record(history.Create, "PartnerUsers", partnerID, nil, map[string]any{"ProjectId": c.ProjectID, "UserId": login})
}

// Declare keeps the partner named name at place among the change's project's capital tables, with its History line of creation: the one way a partner is
// saved new, which Add calls and a registration calls for each partner it declares, so the partner history shows when every partner was added
// (findings row 294).
func Declare(c changes.Change, name string, place int64) (uuid.UUID, error) {
	partner := store.Partner{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Name: name, SortOrder: place}
	if err := c.Q.SavePartner(c.Ctx, store.SavePartnerParams(partner)); err != nil {
		return uuid.Nil, err
	}
	return partner.ID, c.Record(history.Create, "Partners", partner.ID, nil, fields(partner))
}

func orRefused(err error, code string) error {
	if err != nil {
		return err
	}
	return changes.Refuse(http.StatusBadRequest, code)
}

// keptOf is the partner partnerID of c's project while not deleted: changes.NotFound otherwise.
func keptOf(c changes.Change, partnerID uuid.UUID) (store.Partner, error) {
	partners, err := c.Q.PartnersOf(c.Ctx, c.ProjectID)
	if err != nil {
		return store.Partner{}, err
	}
	at := slices.IndexFunc(partners, func(partner store.Partner) bool { return partner.ID == partnerID && !partner.IsDeleted })
	if at < 0 {
		return store.Partner{}, changes.NotFound
	}
	return partners[at], nil
}

// Edit names the partner partnerID of c's project name and makes login their own login, uuid.Nil none, as edit answers it: invalidName,
// changes.NotFound for a partner not kept, then the refusals of a login. The rule both doors call, the app's route and the web's Edit (redix-api
// #169).
func Edit(c changes.Change, partnerID uuid.UUID, name string, login uuid.UUID) error {
	named, ok := naming.Named(name)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	before, err := keptOf(c, partnerID)
	if err != nil {
		return err
	}
	if code, err := refusalOfLogin(c, before.ID, login); err != nil || code != "" {
		return orRefused(err, code)
	}
	after := before
	after.Name = named
	if err := c.Save("Partners", after.ID, false, fields(before), fields(after), func() error { return c.Q.SavePartner(c.Ctx, store.SavePartnerParams(after)) }); err != nil {
		return err
	}
	return linkTo(c, after.ID, login)
}

// linkTo makes userID the partner's own login, uuid.Nil none (Partner.LinkTo), its line an update whatever became of its row.
func linkTo(c changes.Change, partnerID, userID uuid.UUID) error {
	logins, err := c.Q.PartnerLogins(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(logins, func(login store.PartnerUser) bool { return login.PartnerID == partnerID })
	switch {
	case at < 0 && userID == uuid.Nil, at >= 0 && logins[at].UserID == userID:
		return nil
	case userID == uuid.Nil:
		if err := c.Q.RemovePartnerLogin(c.Ctx, partnerID); err != nil {
			return err
		}
		return c.Record(history.Update, "PartnerUsers", partnerID, map[string]any{"ProjectId": c.ProjectID, "UserId": logins[at].UserID}, nil)
	}
	if err := c.Q.SavePartnerLogin(c.Ctx, store.SavePartnerLoginParams{PartnerID: partnerID, ProjectID: c.ProjectID, UserID: userID}); err != nil {
		return err
	}
	if at < 0 {
		return c.Record(history.Update, "PartnerUsers", partnerID, nil, map[string]any{"ProjectId": c.ProjectID, "UserId": userID})
	}
	return c.Record(history.Update, "PartnerUsers", partnerID, map[string]any{"UserId": logins[at].UserID}, map[string]any{"UserId": userID})
}

// Delete deletes the partner partnerID of c's project softly as caller, as delete answers it (redix-api #100): changes.NotFound for a partner not
// kept, partnerNotDeletable (409) unless deletable says so. The rule both doors call, the app's route and the web's Delete (redix-api #169).
func Delete(c changes.Change, caller access.Caller, partnerID uuid.UUID) error {
	partner, err := keptOf(c, partnerID)
	if err != nil {
		return err
	}
	partners, err := c.Q.PartnersOf(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	movements, err := c.Q.CapitalMovements(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	if !deletable(partners, movements, caller, c.ProjectID)[partner.ID] {
		return changes.Refuse(http.StatusConflict, "partnerNotDeletable")
	}
	for _, row := range movements {
		if row.PartnerID == partner.ID && row.Status == ledger.Draft {
			entry := store.Entry{ID: row.ID, ProjectID: row.ProjectID, Kind: row.Kind, Status: row.Status, EntryDate: row.EntryDate, Amount: row.Amount,
				AccountID: row.AccountID, Description: row.Description, CreatedByUserID: row.CreatedByUserID, CreatedAt: row.CreatedAt, ApprovedAt: row.ApprovedAt,
				ColumnValues: row.ColumnValues, Number: row.Number}
			if err := entries.Delete(c, entry); err != nil {
				return err
			}
		}
	}
	after := partner
	after.IsDeleted = true
	if err := c.Q.SavePartner(c.Ctx, store.SavePartnerParams(after)); err != nil {
		return err
	}
	if err := c.Q.RemovePartnerLogin(c.Ctx, partner.ID); err != nil {
		return err
	}
	return c.Record(history.Delete, "Partners", partner.ID, map[string]any{"IsDeleted": false}, map[string]any{"IsDeleted": true})
}
