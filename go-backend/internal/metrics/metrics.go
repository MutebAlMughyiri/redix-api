// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package metrics is the page of figures VictoriaMetrics reads from each instance every 30 seconds, for the dashboard's boxes Inside REDIX: the
// instance's memory against its limit, its goroutines, Go's heap and collections, its database's size with its write-ahead log, how often
// and how long a request waited for a database connection (redix-api #151, the owner 28 Dec 2026), and each named query's runs and their time
// while they are counted (redix-api #232, step 6). It answers on the server's loopback alone,
// never through the API's door or the web's, and reads only the process, the database's files and its pools.
package metrics

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"runtime"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
)

// Page answers the figures under /metrics in Prometheus' text format, read at each request: the database's at databasePath, pools' counts,
// and queries' runs.
func Page(databasePath string, pools func() (write, read sql.DBStats), queries func() []db.QueryRuns) http.Handler {
	page := http.NewServeMux()
	page.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		figures(w, databasePath, pools, queries)
	})
	return page
}

// sample is one value of a figure, with its labels as the text format writes them, "" for none.
type sample struct {
	labels string
	value  float64
}

// figures writes every figure to page; one that cannot be read is left out, its reason written in a comment line, which VictoriaMetrics skips.
func figures(page io.Writer, databasePath string, pools func() (write, read sql.DBStats), queries func() []db.QueryRuns) {
	if memory, limit, err := cgroupMemory(); err != nil {
		_, _ = fmt.Fprintf(page, "# redix_memory_bytes is not measured: %v\n", err)
	} else {
		figure(page, "redix_memory_bytes", "gauge", "The memory systemd counts for the instance, which its MemoryMax caps", sample{"", memory})
		figure(page, "redix_memory_limit_bytes", "gauge", "The instance's MemoryMax, 0 for none", sample{"", limit})
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	figure(page, "redix_goroutines", "gauge", "The goroutines running now", sample{"", float64(runtime.NumGoroutine())})
	figure(page, "redix_heap_bytes", "gauge", "What Go's heap holds now", sample{"", float64(memory.HeapAlloc)})
	figure(page, "redix_heap_goal_bytes", "gauge", "The heap's size at which Go collects next", sample{"", float64(memory.NextGC)})
	figure(page, "redix_gc_cycles_total", "counter", "Go's collections since the start", sample{"", float64(memory.NumGC)})
	figure(page, "redix_gc_pause_seconds_total", "counter", "How long Go's collections stopped the program since the start",
		sample{"", float64(memory.PauseTotalNs) / 1e9})
	var files []sample
	for _, file := range []struct{ labels, name string }{{`{file="database"}`, databasePath}, {`{file="wal"}`, databasePath + "-wal"}} {
		size, err := sizeOf(file.name)
		if err != nil {
			_, _ = fmt.Fprintf(page, "# redix_database_bytes%s is not measured: %v\n", file.labels, err)
			continue
		}
		files = append(files, sample{file.labels, size})
	}
	figure(page, "redix_database_bytes", "gauge", "The database's file and its write-ahead log", files...)
	write, read := pools()
	figure(page, "redix_connection_waits_total", "counter", "How often a request waited for a database connection, by pool",
		sample{`{pool="write"}`, float64(write.WaitCount)}, sample{`{pool="read"}`, float64(read.WaitCount)})
	figure(page, "redix_connection_wait_seconds_total", "counter", "How long requests waited for a database connection, by pool",
		sample{`{pool="write"}`, write.WaitDuration.Seconds()}, sample{`{pool="read"}`, read.WaitDuration.Seconds()})
	var runs, seconds []sample
	for _, query := range queries() {
		labels := fmt.Sprintf(`{query="%s"}`, query.Name)
		runs = append(runs, sample{labels, float64(query.Count)})
		seconds = append(seconds, sample{labels, query.Took.Seconds()})
	}
	figure(page, "redix_query_runs_total", "counter", "How often each named query ran, none while Metrics__Queries is off", runs...)
	figure(page, "redix_query_seconds_total", "counter", "How long each named query's runs took together, none while Metrics__Queries is off", seconds...)
}

// figure writes name's help, its type and each of samples in Prometheus' text format.
func figure(page io.Writer, name, kind, help string, samples ...sample) {
	_, _ = fmt.Fprintf(page, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
	for _, each := range samples {
		_, _ = fmt.Fprintf(page, "%s%s %s\n", name, each.labels, strconv.FormatFloat(each.value, 'f', -1, 64))
	}
}

// sizeOf is the size of the file named, 0 for none: SQLite removes the write-ahead log when its last connection closes.
func sizeOf(name string) (float64, error) {
	info, err := os.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return float64(info.Size()), nil
}

// cgroupMemory is the memory the instance's control group holds and its cap, as systemctl status shows them: memory.current and memory.max
// of the group /proc/self/cgroup names, a cap of 0 where the group has none. Where no group of the unified hierarchy counts it, as on the PC,
// it fails, saying so.
func cgroupMemory() (current, limit float64, err error) {
	membership, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return 0, 0, err
	}
	group, unified := strings.CutPrefix(strings.TrimSpace(string(membership)), "0::")
	if !unified {
		return 0, 0, errors.New("no control group of the unified hierarchy holds the instance")
	}
	folder := path.Join("/sys/fs/cgroup", group)
	current, err = numberIn(path.Join(folder, "memory.current"))
	if err != nil {
		return 0, 0, err
	}
	limit, err = numberIn(path.Join(folder, "memory.max"))
	return current, limit, err
}

// numberIn is the number a control group's file holds, 0 for max, which the kernel writes for no cap.
func numberIn(file string) (float64, error) {
	text, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	value := strings.TrimSpace(string(text))
	if value == "max" {
		return 0, nil
	}
	return strconv.ParseFloat(value, 64)
}
