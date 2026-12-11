// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"slices"

	"github.com/google/uuid"
)

// The codes a change to the structure is refused with (redix-api #148).

// The refusals of a change to a project's structure (StructureChangeOutcome), each raised with its status where it is refused, so the API
// document lists it: those of a row's state are conflicts, the rest bad requests (ProjectStructure.Refused, findings row 299).
const (
	invalidOrder     = "invalidOrder"
	tableNameTaken   = "tableNameTaken"
	tableHasEntries  = "tableHasEntries"
	itemHasEntries   = "itemHasEntries"
	itemHasContract  = "itemHasContract"
	itemOfOtherSide  = "itemOfOtherSide"
	categoryHasItems = "categoryHasItems"
	invalidHolds     = "invalidHolds"
	fixedColumn      = "fixedColumn"
	columnNameTaken  = "columnNameTaken"
	holdsTaken       = "holdsTaken"
	invalidAction    = "invalidAction"
	choiceNameTaken  = "choiceNameTaken"
	unknownColumn    = "unknownColumn"
)

// refuseTaken refuses code, a conflict, when a row of rows other than id already holds name.
func refuseTaken[T any](rows []T, id uuid.UUID, name, code string, of func(T) (uuid.UUID, string)) error {
	taken := slices.ContainsFunc(rows, func(row T) bool { other, named := of(row); return other != id && named == name })
	return conflictIf(taken, code)
}
