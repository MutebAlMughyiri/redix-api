// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/google/uuid"
)

// RoleNameMaxLength is the longest free-text role name (ProjectRoleName.MaxLength): the API's check, and the number the web's field holds the
// browser to and the app reads (redix-api #107 R8).
const RoleNameMaxLength = 50

// change is one write to who is in a project, the change both doors run (changes.Change: its transaction's queries, and who makes it and when,
// which every line it adds to History names), with the membership's own writes as its methods (findings row 364).
type change struct{ changes.Change }

func (c change) record(action history.Action, line history.Change) error {
	return history.Write(c.Ctx, c.Q, c.Now, c.Actor, action, line)
}

// addPermission ticks permission for userID in projectID.
func (c change) addPermission(projectID, userID uuid.UUID, permission access.Permission) error {
	row := store.ProjectPermission{ID: uuid.Must(uuid.NewV7()), ProjectID: projectID, UserID: userID, Permission: string(permission)}
	if err := c.Q.AddPermission(c.Ctx, store.AddPermissionParams{ID: row.ID, ProjectID: projectID, UserID: userID, Permission: row.Permission}); err != nil {
		return err
	}
	return c.record(history.AssignProject, history.Change{Table: "ProjectPermissions", RecordID: row.ID, ProjectID: projectID, After: permissionFields(row)})
}

func (c change) removePermission(row store.ProjectPermission) error {
	if err := c.Q.RemovePermission(c.Ctx, row.ID); err != nil {
		return err
	}
	return c.record(history.RemoveProject, history.Change{Table: "ProjectPermissions", RecordID: row.ID, ProjectID: row.ProjectID, Before: permissionFields(row)})
}

func permissionFields(row store.ProjectPermission) map[string]any {
	permission, _ := access.Named(row.Permission)
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID, "Permission": permission.Number()}
}

// give ticks given unless held already (ProjectUsersEndpoints.GiveAsync).
func (c change) give(projectID, userID uuid.UUID, given access.Permission) error {
	held, err := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: projectID, UserID: userID})
	if err != nil || slices.ContainsFunc(held, func(row store.ProjectPermission) bool { return row.Permission == string(given) }) {
		return err
	}
	return c.addPermission(projectID, userID, given)
}

// take removes taking from userID in projectID; taking ReadProject takes them out of it, with every permission, their role name and their being
// inactive. lastManager (409) when it would leave the project with no active manager of its users (BR-29, ProjectUsersEndpoints.TakeAsync). Taking
// a permission they lack changes nothing.
func (c change) take(projectID, userID uuid.UUID, taking access.Permission) error {
	held, err := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: projectID, UserID: userID})
	if err != nil {
		return err
	}
	taken := slices.DeleteFunc(held, func(row store.ProjectPermission) bool {
		return taking != access.ReadProject && row.Permission != string(taking)
	})
	if slices.ContainsFunc(taken, func(row store.ProjectPermission) bool { return row.Permission == string(access.ManageUsers) }) {
		if last, err := isTheLastManager(c.Ctx, c.Q, projectID, userID); err != nil || last {
			return cmp.Or(err, changes.Refuse(http.StatusConflict, "lastManager"))
		}
	}
	for _, row := range taken {
		if err := c.removePermission(row); err != nil {
			return err
		}
	}
	if taking != access.ReadProject {
		return nil
	}
	if err := c.nameRole(projectID, userID, ""); err != nil {
		return err
	}
	return c.endInactive(projectID, userID, history.RemoveProject)
}

// unseenKinds are the tables a person can be unticked from, each kept in its own store so each keeps its foreign key (#106, #184): its History
// table, whether a table is of the kind, the rows unticking it for someone, and the writes that untick and tick it again.
type unseenKind struct {
	table  string
	is     func(c change, projectID, tableID uuid.UUID) (bool, error)
	rows   func(c change, projectID, userID, tableID uuid.UUID) ([]uuid.UUID, error)
	add    func(c change, id, projectID, userID, tableID uuid.UUID) error
	remove func(c change, id uuid.UUID) error
}

