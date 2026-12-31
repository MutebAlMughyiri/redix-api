// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package history

// always are owners every request has: a file kept never shows alone, but through what it is attached to (D4).
var always = []string{""}

// Owners is what the records of each History table belong to: a part's lines are its owner's too, so an entry's last change reads its
// parts' lines (entries.LastChangeOf) and a history shows a part's line only where its owner's request wrote it (D4). A table missing here
// belongs to nothing else.
var Owners = map[string][]string{
	"EntryTables":         {"Entries"},
	"EntryAccounts":       {"Entries"},
	"EntryPaymentMethods": {"Entries"},
	"EntrySuppliers":      {"Entries"},
	"EntryAttachments":    {"Entries"},
	"Attachments":         always,
	"AccountCustodians":   {"Accounts"},
	"ContractAttachments": {"Contracts"},
	"Items":               {"Projects"},
	"ItemTables":          {"Items"},
	"ProjectColumns":      {"Projects"},
	"ColumnChoices":       {"ProjectColumns"},
	"ProjectPermissions":  {"Projects"},
	"InactiveMembers":     {"ProjectPermissions"},
	"ProjectRoleNames":    {"ProjectPermissions"},
	"UntickedTables":      {"ProjectPermissions"},
}
