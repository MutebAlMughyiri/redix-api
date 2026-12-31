// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package history

// Action is what was done, as LK_HistoryAction names it.
type Action string

// The actions History records.
const (
	SignIn  Action = "SignIn"
	SignOut Action = "SignOut"
	Create  Action = "Create"
	Update  Action = "Update"
	Disable Action = "Disable"
	Enable  Action = "Enable"
	// Give and Take tick and untick a person's permission or table, as the screen's «منح» and «سحب» say (findings row 625).
	Give              Action = "Give"
	Take              Action = "Take"
	RegisterProject   Action = "RegisterProject"
	ApproveProject    Action = "ApproveProject"
	Approve           Action = "Approve"
	Reject            Action = "Reject"
	RejectProject     Action = "RejectProject"
	TurnOnBiometrics  Action = "TurnOnBiometrics"
	TurnOffBiometrics Action = "TurnOffBiometrics"
	Submit            Action = "Submit"
	Attach            Action = "Attach"
	CloseProject      Action = "CloseProject"
	Delete            Action = "Delete"
	Restore           Action = "Restore"
	// SignInByFingerprint is a session a code began, opened again by the phone's fingerprint or face after it ended (redix-api #190 R8).
	SignInByFingerprint Action = "SignInByFingerprint"
	// SignInByGoogle is a session opened by the email a Google account proved (redix-api #190 R20).
	SignInByGoogle Action = "SignInByGoogle"
	// Archive and Retrieve are a project archived and retrieved from an archive, one line each on the project (UC-073 D9).
	Archive  Action = "Archive"
	Retrieve Action = "Retrieve"
)