var unseenKinds = []unseenKind{
	{
		table: "UnseenGroups",
		is: func(c change, projectID, tableID uuid.UUID) (bool, error) {
			groups, err := c.Q.GroupInProject(c.Ctx, store.GroupInProjectParams{TableID: tableID, ProjectID: projectID})
			return len(groups) > 0, err
		},
		rows: func(c change, projectID, userID, tableID uuid.UUID) ([]uuid.UUID, error) {
			held, err := c.Q.UnseenGroupOf(c.Ctx, store.UnseenGroupOfParams{ProjectID: projectID, UserID: userID, SubgroupID: tableID})
			return idsOf(held, func(row store.UnseenGroup) uuid.UUID { return row.ID }), err
		},
		add: func(c change, id, projectID, userID, tableID uuid.UUID) error {
			return c.Q.AddUnseenGroup(c.Ctx, store.AddUnseenGroupParams{ID: id, ProjectID: projectID, UserID: userID, SubgroupID: tableID})
		},
		remove: func(c change, id uuid.UUID) error { return c.Q.RemoveUnseenGroup(c.Ctx, id) },
	},
	{
		table: "UnseenContracts",
		is: func(c change, projectID, tableID uuid.UUID) (bool, error) {
			contracts, err := c.Q.ContractInProject(c.Ctx, store.ContractInProjectParams{TableID: tableID, ProjectID: projectID})
			return len(contracts) > 0, err
		},
		rows: func(c change, projectID, userID, tableID uuid.UUID) ([]uuid.UUID, error) {
			held, err := c.Q.UnseenContractOf(c.Ctx, store.UnseenContractOfParams{ProjectID: projectID, UserID: userID, ContractID: tableID})
			return idsOf(held, func(row store.UnseenContract) uuid.UUID { return row.ID }), err
		},
		add: func(c change, id, projectID, userID, tableID uuid.UUID) error {
			return c.Q.AddUnseenContract(c.Ctx, store.AddUnseenContractParams{ID: id, ProjectID: projectID, UserID: userID, ContractID: tableID})
		},
		remove: func(c change, id uuid.UUID) error { return c.Q.RemoveUnseenContract(c.Ctx, id) },
	},
	{
		table: "UnseenPartners",
		is: func(c change, projectID, tableID uuid.UUID) (bool, error) {
			kept, err := c.Q.KeptPartnerIDs(c.Ctx, store.KeptPartnerIDsParams{ProjectID: projectID, Ids: []uuid.UUID{tableID}})
			return len(kept) > 0, err
		},
		rows: func(c change, projectID, userID, tableID uuid.UUID) ([]uuid.UUID, error) {
			held, err := c.Q.UnseenPartnerOf(c.Ctx, store.UnseenPartnerOfParams{ProjectID: projectID, UserID: userID, PartnerID: tableID})
			return idsOf(held, func(row store.UnseenPartner) uuid.UUID { return row.ID }), err
		},
		add: func(c change, id, projectID, userID, tableID uuid.UUID) error {
			return c.Q.AddUnseenPartner(c.Ctx, store.AddUnseenPartnerParams{ID: id, ProjectID: projectID, UserID: userID, PartnerID: tableID})
		},
		remove: func(c change, id uuid.UUID) error { return c.Q.RemoveUnseenPartner(c.Ctx, id) },
	},
}

func idsOf[T any](rows []T, id func(T) uuid.UUID) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, id(row))
	}
	return ids
}

// kindOf is the kind of table tableID is in projectID - a group, a contract or a partner -, found false for none.
func (c change) kindOf(projectID, tableID uuid.UUID) (unseenKind, bool, error) {
	for _, kind := range unseenKinds {
		is, err := kind.is(c, projectID, tableID)
		if err != nil || is {
			return kind, is, err
		}
	}
	return unseenKind{}, false, nil
}

// unsee unticks tableID, a group, a contract or a partner of projectID, for userID: they no longer see its entries nor count them (#106, #184);
// one already unticked, or no table of the project, changes nothing.
func (c change) unsee(projectID, userID, tableID uuid.UUID) error {
	kind, found, err := c.kindOf(projectID, tableID)
	if err != nil || !found {
		return err
	}
	held, err := kind.rows(c, projectID, userID, tableID)
	if err != nil || len(held) > 0 {
		return err
	}
	id := uuid.Must(uuid.NewV7())
	if err := kind.add(c, id, projectID, userID, tableID); err != nil {
		return err
	}
	return c.record(history.RemoveProject, history.Change{Table: kind.table, RecordID: id, ProjectID: projectID,
		After: map[string]any{"ProjectId": projectID, "UserId": userID, "TableId": tableID}})
}

