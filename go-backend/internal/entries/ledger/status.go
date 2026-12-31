// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package ledger

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Status is where an entry stands.
type Status int64

// The statuses, in the order the database keeps them.
const (
	Draft Status = iota
	PendingApproval
	Approved
	Rejected
	Removed
)

// Statuses names the statuses as the API writes and reads them.
var Statuses = web.Enum{"draft", "pendingApproval", "approved", "rejected", "removed"}

// Name is the status's name, as the API writes it: "pendingApproval"; the web shows the word keyed by it (redix-api #165).
func (s Status) Name() string { return Statuses[s] }

// Word is the key of the status's word, as the web shows it: entries.pendingApproval.
func (s Status) Word() string { return "entries." + s.Name() }

// MarshalJSON writes the status by its name.
func (s Status) MarshalJSON() ([]byte, error) { return Statuses.Write(int64(s)) }
