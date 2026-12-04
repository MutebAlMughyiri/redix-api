// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
)

// tableForm is the form of a table, the one wherever a table is asked (UC-012, UC-020, redix-api #193 R21 to R24, D23): Add item asks any number of
// them, isList, and an item's Tables one, for the item called itemName. Whatever changes what it asks - a table added or taken away, the
// contract ticked, the side chosen - draws its tables again at redraw, from what is typed.
type tableForm struct {
	id, redraw, itemName, contractor string
	itemType                         structure.ItemType
	isList                           bool
	sets                             []structure.Set
	tables                           []tableTyped
}

// tableTyped is a table as its form typed it, and the contractors its search found. An empty contractor keeps a contract's own.
type tableTyped struct {
	name, contractorText, value string
	setID, contractor           uuid.UUID
	isContract, isOpenValue     bool
	contractors                 []suppliers.View
}

// tablesIn is the tables form typed, in order.
func tablesIn(form url.Values) []tableTyped {
	var typed []tableTyped
	for _, at := range form["table"] {
		table := tableTyped{name: form.Get("name." + at), contractorText: form.Get("contractorText." + at), value: form.Get("value." + at),
			isContract: form.Get("contract."+at) == "on", isOpenValue: form.Get("openValue."+at) == "on"}
		table.setID, _ = uuid.Parse(form.Get("set." + at))
		table.contractor, _ = uuid.Parse(form.Get("contractor." + at))
		typed = append(typed, table)
	}
	return typed
}

// tablesTyped is the tables form typed as the rules take them: invalidValue (400) for a contract's value that is no number, as the app refuses it before
// sending.
func tablesTyped(form url.Values) ([]contracts.NewTable, error) {
	var tables []contracts.NewTable
	for _, typed := range tablesIn(form) {
		value, isNumber := typedIn(typed.value)
		if typed.isContract && !typed.isOpenValue && !isNumber {
			return nil, changes.Refuse(http.StatusBadRequest, "invalidValue")
		}
		tables = append(tables, contracts.NewTable{Name: typed.name, SetID: typed.setID, IsContract: typed.isContract, SupplierID: typed.contractor,
			Value: value.Number, IsOpenValue: typed.isOpenValue})
	}
	return tables, nil
}

// asksContract says whether the form asks if a table is a contract: of an expense item's alone (R24).
func (f tableForm) asksContract() bool { return f.itemType == structure.Expenses }

// offered is table with the columns it is offered first: those of the project's newest table of its kind, else the project's first set (D25).
func (f tableForm) offered(table tableTyped) tableTyped {
	if len(f.sets) == 0 {
		return table
	}
	used := slices.IndexFunc(f.sets, func(set structure.Set) bool {
		if table.isContract {
			return set.ForContracts
		}
		return slices.Contains(set.ForTables, f.itemType)
	})
	table.setID = f.sets[max(used, 0)].ID
	return table
}

// pressed is the tables form typed once what it says was pressed is done: a table added, the at-th taken away, its contract ticked or not, or the side
// chosen. A table whose kind or side changed is offered its columns again.
func (f tableForm) pressed(form url.Values) []tableTyped {
	typed := tablesIn(form)
	at, _ := strconv.Atoi(form.Get("at"))
	isOne := at >= 0 && at < len(typed)
	switch press := form.Get("press"); {
	case press == "add":
		return append(typed, f.offered(tableTyped{}))
	case press == "remove" && isOne:
		return slices.Delete(typed, at, at+1)
	case press == "tick" && isOne:
		typed[at] = f.offered(typed[at])
	case press == "side":
		for at, table := range typed {
			table.isContract = table.isContract && f.asksContract()
			typed[at] = f.offered(table)
		}
	}
	return typed
}

// draws is what makes an element draw the form's tables again as press on the at-th leaves them.
func (f tableForm) draws(press string, at int) templ.Attributes {
	return f.redraws(press, at, f.id+".all")
}

// redraws is what makes an element draw the part of the form with id again as press on the at-th leaves it.
func (f tableForm) redraws(press string, at int, id string) templ.Attributes {
	part := "[id='" + id + "']"
	return templ.Attributes{"hx-get": f.redraw, "hx-include": "closest form", "hx-target": part, "hx-select": part, "hx-swap": "outerHTML",
		"hx-vals": `{"press":"` + press + `","at":"` + strconv.Itoa(at) + `"}`}
}