// see ticks tableID for userID again in projectID, as every table is until unticked (#106 D1).
func (c change) see(projectID, userID, tableID uuid.UUID) error {
	fields := map[string]any{"ProjectId": projectID, "UserId": userID, "TableId": tableID}
	for _, kind := range unseenKinds {
		held, err := kind.rows(c, projectID, userID, tableID)
		if err != nil {
			return err
		}
		for _, id := range held {
			if err := kind.remove(c, id); err != nil {
				return err
			}
			if err := c.record(history.AssignProject, history.Change{Table: kind.table, RecordID: id, ProjectID: projectID, Before: fields}); err != nil {
				return err
			}
		}
	}
	return nil
}

// isTable says whether tableID is a group, a contract or a partner of projectID (#106, #184).
func isTable(c changes.Change, projectID, tableID uuid.UUID) (bool, error) {
	_, found, err := changeOf(c).kindOf(projectID, tableID)
	return found, err
}

// nameRole gives userID the free-text role name roleName in projectID, "" taking it away (ProjectRoleName.NameAsync).
func (c change) nameRole(projectID, userID uuid.UUID, roleName string) error {
	named, err := c.Q.RoleNameOf(c.Ctx, store.RoleNameOfParams{ProjectID: projectID, UserID: userID})
	if err != nil {
		return err
	}
	if len(named) == 0 {
		if roleName == "" {
			return nil
		}
		row := store.ProjectRoleName{ID: uuid.Must(uuid.NewV7()), ProjectID: projectID, UserID: userID, RoleName: roleName}
		if err := c.Q.AddRoleName(c.Ctx, store.AddRoleNameParams{ID: row.ID, ProjectID: projectID, UserID: userID, RoleName: roleName}); err != nil {
			return err
		}
		return c.record(history.Create, history.Change{Table: "ProjectRoleNames", RecordID: row.ID, ProjectID: projectID, After: roleFields(row)})
	}
	row := named[0]
	switch {
	case row.RoleName == roleName:
		return nil
	case roleName == "":
		if err := c.Q.RemoveRoleName(c.Ctx, row.ID); err != nil {
			return err
		}
		return c.record(history.Delete, history.Change{Table: "ProjectRoleNames", RecordID: row.ID, ProjectID: projectID, Before: roleFields(row)})
	default:
		if err := c.Q.SetRoleName(c.Ctx, store.SetRoleNameParams{ID: row.ID, RoleName: roleName}); err != nil {
			return err
		}
		return c.record(history.Update, history.Change{Table: "ProjectRoleNames", RecordID: row.ID, ProjectID: projectID,
			Before: map[string]any{"RoleName": row.RoleName}, After: map[string]any{"RoleName": roleName}})
	}
}

func roleFields(row store.ProjectRoleName) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID, "RoleName": row.RoleName}
}

// disable makes userID inactive in projectID, unless they are already (#126).
func (c change) disable(projectID, userID uuid.UUID) error {
	inactive, err := c.Q.InactiveOf(c.Ctx, store.InactiveOfParams{ProjectID: projectID, UserID: userID})
	if err != nil || len(inactive) > 0 {
		return err
	}
	row := store.InactiveMember{ID: uuid.Must(uuid.NewV7()), ProjectID: projectID, UserID: userID}
	if err := c.Q.AddInactive(c.Ctx, store.AddInactiveParams{ID: row.ID, ProjectID: projectID, UserID: userID}); err != nil {
		return err
	}
	return c.record(history.Disable, history.Change{Table: "InactiveMembers", RecordID: row.ID, ProjectID: projectID, After: inactiveFields(row)})
}

// endInactive makes userID active in projectID again, recording action (InactiveMember.EndAsync).
func (c change) endInactive(projectID, userID uuid.UUID, action history.Action) error {
	inactive, err := c.Q.InactiveOf(c.Ctx, store.InactiveOfParams{ProjectID: projectID, UserID: userID})
	if err != nil {
		return err
	}
	for _, row := range inactive {
		if err := c.Q.RemoveInactive(c.Ctx, row.ID); err != nil {
			return err
		}
		if err := c.record(action, history.Change{Table: "InactiveMembers", RecordID: row.ID, ProjectID: projectID, Before: inactiveFields(row)}); err != nil {
			return err
		}
	}
	return nil
}

func inactiveFields(row store.InactiveMember) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID}
}

