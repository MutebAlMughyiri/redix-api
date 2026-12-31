// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package db owns the REDIX database: its schema, its two connection pools, the named queries prepared once on each, and the one way to write
// (redix-api #140).
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sync"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

// pragmas hold on every connection (R12). mmap_size reads the file's pages through the operating system's cache, which every connection
// shares and no commit empties, instead of copying them into each connection's own 2 MB cache (redix-api #232).
const pragmas = "_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)" +
	"&_pragma=mmap_size(268435456)"

// readers is the read pool's size (G3).
const readers = 4

// DB is the database's two pools - the one connection that writes, and several that only read (R13) - each with every named query prepared on
// it once, so SQLite compiles a query as the server starts rather than on every call: 7.5 µs a query instead of 14.7 (measured 16 Nov 2026).
// Read is the read pool itself, for the reads no named query holds.
type DB struct {
	write     *sql.DB
	Read      *sql.DB
	reads     *store.Queries
	writes    *store.Queries
	committed *afterCommit
	times     *queryTimes
}

// afterCommit holds what runs after every committed write.
type afterCommit struct {
	mu    sync.Mutex
	calls []func()
}

// Open opens the database file at path, brings its schema up to date and returns its pools.
func Open(ctx context.Context, path string) (DB, error) {
	file := "file:" + path + "?" + pragmas + "&_txlock=immediate"
	if err := migrate(ctx, file); err != nil {
		return DB{}, fmt.Errorf("migrating %s: %w", path, err)
	}
	times := &queryTimes{named: map[string]*counted{}}
	write := times.pool(file, 1)
	read := times.pool("file:"+path+"?mode=ro&"+pragmas, readers)
	reads, err := store.Prepare(ctx, read)
	if err != nil {
		return DB{}, errors.Join(err, read.Close(), write.Close())
	}
	writes, err := store.Prepare(ctx, write)
	if err != nil {
		return DB{}, errors.Join(err, reads.Close(), read.Close(), write.Close())
	}
	return DB{write: write, Read: read, reads: reads, writes: writes, committed: &afterCommit{}, times: times}, nil
}

// migrate brings the database at file up to date through one connection of its own, as the write pool has one - with more, goose's reads and
// its immediate transactions would wait on each other - closed on every path: goose's provider closes it too, and closing it twice does nothing.
func migrate(ctx context.Context, file string) error {
	database, _ := sql.Open("sqlite", file)
	database.SetMaxOpenConns(1)
	provider, err := migrationsOn(database)
	if err != nil {
		return errors.Join(err, database.Close())
	}
	_, err = provider.Up(ctx)
	return errors.Join(err, provider.Close(), database.Close())
}

// migrationsOn is the server's migrations, to run on database.
func migrationsOn(database *sql.DB) (*goose.Provider, error) {
	scripts, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectSQLite3, database, scripts)
}

// Release is the migration the database stands at, which an archive keeps as the release it was taken on (UC-073 AC-58.1).
func (db DB) Release(ctx context.Context) (int64, error) {
	var release int64
	err := db.Read.QueryRowContext(ctx, "SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied = 1").Scan(&release)
	return release, err
}

// Scratch is a database in memory made by the server's own migrations up to a release, checking no foreign key, so one project's rows go in
// without the people and lookups they name; Up brings it, rows and all, to the server's release (UC-073 D7). It holds one connection, the
// database itself.
type Scratch struct {
	*sql.DB
	migrations *goose.Provider
}

// OpenScratch is a Scratch at release.
func OpenScratch(ctx context.Context, release int64) (Scratch, error) {
	memory, _ := sql.Open("sqlite", ":memory:")
	memory.SetMaxOpenConns(1)
	provider, err := migrationsOn(memory)
	if err == nil {
		_, err = provider.UpTo(ctx, release)
	}
	if err != nil {
		return Scratch{}, errors.Join(err, memory.Close())
	}
	return Scratch{DB: memory, migrations: provider}, nil
}

// Up runs the migrations the scratch has not run yet.
func (s Scratch) Up(ctx context.Context) error {
	_, err := s.migrations.Up(ctx)
	return err
}

// Queries are the named queries prepared on the read pool, for whatever only reads.
func (db DB) Queries() *store.Queries { return db.reads }

// InTx runs change in one IMMEDIATE transaction on the write connection, with the named queries prepared there, and commits it. Nothing inside
// change may wait on the network or a file (R14).
func (db DB) InTx(ctx context.Context, change func(*store.Queries) error) error {
	return db.inTx(ctx, func(tx *sql.Tx) error { return change(db.writes.WithTx(tx)) })
}

// InSQL runs change in one IMMEDIATE transaction as InTx does, handing it the transaction itself beside the named queries, for statements no
// named query can hold: a retrieve's, whose tables and columns come from the schema (UC-073 AC-58.3).
func (db DB) InSQL(ctx context.Context, change func(*sql.Tx, *store.Queries) error) error {
	return db.inTx(ctx, func(tx *sql.Tx) error { return change(tx, db.writes.WithTx(tx)) })
}

func (db DB) inTx(ctx context.Context, change func(*sql.Tx) error) error {
	tx, err := db.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := change(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	db.committed.mu.Lock()
	calls := db.committed.calls
	db.committed.mu.Unlock()
	for _, call := range calls {
		call()
	}
	return nil
}

// AfterEveryWrite runs call after each committed write, so whatever leaves after a change - the courier's notices - leaves only once it is kept,
// without any endpoint having to remember it (redix-api #124 D8).
func (db DB) AfterEveryWrite(call func()) {
	db.committed.mu.Lock()
	db.committed.calls = append(db.committed.calls, call)
	db.committed.mu.Unlock()
}

// Stats is what each pool counts since the server started, the write pool's one connection and the read pool's, among it how often and how
// long a request waited for a connection: what the metrics page shows (redix-api #151).
func (db DB) Stats() (write, read sql.DBStats) { return db.write.Stats(), db.Read.Stats() }

// CountQueries starts counting every named query's runs and their time, off until then (redix-api #232, step 6).
func (db DB) CountQueries() { db.times.on.Store(true) }

// QueryRuns is every named query's runs since CountQueries, none without it: what the metrics page shows (redix-api #232, step 6).
func (db DB) QueryRuns() []QueryRuns { return db.times.all() }

// Close closes the prepared queries and both pools.
func (db DB) Close() error {
	return errors.Join(db.reads.Close(), db.writes.Close(), db.Read.Close(), db.write.Close())
}
