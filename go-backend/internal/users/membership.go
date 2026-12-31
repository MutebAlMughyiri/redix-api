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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/google/uuid"
)

// RoleNameMaxLength is the longest free-text role name: the API's check, and the number the web's field holds the
// browser to and the app reads (redix-api #107 R8).
const RoleNameMaxLength = 50

// roleNameOf is typed as a role name, trimmed, or invalidRoleName (400) past RoleNameMaxLength characters: the one check Set role name and New
// user both make (FR-02, redix-api #225 row 624).
func roleNameOf(typed string) (string, error) {
	roleName := strings.TrimSpace(typed)
	if utf8.RuneCountInString(roleName) > RoleNameMaxLength {
		return "", changes.Refuse(http.StatusBadRequest, "invalidRoleName")
	}
	return roleName, nil
}

func record(c changes.Change, action history.Action, line history.Change) error {
	return history.Write(c.Ctx, c.Q, c.Now, c.Actor, action, line)
}

// addPermission ticks permission for userID in the change's project.
func addPermission(c changes.Change, userID uuid.UUID, permission access.Permission) error {
	row := store.ProjectPermission{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, UserID: userID, Permission: string(permission)}
	if err := c.Q.AddPermission(c.Ctx, store.AddPermissionParams{ID: row.ID, ProjectID: c.ProjectID, UserID: userID, Permission: row.Permission}); err != nil {
		return err
	}
	return record(c, history.Give, history.Change{Table: "ProjectPermissions", RecordID: row.ID, ProjectID: c.ProjectID, After: permissionFields(row)})
}

func removePermission(c changes.Change, row store.ProjectPermission) error {
	if err := c.Q.RemovePermission(c.Ctx, row.ID); err != nil {
		return err
	}
	return record(c, history.Take, history.Change{Table: "ProjectPermissions", RecordID: row.ID, ProjectID: row.ProjectID, Before: permissionFields(row)})
}

// permissionFields is what History keeps of a permission given or taken: the permission by its name, as the database keeps it (findings row 551).
func permissionFields(row store.ProjectPermission) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID, "Permission": row.Permission}
}

// give ticks given unless held already; changed says it was not.
func give(c changes.Change, userID uuid.UUID, given access.Permission) (changed bool, err error) {
	held, err := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: c.ProjectID, UserID: userID})
	if err != nil || slices.ContainsFunc(held, func(row store.ProjectPermission) bool { return row.Permission == string(given) }) {
		return false, err
	}
	return true, addPermission(c, userID, given)
}

// take removes taking from userID in the change's project; taking ReadProject takes them out of it, with every permission, their role name, their being
// inactive and their permission request waiting, which approving would otherwise let them in again (the owner, 28 Dec 2026). lastManager (409) when it would leave the project with no active holder of GrantPermissions (BR-29, #208 D7). Taking
// a permission they lack changes nothing, and changed says so.
func take(c changes.Change, userID uuid.UUID, taking access.Permission) (changed bool, err error) {
	held, err := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: c.ProjectID, UserID: userID})
	if err != nil {
		return false, err
	}
	taken := slices.DeleteFunc(held, func(row store.ProjectPermission) bool {
		return taking != access.ReadProject && row.Permission != string(taking)
	})
	if slices.ContainsFunc(taken, func(row store.ProjectPermission) bool { return row.Permission == string(access.GrantPermissions) }) {
		if last, err := isTheLastManager(c.Ctx, c.Q, c.ProjectID, userID); err != nil || last {
			return false, cmp.Or(err, changes.Refuse(http.StatusConflict, "lastManager"))
		}
	}
	for _, row := range taken {
		if err := removePermission(c, row); err != nil {
			return false, err
		}
	}
	if taking != access.ReadProject {
		return len(taken) > 0, nil
	}
	if err := nameRole(c, userID, ""); err != nil {
		return false, err
	}
	if err := withdrawWaiting(c, userID); err != nil {
		return false, err
	}
	return len(taken) > 0, endInactive(c, userID, history.Take)
}

// areTables says whether every one of tableIDs is a table of the change's project, asked in one query however many (#106, #184, redix-api
// #160 B8).
func areTables(c changes.Change, tableIDs []uuid.UUID) (bool, error) {
	found, err := c.Q.TablesInProject(c.Ctx, store.TablesInProjectParams{Tables: db.IDList(tableIDs), ProjectID: c.ProjectID})
	return db.AllFound(tableIDs, found), err
}

// unsee unticks tableID, a table of the change's project its callers checked, for userID: they no longer see its entries nor count them (#106,
// #184); one already unticked changes nothing.
func unsee(c changes.Change, userID, tableID uuid.UUID) error {
	row := store.UntickedTable{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, UserID: userID, TableID: tableID}
	held, err := c.Q.UntickedTableOf(c.Ctx, store.UntickedTableOfParams{ProjectID: c.ProjectID, UserID: userID, TableID: tableID})
	if err != nil || len(held) > 0 {
		return err
	}
	if err := c.Q.UntickTable(c.Ctx, store.UntickTableParams(row)); err != nil {
		return err
	}
	return record(c, history.Take, history.Change{Table: "UntickedTables", RecordID: row.ID, ProjectID: c.ProjectID, After: untickedFields(row)})
}

