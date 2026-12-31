// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package notifications

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"strconv"
)

// Kind is what happened, as the database keeps it.
type Kind int64

// The kinds of thing a person is told.
const (
	EntrySubmitted Kind = iota
	EntryApproved
	EntryRejected
	ProjectApproved
	ProjectRejected
	// PermissionRequested tells whoever approves a project's permission requests of one waiting; PermissionRequestApproved and
	// PermissionRequestRejected tell the person who asked (redix-api #112 R6).
	PermissionRequested
	PermissionRequestApproved
	PermissionRequestRejected
	// JoinRequested tells whoever approves a project's join requests of one waiting; JoinRequestApproved and JoinRequestRejected tell the
	// person who asked, a rejection naming no project (redix-api #202 R14, G6).
	JoinRequested
	JoinRequestApproved
	JoinRequestRejected
	// AddedToProject welcomes a person whom New user added to a project, which tapping it opens, and is emailed even before their first sign-in
	// (redix-api #124 R3).
	AddedToProject
	// ProjectRegistered tells whoever approves the projects people register of one waiting, which tapping opens Registered projects (UC-066, the
	// owner, 28 Dec 2026).
	ProjectRegistered
	// EntryRemoved tells whoever recorded an approved entry that it was removed, which tapping opens the project's Home, the entry read no more;
	// PermissionsChanged tells a person that a manager ticked or unticked one of their permissions, which tapping opens My permissions; and
	// RemovedFromProject tells them they were taken out of the project, the last they are told of it (UC-036, the owner, 28 Dec 2026).
	EntryRemoved
	PermissionsChanged
	RemovedFromProject
)

var kinds = web.Enum{"entrySubmitted", "entryApproved", "entryRejected", "projectApproved", "projectRejected", "permissionRequested",
	"permissionRequestApproved", "permissionRequestRejected", "joinRequested", "joinRequestApproved", "joinRequestRejected", "addedToProject",
	"projectRegistered", "entryRemoved", "permissionsChanged", "removedFromProject"}

// Name is the kind's name, as the API writes it and the app's words key it: notifications.entrySubmitted.
func (k Kind) Name() string { return kinds[k] }

// IsAboutProject says whether the notification is about its project itself, approved, rejected or registered, which opens no screen of the
// project on the app and the web alike: the project list, or Registered projects for one registered (redix-app's NotificationRow.isAboutProject).
func (k Kind) IsAboutProject() bool {
	return k == ProjectApproved || k == ProjectRejected || k == ProjectRegistered
}

// IsForOutsiders says whether k is told to someone who holds nothing in its project, so the bell lists it all the same: a rejected request to
// join, the person never let in (redix-api #202 G6), a project registered, told to the admins (UC-066), and a removal from the project, told
// once it is done (the owner, 28 Dec 2026).
func (k Kind) IsForOutsiders() bool {
	return k == JoinRequestRejected || k == ProjectRegistered || k == RemovedFromProject
}

// IsOnceUntilRead says whether k is told once until its person reads it: permissions changed, which a manager ticking one permission after
// another would otherwise tell, push and mail at every tick (UC-036).
func (k Kind) IsOnceUntilRead() bool { return k == PermissionsChanged }

// Kinds is every kind, in the order the database numbers them: what a person chooses to have emailed (redix-api #124 R4).
func Kinds() []Kind {
	all := make([]Kind, len(kinds))
	for i := range all {
		all[i] = Kind(i)
	}
	return all
}

// KindNamed is the kind name names, as Name writes it; false for none.
func KindNamed(name string) (Kind, bool) {
	value, err := kinds.Parse(name)
	return Kind(value), err == nil
}

// EmailsByDefault says whether k is emailed to someone who never chose: the welcome, which the owner asked for by name, and an entry waiting for
// a decision, until prod has its push keys (the owner, 28 Dec 2026, decisions); every other kind waits for the person to turn it on
// (redix-api #124 R12, D7).
func (k Kind) EmailsByDefault() bool { return k == AddedToProject || k == EntrySubmitted }

// ByTelegram says whether k also goes to its person's linked Telegram chat: the welcome alone, which the owner asked for by name (redix-api #219
// R2, R3).
func (k Kind) ByTelegram() bool { return k == AddedToProject }

// TelegramWord is the key of k's Telegram text, which names its project: notifications.addedToProjectTelegram (redix-api #219 R2, #225 row 619).
func (k Kind) TelegramWord() string { return "notifications." + k.Name() + "Telegram" }

// IsWelcome says whether k is the welcome, emailed by its own template with the server's links and the stores' badges (redix-api #219 R10, R12).
func (k Kind) IsWelcome() bool { return k == AddedToProject }

// TextIn is what a notice of k says in words, in the bell and on the phone: one about an entry, entryNumber above 0, names the entry by its
// number, notifications.<kind>Numbered, and never its amount, which a lock screen would show (the owner, 28 Dec 2026).
func (k Kind) TextIn(words map[string]string, entryNumber int64) string {
	if entryNumber == 0 {
		return words["notifications."+k.Name()]
	}
	return translations.Fill(words["notifications."+k.Name()+"Numbered"], strconv.FormatInt(entryNumber, 10))
}

// EmailTextIn is what an email of k says in words: the welcome's own, notifications.addedToProjectEmail, which tells a newcomer how to sign in
// and stays out of the bell and the phone, where the welcome says only that they were added (the owner, 28 Dec 2026); any other kind's TextIn.
func (k Kind) EmailTextIn(words map[string]string, entryNumber int64) string {
	if k.IsWelcome() {
		return words["notifications."+k.Name()+"Email"]
	}
	return k.TextIn(words, entryNumber)
}

// MailsUnproven says whether k is emailed to an address no code or Google ever reached: the welcome alone, which comes before the person's first
// sign-in (redix-api #124 R10).
func (k Kind) MailsUnproven() bool { return k == AddedToProject }

// ProjectNameOf is name, its project's, as a notification of k shows it on every door: "" for a rejected request to join, the person never let in
// (redix-api #202 G6, #225 row 618).
func (k Kind) ProjectNameOf(name string) string {
	if k == JoinRequestRejected {
		return ""
	}
	return name
}

// MarshalJSON writes the kind by its name.
func (k Kind) MarshalJSON() ([]byte, error) { return kinds.Write(int64(k)) }
