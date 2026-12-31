// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"modernc.org/sqlite"
)

// QueryRuns is how many times one named query ran and how long its runs took together, each from its call until its last row was read, as the
// metrics page shows it (redix-api #232, step 6). It names the query as sqlc does and holds neither its text nor a value.
type QueryRuns struct {
	Name  string
	Count int64
	Took  time.Duration
}

// queryTimes counts every named query's runs on the pools it opens, once switched on (redix-api #232, step 6). It wraps SQLite's connections,
// since the driver has no hook that times a statement; whatever it does not time reaches the driver as it came.
type queryTimes struct {
	on    atomic.Bool
	mu    sync.Mutex
	named map[string]*counted
}

// counted is one named query's runs, shared by every connection the query is prepared on.
type counted struct{ runs, nanoseconds atomic.Int64 }

// ended counts a run that began at began and ends now.
func (c *counted) ended(began time.Time) {
	c.runs.Add(1)
	c.nanoseconds.Add(int64(time.Since(began)))
}

// pool is a pool of at most connections to the database source names, its named queries timed, every one of them kept open once opened, so
// none is opened again with its queries compiled anew and its cache empty (redix-api #232). A source the driver cannot read has failed already
// in migrate, which opens the same file first.
func (q *queryTimes) pool(source string, connections int) *sql.DB {
	connector, _ := sqlite.NewConnector(source)
	pool := sql.OpenDB(timedConnector{connector, q})
	pool.SetMaxOpenConns(connections)
	pool.SetMaxIdleConns(connections)
	return pool
}

// of is what counts the query called name.
func (q *queryTimes) of(name string) *counted {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.named[name] == nil {
		q.named[name] = &counted{}
	}
	return q.named[name]
}

// all is every named query's runs in the order of their names, 0 for one that never ran; none while the counting is off.
func (q *queryTimes) all() []QueryRuns {
	if !q.on.Load() {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	all := make([]QueryRuns, 0, len(q.named))
	for _, name := range slices.Sorted(maps.Keys(q.named)) {
		query := q.named[name]
		all = append(all, QueryRuns{Name: name, Count: query.runs.Load(), Took: time.Duration(query.nanoseconds.Load())})
	}
	return all
}

type timedConnector struct {
	driver.Connector
	times *queryTimes
}

// Connect opens one connection.
func (c timedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	opened, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return timedConnection{opened.(connection), c.times}, nil
}

// connection is all that database/sql asks of SQLite's connection, so a timed one offers it too.
type connection interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}

type timedConnection struct {
	connection
	times *queryTimes
}

// PrepareContext prepares query, timed when it opens with the name sqlc gives each of its queries: "-- name: EntryOf :one".
func (c timedConnection) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	prepared, err := c.connection.PrepareContext(ctx, query)
	named, isNamed := strings.CutPrefix(query, "-- name: ")
	if err != nil || !isNamed {
		return prepared, err
	}
	name, _, _ := strings.Cut(named, " ")
	return timedStatement{prepared.(statement), &c.times.on, c.times.of(name)}, nil
}

// statement is all that database/sql asks of SQLite's prepared statement.
type statement interface {
	driver.Stmt
	driver.StmtExecContext
	driver.StmtQueryContext
}

type timedStatement struct {
	statement
	on    *atomic.Bool
	query *counted
}

// ExecContext runs a query that answers no rows.
func (s timedStatement) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	if s.on.Load() {
		defer s.query.ended(time.Now())
	}
	return s.statement.ExecContext(ctx, args)
}

// QueryContext runs a query whose rows SQLite finds as they are read, so its run ends as they close.
func (s timedStatement) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if !s.on.Load() {
		return s.statement.QueryContext(ctx, args)
	}
	began := time.Now()
	found, err := s.statement.QueryContext(ctx, args)
	if err != nil {
		s.query.ended(began)
		return nil, err
	}
	return timedRows{found.(driver.RowsColumnScanner), began, s.query}, nil
}

type timedRows struct {
	driver.RowsColumnScanner
	began time.Time
	query *counted
}

// Close ends the query's run.
func (r timedRows) Close() error {
	defer r.query.ended(r.began)
	return r.RowsColumnScanner.Close()
}
