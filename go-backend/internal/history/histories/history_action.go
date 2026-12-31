// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// HistoryAction is what a line of the project history says was done (D5).
type HistoryAction int64

// The actions, in the order the API names them.
const (
	ActionCreated HistoryAction = iota
	ActionChanged
	ActionDeleted
	ActionDisabled
	ActionEnabled
	ActionDrafted
	ActionSent
	ActionApproved
	ActionRejected
	ActionRestored
	ActionRegistered
	ActionClosed
	ActionAttached
	ActionGiven
	ActionTaken
	ActionIssued
	ActionArchived
	ActionRetrieved
)

var actions = web.Enum{"created", "changed", "deleted", "disabled", "enabled", "drafted", "sent", "approved", "rejected", "restored", "registered", "closed", "attached", "given", "taken", "issued", "archived", "retrieved"}

// MarshalJSON writes the action by its name.
func (v HistoryAction) MarshalJSON() ([]byte, error) { return actions.Write(int64(v)) }

// Name is the action by its name, as the API writes it and the web's words key it: "created".
func (v HistoryAction) Name() string { return actions[v] }

// actionOf is what a line of action says was done; a Create is said as its thing says it (an entry's is a draft, a report's is issued).
var actionOf = map[history.Action]HistoryAction{history.Create: ActionCreated, history.Update: ActionChanged, history.Delete: ActionDeleted, history.Disable: ActionDisabled,
	history.Enable: ActionEnabled, history.Submit: ActionSent, history.Approve: ActionApproved, history.Reject: ActionRejected, history.Restore: ActionRestored,
	history.RegisterProject: ActionRegistered, history.ApproveProject: ActionApproved, history.RejectProject: ActionRejected, history.CloseProject: ActionClosed,
	history.Attach: ActionAttached, history.Give: ActionGiven, history.Take: ActionTaken, history.Archive: ActionArchived, history.Retrieve: ActionRetrieved}
