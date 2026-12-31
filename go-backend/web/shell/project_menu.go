// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// joinRemoval is how a join request is taken back, by its id's end and its word: Withdraw while it waits, Dismiss once rejected (D4).
func joinRemoval(request users.JoinRequestView) (string, string) {
	if request.IsWaiting() {
		return "withdraw", translations.ProjectsJoinWithdraw
	}
	return "dismiss", translations.ProjectsJoinDismiss
}

// joinRequestText is a join request as the person's project menu says it (D4): waiting, or rejected and why, over the UUID they typed.
func joinRequestText(p Page, request users.JoinRequestView) string {
	stands := p.Words.Of(translations.ProjectsJoinWaiting)
	if !request.IsWaiting() {
		stands = p.Words.Of(translations.ProjectsJoinRejected, request.RejectionReason)
	}
	return stands + "\n" + request.ProjectID.String()
}
