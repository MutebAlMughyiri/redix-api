// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
)

// Routes exports and imports project files.
type Routes struct {
	database db.DB
	importer Importer
}

// Importer brings project files into projects one at a time, whichever door asks, the app's or the web's: an import asked while another runs
// waits in a queue and starts when it finishes, a preview too, since it does the whole import and undoes it (the owner, 30 Dec 2026,
// redix-api #232). running holds the one place.
type Importer struct {
	writer  changes.Writer
	running chan struct{}
}

// NewImporter is the server's one Importer, writing to database as clock tells the time.
func NewImporter(database db.DB, clock clock.Clock) Importer {
	return Importer{writer: changes.Writer{Database: database, Clock: clock}, running: make(chan struct{}, 1)}
}

// Map routes the export of a project's tables, for whoever holds ExportProjectFile, and the import of a project file, for whoever holds
// ImportProjectFile (D10, redix-api #130 D2, #208 R3); a file that records rows also needs what recording them does
// (access.Access.LoadsProjectFiles, findings row 342).
func Map(router *web.Router, gate *access.Gate, database db.DB, importer Importer) {
	s := Routes{database: database, importer: importer}
	// Downloads the project's setup as a project file: its columns, categories, items and tables, accounts, payment methods and approved suppliers,
	// and no entry or person.
	router.Handle("GET", "/projects/{projectId:guid}/project-file/json", gate.Needs(access.ExportProjectFile, s.export))
	// Downloads the same as a project workbook, a sheet per table headed by its columns, to fill and import (redix-api #199).
	router.Handle("GET", "/projects/{projectId:guid}/project-file/xlsx", gate.Needs(access.ExportProjectFile, s.exportWorkbook))
	// Imports a project file into the project. With preview=true it answers what it would add and changes nothing.
	router.Handle("POST", "/projects/{projectId:guid}/project-file", gate.Changes(access.ImportProjectFile, s.load))
}

// Owner is whose rule refused a part of a project file, which says whose words the app shows for its code (D14).
type Owner string

const (
	// OwnerFile is the file itself, read as a project: an account the project lacks, a file named in a row, a choice no list holds, a column
	// that holds something else, a report the project issued already.
	OwnerFile Owner = "file"
	// OwnerEntry is Add entry, which every row goes through (AC-57.4).
	OwnerEntry Owner = "entry"
	// OwnerStructure is the structure: a category, an item or a table.
	OwnerStructure Owner = "structure"
	// OwnerColumn is a column or a choice of it.
	OwnerColumn Owner = "column"
	// OwnerAccount is an account.
	OwnerAccount Owner = "account"
	// OwnerContract is a contract.
	OwnerContract Owner = "contract"
	// OwnerSupplier is a supplier of the register.
	OwnerSupplier Owner = "supplier"
	// OwnerPaymentMethod is a payment method.
	OwnerPaymentMethod Owner = "paymentMethod"
	// OwnerReconciliation is the reconciliation of the actual balances.
	OwnerReconciliation Owner = "reconciliation"
)

// Refusal is one refusal of an import (AC-57.5, D14): where it is, by the file's category, item and table, and the
// row's place counted from 1 (0 for the part itself), whose rule refused it and its code, with the value and the column's name a code names.
type Refusal struct {
	Category string `json:"category"`
	Item     string `json:"item"`
	Table    string `json:"table"`
	Row      int    `json:"row"`
	Owner    Owner  `json:"owner"`
	Code     string `json:"code"`
	Value    string `json:"value"`
	Column   string `json:"column"`
}

// Parts are what an import may add, in the order it says so.
var Parts = []string{"categories", "items", "tables", "columns", "choices", "accounts", "paymentMethods", "suppliers", "actualBalances"}

// Added is how many of a part of Parts an import adds.
type Added struct {
	Part  string `json:"part"`
	Count int    `json:"count"`
}

