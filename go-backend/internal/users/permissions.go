// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
)

// addPermission ticks permission for userID in the change's project.
func addPermission(c changes.Change, userID uuid.UUID, permission access.Permission) error {
	row := store.ProjectPermission{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, UserID: userID, Permission: string(permission)}
	if err := c.Q.AddPermission(c.Ctx, store.AddPermissionParams{ID: row.ID, ProjectID: c.ProjectID, UserID: userID, Permission: row.Permission}); err != nil {
		return err
	}
	return record(c, historyaction.Give, history.Change{Table: "ProjectPermissions", RecordID: row.ID, ProjectID: c.ProjectID, After: permissionFields(row)})
}

func removePermission(c changes.Change, row store.ProjectPermission) error {
	if err := c.Q.RemovePermission(c.Ctx, row.ID); err != nil {
		return err
	}
	return record(c, historyaction.Take, history.Change{Table: "ProjectPermissions", RecordID: row.ID, ProjectID: row.ProjectID, Before: permissionFields(row)})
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
	return len(taken) > 0, endInactive(c, userID, historyaction.Take)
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
