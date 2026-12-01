// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// A project's units: adding, renaming and deleting them (UC-006, redix-api #148).

// AddUnit adds the unit named name after the change's project's last, as addUnit does: the rule both doors call, the app's route and the web's
// More info (redix-api #175). Refused as changeProject refuses; invalidName (400) or unitNameTaken (409).
func AddUnit(c changes.Change, name string) error {
	return changeProject(c, history.Create, func(project projectChangeContext) error {
		named, ok := naming.Named(name)
		switch {
		case !ok:
			return changes.Refuse(http.StatusBadRequest, invalidName)
		case project.unitNamed(named, uuid.Nil):
			return changes.Refuse(http.StatusConflict, unitNameTaken)
		}
		order := int64(0)
		for _, unit := range *project.units {
			order = max(order, unit.SortOrder+1)
		}
		*project.units = append(*project.units, store.Unit{ID: uuid.Must(uuid.NewV7()), ProjectID: project.project.ID, Name: named, SortOrder: order})
		return nil
	})
}

// RenameUnit names unitID of the change's project name, as renameUnit does: the rule both doors call, the app's route and the web's More info
// (redix-api #175). Refused as changeProject refuses; NotFound for a unit it does not have, invalidName (400) or unitNameTaken (409).
func RenameUnit(c changes.Change, unitID uuid.UUID, name string) error {
	return changeProject(c, history.Update, func(project projectChangeContext) error {
		unit := project.unit(unitID)
		if unit == nil {
			return changes.NotFound
		}
		named, ok := naming.Named(name)
		switch {
		case !ok:
			return changes.Refuse(http.StatusBadRequest, invalidName)
		case project.unitNamed(named, unitID):
			return changes.Refuse(http.StatusConflict, unitNameTaken)
		}
		unit.Name = named
		return nil
	})
}

// DeleteUnit removes unitID from the change's project, as deleteUnit does: the rule both doors call, the app's route and the web's More info
// (redix-api #175). Refused as changeProject refuses; NotFound for a unit it does not have.
func DeleteUnit(c changes.Change, unitID uuid.UUID) error {
	return changeProject(c, history.Delete, func(project projectChangeContext) error {
		if project.unit(unitID) == nil {
			return changes.NotFound
		}
		var kept []store.Unit
		for _, unit := range *project.units {
			if unit.ID != unitID {
				kept = append(kept, unit)
			}
		}
		*project.units = kept
		return nil
	})
}

func (c projectChangeContext) unit(id uuid.UUID) *store.Unit {
	for i := range *c.units {
		if (*c.units)[i].ID == id {
			return &(*c.units)[i]
		}
	}
	return nil
}

func (c projectChangeContext) unitNamed(name string, other uuid.UUID) bool {
	for _, unit := range *c.units {
		if unit.Name == name && unit.ID != other {
			return true
		}
	}
	return false
}
