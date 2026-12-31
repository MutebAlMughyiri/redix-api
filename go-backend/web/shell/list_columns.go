// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// listColumn is a column a person may show or hide in a list: its key in the list's cells and the word of its head.
type listColumn struct{ Key, Word string }

// ListColumns are each list's columns a person chooses among with «الأعمدة» (the owner, 24 Nov 2026), its first column, which names the row,
// always shown.
var ListColumns = map[string][]listColumn{
	"entries": {{"date", translations.ExpensesDate}, {"enteredAt", translations.EntriesEnteredAt}, {"item", translations.ContractsItem}, {"supplier", translations.ExpensesSupplier},
		{"status", translations.EntriesStatus}, {"amount", translations.ExpensesAmount}},
}

// Shows says whether the list's column key is shown: every column but those the person hid.
func (v View) Shows(list, key string) bool { return !slices.Contains(v.Hidden[list], key) }

// chooseColumns keeps the columns the «الأعمدة» menu of the list the path names left shown, hiding the others, in their cookie, and draws the
// tab in front again with them; 404 for a list with no choice of columns.
func (s Site) chooseColumns(w http.ResponseWriter, r *http.Request, p Page, caller access.Caller) {
	list := r.PathValue("list")
	columns, known := ListColumns[list]
	if !known || r.ParseForm() != nil {
		http.NotFound(w, r)
		return
	}
	hidden := viewOf(r, s.Contents).Hidden
	hidden.Del(list)
	for _, column := range columns {
		if !slices.Contains(r.PostForm["shown"], column.Key) {
			hidden.Add(list, column.Key)
		}
	}
	SetPreference(w, columnsCookie, hidden.Encode())
	s.turn(w, r, p, caller, func(v View) View {
		v.Hidden = hidden
		return v
	})
}