// see ticks tableID for userID again in the change's project, as every table is until unticked (#106 D1).
func see(c changes.Change, userID, tableID uuid.UUID) error {
	held, err := c.Q.UntickedTableOf(c.Ctx, store.UntickedTableOfParams{ProjectID: c.ProjectID, UserID: userID, TableID: tableID})
	if err != nil || len(held) == 0 {
		return err
	}
	if err := c.Q.TickTable(c.Ctx, held[0].ID); err != nil {
		return err
	}
	return record(c, history.Give, history.Change{Table: "UntickedTables", RecordID: held[0].ID, ProjectID: c.ProjectID, Before: untickedFields(held[0])})
}

func untickedFields(row store.UntickedTable) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID, "TableId": row.TableID}
}

// nameRole gives userID the free-text role name roleName in the change's project, "" taking it away.
func nameRole(c changes.Change, userID uuid.UUID, roleName string) error {
	named, err := c.Q.RoleNameOf(c.Ctx, store.RoleNameOfParams{ProjectID: c.ProjectID, UserID: userID})
	if err != nil {
		return err
	}
	if len(named) == 0 {
		if roleName == "" {
			return nil
		}
		row := store.ProjectRoleName{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, UserID: userID, RoleName: roleName}
		if err := c.Q.AddRoleName(c.Ctx, store.AddRoleNameParams{ID: row.ID, ProjectID: c.ProjectID, UserID: userID, RoleName: roleName}); err != nil {
			return err
		}
		return record(c, history.Create, history.Change{Table: "ProjectRoleNames", RecordID: row.ID, ProjectID: c.ProjectID, After: roleFields(row)})
	}
	row := named[0]
	switch {
	case row.RoleName == roleName:
		return nil
	case roleName == "":
		if err := c.Q.RemoveRoleName(c.Ctx, row.ID); err != nil {
			return err
		}
		return record(c, history.Delete, history.Change{Table: "ProjectRoleNames", RecordID: row.ID, ProjectID: c.ProjectID, Before: roleFields(row)})
	default:
		if err := c.Q.SetRoleName(c.Ctx, store.SetRoleNameParams{ID: row.ID, RoleName: roleName}); err != nil {
			return err
		}
		return record(c, history.Update, history.Change{Table: "ProjectRoleNames", RecordID: row.ID, ProjectID: c.ProjectID,
			Before: map[string]any{"RoleName": row.RoleName}, After: map[string]any{"RoleName": roleName}})
	}
}

func roleFields(row store.ProjectRoleName) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID, "RoleName": row.RoleName}
}

// disable makes userID inactive in the change's project, unless they are already (#126).
func disable(c changes.Change, userID uuid.UUID) error {
	inactive, err := c.Q.InactiveOf(c.Ctx, store.InactiveOfParams{ProjectID: c.ProjectID, UserID: userID})
	if err != nil || len(inactive) > 0 {
		return err
	}
	row := store.InactiveMember{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, UserID: userID}
	if err := c.Q.AddInactive(c.Ctx, store.AddInactiveParams{ID: row.ID, ProjectID: c.ProjectID, UserID: userID}); err != nil {
		return err
	}
	if err := withdrawWaiting(c, userID); err != nil {
		return err
	}
	return record(c, history.Disable, history.Change{Table: "InactiveMembers", RecordID: row.ID, ProjectID: c.ProjectID, After: inactiveFields(row)})
}

// endInactive makes userID active in the change's project again, recording action.
func endInactive(c changes.Change, userID uuid.UUID, action history.Action) error {
	inactive, err := c.Q.InactiveOf(c.Ctx, store.InactiveOfParams{ProjectID: c.ProjectID, UserID: userID})
	if err != nil {
		return err
	}
	for _, row := range inactive {
		if err := c.Q.RemoveInactive(c.Ctx, row.ID); err != nil {
			return err
		}
		if err := record(c, action, history.Change{Table: "InactiveMembers", RecordID: row.ID, ProjectID: c.ProjectID, Before: inactiveFields(row)}); err != nil {
			return err
		}
	}
	return nil
}

func inactiveFields(row store.InactiveMember) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID}
}

// isTheLastManager says whether userID is the only one active in projectID who holds GrantPermissions (redix-api #208 D7), so they may not lose
// it or be made inactive.
func isTheLastManager(ctx context.Context, q *store.Queries, projectID, userID uuid.UUID) (bool, error) {
	held, err := q.PermissionsOf(ctx, store.PermissionsOfParams{ProjectID: projectID, UserID: userID})
	if err != nil {
		return false, err
	}
	inactive, err := q.InactiveOf(ctx, store.InactiveOfParams{ProjectID: projectID, UserID: userID})
	if err != nil {
		return false, err
	}
	manages := slices.ContainsFunc(held, func(row store.ProjectPermission) bool { return row.Permission == string(access.GrantPermissions) })
	if !manages || len(inactive) > 0 {
		return false, nil
	}
	others, err := q.OtherActiveManagers(ctx, store.OtherActiveManagersParams{ProjectID: projectID, UserID: userID})
	return others == 0, err
}

