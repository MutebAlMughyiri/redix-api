// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package archive

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Parts are what a preview counts, now and after, each a table of tables (D8).
var Parts = []string{"entries", "contracts", "accounts", "suppliers", "items", "attachments"}

// Retrieval is what a retrieve answers: when the archive was taken, and how many of each part the project holds after it; a preview also says
// by whom it was taken and how many it holds now (AC-58.2).
type Retrieval struct {
	ArchivedAt moment.Moment    `json:"archivedAt"`
	ArchivedBy string           `json:"archivedBy,omitempty"`
	Now        map[string]int64 `json:"now,omitempty"`
	After      map[string]int64 `json:"after"`
}

// retrieve makes the project's own rows its archive's (AC-58.3): every retrieved table emptied of the project's rows and filled with the
// archive's, each row as it was, in one transaction, with one History line, Retrieve. A bill's or a PDF's row names its file in the storage, which
// a retrieve never touches. ?preview=true says what it would do and changes nothing (AC-58.2). An archive of another project or of a newer
// release, or naming what this server lacks, is refused, and nothing is saved (AC-58.5).
func (s Routes) retrieve(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	content, _, sent := attachments.Sent(w, r)
	if !sent {
		return
	}
	retrieved, err := Retrieve(r.Context(), s.writer, web.ID(r, "projectId"), caller, content, r.URL.Query().Get("preview") == "true")
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, retrieved)
	}
}

// Retrieve makes projectID's own rows those of the archive content holds, retrieved by caller through writer's database and clock (AC-58.3):
// every retrieved table emptied of the project's rows and filled with the archive's, in one transaction, with one History line, Retrieve; with
// preview, what it would do, changing nothing (AC-58.2). A file that is no archive is notAnArchive, one of a newer release newerArchive (400),
// one of another project archiveOfAnotherProject (409, naming it), and nothing is saved (AC-58.5).
func Retrieve(ctx context.Context, writer changes.Writer, projectID uuid.UUID, caller access.Caller, content []byte, preview bool) (Retrieval, error) {
	s := Routes{database: writer.Database, writer: writer}
	archived, err := opened(content)
	if err != nil {
		return Retrieval{}, err
	}
	release, err := s.database.Release(ctx)
	switch {
	case err != nil:
		return Retrieval{}, err
	case archived.Project.ID != projectID:
		return Retrieval{}, changes.RefuseOver(http.StatusConflict, "archiveOfAnotherProject", "project", archived.Project.Name)
	case archived.Release > release:
		return Retrieval{}, changes.Refuse(http.StatusBadRequest, "newerArchive")
	case archived.Release < firstRelease:
		return Retrieval{}, changes.Refuse(http.StatusConflict, "archiveDoesNotFit")
	}
	rows, err := broughtUp(ctx, archived)
	if err != nil {
		return Retrieval{}, err
	}
	after := map[string]int64{}
	for _, part := range Parts {
		after[part] = int64(len(rows[part]))
	}
	if preview {
		now, err := s.counted(ctx, projectID)
		return Retrieval{ArchivedAt: archived.ArchivedAt, ArchivedBy: archived.ArchivedBy.Name, Now: now, After: after}, err
	}
	err = s.database.InSQL(ctx, func(tx *sql.Tx, q *store.Queries) error {
		if err := override(ctx, tx, projectID, rows); err != nil {
			return err
		}
		c := changes.Change{Ctx: ctx, Q: q, ProjectID: projectID, Actor: caller.UserID, Now: moment.Of(s.writer.Clock.Now())}
		return c.Record(history.Retrieve, "Projects", projectID, nil, map[string]any{"ArchivedAt": archived.ArchivedAt, "ArchivedByUserId": archived.ArchivedBy.ID})
	})
	return Retrieval{ArchivedAt: archived.ArchivedAt, After: after}, err
}

// firstRelease is the release whose columns became the project's own (redix-api #193): nothing of an earlier one is converted, so an archive of one
// is archiveDoesNotFit (D16).
const firstRelease = 41

