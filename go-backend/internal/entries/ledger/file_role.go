// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package ledger

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// FileRole is what a file attached to an entry is: an entry's invoice, a contractor payment's receipt, or any other entry's file (UC-039).
type FileRole int64

// The roles, as the database keeps them.
const (
	Invoice FileRole = iota
	Receipt
	OtherFile
)

var fileRoles = web.Enum{"invoice", "receipt", "other"}

// MarshalJSON writes the role by its name.
func (r FileRole) MarshalJSON() ([]byte, error) { return fileRoles.Write(int64(r)) }

// Word is the key of the role's word, as the web shows it: entries.fileInvoice.
func (r FileRole) Word() string { return fileRoles.Word("entries.file", int64(r)) }