// Loaded is what an import answers: what it added to the project, each part it added to; and how many entries it recorded, in how many
// tables, and the number of the report it issued, 0 for none (AC-57.7).
type Loaded struct {
	Adds    []Added `json:"adds"`
	Entries int     `json:"entries"`
	Tables  int     `json:"tables"`
	Report  int64   `json:"report"`
}

// load imports a project file as Importer.Import says; ?preview=true answers what it would add, changing nothing.
func (s Routes) load(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	content, _, sent := attachments.Sent(w, r)
	if !sent {
		return
	}
	loaded, err := s.importer.Import(r.Context(), web.ID(r, "projectId"), caller, content, r.URL.Query().Get("preview") == "true")
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, loaded)
	}
}

// errPreviewed undoes an import that was only to be previewed.
var errPreviewed = errors.New("projectfile: previewed")

// Import brings the project file content holds into projectID, by caller, as one change (FR-57, redix-api #193 R13): the rule both doors call; with
// preview, everything is done and undone, so it answers what the import would add, or refuse. A file that is not a project file answers
// notAProjectFile, a newer one newerVersion (400, AC-57.9). One that brings money in also needs what recording it by hand does,
// needsWhatLoadingDoes (403, findings row 342), and a project holding no entry, projectHasEntries (409, AC-57.3). Then everything the project
// lacks is added, and nothing it holds is changed (R16); every row is recorded through Add entry's own checks and approved in the caller's name
// (D7, AC-57.4), counting from the file's report time (D12), what each account really held becomes one reconciliation (D8, AC-57.8), and the
// file's report is issued with its number and time (D9, AC-57.7). Any refusal, a row's or a part's, answers rowsRefused (400) with every one of
// them under rows, and nothing is saved (D3, D14, AC-57.5). It waits its turn while another import runs, and runs none for a request gone
// while it waited.
func (i Importer) Import(ctx context.Context, projectID uuid.UUID, caller access.Caller, content []byte, preview bool) (Loaded, error) {
	select {
	case i.running <- struct{}{}:
		defer func() { <-i.running }()
	case <-ctx.Done():
		return Loaded{}, ctx.Err()
	}
	var loaded Loaded
	err := i.writer.Run(ctx, projectID, caller, func(c changes.Change) (err error) {
		if loaded, err = load(c, content); err != nil || !preview {
			return err
		}
		return errPreviewed
	})
	if errors.Is(err, errPreviewed) {
		err = nil
	}
	return loaded, err
}

// importing is a project file being brought into c's project: what it added so far, what was refused, and the project's own parts by name, which
// the file's parts name; ownNames is the project's name of each fact of the entry the file names otherwise, by the file's name (findings row 467);
// says is every word in Arabic, which a workbook and a row's words are written in.
type importing struct {
	c                            changes.Change
	says                         arabic
	file                         file
	adds                         map[string]int
	refused                      []Refusal
	accounts, methods, suppliers map[string]uuid.UUID
	ownNames                     map[string]string
}

// load imports content into c's project, as Importer.Import says: a JSON project file, or a project workbook read in the Arabic words (redix-api #199 R9).
func load(c changes.Change, content []byte) (Loaded, error) {
	says, err := translations.Words(c.Ctx, c.Q, "ar")
	if err != nil {
		return Loaded{}, err
	}
	projectFile, refused, err := read(content, says)
	if err != nil {
		return Loaded{}, err
	}
	if projectFile.records() {
		if err := refuseRecording(c); err != nil {
			return Loaded{}, err
		}
	}
	i := &importing{c: c, says: says, file: projectFile, adds: map[string]int{}, refused: refused, ownNames: map[string]string{}}
	if err := i.refuseTheReport(); err != nil {
		return Loaded{}, err
	}
	places, err := i.parts()
	if err != nil {
		return Loaded{}, err
	}
	balances := i.balances()
	i.adds["actualBalances"] = len(balances)
	recorded, err := i.record(places)
	if err != nil {
		return Loaded{}, err
	}
	if len(i.refused) > 0 {
		return Loaded{}, changes.RefuseOver(http.StatusBadRequest, "rowsRefused", "rows", i.refused)
	}
	tables, err := i.settle(recorded, balances)
	loaded := Loaded{Entries: len(recorded), Tables: tables, Report: projectFile.Report.Number}
	for _, part := range Parts {
		if i.adds[part] > 0 {
			loaded.Adds = append(loaded.Adds, Added{Part: part, Count: i.adds[part]})
		}
	}
	return loaded, err
}

