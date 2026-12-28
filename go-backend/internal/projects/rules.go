// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package projects keeps the projects themselves: listing them, starting one, its name, description and units, closing it, the one a person
// opens straight into, and the admin's approval (redix-api #140).
package projects

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Status is where a project stands, as the database keeps it, written by name (redix-api #225 row 617).
type Status int64

// The statuses, in the order the database keeps them (lk_project_status).
const (
	Active Status = iota
	Finished
	PendingApproval
	Rejected
)

// statuses names the statuses as the API writes them.
var statuses = web.Enum{"active", "finished", "pendingApproval", "rejected"}

// Name is the status's name, as the API writes it and the web's words key it: "pendingApproval".
func (s Status) Name() string { return statuses[s] }

// MarshalJSON writes the status by its name.
func (s Status) MarshalJSON() ([]byte, error) { return statuses.Write(int64(s)) }

// IsApproved says whether the admin let the project in: active or finished, the projects a person's permissions count in (BR-34).
func (s Status) IsApproved() bool { return s == Active || s == Finished }

// The longest description a project keeps and the longest location (redix-api #194): the API's checks, and the
// numbers the web's fields hold the browser to and the app reads (redix-api #107 R8).
const (
	DescriptionMaxLength = 2000
	LocationMaxLength    = 2000
)

// LinkPattern is what a project's location is, as the web's field holds the browser to it: an HTTPS link with no space (redix-api #194).
const LinkPattern = `https://\S+`

// link is LinkPattern, the whole location.
var link = regexp.MustCompile(`^` + LinkPattern + `$`)

// The refusals a change to a project answers with.
const (
	projectFinished    = "projectFinished"
	invalidName        = naming.Invalid
	invalidDescription = "invalidDescription"
	invalidLocation    = "invalidLocation"
	unitNameTaken      = "unitNameTaken"
	pendingEntries     = "pendingEntries"
	notPending         = "notPending"
)

// newProject is a project as it is made: its name, its description and its units, each trimmed; "" when it may be kept, or the last
// refusal found - invalidName, invalidDescription, or unitNameTaken.
func newProject(name, description string, units []string) (string, string, []string, string) {
	kept, ok := naming.Named(name)
	refusal := ""
	trimmed := strings.TrimSpace(description)
	switch {
	case !ok:
		refusal = invalidName
	case utf8.RuneCountInString(trimmed) > DescriptionMaxLength:
		refusal = invalidDescription
	}
	var names []string
	for _, unit := range units {
		unitName, ok := naming.Named(unit)
		switch {
		case !ok:
			refusal = invalidName
		case slices.Contains(names, unitName):
			refusal = unitNameTaken
		default:
			names = append(names, unitName)
		}
	}
	return kept, trimmed, names, refusal
}

// projectFields is a project as History keeps it, under the names its lines have always used, such as ProjectId.
func projectFields(project store.Project) map[string]any {
	return map[string]any{
		"Name": project.Name, "StartDate": project.StartDate, "Status": project.Status, "RejectionReason": project.RejectionReason,
		"Description": project.Description, "Location": project.Location, "LastEntryNumber": project.LastEntryNumber, "Sells": project.Sells,
	}
}

// projectChange is what changed on a project, as History keeps it.
func projectChange(before, after store.Project) history.Change {
	was, is := history.Changed(projectFields(before), projectFields(after))
	return history.Change{Table: "Projects", RecordID: after.ID, ProjectID: after.ID, Before: was, After: is}
}

func unitFields(unit store.Unit) map[string]any {
	return map[string]any{"ProjectId": unit.ProjectID, "Name": unit.Name, "SortOrder": unit.SortOrder}
}
