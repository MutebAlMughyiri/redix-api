// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// choiceSigns are the signs a choice may give its entry's amount, in the order its form lists them.
var choiceSigns = []structure.Sign{structure.Unsigned, structure.Plus, structure.Minus}

// signWord is the word of a choice's sign: plus is lists.plus.
func signWord(sign structure.Sign) string { return "lists." + sign.Name() }

// choicesLine is a list's choices as a column's panel says them, each with its sign when it gives one.
func choicesLine(p page, choices []structure.Choice) string {
	names := make([]string, 0, len(choices))
	for _, choice := range choices {
		name := choice.Name
		if choice.Sign != structure.Unsigned {
			name += " (" + p.words.Of(signWord(choice.Sign)) + ")"
		}
		names = append(names, name)
	}
	return parts(names...)
}

// choiceLine is what a choice's row says under its name: that it is stopped, and its sign.
func choiceLine(p page, choice structure.Choice) string {
	stopped := ""
	if !choice.IsOffered {
		stopped = p.words.Of("lists.stopped")
	}
	return parts(stopped, p.words.Of(signWord(choice.Sign)))
}

// listPath is the page that keeps a list's choices, and choiceAt the page that draws one in the details panel.
func listPath(list structure.ProjectList) string { return "/list/" + list.ID.String() }

func choiceAt(list structure.ProjectList, choice structure.Choice) string {
	return "/details" + listPath(list) + "/" + choice.ID.String()
}

// choiceRows is a list's choices, in order.
func choiceRows(p page, list structure.ProjectList) []shapeRow {
	var rows []shapeRow
	for _, choice := range list.Choices {
		rows = append(rows, shapeRow{id: choice.ID, name: choice.Name, line: choiceLine(p, choice), detailsAt: choiceAt(list, choice)})
	}
	return rows
}

// choiceOf is the choice of list with choiceID, and whether it has one.
func choiceOf(list structure.ProjectList, choiceID uuid.UUID) (structure.Choice, bool) {
	at := slices.IndexFunc(list.Choices, func(choice structure.Choice) bool { return choice.ID == choiceID })
	if at < 0 {
		return structure.Choice{}, false
	}
	return list.Choices[at], true
}

// listOf is listID of the project, read through the rule the app's route answers; found false for one the project does not hold. The error is the
// database's.
func (s site) listOf(ctx context.Context, p page, listID uuid.UUID) (list structure.ProjectList, found bool, err error) {
	lists, err := structure.ListsOf(ctx, s.Database.Queries(), p.project.ID)
	at := slices.IndexFunc(lists, func(list structure.ProjectList) bool { return list.ID == listID })
	if at < 0 {
		return list, false, err
	}
	return lists[at], true, err
}

// choicesTab is a list's choices in its tab (redix-api #193 R9), opened from the list's panel. A list the project does not hold leaves the tab
// empty.
func (s site) choicesTab(r *http.Request, p page) (templ.Component, error) {
	listID, _ := uuid.Parse(r.URL.Query().Get("list"))
	list, _, err := s.listOf(r.Context(), p, listID)
	return choicesList(p, list, ""), err
}

// choiceAsked is the list a choice's page is about and the choice its path names, an empty one for a new one; ok false once answered 404 for a
// list or a choice there is none of.
func (s site) choiceAsked(w http.ResponseWriter, r *http.Request, p page) (list structure.ProjectList, choice structure.Choice, ok bool) {
	listID, _ := uuid.Parse(r.PathValue("list"))
	choiceID, _ := uuid.Parse(r.PathValue("id"))
	list, found, err := s.listOf(r.Context(), p, listID)
	choice, choiceFound := choiceOf(list, choiceID)
	return list, choice, answeredFound(w, r, found && (choiceFound || r.PathValue("id") == "new"), err)
}

// choiceDetails is a choice in the details panel, or a form of it: New choice (id new) and Edit (asking=edit). 404 as shaper and choiceAsked say.
func (s site) choiceDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	list, choice, ok := s.choiceAsked(w, r, p)
	switch {
	case !ok:
	case choice.ID == uuid.Nil || r.URL.Query().Get("asking") == "edit":
		draw(w, r, http.StatusOK, choiceForm(p, list, choice, said{}))
	default:
		draw(w, r, http.StatusOK, choicePanel(p, list, choice, said{}))
	}
}

// keepChoice keeps New choice (POST /list/{list}/new/add), Edit (…/{id}/edit), or Stop and Offer again (…/{id}/stop, …/{id}/offer, D4) through
// the rule the app's route runs, and answers the choice's panel, the list's choices beside it; refused, the form or the panel says why. 404 for an
// action there is none of.
func (s site) keepChoice(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	list, choice, ok := s.choiceAsked(w, r, p)
	if !ok {
		return
	}
	action := r.PathValue("action")
	if (choice.ID == uuid.Nil) != (action == "add") || !slices.Contains([]string{"add", "edit", "stop", "offer"}, action) {
		http.NotFound(w, r)
		return
	}
	typed := structure.ChoiceRequest{Name: choice.Name, Sign: choice.Sign, IsOffered: action == "offer"}
	if action == "add" || action == "edit" {
		at := slices.IndexFunc(choiceSigns, func(sign structure.Sign) bool { return sign.Name() == r.PostFormValue("sign") })
		typed = structure.ChoiceRequest{Name: r.PostFormValue("name"), Sign: choiceSigns[max(at, 0)], IsOffered: choice.IsOffered}
	}
	answer, err := s.shape(r, p, "lists", func(c changes.Change) error {
		if action == "add" {
			return structure.CreateChoice(c, list.ID, typed)
		}
		return structure.EditChoice(c, list.ID, choice.ID, typed)
	})
	if err == nil && answer.refusal == "" {
		list, _, err = s.listOf(r.Context(), p, list.ID)
	}
	switch {
	case err != nil:
		failed(w)
	case answer.refusal != "" && (action == "add" || action == "edit"):
		choice.Name, choice.Sign = typed.Name, typed.Sign
		draw(w, r, http.StatusOK, choiceForm(p, list, choice, answer))
	case answer.refusal != "":
		draw(w, r, http.StatusOK, choicePanel(p, list, choice, answer))
	default:
		kept, found := choiceOf(list, choice.ID)
		if !found {
			kept = list.Choices[len(list.Choices)-1]
		}
		draw(w, r, http.StatusOK, choicePanel(p, list, kept, said{}), choicesBeside(p, list))
	}
}

// reorderChoices keeps the order a drag or Alt+Up and Alt+Down left a list's choices in, through structure.ReorderChoices, and draws them again;
// refused, it says why above the list.
func (s site) reorderChoices(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	listID, _ := uuid.Parse(r.PathValue("list"))
	if _, found, err := s.listOf(r.Context(), p, listID); !answeredFound(w, r, found, err) {
		return
	}
	answer, err := s.shape(r, p, "lists", func(c changes.Change) error { return structure.ReorderChoices(c, listID, postedIDs(r)) })
	list, _, readErr := s.listOf(r.Context(), p, listID)
	if errors.Join(err, readErr) != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, choicesList(p, list, answer.refusal))
}