// idOf is the id of the at-th table's part named part.
func (f tableForm) idOf(at int, part string) string {
	return f.id + "." + strconv.Itoa(at) + "." + part
}

// tableFormOf is asked as form typed it: its tables as what was pressed leaves them, else those asked begins with, else one; the project's column sets;
// and the contractors each ticked one's search finds. The error is the database's.
func (s site) tableFormOf(ctx context.Context, p page, asked tableForm, form url.Values) (tableForm, error) {
	read := s.Database.Queries()
	sets, err := structure.SetsOf(ctx, read, p.project.ID)
	asked.sets = sets
	switch {
	case form.Has("typed"):
		asked.tables = asked.pressed(form)
	case len(asked.tables) == 0:
		asked.tables = []tableTyped{asked.offered(tableTyped{})}
	}
	for at, table := range asked.tables {
		if table.isContract {
			found, searchErr := suppliers.Search(ctx, read, p.project.ID, p.caller, table.contractorText)
			asked.tables[at].contractors, err = found, errors.Join(err, searchErr)
		}
	}
	return asked, err
}

// setChoice is a form's choice of a table's columns: its id, the name of its field, its item's name, which a new set is offered when nothing else names
// it, the project's sets, the one chosen, whether a new one's name is being asked, what that name begins as, and why it was refused.
type setChoice struct {
	id, name, itemName, newName string
	sets                        []structure.Set
	chosen                      uuid.UUID
	isNaming                    bool
	refusal                     string
}

// newWord is the word of the button a new set is made with: the first one the project has, or another.
func (f setChoice) newWord() string {
	if len(f.sets) == 0 {
		return "columns.addHere"
	}
	return "columns.newSet"
}

// asks is what each of the choice's buttons sends of it.
func (f setChoice) asks() templ.Attributes {
	asked, _ := json.Marshal(map[string]string{"field": f.id, "of": f.name, "offered": f.itemName})
	return templ.Attributes{"hx-vals": string(asked)}
}

// setField draws a form's choice of a table's columns again (redix-api #193 R46): asking a new set's name (GET /set-field?naming=on) - the table's, else
// its item's, as the form around it has them typed or chosen -, or once the set is added (POST /set-field), chosen, its Columns open beside the form; refused, it
// says why.
func (s site) setField(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	f := setChoice{id: r.Form.Get("field"), name: r.Form.Get("of"), isNaming: r.Form.Get("naming") == "on"}
	f.chosen, _ = uuid.Parse(r.Form.Get(f.name))
	itemID, _ := uuid.Parse(r.Form.Get("item"))
	item, _, _, err := structure.ViewOf(r.Context(), s.Database.Queries(), p.project.ID, itemID)
	if err != nil {
		failed(w)
		return
	}
	f.itemName = cmp.Or(item.Name, r.Form.Get("offered"))
	f.newName = cmp.Or(strings.TrimSpace(r.Form.Get(strings.Replace(f.name, "set", "name", 1))), strings.TrimSpace(r.Form.Get("name")), f.itemName)
	if r.Method == http.MethodPost {
		var answer said
		answer, err = s.shape(r, p, "columnSets", func(c changes.Change) error {
			added, err := structure.CreateSet(c, r.PostFormValue("newSet"))
			if err == nil {
				f.chosen = added
			}
			return err
		})
		if f.refusal, f.isNaming = answer.refusal, answer.refusal != ""; f.isNaming {
			f.newName = r.PostFormValue("newSet")
		}
	}
	sets, setsErr := structure.SetsOf(r.Context(), s.Database.Queries(), p.project.ID)
	shown, _, shownErr := s.setOf(r.Context(), p, f.chosen)
	if errors.Join(err, setsErr, shownErr) != nil {
		failed(w)
		return
	}
	f.sets = sets
	if r.Method == http.MethodPost && !f.isNaming {
		draw(w, r, http.StatusOK, setField(p, f), columnsBeside(p, shown))
		return
	}
	draw(w, r, http.StatusOK, setField(p, f))
}
