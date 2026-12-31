// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfiles

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/archive"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projectfile"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// ownerWords are where each owner's words start, so a refused row says why in the words of the rule that refused it, as the app's
// ProjectFileOwner does (D14).
var ownerWords = map[projectfile.Owner]string{projectfile.OwnerFile: "projects.loadFile", projectfile.OwnerEntry: "expenses",
	projectfile.OwnerStructure: "categories", projectfile.OwnerColumn: "columns", projectfile.OwnerAccount: "accounts", projectfile.OwnerContract: "contracts",
	projectfile.OwnerSupplier: "suppliers", projectfile.OwnerPaymentMethod: "paymentMethods", projectfile.OwnerReconciliation: "reconciliations"}

// placeOf is where a refused row is, as the file and its workbook name it: the item, the table and «#» with the row's place.
func placeOf(refused projectfile.Refusal) string {
	row := ""
	if refused.Row > 0 {
		row = "#" + strconv.Itoa(refused.Row)
	}
	return shell.PartsLine(refused.Category, refused.Item, refused.Table, row)
}

// reasonOf is why a row was refused, in p's words: its owner's word for its code, with the value and the column it names in its places.
func reasonOf(p shell.Page, refused projectfile.Refusal) string {
	return p.Words.Of(ownerWords[refused.Owner]+"."+refused.Code, refused.Value, refused.Column)
}

// loaded is what Import a file says once it answered: what the file would add, asked first, or what it brought; why it refused, and every refused
// row.
type loaded struct {
	shell.Said
	asks bool
	rows []projectfile.Refusal
}

// loadFileTab is Import a file in its tab (UC-071, redix-api #175 D3, #193 R13), for whoever handles the project's files.
func (s site) loadFileTab(_ *http.Request, p shell.Page) (templ.Component, error) {
	return loadFileView(p, loaded{}), nil
}

// loadFile answers the project file the form sent through the rule the app's route runs: what it would add (POST /load-file/preview), asking to
// import it, as the app's question asks; or the import itself (POST /load-file/import), saying what it brought. Refused, it says why in the app's
// words, every refused row listed as the app's Refused screen lists them. 403 without ImportProjectFile; 404 with no project open; a finished
// project imports nothing (AC-04.1).
func (s site) loadFile(w http.ResponseWriter, r *http.Request, p shell.Page) {
	step, ok := s.bringsIn(w, r, p, access.ImportProjectFile, "preview", "import")
	if !ok {
		return
	}
	content, _, err := web.FormFile(r)
	answer := loaded{Refusal: translations.ProjectsLoadFileProjectFinished, asks: step == "preview"}
	switch {
	case shell.NoFileSent(err):
		answer.Refusal = translations.DocumentsFileRequired
	case err != nil:
		shell.Failed(w, r, err)
		return
	case !p.Finished():
		var done projectfile.Loaded
		done, err = s.Importer.Import(r.Context(), p.Project.ID, p.Caller, content, answer.asks)
		refused, _ := errors.AsType[changes.Refusal](err)
		if answer.Refusal, err = shell.RefusalOf("projects.loadFile", err); err != nil {
			shell.Failed(w, r, err)
			return
		}
		answer.rows, _ = refused.Detail.([]projectfile.Refusal)
		if answer.Refusal == "" {
			answer.Notice = loadedWords(p, done)
		}
	}
	shell.Draw(w, r, http.StatusOK, loadFileAnswer(p, answer))
}

// bringsIn is the step, one of two, of a file r brings into p's project, ok false once the answer says why not: 404 with no project open or for
// another step, 403 without needs, ImportProjectFile or RetrieveProject (redix-api #208 R3).
func (s site) bringsIn(w http.ResponseWriter, r *http.Request, p shell.Page, needs access.Permission, preview, brings string) (step string, ok bool) {
	if step = r.PathValue("step"); !p.InProject() || (step != preview && step != brings) {
		http.NotFound(w, r)
		return step, false
	}
	if !p.May(needs) {
		s.Forbidden(w, r, p, needs)
		return step, false
	}
	return step, true
}

// loadedWords is what an import brings, as the app says it: what it adds to the project's tables, or that they hold everything already; and the
// entries it records, in how many tables, and the report when the file issued one.
func loadedWords(p shell.Page, done projectfile.Loaded) string {
	var adds []string
	for _, added := range done.Adds {
		adds = append(adds, p.Words.Of("projects.importPart."+added.Part, strconv.Itoa(added.Count)))
	}
	said := p.Words.Of(translations.ProjectsImportNothing)
	if len(adds) > 0 {
		said = p.Words.Of(translations.ProjectsImportAdds, p.Project.Name, shell.PartsLine(adds...))
	}
	records := ""
	switch {
	case done.Report > 0:
		records = p.Words.Of(translations.ProjectsLoadFileDone, strconv.Itoa(done.Entries), strconv.Itoa(done.Tables), strconv.FormatInt(done.Report, 10))
	case done.Entries > 0:
		records = p.Words.Of(translations.ProjectsLoadFileDoneNoReport, strconv.Itoa(done.Entries), strconv.Itoa(done.Tables))
	}
	return shell.PartsLine(said, records)
}

