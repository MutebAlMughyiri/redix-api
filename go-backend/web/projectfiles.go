// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/a-h/templ"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/archive"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/projectfile"
)

// mayHandFiles says whether p's caller handles the project's files, ManageProjectFiles, as the app's Project.mayHandFiles: More info then offers
// Export tables, Import a file, Archive and Retrieve (the owner, 8 Dec 2026).
func (p page) mayHandFiles() bool { return p.may(access.ManageProjectFiles) }

// mayBringIn says whether p's caller may import a project file or retrieve an archive: they handle its files, in a project not finished, as the
// app's Project.mayBringIn (UC-071, UC-073 R17).
func (p page) mayBringIn() bool { return !p.finished() && p.mayHandFiles() }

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
	return parts(refused.Category, refused.Item, refused.Table, row)
}

// reasonOf is why a row was refused, in p's words: its owner's word for its code, with the value and the column it names in its places.
func reasonOf(p page, refused projectfile.Refusal) string {
	return p.words.Of(ownerWords[refused.Owner]+"."+refused.Code, refused.Value, refused.Column)
}

// loaded is what Import a file says once it answered: what the file would add, asked first, or what it brought; why it refused, and every refused
// row.
type loaded struct {
	said
	asks bool
	rows []projectfile.Refusal
}

// loadFileTab is Import a file in its tab (UC-071, redix-api #175 D3, #193 R13), for whoever handles the project's files.
func (s site) loadFileTab(_ *http.Request, p page) (templ.Component, error) {
	return loadFileView(p, loaded{}), nil
}

// loadFile answers the project file the form sent through the rule the app's route runs: what it would add (POST /load-file/preview), asking to
// import it, as the app's question asks; or the import itself (POST /load-file/import), saying what it brought. Refused, it says why in the app's
// words, every refused row listed as the app's Refused screen lists them. 403 without ManageProjectFiles; 404 with no project open; a finished
// project imports nothing (AC-04.1).
func (s site) loadFile(w http.ResponseWriter, r *http.Request) {
	p, step, ok := s.bringsIn(w, r, "preview", "import")
	if !ok {
		return
	}
	content, _, err := attachments.FormFile(r)
	answer := loaded{said: said{refusal: "projects.loadFile.projectFinished"}, asks: step == "preview"}
	switch {
	case err != nil:
		answer.refusal = "documents.fileRequired"
	case !p.finished():
		var done projectfile.Loaded
		done, err = projectfile.Import(r.Context(), changes.Writer{Database: s.Database, Clock: s.Clock}, p.project.ID, p.caller, content, answer.asks)
		refused, _ := errors.AsType[changes.Refusal](err)
		if answer.refusal, err = refusalOf("projects.loadFile", err); err != nil {
			failed(w)
			return
		}
		answer.rows, _ = refused.Detail.([]projectfile.Refusal)
		if answer.refusal == "" {
			answer.notice = p.loadedWords(done)
		}
	}
	draw(w, r, http.StatusOK, loadFileAnswer(p, answer))
}

// bringsIn is the page and the step, one of two, of a file r brings into the project, ok false once the answer says why not: 404 with no project
// open or for another step, 403 without ManageProjectFiles.
func (s site) bringsIn(w http.ResponseWriter, r *http.Request, preview, brings string) (p page, step string, ok bool) {
	if p, ok = s.working(w, r); !ok {
		return p, "", false
	}
	if step = r.PathValue("step"); !p.inProject() || (step != preview && step != brings) {
		http.NotFound(w, r)
		return p, step, false
	}
	if !p.may(access.ManageProjectFiles) {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		return p, step, false
	}
	return p, step, true
}

// loadedWords is what an import brings, as the app says it: what it adds to the project's tables, or that they hold everything already; and the
// entries it records, in how many tables, and the report when the file issued one.
func (p page) loadedWords(done projectfile.Loaded) string {
	var adds []string
	for _, added := range done.Adds {
		adds = append(adds, p.words.Of("projects.importPart."+added.Part, strconv.Itoa(added.Count)))
	}
	said := p.words.Of("projects.importNothing")
	if len(adds) > 0 {
		said = p.words.Of("projects.importAdds", p.project.Name, parts(adds...))
	}
	records := ""
	switch {
	case done.Report > 0:
		records = p.words.Of("projects.loadFileDone", strconv.Itoa(done.Entries), strconv.Itoa(done.Tables), strconv.FormatInt(done.Report, 10))
	case done.Entries > 0:
		records = p.words.Of("projects.loadFileDoneNoReport", strconv.Itoa(done.Entries), strconv.Itoa(done.Tables))
	}
	return parts(said, records)
}

