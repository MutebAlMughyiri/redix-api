// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Command server is the REDIX API: one process that owns the SQLite database and answers the app and the web front end (redix-api #140, R3).
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/push"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/server"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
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
// variable gave (R6). version alone opens nothing: it prints the web's Version (web/shell/site.go), which deploy/setup.sh compares with the one an instance runs before
// it installs a changed program (the owner, 28 Dec 2026).
func run(ctx context.Context, logger *slog.Logger, args []string) error {
	if len(args) == 1 && args[0] == "version" {
		_, err := fmt.Println(shell.Version)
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
	settings, err := settingsOf(ctx, database)
	if err != nil {
		return err
	}
	return start(ctx, logger, database, settings)
}

// settingsOf is the instance's settings, read from the variables and the database, which keeps what a variable gave (redix-api #186 R6); a
// setting may have the database count its queries.
func settingsOf(ctx context.Context, database db.DB) (environment.Settings, error) {
	stored, err := config.Stored(ctx, database)
	if err != nil {
		return environment.Settings{}, err
	}
	settings, err := environment.Read(os.LookupEnv, stored)
	if err != nil {
		return environment.Settings{}, err
	}
	if err := config.Save(ctx, database, settings.Given); err != nil {
		return environment.Settings{}, err
	}
	if settings.CountQueries {
		database.CountQueries()
	}
	return settings, nil
}

// start opens what the API works with - its limits and words, the first administrator, the Telegram bot, the courier of notifications and the
// PDF maker - and serves the API and the web's pages with them until ctx ends.
func start(ctx context.Context, logger *slog.Logger, database db.DB, settings environment.Settings) error {
	requestSize, err := config.RequestSize(ctx, database)
	if err != nil {
		return err
	}
	pageMost, err := config.PageMostOf(ctx, database)
	if err != nil {
		return err
	}
	words, err := translations.Read(ctx, database.Queries())
	if err != nil {
		return err
	}
	now := clock.Of(settings.MovableClock)
	if err := auth.SeedAdmin(ctx, database, settings.AdminEmail, moment.Of(now.Now())); err != nil {
		return err
	}
	telegram := auth.NewTelegram(settings.TelegramToken, settings.TelegramBot, settings.TelegramURL, database, words, now, logger)
	if telegram.Ready() {
		go telegram.Listen(ctx)
	}
	sender, mails, err := startCourier(ctx, logger, database, settings, words, now, telegram)
	if err != nil {
		return err
	}
	typst, err := statement.NewTypst(settings.TypstPath, filepath.Join(settings.AttachmentsFolder, "periodic-reports"))
	if err != nil {
		return err
	}
	doors := server.Routes(server.Parts{
		Database: database, Clock: now, SigningKey: settings.SigningKey, Sender: sender, Mails: mails,
		SessionIdle: settings.SessionIdle, WebSessionIdle: settings.WebSessionIdle, PageMost: pageMost, Words: words,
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

// startCourier starts the courier that sends each notification by email, push and Telegram, woken after every write, and answers the sender
// and the mails the routes send their codes with.
func startCourier(ctx context.Context, logger *slog.Logger, database db.DB, settings environment.Settings, words translations.Book, now clock.Clock, telegram auth.Telegram) (email.Sender, email.Mails, error) {
	sender := email.SenderOf(settings.ResendKey, settings.EmailFrom, settings.ResendURL, settings.EmailFolder)
	mails := email.Mails{SignIn: email.Kind{Arabic: settings.SignInTemplateArabic, English: settings.SignInTemplateEnglish},
		Confirm: email.Kind{Arabic: settings.ConfirmTemplateArabic, English: settings.ConfirmTemplateEnglish},
		Notice:  email.Kind{Arabic: settings.NoticeTemplateArabic, English: settings.NoticeTemplateEnglish},
		Welcome: email.Kind{Arabic: settings.WelcomeTemplateArabic, English: settings.WelcomeTemplateEnglish}}
	pushers, err := push.SendersOf(settings.PushFirebaseKey, settings.PushHuaweiApp, settings.PushHuaweiSecret, settings.PushURL)
	if err != nil {
		return nil, email.Mails{}, err
	}
	courier, err := notifications.NewCourier(ctx, database, notifications.Channels{Sender: sender, Mails: mails, Pushers: pushers, Messenger: telegram,
		WebAddress: settings.WebAddress(), Stores: settings.Stores}, words, now, logger)
	if err != nil {
		return nil, email.Mails{}, err
	}
	database.AfterEveryWrite(courier.Wake)
	go courier.Run(ctx)
	return sender, mails, nil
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
