// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// A project's own lists, which its columns offer: each choice named, with the sign it gives the amount, and stopped rather than deleted, so an
// entry never points at nothing (UC-013, FR-41, redix-api #193 R9, D4).

// ProjectList is one of a project's lists with its choices in order, as the app's Lists shows it and the web's.
type ProjectList struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Choices []Choice  `json:"choices"`
}

// ChoiceRequest is a choice as the app sends it, new or edited; a new one is offered whatever IsOffered says.
type ChoiceRequest struct {
	Name      string `json:"name"`
	Sign      Sign   `json:"sign,omitzero"`
	IsOffered bool   `json:"isOffered,omitzero"`
}

// ListsOf is projectID's lists in order, as the app's Lists shows them and the web's. The error is the database's.
func ListsOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]ProjectList, error) {
	rows, err := read.ListsOf(ctx, projectID)
	choices, choicesErr := choicesOf(ctx, read, projectID)
	var lists []ProjectList
	for _, row := range rows {
		lists = append(lists, ProjectList{ID: row.ID, Name: row.Name, Choices: choices[row.ID]})
	}
	return lists, errors.Join(err, choicesErr)
}

// listIn is listID of the change's project, with every list of it: changes.NotFound for one the project does not hold.
func listIn(c changes.Change, listID uuid.UUID) (store.List, []store.List, error) {
	lists, err := c.Q.ListsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return store.List{}, nil, err
	}
	at := slices.IndexFunc(lists, func(list store.List) bool { return list.ID == listID })
	if at < 0 {
		return store.List{}, nil, changes.NotFound
	}
	return lists[at], lists, nil
}

func nameOfList(row store.List) (uuid.UUID, string) { return row.ID, row.Name }