// broughtUp is the archive's rows of the tables a retrieve replaces, as the server's release keeps them (D7): put into a scratch database at the
// archive's release, which the server's own migrations then bring up, its data migrations reaching the archive's rows too. A table, a column or a
// value the archive's release does not hold is notAnArchive (400); rows a migration cannot bring up are archiveDoesNotFit (409).
func broughtUp(ctx context.Context, archived file) (map[string][]row, error) {
	scratch, err := db.OpenScratch(ctx, archived.Release)
	if err != nil {
		return nil, err
	}
	defer func() { _ = scratch.Close() }()
	if err := filled(ctx, scratch, archived); err != nil {
		return nil, err
	}
	if scratch.Up(ctx) != nil {
		return nil, changes.Refuse(http.StatusConflict, "archiveDoesNotFit")
	}
	if err := ownRowsOnly(ctx, scratch, archived.Project.ID); err != nil {
		return nil, err
	}
	brought := map[string][]row{}
	for _, t := range retrieved {
		if brought[t.name], err = rowsOf(ctx, scratch, t, archived.Project.ID); err != nil {
			return nil, err
		}
	}
	return brought, nil
}

// notAnArchive is a file whose tables, columns or values its release does not hold.
var notAnArchive = changes.Refuse(http.StatusBadRequest, "notAnArchive")

// ownRowsOnly refuses as notAnArchive an archive edited by hand to reach past its project: a row of another project, or a row naming one the
// archive does not hold, as an entry's line on another project's account (findings row 696). A row naming a person names a shared table, which
// this server keeps.
func ownRowsOnly(ctx context.Context, scratch db.Scratch, projectID uuid.UUID) error {
	for _, t := range retrieved {
		var others int
		if err := scratch.QueryRowContext(ctx, "SELECT count(*) FROM "+t.name+" WHERE NOT ("+t.scope+")", sql.Named("project", projectID)).Scan(&others); err != nil {
			return err
		}
		if others > 0 {
			return notAnArchive
		}
	}
	broken, err := scratch.QueryContext(ctx, "SELECT DISTINCT parent FROM pragma_foreign_key_check")
	if err != nil {
		return err
	}
	defer func() { _ = broken.Close() }()
	for broken.Next() {
		var parent string
		if err := broken.Scan(&parent); err != nil {
			return err
		}
		if _, isShared := shared[parent]; !isShared {
			return notAnArchive
		}
	}
	return broken.Err()
}

// filled puts every row of the archive into scratch, in the tables of its own release, or refuses it as notAnArchive: a table that release does not
// hold, or a shared one.
func filled(ctx context.Context, scratch db.Scratch, archived file) error {
	tx, err := scratch.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for name, rows := range archived.Tables {
		columns, err := columnsOf(ctx, tx, name)
		if err != nil {
			return err
		}
		if _, isShared := shared[name]; isShared || len(columns) == 0 {
			return notAnArchive
		}
		for _, r := range rows {
			if put(ctx, tx, name, r, columns) != nil {
				return notAnArchive
			}
		}
	}
	return tx.Commit()
}

// override makes the project's own rows the archive's (AC-58.3): every retrieved table emptied of the project's rows, the rows naming others
// first, then filled from rows, each row as it was. A row this server's database does not take, naming a person it lacks, is archiveDoesNotFit,
// and the transaction keeps nothing.
func override(ctx context.Context, tx *sql.Tx, projectID uuid.UUID, rows map[string][]row) error {
	project := sql.Named("project", projectID)
	for _, t := range slices.Backward(retrieved) {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+t.name+" WHERE "+t.scope, project); err != nil {
			return err
		}
	}
	for _, t := range retrieved {
		columns, err := columnsOf(ctx, tx, t.name)
		if err != nil {
			return err
		}
		for _, r := range rows[t.name] {
			if err := put(ctx, tx, t.name, r, columns); errors.Is(err, errUnfit) || db.Refuses(err) {
				return changes.Refuse(http.StatusConflict, "archiveDoesNotFit")
			} else if err != nil {
				return err
			}
		}
	}
	return nil
}

// errUnfit is a row whose names or values its table's columns do not take.
var errUnfit = errors.New("archive: a row its table does not take")

// put puts r into table through tx as columns take it, or answers errUnfit (G8).
func put(ctx context.Context, tx *sql.Tx, table string, r row, columns map[string]bool) error {
	statement, values, fits := insertOf(table, r, columns)
	if !fits {
		return errUnfit
	}
	_, err := tx.ExecContext(ctx, statement, values...)
	return err
}

// counted is how many of each part the project holds now.
func (s Routes) counted(ctx context.Context, projectID uuid.UUID) (map[string]int64, error) {
	counts := map[string]int64{}
	for _, part := range Parts {
		t := tablesByName[part]
		var count int64
		if err := s.database.Read.QueryRowContext(ctx, "SELECT count(*) FROM "+t.name+" WHERE "+t.scope, sql.Named("project", projectID)).Scan(&count); err != nil {
			return nil, err
		}
		counts[part] = count
	}
	return counts, nil
}
