// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package ledger

// Step is what one step of an entry's approval was, as entry_decisions keeps it: sent for approval, approved or rejected (UC-028, UC-032).
type Step int64

// The steps, as the database keeps them.
const (
	SubmittedBy Step = iota
	ApprovedBy
	RejectedBy
)