// CreateList adds the list typed as name, with no choices yet, as addList does: the rule both doors call. invalidName (400); listNameTaken (409).
func CreateList(c changes.Change, name string) (uuid.UUID, error) {
	named, ok := naming.Named(name)
	if !ok {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	return AddList(c, named)
}

// AddList adds the list named name after the project's own: listNameTaken (409). The one way a list is added, by hand, by a project file's import
// or with a new project.
func AddList(c changes.Change, name string) (uuid.UUID, error) {
	lists, err := c.Q.ListsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := refuseTaken(lists, uuid.Nil, name, listNameTaken, nameOfList); err != nil {
		return uuid.Nil, err
	}
	list := store.List{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Name: name, SortOrder: nextPlace(lists, func(row store.List) int64 { return row.SortOrder })}
	return list.ID, change{c}.saveList(store.List{}, list)
}

// RenameList names listID name, as renameList does: the rule both doors call. NotFound for a list the project does not hold; invalidName (400);
// listNameTaken (409).
func RenameList(c changes.Change, listID uuid.UUID, name string) error {
	named, ok := naming.Named(name)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	before, lists, err := listIn(c, listID)
	if err != nil {
		return err
	}
	if err := refuseTaken(lists, listID, named, listNameTaken, nameOfList); err != nil {
		return err
	}
	after := before
	after.Name = named
	return change{c}.saveList(before, after)
}

// DeleteList removes listID with its choices while no column offers it, as deleteList does: the rule both doors call. NotFound for a list the
// project does not hold; listInUse (409).
func DeleteList(c changes.Change, listID uuid.UUID) error {
	list, _, err := listIn(c, listID)
	if err != nil {
		return err
	}
	columns, err := ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	choices, choicesErr := c.Q.ListChoicesOf(c.Ctx, c.ProjectID)
	if err := errors.Join(err, choicesErr); err != nil {
		return err
	}
	for _, ofSet := range columns {
		if slices.ContainsFunc(ofSet, func(column Column) bool { return column.ListID == listID }) {
			return changes.Refuse(http.StatusConflict, listInUse)
		}
	}
	for _, choice := range choices {
		if choice.ListID != listID {
			continue
		}
		if err := c.Remove("ListChoices", choice.ID, choiceFields(choice), func() error { return c.Q.RemoveListChoice(c.Ctx, choice.ID) }); err != nil {
			return err
		}
	}
	return c.Remove("Lists", listID, listFields(list), func() error { return c.Q.RemoveList(c.Ctx, listID) })
}

// choicesIn is the choices of listID, in order: changes.NotFound for a list the change's project does not hold.
func choicesIn(c changes.Change, listID uuid.UUID) ([]store.ListChoice, error) {
	if _, _, err := listIn(c, listID); err != nil {
		return nil, err
	}
	choices, err := c.Q.ListChoicesOf(c.Ctx, c.ProjectID)
	return slices.DeleteFunc(choices, func(choice store.ListChoice) bool { return choice.ListID != listID }), err
}

func nameOfChoice(row store.ListChoice) (uuid.UUID, string) { return row.ID, row.Name }

// CreateChoice adds the choice typed at the end of listID, offered whatever it says, as addChoice does: the rule both doors call. The refusals of
// AddChoice.
func CreateChoice(c changes.Change, listID uuid.UUID, typed ChoiceRequest) error {
	typed.IsOffered = true
	return AddChoice(c, listID, typed)
}

// AddChoice adds the choice typed at the end of listID: NotFound for a list the project does not hold; invalidName and signedListExists (400);
// choiceNameTaken (409). The one way a choice is added, by hand, by a project file's import or with a new project.
func AddChoice(c changes.Change, listID uuid.UUID, typed ChoiceRequest) error {
	choices, err := choicesIn(c, listID)
	if err != nil {
		return err
	}
	after := store.ListChoice{ID: uuid.Must(uuid.NewV7()), ListID: listID, SortOrder: nextPlace(choices, func(row store.ListChoice) int64 { return row.SortOrder })}
	return keepChoice(c, choices, store.ListChoice{}, after, typed)
}

// EditChoice makes choiceID of listID as typed - its name, its sign, and whether a new entry is offered it -, as editChoice does: the rule both
// doors call. What entries already chose keeps its amount (R4). NotFound for a choice not the project's; invalidName and signedListExists (400);
// choiceNameTaken (409).
func EditChoice(c changes.Change, listID, choiceID uuid.UUID, typed ChoiceRequest) error {
	choices, err := choicesIn(c, listID)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(choices, func(choice store.ListChoice) bool { return choice.ID == choiceID })
	if at < 0 {
		return changes.NotFound
	}
	return keepChoice(c, choices, choices[at], choices[at], typed)
}

// keepChoice saves after, as typed makes it, in place of before among choices, its list's.
func keepChoice(c changes.Change, choices []store.ListChoice, before, after store.ListChoice, typed ChoiceRequest) error {
	name, named := naming.Named(typed.Name)
	if !named {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	if err := refuseTaken(choices, after.ID, name, choiceNameTaken, nameOfChoice); err != nil {
		return err
	}
	after.Name, after.Sign, after.IsOffered = name, int64(typed.Sign), typed.IsOffered
	if err := (change{c}).saveChoice(before, after); err != nil {
		return err
	}
	return refuseASecondSigned(c)
}

// refuseASecondSigned refuses signedListExists over the name of a set that now holds two lists whose choices give a sign (G4).
func refuseASecondSigned(c changes.Change) error {
	sets, err := c.Q.ColumnSetsOf(c.Ctx, c.ProjectID)
	columns, columnsErr := ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err := errors.Join(err, columnsErr); err != nil {
		return err
	}
	for _, set := range sets {
		if refuseTwoSigned(columns[set.ID]) != nil {
			return changes.RefuseOver(http.StatusBadRequest, signedListExists, "set", set.Name)
		}
	}
	return nil
}

// ReorderChoices puts listID's choices in the order ids gives, as reorderChoices does: the rule both doors call. NotFound for a list the project
// does not hold; invalidOrder (400) for ids that are not exactly its choices.
func ReorderChoices(c changes.Change, listID uuid.UUID, ids []uuid.UUID) error {
	choices, err := choicesIn(c, listID)
	if err != nil {
		return err
	}
	return reorder(choices, ids, func(row store.ListChoice) uuid.UUID { return row.ID },
		func(row store.ListChoice, place int64) store.ListChoice { row.SortOrder = place; return row }, change{c}.saveChoice)
}
