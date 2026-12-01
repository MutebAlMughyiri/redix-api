// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package attachments_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// NFR-06, #97 D2 (the owner, 24 Nov 2026): the largest picture and the largest file are the config's pictureLimitBytes and fileLimitBytes, a
// changed value holding at the next file, and every word naming one says the limit that holds.
func TestR97_TheFileLimitsAreTheConfigsAndTheWordsSayThem(t *testing.T) {
	a := testapi.New(t)
	person, _ := a.Person("A")
	project := uuid.Must(uuid.NewV7())
	a.Exec(`INSERT INTO projects (id, name, start_date, status, rejection_reason, description, is_template, last_entry_number)
		VALUES (?, 'مشروع A', '2026-11-01', 0, '', '', 0, 0)`, project)
	a.Exec("UPDATE config_values SET value = '2500000' WHERE key = 'fileLimitBytes'")
	a.Exec("UPDATE config_values SET value = '500' WHERE key = 'pictureLimitBytes'")
	writer := changes.Writer{Database: a.Database, Clock: a.Clock}
	kept := func(content []byte, name string, anyFile bool) string {
		err := writer.Run(context.Background(), project, access.Caller{UserID: person}, func(c changes.Change) error {
			_, _, err := attachments.Keep(c, a.AttachmentsFolder, content, name, anyFile)
			return err
		})
		if refused, isRefusal := errors.AsType[changes.Refusal](err); isRefusal {
			return refused.Code
		}
		if err != nil {
			t.Fatal(err)
		}
		return ""
	}
	picture := func(size int) []byte {
		return append([]byte{0x89, 0x50, 0x4E, 0x47}, strings.Repeat(uuid.NewString(), size/36+1)[:size-4]...)
	}
	if got := kept(picture(600), "big.png", false); got != "imageTooLarge" {
		t.Errorf("a picture over the limit: %q", got)
	}
	if got := kept(picture(400), "small.png", false); got != "" {
		t.Errorf("a picture under the limit: %q", got)
	}
	if got := kept([]byte("%PDF-1.4 "+strings.Repeat("x", 2_600_000)), "big.pdf", true); got != "fileTooLarge" {
		t.Errorf("a file over the limit: %q", got)
	}
	_, words := a.Ask("GET", "/translations/ar", "", "")
	if got := testapi.Field(words, "documents.fileTooLarge"); got != "يجب أن يكون المستند أصغر من 2.5 ميغابايت." {
		t.Errorf("the file's word: %v", got)
	}
	if got := testapi.Field(words, "attachments.imageTooLarge"); got != "يجب أن تكون الصورة أقل من 0.0005 ميجابايت." {
		t.Errorf("the picture's word: %v", got)
	}
}
