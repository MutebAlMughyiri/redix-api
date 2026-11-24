// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package attachments_test

import (
	"context"
	"io/fs"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// Findings row 341: a file kept by a change that is then refused - a later file too large, as the web's contract form can send - goes with the
// change, leaving nothing on disk; a change that is kept keeps its file.
func TestR341_AFileKeptByAChangeNotKeptLeavesNothingOnDisk(t *testing.T) {
	a := testapi.New(t)
	person, _ := a.Person("A")
	project := uuid.Must(uuid.NewV7())
	a.Exec(`INSERT INTO projects (id, name, start_date, status, rejection_reason, description, is_template, last_entry_number)
		VALUES (?, 'مشروع A', '2026-11-01', 0, '', '', 0, 0)`, project)
	writer := changes.Writer{Database: a.Database, Clock: a.Clock}
	files := func() []string {
		var found []string
		_ = filepath.WalkDir(a.AttachmentsFolder, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				found = append(found, path)
			}
			return nil
		})
		return found
	}
	err := writer.Run(context.Background(), project, access.Caller{UserID: person}, func(c changes.Change) error {
		if _, _, err := attachments.Keep(c, a.AttachmentsFolder, []byte("%PDF-1.4 the first"), "first.pdf", true); err != nil {
			return err
		}
		return changes.Refuse(http.StatusBadRequest, "fileTooLarge")
	})
	if err == nil || len(files()) != 0 {
		t.Errorf("a refused change answered %v and left %v on disk", err, files())
	}
	err = writer.Run(context.Background(), project, access.Caller{UserID: person}, func(c changes.Change) error {
		_, _, err := attachments.Keep(c, a.AttachmentsFolder, []byte("%PDF-1.4 the second"), "second.pdf", true)
		return err
	})
	if err != nil || len(files()) != 1 {
		t.Errorf("a kept change answered %v and kept %v", err, files())
	}
}
