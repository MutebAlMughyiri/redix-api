// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
)

// vatRateDialog is Settings' VAT rate in the details panel, for everyone signed in: the rate in force and its changes (redix-api #198 R7, R9).
func (s site) vatRateDialog(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	changed, err := config.VatRateChangesOf(r.Context(), s.Database.Queries())
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, vatRatePanel(p, p.vatRate, "", changed))
}

// keepVatRate keeps the rate typed through config.ChangeVatRate, the server's change, so no project's (#198 R1, R6), and draws the panel again
// with its new line, the rate under Settings' VAT rate beside it; refused, the panel keeps what was typed and says why.
func (s site) keepVatRate(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	typed := r.PostFormValue("rate")
	err := s.writer().Run(r.Context(), uuid.Nil, p.caller, func(c changes.Change) error { return config.ChangeVatRate(c, westernDigits(typed)) })
	refusal, err := refusalOf("vatRate", err)
	rate, rateErr := config.VatRateOf(r.Context(), s.Database.Queries())
	changed, changesErr := config.VatRateChangesOf(r.Context(), s.Database.Queries())
	p.vatRate = rate
	switch {
	case err != nil || rateErr != nil || changesErr != nil:
		failed(w)
	case refusal != "":
		draw(w, r, http.StatusOK, vatRatePanel(p, typed, refusal, changed))
	default:
		draw(w, r, http.StatusOK, vatRateKept(p, changed))
	}
}
