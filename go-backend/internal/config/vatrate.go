// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package config

import (
	"context"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/stored"
	"github.com/google/uuid"
)

// vatRate is the key of the VAT rate, as a percentage: 15 for 15% (UC-070).
const vatRate = "vatRatePercent"

// mostVatRate is the largest VAT rate, 100% (redix-api #198 R4).
const mostVatRate = 100

// VatRateChange is one change of the VAT rate: when, by whom, and the rate it was and became (redix-api #198 R2).
type VatRateChange struct {
	ID       int64
	At       moment.Moment
	By       string
	From, To string
}

// vatRateKept is a History line's values of the VAT rate's row.
type vatRateKept struct{ VatRatePercent string }

// VatRateOf is the VAT rate in force, as its value keeps it, 15 for 15%: read each time it is asked, so a change holds at the next VAT workbook
// (#198 D7).
func VatRateOf(ctx context.Context, q *store.Queries) (string, error) {
	kept, err := q.ValueNamed(ctx, vatRate)
	if err != nil {
		return "", err
	}
	return kept.Value, nil
}

// VatRateChangesOf is every change of the VAT rate, newest first (#198 R9).
func VatRateChangesOf(ctx context.Context, q *store.Queries) ([]VatRateChange, error) {
	lines, err := q.ValueHistory(ctx, store.ValueHistoryParams{ProjectID: uuid.Nil, Key: vatRate})
	changed := make([]VatRateChange, 0, len(lines))
	for _, line := range lines {
		var was, is vatRateKept
		stored.Read([]byte(line.Before), &was)
		stored.Read([]byte(line.After), &is)
		changed = append(changed, VatRateChange{ID: line.ID, At: line.At, By: line.DisplayName, From: was.VatRatePercent, To: is.VatRatePercent})
	}
	return changed, err
}

// ChangeVatRate keeps typed as the VAT rate every VAT workbook works at from its next download, older periods too (redix-api #198 R1, R3), with
// one History line on its row (R2): 403 without ChangeVatRate (R7); invalidVatRate (400), the rate as it was, unless typed is a percentage from 0
// to 100 with at most two decimals (R4). The rule the web's Settings calls; the server's, so c names no project.
func ChangeVatRate(c changes.Change, typed string) error {
	if !c.Access.Holds(c.ProjectID, access.ChangeVatRate) {
		return changes.Refusal{Status: http.StatusForbidden}
	}
	rate, ok := fixed.TypedIn(typed)
	if !ok || rate < 0 || rate.Float() > mostVatRate || !rate.IsAcceptableMoney() {
		return changes.Refuse(http.StatusBadRequest, "invalidVatRate")
	}
	kept, err := c.Q.ValueNamed(c.Ctx, vatRate)
	if err != nil {
		return err
	}
	return c.SaveAs(historyaction.Update, "ConfigValues", kept.ID, map[string]any{"VatRatePercent": kept.Value}, map[string]any{"VatRatePercent": rate.Plain()},
		func() error {
			return c.Q.SaveValue(c.Ctx, store.SaveValueParams{ID: kept.ID, Key: vatRate, Value: rate.Plain()})
		})
}
