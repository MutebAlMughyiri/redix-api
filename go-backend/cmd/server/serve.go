// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/klauspost/compress/gzhttp"
	"golang.org/x/crypto/acme/autocert"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// serve answers until ctx ends: the API on the first of Urls and, when Web__Urls names one, the web's pages on its first (redix-api #161 S14).
// With a domain, as the server's instances run, both answer HTTPS, the API on 8443 and the web on 443 for production, with the certificate Let's
// Encrypt gives the domain, which autocert keeps in the certificates folder and renews (redix-api #145, D1, R21). Let's Encrypt checks a name over
// HTTP on port 80, which one process alone can hold: the instance whose Urls name a second, HTTP address, production, proves its own name there
// and those of Certificates__Proves, and sends every other request to HTTPS; qa and dev name none, and their tokens reach port 80 through the
// certificates folder the three share (D-R25). Without a domain, as Dev and QA run on a PC, plain HTTP. No request's body passes requestSize
// bytes, as sent or once unzipped (R17, config.RequestSize), and every answer carries the headers web.Guarded sets. gzhttp gzips both ways by
// one rule: an answer over 1 KB for a client that takes gzip, but a file compressed already, and a body sent gzipped is read unzipped (the
// owner, 30 Dec 2026, redix-api #232). Beside them, on the server itself alone, the profiler and the metrics page answer while their settings
// name an address.
func serve(ctx context.Context, logger *slog.Logger, settings environment.Settings, requestSize int64, api, pages, figures http.Handler) error {
	addresses, err := listenAddresses(settings.Urls)
	if err != nil {
		return err
	}
	https := settings.Domain != ""
	compressing, err := gzhttp.NewWrapper(gzhttp.EnableZstd(false), gzhttp.AllowCompressedRequests(true), gzhttp.ExceptContentTypes(shell.CompressedAlready))
	if err != nil {
		return err
	}
	door := func(handler http.Handler) http.Handler {
		return web.Guarded(http.MaxBytesHandler(compressing(http.MaxBytesHandler(handler, requestSize)), requestSize), https)
	}
	servers := []*http.Server{newServer(addresses[0], door(api))}
	if settings.WebUrls != "" {
		pagesAt, err := listenAddresses(settings.WebUrls)
		if err != nil {
			return err
		}
		servers = append(servers, newServer(pagesAt[0], door(pages)))
	}
	logger.Info("the API is listening", "address", servers[0].Addr, "web", settings.WebUrls, "domain", settings.Domain, "environment", settings.Environment,
		"database", settings.DatabasePath, "profiler", settings.ProfilingAddress, "metrics", settings.MetricsAddress)
	if settings.ProfilingAddress != "" {
		// Every wait of 10 µs or more is kept in the block profile, a shorter one by chance in proportion, so it shows how long requests
		// waited for a connection of the database's pools and where: database/sql's (*DB).conn (the owner, 27 Dec 2026).
		runtime.SetBlockProfileRate(int(10 * time.Microsecond))
		go aside(ctx, logger, "the profiler stopped", newServer(settings.ProfilingAddress, profiling()))
	}
	if settings.MetricsAddress != "" {
		go aside(ctx, logger, "the metrics page stopped", newServer(settings.MetricsAddress, figures))
	}
	if !https {
		return serveAll(ctx, servers, (*http.Server).ListenAndServe)
	}
	return serveTLS(ctx, logger, settings, addresses, servers)
}

