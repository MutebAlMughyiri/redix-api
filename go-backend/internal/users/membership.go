// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"context"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
)

func record(c changes.Change, action historyaction.Action, line history.Change) error {
	return history.Write(c.Ctx, c.Q, c.Now, c.Actor, action, line)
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
	return record(c, historyaction.Disable, history.Change{Table: "InactiveMembers", RecordID: row.ID, ProjectID: c.ProjectID, After: inactiveFields(row)})
}

// endInactive makes userID active in the change's project again, recording action.
func endInactive(c changes.Change, userID uuid.UUID, action historyaction.Action) error {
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
	return endInactive(c, userID, historyaction.Enable)
}

// inProject is NotFound unless userID is in the change's project.
func inProject(c changes.Change, userID uuid.UUID) error {
	held, err := c.Q.PermissionsOf(c.Ctx, store.PermissionsOfParams{ProjectID: c.ProjectID, UserID: userID})
	if err == nil && len(held) == 0 {
		return changes.NotFound
	}
	return err
}
