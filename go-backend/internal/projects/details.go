// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projects

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// A project's own details: its time zone, name and description, and closing it (UC-006, redix-api #148).

// SetTimeZone sets the change's project's time zone to timeZone, as setTimeZone does: the rule both doors call, the app's route and the web's
// More info (redix-api #175). unknownTimeZone (400) for one REDIX does not offer; NotFound for no such project; projectFinished (409).
func SetTimeZone(c changes.Change, timeZone string) error {
	if !zones.Offered(timeZone) {
		return changes.Refuse(http.StatusBadRequest, "unknownTimeZone")
	}
	project, err := changes.Found(c.Q.ProjectWithID(c.Ctx, c.ProjectID))
	if err != nil {
		return err
	}
	if Status(project.Status) == Finished {
		return changes.Refuse(http.StatusConflict, projectFinished)
	}
	before, err := zones.Of(c.Ctx, c.Q, c.ProjectID)
	if err != nil || before == timeZone {
		return err
	}
	if err := c.Q.SetProjectTimeZone(c.Ctx, store.SetProjectTimeZoneParams{ProjectID: c.ProjectID, TimeZone: timeZone}); err != nil {
		return err
	}
	return c.Record(historyaction.Update, "ProjectTimeZones", c.ProjectID, map[string]any{"TimeZone": before}, map[string]any{"TimeZone": timeZone})
}

// RenameProject names the change's project name, as rename does: the rule both doors call, the app's route and the web's More info (redix-api
// #175). Refused as changeProject refuses; invalidName for a name not 1 to 100 letters.
func RenameProject(c changes.Change, name string) error {
	return changeProject(c, historyaction.Update, func(project projectChangeContext) error {
		named, ok := naming.Named(name)
		if !ok {
			return changes.Refuse(http.StatusBadRequest, invalidName)
		}
		project.project.Name = named
		return nil
	})
}

// DescribeProject gives the change's project description, as describe does: the rule both doors call, the app's route and the web's More info
// (redix-api #175). Refused as changeProject refuses; invalidDescription past 2,000 characters.
func DescribeProject(c changes.Change, description string) error {
	return changeProject(c, historyaction.Update, func(project projectChangeContext) error {
		kept := strings.TrimSpace(description)
		if len([]rune(kept)) > DescriptionMaxLength {
			return changes.Refuse(http.StatusBadRequest, invalidDescription)
		}
		project.project.Description = kept
		return nil
	})
}

// LocateProject keeps location, trimmed, as where the change's project's real estate is, as locate does: the rule both doors call, the app's route
// and the web's More info (redix-api #194); empty clears it. Refused as changeProject refuses; invalidLocation for anything but an HTTPS link
// with no space of at most 2,000 characters.
func LocateProject(c changes.Change, location string) error {
	return changeProject(c, historyaction.Update, func(project projectChangeContext) error {
		kept := strings.TrimSpace(location)
		if kept != "" && (!link.MatchString(kept) || utf8.RuneCountInString(kept) > LocationMaxLength) {
			return changes.Refuse(http.StatusBadRequest, invalidLocation)
		}
		project.project.Location = kept
		return nil
	})
}

// SellProject keeps whether the change's project shows «البيع والربح» on its summary, as sell does: the rule both doors call, the app's route
// and the web's More info (redix-api #229 D4). It changes no figure. Refused as changeProject refuses.
func SellProject(c changes.Change, sells bool) error {
	return changeProject(c, historyaction.Update, func(project projectChangeContext) error {
		project.project.Sells = sells
		return nil
	})
}

// CloseProject finishes the change's project, which then only reads (AC-04.1), as close does: the rule both doors call, the app's route and the
// web's More info (redix-api #175). Refused as changeProject refuses; pendingEntries (409) while an entry waits for approval.
func CloseProject(c changes.Change) error {
	waiting, err := c.Q.HasEntriesWaiting(c.Ctx, store.HasEntriesWaitingParams{ProjectID: c.ProjectID, PendingApproval: ledger.PendingApproval})
	if err != nil {
		return err
	}
	return changeProject(c, historyaction.CloseProject, func(project projectChangeContext) error {
		if waiting {
			return changes.Refuse(http.StatusConflict, pendingEntries)
		}
		project.project.Status = int64(Finished)
		return nil
	})
}
