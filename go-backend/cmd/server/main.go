// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Command server is the REDIX API: one process that owns the SQLite database and answers the app and the web front end (redix-api #140, R3).
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/klauspost/compress/gzhttp"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/archive"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/email"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/incidents"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/metrics"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/push"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/server"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	site "github.com/MutebAlMughyiri/redix-api/go-backend/web"
	"golang.org/x/crypto/acme/autocert"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, logger, os.Args[1:]); err != nil {
		logger.Error("the API stopped", "error", err)
		os.Exit(1)
	}
}

// run serves the API until ctx ends, as systemd's stop ends it, or does what args name and stops (command). It opens the database first,
// where the variables place it (redix-api #186 R5), reads its settings from the variables and the database, and keeps in the database what a
// variable gave (R6). version alone opens nothing: it prints the web's Version (web/web.go), which deploy/setup.sh compares with the one an instance runs before
// it installs a changed program (the owner, 28 Dec 2026).
func run(ctx context.Context, logger *slog.Logger, args []string) error {
	if len(args) == 1 && args[0] == "version" {
		_, err := fmt.Println(site.Version)
		return err
	}
	databasePath, err := environment.DatabasePathOf(os.LookupEnv)
	if err != nil {
		return err
	}
	database, err := db.Open(ctx, databasePath)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()
	if len(args) > 0 {
		return command(ctx, logger, database, databasePath, args)
	}
	if err := archive.Placed(ctx, database.Read); err != nil {
		return err
	}
	stored, err := config.Stored(ctx, database)
	if err != nil {
		return err
	}
	settings, err := environment.Read(os.LookupEnv, stored)
	if err != nil {
		return err
	}
	if err := config.Save(ctx, database, settings.Given); err != nil {
		return err
	}
	if settings.CountQueries {
		database.CountQueries()
	}
	requestSize, err := config.RequestSize(ctx, database)
	if err != nil {
		return err
	}
	pageMost, err := config.PageMostOf(ctx, database)
	if err != nil {
		return err
	}
	now := clock.Of(settings.MovableClock)
	if err := auth.SeedAdmin(ctx, database, settings.AdminEmail, moment.Of(now.Now())); err != nil {
		return err
	}
	telegram := auth.NewTelegram(settings.TelegramToken, settings.TelegramBot, settings.TelegramURL, database, now, logger)
	if telegram.Ready() {
		go telegram.Listen(ctx)
	}
	sender := email.SenderOf(settings.ResendKey, settings.EmailFrom, settings.ResendURL, settings.EmailFolder)
	mails := email.Mails{SignIn: email.Kind{Arabic: settings.SignInTemplateArabic, English: settings.SignInTemplateEnglish},
		Confirm: email.Kind{Arabic: settings.ConfirmTemplateArabic, English: settings.ConfirmTemplateEnglish},
		Notice:  email.Kind{Arabic: settings.NoticeTemplateArabic, English: settings.NoticeTemplateEnglish},
		Welcome: email.Kind{Arabic: settings.WelcomeTemplateArabic, English: settings.WelcomeTemplateEnglish}}
	pushers, err := push.SendersOf(settings.PushFirebaseKey, settings.PushHuaweiApp, settings.PushHuaweiSecret, settings.PushURL)
	if err != nil {
		return err
	}
	courier, err := notifications.NewCourier(ctx, database, notifications.Channels{Sender: sender, Mails: mails, Pushers: pushers, Messenger: telegram,
		WebAddress: settings.WebAddress(), Stores: settings.Stores}, now, logger)
	if err != nil {
		return err
	}
	database.AfterEveryWrite(courier.Wake)
	go courier.Run(ctx)
	typst, err := statement.NewTypst(settings.TypstPath, filepath.Join(settings.AttachmentsFolder, "periodic-reports"))
	if err != nil {
		return err
	}
	doors := server.Routes(server.Parts{
		Database: database, Clock: now, SigningKey: settings.SigningKey, Sender: sender, Mails: mails,
		SessionIdle: settings.SessionIdle, WebSessionIdle: settings.WebSessionIdle, PageMost: pageMost,
		AttachmentsFolder: settings.AttachmentsFolder, Typst: typst, Documented: settings.Documented, Log: logger,
		Google:        auth.NewGoogle(settings.GoogleClientID, settings.GoogleClientSecret, settings.GoogleURL, logger),
		Telegram:      telegram,
		Stores:        settings.Stores,
		MonitoringURL: settings.MonitoringURL,
	})
	recorded := func(door http.Handler) http.Handler {
		return problem.Traced(incidents.Recorded(door, logger, now))
	}
	return serve(ctx, logger, settings, requestSize, recorded(doors.API), recorded(doors.Pages), metrics.Page(settings.DatabasePath, database.Stats, database.QueryRuns))
}

// command does what args name, on the database at databasePath, which opening it brought up to date, and stops (redix-api #186 D4):
// migrate, for that alone; settings export, which writes every setting the database keeps as a settings file holds them; settings import,
// which keeps what the settings file on its standard input names. It reads the input it was handed rather than reopening a path, which the
// redix user setup.sh runs it as may not open (found on the server, 30 Nov 2026). setup.sh reads and seeds an instance through them, and copying a database into another
// instance keeps that one's settings by exporting them before and importing them after (R8, R9).
func command(ctx context.Context, logger *slog.Logger, database db.DB, databasePath string, args []string) error {
	switch {
	case len(args) == 1 && args[0] == "migrate":
		logger.Info("the database's schema is up to date", "path", databasePath)
		return nil
	case len(args) == 2 && args[0] == "settings" && args[1] == "export":
		stored, err := config.Stored(ctx, database)
		if err != nil {
			return err
		}
		_, err = fmt.Print(environment.Lines(stored))
		return err
	case len(args) == 2 && args[0] == "settings" && args[1] == "import":
		text, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		kept, err := environment.Kept(string(text), os.LookupEnv)
		if err != nil {
			return err
		}
		return config.Save(ctx, database, kept)
	}
	return fmt.Errorf("the server takes version, migrate, settings export or settings import, not %q", args)
}

// compressedAlready are the types gzhttp leaves as they are whatever their size: a PDF, a workbook, a ZIP and the pictures a person sends, and
// Word and PowerPoint files, ZIPs inside (the owner, 30 Dec 2026, redix-api #232). gzhttp's own list leaves only audio, video, JPEG and ZIP
// types, and would gzip a PDF, a PNG and a workbook. Gzip only, as decided for answers on 30 Dec 2026: zstd is off.
var compressedAlready = []string{"application/pdf", statement.WorkbookType, "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation", "application/zip", "application/x-zip-compressed", "image/jpeg",
	"image/png", "image/webp", "image/gif"}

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
	compressing, err := gzhttp.NewWrapper(gzhttp.EnableZstd(false), gzhttp.AllowCompressedRequests(true), gzhttp.ExceptContentTypes(compressedAlready))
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