// isTheLastManager says whether userID is the only one active in projectID who manages its users, so they may not lose that or be made inactive
// (ProjectManagers.IsTheLastAsync).
func isTheLastManager(ctx context.Context, q *store.Queries, projectID, userID uuid.UUID) (bool, error) {
	held, err := q.PermissionsOf(ctx, store.PermissionsOfParams{ProjectID: projectID, UserID: userID})
	if err != nil {
		return false, err
	}
	inactive, err := q.InactiveOf(ctx, store.InactiveOfParams{ProjectID: projectID, UserID: userID})
	if err != nil {
		return false, err
	}
	manages := slices.ContainsFunc(held, func(row store.ProjectPermission) bool { return row.Permission == string(access.ManageUsers) })
	if !manages || len(inactive) > 0 {
		return false, nil
	}
	others, err := q.OtherActiveManagers(ctx, store.OtherActiveManagersParams{ProjectID: projectID, UserID: userID})
	return others == 0, err
}

// TickStarter gives whoever starts or registers a project every permission in it but RemoveApprovedEntries, SeeProjectHistory
// among them (UC-069 D7), each recorded as theirs (ProjectsEndpoints.AddWithManager, ProjectPermission.OfWhoeverStarts). They count once the
// admin approves the project (BR-34).
func TickStarter(ctx context.Context, q *store.Queries, projectID, managerID uuid.UUID, now moment.Moment) error {
	c := change{changes.Change{Ctx: ctx, Q: q, Actor: managerID, Now: now}}
	for _, permission := range access.All {
		if !permission.InAProject() || permission == access.RemoveApprovedEntries {
			continue
		}
		if err := c.addPermission(projectID, managerID, permission); err != nil {
			return err
		}
	}
	return nil
}

// Give ticks the permission named permission for userID in the change's project, as give does: the rule both doors call, the app's route and
// the web's Users (redix-api #173). NotFound when they are not in it; invalidPermission (400) for one that is not a project's.
func Give(c changes.Change, userID uuid.UUID, permission string) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	given, ok := access.Named(permission)
	if !ok || !given.InAProject() {
		return changes.Refuse(http.StatusBadRequest, "invalidPermission")
	}
	return changeOf(c).give(c.ProjectID, userID, given)
}

// Take removes the permission named permission from userID in the change's project, as take does: the rule both doors call, the app's route and
// the web's Users (redix-api #173). NotFound when they are not in it; invalidPermission (400); lastManager (409).
func Take(c changes.Change, userID uuid.UUID, permission string) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	taking, ok := access.Named(permission)
	if !ok || !taking.InAProject() {
		return changes.Refuse(http.StatusBadRequest, "invalidPermission")
	}
	return changeOf(c).take(c.ProjectID, userID, taking)
}

// SeeTables ticks tableIDs for userID in the change's project when seen, or unticks them, as seeTables does: the rule both doors call, the app's
// route and the web's Users (redix-api #173). NotFound when they are not in it, or for a table that is no group, contract or partner of the
// project (#184), and then nothing changes.
func SeeTables(c changes.Change, userID uuid.UUID, seen bool, tableIDs []uuid.UUID) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	for _, tableID := range tableIDs {
		known, err := isTable(c, c.ProjectID, tableID)
		if err != nil {
			return err
		}
		if !known {
			return changes.NotFound
		}
	}
	apply := changeOf(c).unsee
	if seen {
		apply = changeOf(c).see
	}
	for _, tableID := range tableIDs {
		if err := apply(c.ProjectID, userID, tableID); err != nil {
			return err
		}
	}
	return nil
}

// NameRole gives userID in the change's project the free-text role name, "" taking it away, as setRoleName does: the rule both doors call, the
// app's route and the web's Users (redix-api #173). NotFound when they are not in it; invalidRoleName (400) past 50 characters.
func NameRole(c changes.Change, userID uuid.UUID, roleName string) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	roleName = strings.TrimSpace(roleName)
	if utf8.RuneCountInString(roleName) > RoleNameMaxLength {
		return changes.Refuse(http.StatusBadRequest, "invalidRoleName")
	}
	return changeOf(c).nameRole(c.ProjectID, userID, roleName)
}

// Disable makes userID inactive in the change's project (#126), as disable does: the rule both doors call, the app's route and the web's Users
// (redix-api #173). NotFound when they are not in it; lastManager (409) when they are its only active manager of users.
func Disable(c changes.Change, userID uuid.UUID) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	last, err := isTheLastManager(c.Ctx, c.Q, c.ProjectID, userID)
	if err != nil {
		return err
	}
	if last {
		return changes.Refuse(http.StatusConflict, "lastManager")
	}
	return changeOf(c).disable(c.ProjectID, userID)
}

// Enable makes userID active in the change's project again (#126), as enable does: the rule both doors call (redix-api #173). NotFound when they
// are not in it.
func Enable(c changes.Change, userID uuid.UUID) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	return changeOf(c).endInactive(c.ProjectID, userID, history.Enable)
}
