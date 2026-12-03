// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
)

// What a new project holds (FR-05, redix-api #193 R12): its capital item, رأس المال, standing alone, with the column set and the list it asks a
// movement with, all of which the project may change but the date and the amount (D17, D21). Nothing is copied from another project.

// Start gives the change's project, just made, its capital item, whose sheet calculates each partner's share (AC-46.9), and the set it points at.
func Start(c changes.Change) error {
	const movements = "نوع الحركة"
	list, err := AddList(c, movements)
	if err != nil {
		return err
	}
	for _, choice := range []ChoiceRequest{{Name: "إضافة مبلغ", Sign: Plus, IsOffered: true}, {Name: "سحب مبلغ", Sign: Minus, IsOffered: true}} {
		if err := AddChoice(c, list, choice); err != nil {
			return err
		}
	}
	fixed := FixedColumns()
	columns := []Column{{Key: NewKey(), Name: movements, Holds: List, ShowInReports: true, ListID: list},
		{Key: NewKey(), Name: "الوصف", Holds: Description, ShowInReports: true}, fixed[0],
		{Key: NewKey(), Name: "الحساب", Holds: Account, IsRequired: true, ShowInReports: true},
		{Key: NewKey(), Name: "المرفق", Holds: File, ShowInReports: true}, fixed[1]}
	set, err := AddSet(c, nil, "أعمدة رأس المال", columns)
	if err != nil {
		return err
	}
	_, _, err = AddItem(c, NewItem{Name: "رأس المال", Type: Capital, SetID: set}, true)
	return err
}

// FixedColumns is the two columns every set has, the entry's date and its amount (R7).
func FixedColumns() []Column {
	return []Column{{Key: NewKey(), Name: "التاريخ", Holds: EntryDate, IsRequired: true, ShowInReports: true},
		{Key: NewKey(), Name: "المبلغ", Holds: EntryAmount, IsRequired: true, ShowInReports: true}}
}
