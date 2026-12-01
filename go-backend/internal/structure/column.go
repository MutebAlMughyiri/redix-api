// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/stored"
	"github.com/google/uuid"
)

// A column and its choices: what it is, what it accepts and the rules of a request to add or edit one (UC-013, BR-20, BR-21,
// redix-api #148).

// choice is one choice of a list column, as the column's definition keeps it (ColumnChoice): its id - what an entry keeps once it chooses it -
// its name and its sign, under the C# names, its sign a number.
type choice struct {
	ID   uuid.UUID `json:"Id"`
	Name string    `json:"Name"`
	Sign int64     `json:"Sign"`
}

// ChoiceView is a choice as the API writes it.
type ChoiceView struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Sign Sign      `json:"sign"`
}

// ChoiceRequest is a choice as the app sends it, for a new list or one gaining choices (ChoiceRequest).
type ChoiceRequest struct {
	Name string `json:"name"`
	Sign Sign   `json:"sign,omitzero"`
}

// column is what a default column and an item column hold alike (Column, FR-41): the rules of BR-20 and BR-21 are about it.
type column struct {
	Key           string
	Name          string
	DataType      DataType
	IsCore        bool
	IsRequired    bool
	ShowInReports bool
	SortOrder     int64
	Choices       []choice
}

const customKeyPrefix = "custom."

// entryFieldKeys are the columns an entry answers in a field of its own (Column.EntryFieldKeys, redix-api #129, R5).
var entryFieldKeys = []string{"description", "date", "supplier", "total", "amount", "account", "paymentMethod", "attachment", "contract", "outsideContract"}

func choicesIn(kept string) []choice {
	var choices []choice
	stored.Read([]byte(kept), &choices)
	return choices
}

func (c column) choicesText() string {
	written, _ := encode.JSON(append([]choice{}, c.Choices...))
	return string(written)
}

func ofItemColumn(row store.ItemColumn) column {
	return column{Key: row.Key, Name: row.Name, DataType: DataType(row.DataType), IsCore: row.IsCore, IsRequired: row.IsRequired,
		ShowInReports: row.ShowInReports, SortOrder: row.SortOrder, Choices: choicesIn(row.Choices)}
}

func ofDefaultColumn(row store.DefaultColumn) column {
	return column{Key: row.Key, Name: row.Name, DataType: DataType(row.DataType), IsCore: row.IsCore, IsRequired: row.IsRequired,
		ShowInReports: row.ShowInReports, SortOrder: row.SortOrder, Choices: choicesIn(row.Choices)}
}

// onItem is the column as item itemID's, at its own place (ItemColumn.Of).
func (c column) onItem(id, itemID uuid.UUID, isHidden bool) store.ItemColumn {
	return store.ItemColumn{ID: id, ItemID: itemID, IsHidden: isHidden, Key: c.Key, Name: c.Name, DataType: int64(c.DataType), IsCore: c.IsCore,
		IsRequired: c.IsRequired, ShowInReports: c.ShowInReports, SortOrder: c.SortOrder, Choices: c.choicesText()}
}

// inTemplate is the column as projectID's default column for itemType.
func (c column) inTemplate(id, projectID uuid.UUID, itemType int64) store.DefaultColumn {
	return store.DefaultColumn{ID: id, ProjectID: projectID, ItemType: itemType, Key: c.Key, Name: c.Name, DataType: int64(c.DataType), IsCore: c.IsCore,
		IsRequired: c.IsRequired, ShowInReports: c.ShowInReports, SortOrder: c.SortOrder, Choices: c.choicesText()}
}

// isCustom says whether a person added the column, rather than the template starting with it.
func (c column) isCustom() bool { return strings.HasPrefix(c.Key, customKeyPrefix) }

// signed says whether the column is a list whose choices give the amount a sign: a table has at most one (redix-api #129).
func (c column) signed() bool {
	return slices.ContainsFunc(c.Choices, func(one choice) bool { return Sign(one.Sign) != Unsigned })
}

func hasTwoSignedLists(columns []column) bool {
	count := 0
	for _, one := range columns {
		if one.signed() {
			count++
		}
	}
	return count > 1
}

// ColumnView is a column as the app shows it (ColumnView), and as the web's Add entry draws its field (redix-api #166).
type ColumnView struct {
	ID            uuid.UUID    `json:"id"`
	Key           string       `json:"key"`
	Name          string       `json:"name"`
	DataType      DataType     `json:"dataType"`
	IsCore        bool         `json:"isCore"`
	IsCustom      bool         `json:"isCustom"`
	IsRequired    bool         `json:"isRequired"`
	ShowInReports bool         `json:"showInReports"`
	Choices       []ChoiceView `json:"choices"`
	IsEntryField  bool         `json:"isEntryField"`
}

