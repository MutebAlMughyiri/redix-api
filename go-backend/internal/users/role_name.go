// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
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
		return record(c, historyaction.Create, history.Change{Table: "ProjectRoleNames", RecordID: row.ID, ProjectID: c.ProjectID, After: roleFields(row)})
	}
	row := named[0]
	switch {
	case row.RoleName == roleName:
		return nil
	case roleName == "":
		if err := c.Q.RemoveRoleName(c.Ctx, row.ID); err != nil {
			return err
		}
		return record(c, historyaction.Delete, history.Change{Table: "ProjectRoleNames", RecordID: row.ID, ProjectID: c.ProjectID, Before: roleFields(row)})
	default:
		if err := c.Q.SetRoleName(c.Ctx, store.SetRoleNameParams{ID: row.ID, RoleName: roleName}); err != nil {
			return err
		}
		return record(c, historyaction.Update, history.Change{Table: "ProjectRoleNames", RecordID: row.ID, ProjectID: c.ProjectID,
			Before: map[string]any{"RoleName": row.RoleName}, After: map[string]any{"RoleName": roleName}})
	}
}

func roleFields(row store.ProjectRoleName) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "UserId": row.UserID, "RoleName": row.RoleName}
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