// serveTLS answers HTTPS on servers with the certificate Let's Encrypt gives the domain and the names Certificates__Proves adds, kept in the
// certificates folder, and, where addresses name a second, proves those names over HTTP on it.
func serveTLS(ctx context.Context, logger *slog.Logger, settings environment.Settings, addresses []string, servers []*http.Server) error {
	certificates := &autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		HostPolicy: autocert.HostWhitelist(append([]string{settings.Domain}, settings.CertificatesProves...)...),
		Cache:      autocert.DirCache(settings.CertificatesFolder),
	}
	// Asking for the HTTP handler is what makes autocert prove the name over HTTP, the one check port 443's absence leaves, here too where
	// another instance serves it.
	proofs := certificates.HTTPHandler(nil)
	if len(addresses) > 1 {
		httpPort, err := net.Listen("tcp", addresses[1])
		if err != nil {
			return fmt.Errorf("the HTTP port proves the domain to Let's Encrypt: %w", err)
		}
		challenges := newServer("", proofs)
		go func() {
			if err := until(ctx, challenges, func() error { return challenges.Serve(httpPort) }); err != nil {
				logger.Error("the HTTP port stopped proving the domain to Let's Encrypt", "error", err)
			}
		}()
	}
	for _, door := range servers {
		door.TLSConfig = certificates.TLSConfig()
	}
	return serveAll(ctx, servers, func(door *http.Server) error { return door.ListenAndServeTLS("", "") })
}

// profiling is Go's profiler, net/http/pprof, under /debug/pprof/: the processor, the heap, what was allocated, the waits, the goroutines and a trace, read
// with go tool pprof (the owner, 27 Dec 2026). It has a mux of its own, served in plain HTTP on the server itself alone (ProfilingAddress): the
// package's init also adds its pages to http.DefaultServeMux, which no door of REDIX serves.
func profiling() http.Handler {
	pages := http.NewServeMux()
	pages.HandleFunc("/debug/pprof/", pprof.Index)
	pages.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	pages.HandleFunc("/debug/pprof/profile", pprof.Profile)
	pages.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	pages.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return pages
}

// aside runs server in plain HTTP until ctx ends, as the profiler and the metrics page answer on the server itself, and logs stopped with
// the error that ended it otherwise.
func aside(ctx context.Context, logger *slog.Logger, stopped string, server *http.Server) {
	if err := until(ctx, server, server.ListenAndServe); err != nil {
		logger.Error(stopped, "address", server.Addr, "error", err)
	}
}

// newServer serves handler at address: a request's headers arrive within 10 seconds, the whole request within 5 minutes and its answer within 5
// more, and a connection left open between requests closes after two idle minutes, so no connection holds the small server for good (findings
// rows 520, 549). Five minutes carry a file of requestSize, 30 MB, at 0.8 Mbit/s, and an invoice's picture, 1 MB, at 30 kbit/s.
func newServer(address string, handler http.Handler) *http.Server {
	return &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 5 * time.Minute, WriteTimeout: 5 * time.Minute,
		IdleTimeout: 2 * time.Minute}
}

// serveAll runs every one of servers with listen until ctx ends, or until one stops with an error, which stops the others and is answered.
func serveAll(ctx context.Context, servers []*http.Server, listen func(*http.Server) error) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	stopped := make(chan error, len(servers))
	for _, door := range servers {
		go func() { stopped <- until(ctx, door, func() error { return listen(door) }) }()
	}
	var first error
	for range servers {
		if err := <-stopped; err != nil && first == nil {
			first = err
			stop()
		}
	}
	return first
}

// until runs listen until ctx ends, then shuts server down within ten seconds and waits for it: a server closed that way is no error, a
// failed shutdown is an error.
func until(ctx context.Context, server *http.Server, listen func() error) error {
	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		stopped <- server.Shutdown(shutdown)
	}()
	if err := listen(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-stopped
}

// listenAddresses is the host and port of each of urls, which the Urls setting lists separated by semicolons: "http://0.0.0.0:5012;http://...".
func listenAddresses(urls string) ([]string, error) {
	var addresses []string
	for each := range strings.SplitSeq(urls, ";") {
		parsed, err := url.Parse(each)
		if err != nil {
			return nil, err
		}
		addresses = append(addresses, parsed.Host)
	}
	return addresses, nil
}