// ColumnOf is the item's column row as the app shows it: the one view both doors draw a column from (redix-api #166).
func ColumnOf(row store.ItemColumn) ColumnView { return ofItemColumn(row).view(row.ID) }

func (c column) view(id uuid.UUID) ColumnView {
	var choices []ChoiceView
	for _, one := range c.Choices {
		choices = append(choices, ChoiceView{ID: one.ID, Name: one.Name, Sign: Sign(one.Sign)})
	}
	return ColumnView{ID: id, Key: c.Key, Name: c.Name, DataType: c.DataType, IsCore: c.IsCore, IsCustom: c.isCustom(), IsRequired: c.IsRequired,
		ShowInReports: c.ShowInReports, Choices: choices, IsEntryField: slices.Contains(entryFieldKeys, c.Key)}
}

// choicesOf is what was typed as a list's choices, each a new choice with its sign: each name trimmed, the empty and the repeated ones gone
// (Column.ChoicesOf).
func choicesOf(typed []ChoiceRequest) []choice {
	var choices []choice
	for _, one := range typed {
		name := strings.TrimSpace(one.Name)
		if name != "" && !slices.ContainsFunc(choices, func(kept choice) bool { return kept.Name == name }) {
			choices = append(choices, choice{ID: uuid.Must(uuid.NewV7()), Name: name, Sign: int64(one.Sign)})
		}
	}
	return choices
}

func acceptable(choices []choice) bool {
	return !slices.ContainsFunc(choices, func(one choice) bool { _, ok := naming.Named(one.Name); return !ok })
}

// ColumnRequest is a new column as the app sends it (AddColumnRequest).
type ColumnRequest struct {
	Name          string          `json:"name"`
	DataType      DataType        `json:"dataType"`
	IsRequired    bool            `json:"isRequired"`
	ShowInReports bool            `json:"showInReports"`
	Choices       []ChoiceRequest `json:"choices"`
}

// refusalOfNew is why a column typed so cannot be added (Column.CheckNew): invalidName, invalidDataType for a file, or invalidOptions for a list
// with no acceptable choice, each a bad request; nil when it can.
func (typed ColumnRequest) refusalOfNew() error {
	choices := choicesOf(typed.Choices)
	_, named := naming.Named(typed.Name)
	switch {
	case !named:
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	case typed.DataType == File:
		return changes.Refuse(http.StatusBadRequest, invalidDataType)
	case typed.DataType == List && (len(choices) == 0 || !acceptable(choices)):
		return changes.Refuse(http.StatusBadRequest, invalidOptions)
	}
	return nil
}

// newColumn is the column a person typed, at sortOrder, with a key of its own; only a list keeps choices (DefaultColumn.New).
func (typed ColumnRequest) newColumn(sortOrder int64) column {
	name, _ := naming.Named(typed.Name)
	var choices []choice
	if typed.DataType == List {
		choices = choicesOf(typed.Choices)
	}
	return column{Key: customKeyPrefix + strings.ReplaceAll(uuid.Must(uuid.NewV7()).String(), "-", ""), Name: name, DataType: typed.DataType,
		IsRequired: typed.IsRequired, ShowInReports: typed.ShowInReports, SortOrder: sortOrder, Choices: choices}
}

// EditRequest is what a column becomes (EditColumnRequest); its type is not here, because it never changes (BR-21).
type EditRequest struct {
	Name          string          `json:"name"`
	IsRequired    bool            `json:"isRequired"`
	ShowInReports bool            `json:"showInReports"`
	NewChoices    []ChoiceRequest `json:"newChoices,omitzero"`
}

