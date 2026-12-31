// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package vat

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// vatRateDialog is Settings' VAT rate in the details panel, for everyone signed in: the rate in force and its changes (redix-api #198 R7, R9).
func (s site) vatRateDialog(w http.ResponseWriter, r *http.Request, p shell.Page) {
	changed, err := config.VatRateChangesOf(r.Context(), s.Database.Queries())
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, vatRatePanel(p, p.VatRate, "", changed))
}

// keepVatRate keeps the rate typed through config.ChangeVatRate, the server's change, so no project's (#198 R1, R6), and draws the panel again
// with its new line, the rate under Settings' VAT rate beside it; refused, the panel keeps what was typed and says why.
func (s site) keepVatRate(w http.ResponseWriter, r *http.Request, p shell.Page) {
	typed := r.PostFormValue("rate")
	err := s.Writer().Run(r.Context(), uuid.Nil, p.Caller, func(c changes.Change) error { return config.ChangeVatRate(c, spelling.WesternDigits(typed)) })
	refusal, err := shell.RefusalOf("vatRate", err)
	rate, rateErr := config.VatRateOf(r.Context(), s.Database.Queries())
	changed, changesErr := config.VatRateChangesOf(r.Context(), s.Database.Queries())
	p.VatRate = rate
	switch failure := errors.Join(err, rateErr, changesErr); {
	case failure != nil:
		shell.Failed(w, r, failure)
	case refusal != "":
		shell.Draw(w, r, http.StatusOK, vatRatePanel(p, typed, refusal, changed))
	default:
		shell.Draw(w, r, http.StatusOK, vatRateKept(p, changed))
	}
}
