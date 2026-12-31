// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"
	"strings"
	"unicode"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// quickAdding says whether the form shows Quick add: opened by its button, and kept open as the form is drawn again.
func (f entryForm) quickAdding() bool { return f.typed.Get("quickAdd") == "1" }

// searched is what the supplier search holds, trimmed, and whether it is all digits, which Quick add takes as a VAT number, as the app's dialog
// does.
func (f entryForm) searched() (string, bool) {
	text := strings.TrimSpace(f.typed.Get("supplierText"))
	return text, text != "" && !strings.ContainsFunc(text, func(letter rune) bool { return !unicode.IsDigit(letter) })
}

// quickAddName is the name Quick add starts from: what the search held, unless it is a VAT number.
func (f entryForm) quickAddName() string {
	if text, isNumber := f.searched(); !isNumber {
		return text
	}
	return ""
}

// quickAddVatNumber is the VAT number Quick add starts from: what the search held, when it is all digits.
func (f entryForm) quickAddVatNumber() string {
	if text, isNumber := f.searched(); isNumber {
		return text
	}
	return ""
}

// quickAddSupplier adds the supplier Quick add names through suppliers.Add, the rule the app's picker runs - waiting for approval unless the
// caller approves suppliers -, and picks it: Add entry, or Change, drawn again with what was typed and the supplier chosen. Refused, Quick add
// says why in the app's words (UC-019). 403 without AddSupplier
// or in a finished project, where the app grays the button (AC-04.1, redix-api #208).
func (s site) quickAddSupplier(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() || shell.ParsedForm(r) != nil {
		http.NotFound(w, r)
		return
	}
	if p.Refusal(access.AddSupplier) != "" {
		s.Forbidden(w, r, p, access.AddSupplier)
		return
	}
	typed, tab := r.PostForm, "addEntry"
	if typed.Has("entry") {
		tab = "changeEntry"
	}
	var added store.Supplier
	err := s.Change(r, p, func(c changes.Change) (err error) {
		added, err = suppliers.Add(c, suppliers.Request{Name: typed.Get("quickAddName"), VatNumber: spelling.WesternDigits(typed.Get("quickAddVatNumber"))})
		return err
	})
	refusal, err := shell.RefusalOf("suppliers", err)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if refusal != "" {
		shell.Draw(w, r, http.StatusOK, quickAddSupplier(p, "/tab/"+tab, typed.Get("quickAddName"), typed.Get("quickAddVatNumber"), refusal))
		return
	}
	for _, key := range []string{"quickAdd", "quickAddName", "quickAddVatNumber"} {
		typed.Del(key)
	}
	typed.Set("supplier", added.ID.String())
	typed.Set("supplierText", added.Name)
	front := r.Clone(r.Context())
	front.URL.RawQuery = typed.Encode()
	drawn, err := s.Contents[tab](front, p)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	w.Header().Set("HX-Retarget", "[id='addEntry.form']")
	w.Header().Set("HX-Reselect", "[id='addEntry.form']")
	shell.Draw(w, r, http.StatusOK, drawn)
}