// refuseRecording refuses a file that brings money in: needsWhatLoadingDoes (403) to whoever may not do by hand what it does, and
// projectHasEntries (409) for a project holding an entry.
func refuseRecording(c changes.Change) error {
	if !c.Access.LoadsProjectFiles(c.ProjectID) {
		return changes.Refuse(http.StatusForbidden, "needsWhatLoadingDoes")
	}
	holds, err := c.Q.ProjectHoldsEntries(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	if holds {
		return changes.Refuse(http.StatusConflict, "projectHasEntries")
	}
	return nil
}

// refuseTheReport lists reportAlreadyIssued for a report the project issued already.
//
//apidoc:gathers
func (i *importing) refuseTheReport() error {
	number := i.file.Report.Number
	issued, err := i.c.Q.PeriodicReportSnapshot(i.c.Ctx, store.PeriodicReportSnapshotParams{ProjectID: i.c.ProjectID, Number: number})
	if number > 0 && len(issued) > 0 {
		i.refused = append(i.refused, Refusal{Owner: OwnerFile, Code: "reportAlreadyIssued", Value: strconv.FormatInt(number, 10)})
	}
	return err
}

// settle approves the entries recorded, from the file's report time, keeps what each account really held and issues the file's report: how many
// tables hold the entries.
func (i *importing) settle(recorded []kept, balances []accounts.Actual) (int, error) {
	zone, err := zones.Of(i.c.Ctx, i.c.Q, i.c.ProjectID)
	if err != nil {
		return 0, err
	}
	reportedAt, _ := i.file.Report.at(zone)
	approvedAt := i.c.Now
	if i.file.Report.Number > 0 {
		approvedAt = reportedAt
	}
	tables := map[uuid.UUID]bool{}
	for _, row := range recorded {
		if err := entries.Approve(i.c, row.entry, approvedAt); err != nil {
			return 0, err
		}
		tables[row.tableID] = true
	}
	if len(balances) > 0 {
		if code, err := codeOf(accounts.Enter(i.c, balances)); err != nil || code != "" {
			return 0, orRefused(err, []Refusal{{Owner: OwnerReconciliation, Code: code}})
		}
	}
	if i.file.Report.Number > 0 {
		var previous store.LatestPeriodicReportRow
		if previous, err = reports.LatestOf(i.c); err == nil {
			_, err = reports.Issue(i.c, previous, i.file.Report.Number, reportedAt)
		}
	}
	return len(tables), err
}

// codeOf is the code of an owner's refusal, "" when it did not refuse; any other failure stays an error.
//
//apidoc:gathers
func codeOf(err error) (string, error) {
	if refused, ok := errors.AsType[changes.Refusal](err); ok {
		return refused.Code, nil
	}
	return "", err
}

// orRefused is the error given, or the import refused over rows.
func orRefused(err error, rows []Refusal) error {
	if err != nil {
		return err
	}
	return changes.RefuseOver(http.StatusBadRequest, "rowsRefused", "rows", rows)
}

// took says whether an owner added one of part, which is counted, or else lists its refusal at where; any other failure is the error.
func (i *importing) took(part string, where Refusal, err error) (bool, error) {
	code, err := codeOf(err)
	switch {
	case err != nil:
		return false, err
	case code != "":
		where.Code = code
		i.refused = append(i.refused, where)
		return false, nil
	}
	i.adds[part]++
	return true, nil
}

// named is the name typed trimmed, and whether it may name a part; invalidName is listed at where for one that may not.
func (i *importing) named(typed string, where Refusal) (string, bool) {
	name, ok := naming.Named(typed)
	if !ok {
		where.Code = naming.Invalid
		i.refused = append(i.refused, where)
	}
	return name, ok
}