// tablesFile hands over the project's tables as a project file (GET /project-file/tables, redix-api #193 R13) through the rule the app's route runs,
// named as the app names it. 404 without ManageProjectFiles, as More info leaves Export tables out.
func (s site) tablesFile(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	if !p.inProject() || !p.may(access.ManageProjectFiles) {
		http.NotFound(w, r)
		return
	}
	content, projectName, err := projectfile.Export(r.Context(), s.Database.Queries(), p.project.ID)
	if err != nil {
		failed(w)
		return
	}
	web.SendFile(w, "application/json", p.words.Of("projects.tablesFileName", projectName)+".json", content)
}

// archiveFile hands over the project's archive (GET /project-file/archive, AC-58.1) through the rule the app's route runs, named as the app names
// it, «{project} - أرشيف {date time}» by the project's clock. 404 without ManageProjectFiles, as More info leaves Archive out.
func (s site) archiveFile(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	if !p.inProject() || !p.may(access.ManageProjectFiles) {
		http.NotFound(w, r)
		return
	}
	content, projectName, err := archive.Take(r.Context(), changes.Writer{Database: s.Database, Clock: s.Clock}, p.project.ID, p.caller)
	if err != nil {
		failed(w)
		return
	}
	at := s.Clock.Now().In(p.location()).Format("2006-01-02 15.04")
	web.SendFile(w, "application/json", p.words.Of("projects.archiveFileName", projectName, at)+".json", content)
}

// retrieved is what Retrieve says: the preview of the archive chosen, what it retrieved, or why not, with the project an archive of another is
// of.
type retrieved struct {
	said
	preview archive.Retrieval
	when    string
	over    string
}

// retrieveTab is Retrieve in its tab (UC-073, redix-api #175 D3), for whoever handles the project's files.
func (s site) retrieveTab(_ *http.Request, p page) (templ.Component, error) {
	return retrieveView(p, retrieved{}), nil
}

// retrieveArchive answers the archive the form sent through the rule the app's route runs: its preview (POST /retrieve/preview) - when it was
// taken, by whom, and how many of each part the project holds now and after - asking to retrieve it, as the app's question asks; or the
// retrieve itself (POST /retrieve/archive), answering Retrieve again saying what it retrieved. Refused, it says why in the app's words, naming another
// project's archive. 403 without ManageProjectFiles; 404 with no project open; a finished project retrieves nothing (R17).
func (s site) retrieveArchive(w http.ResponseWriter, r *http.Request) {
	p, step, ok := s.bringsIn(w, r, "preview", "archive")
	if !ok {
		return
	}
	preview := step == "preview"
	content, _, err := attachments.FormFile(r)
	answer := retrieved{refusal: "projects.retrieve.projectFinished"}
	switch {
	case err != nil:
		answer.refusal = "documents.fileRequired"
	case !p.finished():
		answer.preview, err = archive.Retrieve(r.Context(), changes.Writer{Database: s.Database, Clock: s.Clock}, p.project.ID, p.caller, content, preview)
		refused, _ := errors.AsType[changes.Refusal](err)
		if answer.refusal, err = refusalOf("projects.retrieve", err); err != nil {
			failed(w)
			return
		}
		answer.over, _ = refused.Detail.(string)
	}
	answer.when = momentText(answer.preview.ArchivedAt, p.location())
	if !preview && answer.refusal == "" {
		answer.notice = p.words.Of("projects.retrieveDone", answer.when, strconv.FormatInt(answer.preview.After["entries"], 10))
		draw(w, r, http.StatusOK, retrieveView(p, answer))
		return
	}
	draw(w, r, http.StatusOK, retrieveAnswer(p, answer))
}

// partLine is a part's line in the preview, as the app's question writes it: its name, how many the project holds now and after.
func partLine(p page, preview archive.Retrieval, part string) string {
	return p.words.Of("projects.retrieve.part."+part) + ": " + p.words.Of("projects.retrieveNow") + " " + strconv.FormatInt(preview.Now[part], 10) + " · " +
		p.words.Of("projects.retrieveAfter") + " " + strconv.FormatInt(preview.After[part], 10)
}
