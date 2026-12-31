// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package ledger names what an entry is and where it stands, as the database keeps them, and how each kind moves its account's money: the one
// owner every package that reads entries asks, so none keeps a copy of its own (EntryKind, EntryStatus, redix-api #87 G4).
package ledger
