// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package incidents writes what every request did, so a problem in production is found from its trace id in the journal Grafana reads
// (redix-api #150, #151): one log line per request, louder for a refusal and louder again for a failure of the API's own, and a panic answered
// 500 with its stack in its line. A password, a token, an emailed code or a file's content is never written (R11): only the request's method,
// route and status, and what the code says.
package incidents

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/google/uuid"
)

// routeOf is the request's path with each id or number it carries named {id}, so the failures of one route group together, and never its
// query, which can hold a code or what was searched.
func routeOf(r *http.Request) string {
	segments := strings.Split(r.URL.Path, "/")
	for i, segment := range segments {
		if _, err := uuid.Parse(segment); (err == nil && len(segment) == 36) || (segment != "" && strings.Trim(segment, "0123456789") == "") {
			segments[i] = "{id}"
		}
	}
	return strings.Join(segments, "/")
}

// answered keeps the status a handler wrote.
type answered struct {
	http.ResponseWriter
	status int
}

// WriteHeader keeps the first status the handler wrote, then sends it.
func (a *answered) WriteHeader(status int) {
	if a.status == 0 {
		a.status = status
	}
	a.ResponseWriter.WriteHeader(status)
}

// Write keeps 200 as the status when the handler wrote none before its body, then sends the body.
func (a *answered) Write(body []byte) (int, error) {
	if a.status == 0 {
		a.status = http.StatusOK
	}
	return a.ResponseWriter.Write(body)
}

// Unwrap lets http.ResponseController reach the writer beneath, to flush an answer before its work goes on (as asking for a sign-in code does).
func (a *answered) Unwrap() http.ResponseWriter { return a.ResponseWriter }

// Recorded wraps the API, inside problem.Traced: it answers a panic as 500 with its code and trace id (R6), and writes one log line per request
// (R5), a panic's stack in it, and the error a failure was answered for (findings row 726).
func Recorded(next http.Handler, log *slog.Logger, clock clock.Clock) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := clock.Now()
		writer := &answered{ResponseWriter: w}
		var stack string
		func() {
			defer func() {
				if failure := recover(); failure != nil {
					stack = fmt.Sprintf("%v\n%s", failure, debug.Stack())
					if writer.status == 0 {
						problem.Status(writer, r, http.StatusInternalServerError)
					}
				}
			}()
			next.ServeHTTP(writer, r)
		}()
		if writer.status == 0 {
			writer.status = http.StatusOK
		}
		facts := problem.FactsOf(r.Context())
		attributes := []any{"method", r.Method, "route", routeOf(r), "status", writer.status, "code", facts.Code,
			"durationMs", clock.Now().Sub(started).Milliseconds(), "userId", facts.UserID, "projectId", facts.ProjectID, "traceId", problem.TraceOf(r.Context())}
		if facts.Cause != "" {
			attributes = append(attributes, "error", facts.Cause)
		}
		if stack != "" {
			attributes = append(attributes, "stack", stack)
		}
		log.Log(r.Context(), levelOf(writer.status), "request", attributes...)
	})
}

// levelOf is how loud a request's log line is: an error for a failure of the API's own, a warning for a refusal, information otherwise.
func levelOf(status int) slog.Level {
	if status >= 500 {
		return slog.LevelError
	}
	if status >= 400 {
		return slog.LevelWarn
	}
	return slog.LevelInfo
}