// tablesFile hands over the project's tables as a project workbook (GET /project-file/tables, redix-api #193 R13, #199 R6) through the rule the
// app's route runs, named as the app names it. 404 without ExportProjectFile, as More info grays Export tables.
func (s site) tablesFile(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() || !p.May(access.ExportProjectFile) {
		http.NotFound(w, r)
		return
	}
	content, projectName, err := projectfile.ExportWorkbook(r.Context(), s.Database.Queries(), s.Words, p.Project.ID)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	web.SendFile(w, statement.WorkbookType, p.Words.Of(translations.ProjectsTablesFileName, projectName)+".xlsx", content)
}

// archiveFile hands over the project's archive (GET /project-file/archive, AC-58.1) through the rule the app's route runs, named as the app names
// it, «{project} - أرشيف {date time}» by the project's clock. 404 without ArchiveProject or every table seen, as More info grays Archive.
func (s site) archiveFile(w http.ResponseWriter, r *http.Request, p shell.Page) {
	if !p.InProject() || p.WholeLacking(access.ArchiveProject) != "" {
		http.NotFound(w, r)
		return
	}
	content, projectName, err := archive.Take(r.Context(), s.Writer(), p.Project.ID, p.Caller)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	at := s.Clock.Now().In(p.Location()).Format("2006-01-02 15.04")
	web.SendFile(w, "application/json", p.Words.Of(translations.ProjectsArchiveFileName, projectName, at)+".json", content)
}

// retrieved is what Retrieve says: the preview of the archive chosen, what it retrieved, or why not, with the project an archive of another is
// of.
type retrieved struct {
	shell.Said
	preview archive.Retrieval
	when    string
	over    string
}

// retrieveTab is Retrieve in its tab (UC-073, redix-api #175 D3), for whoever handles the project's files.
func (s site) retrieveTab(_ *http.Request, p shell.Page) (templ.Component, error) {
	return retrieveView(p, retrieved{}), nil
}

// retrieveArchive answers the archive the form sent through the rule the app's route runs: its preview (POST /retrieve/preview) - when it was
// taken, by whom, and how many of each part the project holds now and after - asking to retrieve it, as the app's question asks; or the
// retrieve itself (POST /retrieve/archive), answering Retrieve again saying what it retrieved. Refused, it says why in the app's words, naming another
// project's archive. 403 without RetrieveProject or every table seen; 404 with no project open; a finished project retrieves nothing (R17).
func (s site) retrieveArchive(w http.ResponseWriter, r *http.Request, p shell.Page) {
	step, ok := s.bringsIn(w, r, p, access.RetrieveProject, "preview", "archive")
	if !ok {
		return
	}
	if !p.Caller.Access.SeesEveryTable(p.Project.ID) {
		s.Forbidden(w, r, p, access.RetrieveProject)
		return
	}
	preview := step == "preview"
	content, _, err := web.FormFile(r)
	answer := retrieved{Refusal: translations.ProjectsRetrieveProjectFinished}
	switch {
	case shell.NoFileSent(err):
		answer.Refusal = translations.DocumentsFileRequired
	case err != nil:
		shell.Failed(w, r, err)
		return
	case !p.Finished():
		answer.preview, err = archive.Retrieve(r.Context(), s.Writer(), p.Project.ID, p.Caller, content, preview)
		refused, _ := errors.AsType[changes.Refusal](err)
		if answer.Refusal, err = shell.RefusalOf("projects.retrieve", err); err != nil {
			shell.Failed(w, r, err)
			return
		}
		answer.over, _ = refused.Detail.(string)
	}
	answer.when = shell.MomentText(answer.preview.ArchivedAt, p.Location())
	if !preview && answer.Refusal == "" {
		answer.Notice = p.Words.Of(translations.ProjectsRetrieveDone, answer.when, strconv.FormatInt(answer.preview.After["entries"], 10))
		shell.Draw(w, r, http.StatusOK, retrieveView(p, answer))
		return
	}
	shell.Draw(w, r, http.StatusOK, retrieveAnswer(p, answer))
}

// partLine is a part's line in the preview, as the app's question writes it: its name, how many the project holds now and after.
func partLine(p shell.Page, preview archive.Retrieval, part string) string {
	return shell.Labelled(p.Words.Of("projects.retrieve.part."+part), shell.PartsLine(p.Words.Of(translations.ProjectsRetrieveNow)+" "+strconv.FormatInt(preview.Now[part], 10),
		p.Words.Of(translations.ProjectsRetrieveAfter)+" "+strconv.FormatInt(preview.After[part], 10)))
}
