// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package reports

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// The VAT statement's files: one ZIP of every file of its expenses, streamed as it is read (the owner, 28 Dec 2026, redix-app #113).

// vatFile is one file of the VAT statement's ZIP: the name it takes there and where it is kept.
type vatFile struct{ name, path string }

// vatFilesOf is every file of vat's expenses kept under folder, each named after its entry's number, a name unique in the ZIP and safe on any
// system, or, once a file is not kept, the number of its entry, which refuses the whole ZIP, so no ZIP leaves a file out unsaid.
func vatFilesOf(vat entries.VatStatement, folder string) ([]vatFile, int64, error) {
	taken := map[string]bool{}
	var files []vatFile
	for _, expense := range vat.Expenses {
		for _, file := range expense.Files {
			path := filepath.Join(folder, filepath.FromSlash(file.StoragePath))
			if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
				return nil, expense.Number, nil
			} else if err != nil {
				return nil, 0, err
			}
			files = append(files, vatFile{name: uniqueName(fmt.Sprintf("%d-%s", expense.Number, safeName(file.FileName)), taken), path: path})
		}
	}
	return files, 0, nil
}

// EntryMissingAFile is the number of the first of vat's expenses whose file is not kept under folder, 0 while every file is: the entry the VAT
// refund page names as it grays its ZIP, in the app and on the web, as the ZIP itself refuses with it.
func EntryMissingAFile(vat entries.VatStatement, folder string) (int64, error) {
	_, missing, err := vatFilesOf(vat, folder)
	return missing, err
}

// safeName is a file's name as any system keeps it: a letter no system takes in a name, a separator among them, as an underscore.
func safeName(name string) string {
	safe := strings.Map(func(letter rune) rune {
		if letter < 0x20 || strings.ContainsRune(`/\:*?"<>|`, letter) {
			return '_'
		}
		return letter
	}, strings.TrimSpace(name))
	if strings.Trim(safe, ". ") == "" {
		return "file"
	}
	return safe
}

// uniqueName is name, or the first of name (2), name (3)... not in taken, its extension kept at its end; the name it answers is taken.
func uniqueName(name string, taken map[string]bool) string {
	extension := filepath.Ext(name)
	unique := name
	for number := 2; taken[strings.ToLower(unique)]; number++ {
		unique = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, extension), number, extension)
	}
	taken[strings.ToLower(unique)] = true
	return unique
}

// SendVatFiles answers the files of c's project's VAT statement for the period r's query names as one ZIP, vat-<from>-<to>.zip, each file read
// from folder as it is written, so none is held whole in memory: the rule both doors call, the app's route and the web's. A refusal, or a file
// not kept, is answered before the ZIP begins; a file that fails once it has begun stops the ZIP short of its directory, which no program opens
// as a ZIP, and is logged.
func SendVatFiles(w http.ResponseWriter, r *http.Request, c changes.Change, folder string) {
	from, to, err := VatPeriodOf(r.URL.Query())
	var vat entries.VatStatement
	if err == nil {
		vat, err = entries.VatStatementOf(c, from, to)
	}
	var files []vatFile
	var missing int64
	if err == nil {
		files, missing, err = vatFilesOf(vat, folder)
	}
	if err == nil && missing != 0 {
		err = changes.RefuseOver(http.StatusConflict, "attachmentMissing", "entryNumber", missing)
	}
	if changes.Answered(w, r, err) {
		return
	}
	web.Keep(w, "application/zip", vatFileName(from, to, ".zip"))
	archive := zip.NewWriter(w)
	for _, file := range files {
		if err := zipped(archive, file); err != nil {
			slog.Error("the VAT statement's ZIP stopped short", "projectId", c.ProjectID, "file", file.name, "error", err)
			return
		}
	}
	if err := archive.Close(); err != nil {
		slog.Error("the VAT statement's ZIP did not end", "projectId", c.ProjectID, "error", err)
	}
}

// zipped writes file into archive under its name, read as it is written.
func zipped(archive *zip.Writer, file vatFile) error {
	kept, err := os.Open(file.path)
	if err != nil {
		return err
	}
	defer kept.Close()
	written, err := archive.Create(file.name)
	if err == nil {
		_, err = io.Copy(written, kept)
	}
	return err
}

// vatFiles downloads the VAT statement's files as one ZIP.
func (s Routes) vatFiles(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	SendVatFiles(w, r, changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}, s.folder)
}