// TickStarter gives whoever starts or registers a project every permission in it but RemoveApprovedEntries and RestoreEntries, which was part
// of it (redix-api #208 R5), SeeProjectHistory among them (UC-069 D7), each recorded as theirs. They count once the admin approves the project (BR-34).
func TickStarter(ctx context.Context, q *store.Queries, projectID, managerID uuid.UUID, now moment.Moment) error {
	c := changes.Change{Ctx: ctx, Q: q, ProjectID: projectID, Actor: managerID, Now: now}
	for _, permission := range access.All {
		if !permission.InAProject() || permission == access.RemoveApprovedEntries || permission == access.RestoreEntries {
			continue
		}
		if err := addPermission(c, managerID, permission); err != nil {
			return err
		}
	}
	return nil
}

// Give ticks the permission named permission for userID in the change's project, as give does, and tells them their permissions changed
// when they did (UC-036, the owner, 28 Dec 2026): the rule both doors call, the app's route and the web's Users (redix-api #173). NotFound
// when they are not in it; invalidPermission (400) for one that is not a project's.
func Give(c changes.Change, userID uuid.UUID, permission string) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	given, ok := access.Named(permission)
	if !ok || !given.InAProject() {
		return changes.Refuse(http.StatusBadRequest, "invalidPermission")
	}
	changed, err := give(c, userID, given)
	if err != nil || !changed {
		return err
	}
	return notifications.Tell(c, userID, notifications.PermissionsChanged)
}

// Take removes the permission named permission from userID in the change's project, as take does, and tells them what takeTells says when it
// changed anything (UC-036, the owner, 28 Dec 2026): the rule both doors call, the app's route and the web's Users (redix-api #173).
// invalidPermission (400); 403 unless the caller holds what TakeAsks; NotFound when they are not in it; lastManager (409).
func Take(c changes.Change, userID uuid.UUID, permission string) error {
	taking, ok := access.Named(permission)
	if !ok || !taking.InAProject() {
		return changes.Refuse(http.StatusBadRequest, "invalidPermission")
	}
	if !c.Access.Holds(c.ProjectID, TakeAsks(taking)) {
		return changes.Refusal{Status: http.StatusForbidden}
	}
	if err := inProject(c, userID); err != nil {
		return err
	}
	changed, err := take(c, userID, taking)
	if err != nil || !changed {
		return err
	}
	return notifications.Tell(c, userID, takeTells(taking))
}

// takeTells is what taking taking tells its person: RemovedFromProject for ReadProject, which takes them out of the project, the last they are
// told of it, and PermissionsChanged for any other (UC-036, the owner, 28 Dec 2026).
func takeTells(taking access.Permission) notifications.Kind {
	if taking == access.ReadProject {
		return notifications.RemovedFromProject
	}
	return notifications.PermissionsChanged
}

// TakeAsks is the permission taking taking asks of the caller: RemoveUsers for ReadProject, which takes the person out of the project (the owner,
// 27 Dec 2026, findings row 669), and GrantPermissions for any other.
func TakeAsks(taking access.Permission) access.Permission {
	if taking == access.ReadProject {
		return access.RemoveUsers
	}
	return access.GrantPermissions
}

// SeeTables ticks tableIDs for userID in the change's project when seen, or unticks them, as seeTables does: the rule both doors call, the app's
// route and the web's Users (redix-api #173). NotFound when they are not in it, or for a table the project does not hold (#184), and
// then nothing changes.
func SeeTables(c changes.Change, userID uuid.UUID, seen bool, tableIDs []uuid.UUID) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	known, err := areTables(c, tableIDs)
	if err != nil {
		return err
	}
	if !known {
		return changes.NotFound
	}
	apply := unsee
	if seen {
		apply = see
	}
	for _, tableID := range tableIDs {
		if err := apply(c, userID, tableID); err != nil {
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
	roleName, err := roleNameOf(roleName)
	if err != nil {
		return err
	}
	return nameRole(c, userID, roleName)
}

// Disable makes userID inactive in the change's project (#126), their permission request waiting withdrawn (the owner, 28 Dec 2026), as disable
// does: the rule both doors call, the app's route and the web's Users (redix-api #173). NotFound when they are not in it; lastManager (409) when
// they are its only active holder of GrantPermissions.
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
	return disable(c, userID)
}

// Enable makes userID active in the change's project again (#126), as enable does: the rule both doors call (redix-api #173). NotFound when they
// are not in it.
func Enable(c changes.Change, userID uuid.UUID) error {
	if err := inProject(c, userID); err != nil {
		return err
	}
	return endInactive(c, userID, history.Enable)
}

// inProject is NotFound unless userID is in the change's project.
func inProject(c changes.Change, userID uuid.UUID) error {
	held, err := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: c.ProjectID, UserID: userID})
	if err == nil && len(held) == 0 {
		return changes.NotFound
	}
	return err
}
