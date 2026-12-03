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

// isTable says whether tableID is a table of projectID (#106, #184).
func isTable(c changes.Change, projectID, tableID uuid.UUID) (bool, error) {
	return c.Q.TableInProject(c.Ctx, store.TableInProjectParams{TableID: tableID, ProjectID: projectID})
}

// unsee unticks tableID of projectID for userID: they no longer see its entries nor count them (#106, #184); one already unticked, or no table of the
// project, changes nothing.
func (c change) unsee(projectID, userID, tableID uuid.UUID) error {
	row := store.UntickedTable{ID: uuid.Must(uuid.NewV7()), ProjectID: projectID, UserID: userID, TableID: tableID}
	found, err := c.Q.TableInProject(c.Ctx, store.TableInProjectParams{TableID: tableID, ProjectID: projectID})
	if err != nil || !found {
		return err
	}
	held, err := c.Q.UntickedTableOf(c.Ctx, store.UntickedTableOfParams{ProjectID: projectID, UserID: userID, TableID: tableID})
	if err != nil || len(held) > 0 {
		return err
	}
	if err := c.Q.UntickTable(c.Ctx, store.UntickTableParams(row)); err != nil {
		return err
	}
	return c.record(history.RemoveProject, history.Change{Table: "UntickedTables", RecordID: row.ID, ProjectID: projectID, After: untickedFields(row)})
}

// see ticks tableID for userID again in projectID, as every table is until unticked (#106 D1).
func (c change) see(projectID, userID, tableID uuid.UUID) error {
	held, err := c.Q.UntickedTableOf(c.Ctx, store.UntickedTableOfParams{ProjectID: projectID, UserID: userID, TableID: tableID})
	if err != nil || len(held) == 0 {
		return err
	}
	if err := c.Q.TickTable(c.Ctx, held[0].ID); err != nil {
		return err
	}
	return c.record(history.AssignProject, history.Change{Table: "UntickedTables", RecordID: held[0].ID, ProjectID: projectID, Before: untickedFields(held[0])})
}

func untickedFields(row store.UntickedTable) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID, "TableId": row.TableID}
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
// route and the web's Users (redix-api #173). NotFound when they are not in it, or for a table the project does not hold (#184), and
// then nothing changes.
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
