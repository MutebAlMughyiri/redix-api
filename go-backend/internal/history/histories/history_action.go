// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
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
var actionOf = map[historyaction.Action]HistoryAction{historyaction.Create: ActionCreated, historyaction.Update: ActionChanged, historyaction.Delete: ActionDeleted, historyaction.Disable: ActionDisabled,
	historyaction.Enable: ActionEnabled, historyaction.Submit: ActionSent, historyaction.Approve: ActionApproved, historyaction.Reject: ActionRejected, historyaction.Restore: ActionRestored,
	historyaction.RegisterProject: ActionRegistered, historyaction.ApproveProject: ActionApproved, historyaction.RejectProject: ActionRejected, historyaction.CloseProject: ActionClosed,
	historyaction.Attach: ActionAttached, historyaction.Give: ActionGiven, historyaction.Take: ActionTaken, historyaction.Archive: ActionArchived, historyaction.Retrieve: ActionRetrieved}
