// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// addItems adds the main categories of the file the project lacks, and to each the items it lacks, at its end (D5, D13): every item of the file
// with the project's. A part its owner refuses is listed, and what is in it passed over.
//
//apidoc:gathers
func (i *importing) addItems() ([]placed, error) {
	lines, err := structure.ListOf(i.c.Ctx, i.c.Q, i.c.ProjectID, "")
	if err != nil {
		return nil, err
	}
	var items []placed
	for _, wanted := range i.file.Categories {
		line, found, err := i.lineOf(lines, wanted)
		if err != nil {
			return nil, err
		}
		for _, one := range wanted.Items {
			where := Refusal{Category: wanted.Name, Item: one.Name, Owner: OwnerStructure}
			name, ok := i.named(one.Name, where)
			if !found || !ok {
				continue
			}
			item, held := heldItem(lines, line, name, one.Side)
			if !held {
				if item, held, err = i.addItem(line, name, one, where); err != nil {
					return nil, err
				}
			}
			if held {
				items = append(items, placed{category: line.Name, wanted: one, item: item})
			}
		}
	}
	return items, nil
}

// lineOf is the line of lines the category wanted is, added when the project lacks it; an empty one for items standing alone. found is false for a
// category refused.
//
//apidoc:gathers
func (i *importing) lineOf(lines []structure.LineView, wanted fileCategory) (line structure.LineView, found bool, err error) {
	if wanted.Name == "" {
		return structure.LineView{}, true, nil
	}
	where := Refusal{Category: wanted.Name, Owner: OwnerStructure}
	name, ok := i.named(wanted.Name, where)
	if !ok {
		return structure.LineView{}, false, nil
	}
	at := slices.IndexFunc(lines, func(line structure.LineView) bool {
		return !line.StandsAlone && line.Name == name && line.Side == wanted.side()
	})
	if at >= 0 {
		return lines[at], true, nil
	}
	category, err := structure.AddCategory(i.c, name, wanted.side())
	if err == nil && wanted.IsDisabled {
		err = structure.ActivateCategory(i.c, category.ID, false)
	}
	found, err = i.took("categories", where, err)
	return structure.LineView{ID: category.ID, Name: name}, found, err
}

// heldItem is the item of the project the file's item named name on side is: in line or, for a line with no id, among those standing alone on side,
// where the built-in items are, so an import adds into them and never a third (redix-api #226 G8).
func heldItem(lines []structure.LineView, line structure.LineView, name string, side structure.Side) (structure.ItemView, bool) {
	for _, held := range lines {
		for _, item := range held.Items {
			isInLine := held.ID == line.ID || held.StandsAlone && line.ID == uuid.Nil && held.Side == side
			if isInLine && item.Name == name {
				return item, true
			}
		}
	}
	return structure.ItemView{}, false
}

// addItem adds wanted, named name, to line.
func (i *importing) addItem(line structure.LineView, name string, wanted fileItem, where Refusal) (structure.ItemView, bool, error) {
	item, err := structure.AddItem(i.c, structure.NewItem{Name: name, Side: wanted.Side, CategoryID: line.ID})
	if err == nil && wanted.IsDisabled {
		err = structure.ActivateItem(i.c, item.ID, false)
	}
	took, err := i.took("items", where, err)
	return structure.ItemViewOf(item), took, err
}