// edited is the column as typed makes it (Column.Edit), or the refusal: invalidName; coreColumn, a conflict, for more than a new name on a core
// column (BR-20); invalidOptions for new choices on anything but a list a person added, or one too long. A list's own choices stay, since
// entries hold their ids; new ones join them.
func (c column) edited(typed EditRequest) (column, error) {
	name, named := naming.Named(typed.Name)
	if !named {
		return c, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	if c.IsCore && (typed.IsRequired != c.IsRequired || typed.ShowInReports != c.ShowInReports) {
		return c, changes.Refuse(http.StatusConflict, coreColumn)
	}
	added := choicesOf(typed.NewChoices)
	if len(added) > 0 && (c.DataType != List || !c.isCustom() || !acceptable(added)) {
		return c, changes.Refuse(http.StatusBadRequest, invalidOptions)
	}
	c.Name, c.IsRequired, c.ShowInReports = name, typed.IsRequired, typed.ShowInReports
	c.Choices = slices.Clone(c.Choices)
	for _, one := range added {
		if !slices.ContainsFunc(c.Choices, func(kept choice) bool { return kept.Name == one.Name }) {
			c.Choices = append(c.Choices, one)
		}
	}
	return c, nil
}

// inOrder is the place of each of rows in ids, when ids name every one of them exactly once (ProjectStructure.PutInOrder).
func inOrder(rows []uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int64, bool) {
	sorted := func(list []uuid.UUID) []uuid.UUID {
		kept := slices.Clone(list)
		slices.SortFunc(kept, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		return kept
	}
	if !slices.Equal(sorted(rows), sorted(ids)) {
		return nil, false
	}
	places := map[uuid.UUID]int64{}
	for place, id := range ids {
		places[id] = int64(place)
	}
	return places, true
}

// IsEntryField says whether an entry answers the column key in a field of its own rather than among its column values: its description, date,
// supplier, amount, account, payment method, file, contract or place in it (Column.IsEntryField, redix-api #129, R5).
func IsEntryField(key string) bool { return slices.Contains(entryFieldKeys, key) }

// SignOfChoice is the sign value - a choice's id - gives the column, and whether the column is a list whose choices carry a sign at all
// (Column.SignedChoiceOf): what decides the direction of an entry's amount.
func SignOfChoice(row store.ItemColumn, value string) (Sign, bool) {
	one := ofItemColumn(row)
	if !one.signed() {
		return Unsigned, false
	}
	return Sign(one.choiceOf(value).Sign), true
}

// choiceOf is the choice whose id value holds; none, which gives no sign, when it names none of the column's.
func (c column) choiceOf(value string) choice {
	id, err := uuid.Parse(value)
	if err != nil {
		return choice{}
	}
	for _, one := range c.Choices {
		if one.ID == id {
			return one
		}
	}
	return choice{}
}

// ValueMaxLength is the longest value an entry may give a column (Column.ValueMaxLength): the API's check, and the number the web's field holds
// the browser to and the app reads (redix-api #107 R8).
const ValueMaxLength = 1000

// Accepts says whether an entry may give the column value (Column.Accepts): a number or an amount not negative with at most two decimals; a date
// as yyyy-MM-dd; the id of one of a list's choices; or a text of at most 1,000 characters.
func Accepts(row store.ItemColumn, value string) bool {
	one := ofItemColumn(row)
	switch one.DataType {
	case Number, Amount:
		typed, ok := fixed.TypedIn(value)
		return ok && typed.Number >= 0 && typed.Number.IsAcceptableMoney()
	case Date:
		_, err := time.Parse(time.DateOnly, value)
		return err == nil && len(value) == 10
	case List:
		return one.choiceOf(value).ID != uuid.Nil
	default:
		return utf8.RuneCountInString(value) <= ValueMaxLength
	}
}

// ChoiceNameIn is the name of what kept - an entry's column values as kept - chose in the one list among columns whose choices carry a sign
// (Column.SignedChoiceOf): a capital movement's type, as its screen names it; "" for none.
func ChoiceNameIn(columns []store.ItemColumn, kept string) (string, error) {
	values := map[string]string{}
	if err := json.Unmarshal([]byte(kept), &values); err != nil {
		return "", err
	}
	for _, row := range columns {
		if one := ofItemColumn(row); one.signed() {
			return one.choiceOf(values[row.Key]).Name, nil
		}
	}
	return "", nil
}

// Choice is one of a list column's choices: the id an entry keeps, its name and the sign it gives the amount.
type Choice struct {
	ID   uuid.UUID
	Name string
	Sign Sign
}

// ChoicesIn is the column's own choices, in their order.
func ChoicesIn(row store.ItemColumn) []Choice {
	var choices []Choice
	for _, one := range ofItemColumn(row).Choices {
		choices = append(choices, Choice{ID: one.ID, Name: one.Name, Sign: Sign(one.Sign)})
	}
	return choices
}

// ChoiceNameOf is the name of the column's choice whose id value holds; "" for none.
func ChoiceNameOf(row store.ItemColumn, value string) string {
	return ofItemColumn(row).choiceOf(value).Name
}
