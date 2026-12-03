// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

// The codes a change to the structure is refused with (redix-api #148).

// The refusals of a change to a project's structure (StructureChangeOutcome), each raised with its status where it is refused, so the API
// document lists it: those of a row's state are conflicts, the rest bad requests (ProjectStructure.Refused, findings row 299).
const (
	invalidOrder         = "invalidOrder"
	generalSubgroup      = "generalSubgroup"
	subgroupInUse        = "subgroupInUse"
	itemHasEntries       = "itemHasEntries"
	itemHasContract      = "itemHasContract"
	itemHasPartners      = "itemHasPartners"
	capitalItemExists    = "capitalItemExists"
	itemTakesNoPurchases = "itemTakesNoPurchases"
	itemOfOtherSide      = "itemOfOtherSide"
	categoryHasItems     = "categoryHasItems"
	invalidHolds         = "invalidHolds"
	fixedColumn          = "fixedColumn"
	columnNameTaken      = "columnNameTaken"
	holdsTaken           = "holdsTaken"
	signedListExists     = "signedListExists"
	setNameTaken         = "setNameTaken"
	setInUse             = "setInUse"
	listNameTaken        = "listNameTaken"
	choiceNameTaken      = "choiceNameTaken"
	listInUse            = "listInUse"
)
