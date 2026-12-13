// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"log/slog"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
)

// DayNotice tells each person, at the minute they chose, of the day's withdrawals in each of their projects (redix-api #121, UC-076).
type DayNotice struct {
	database db.DB
	book     *access.Book
	clock    clock.Clock
	log      *slog.Logger
}

// NewDayNotice is the day's notice on database, reading who sees what from book, the server's one, at clock's time; a failure is logged, as
// Telegram's loop logs its own.
func NewDayNotice(database db.DB, book *access.Book, clock clock.Clock, log *slog.Logger) DayNotice {
	return DayNotice{database: database, book: book, clock: clock, log: log}
}

// Run tells at the start of every minute until ctx ends; a minute the server was down is not told later (redix-api #121 D6, G1).
func (d DayNotice) Run(ctx context.Context) {
	for {
		now := d.clock.Now()
		next := now.Truncate(time.Minute).Add(time.Minute)
		select {
		case <-ctx.Done():
			return
		case <-time.After(next.Sub(now)):
			d.tellAt(ctx, next)
		}
	}
}

// tellAt tells everyone whose minute at is, in each zone a project may be in, of that project's day: the day of the minute before at, so a
// notice at midnight closes the day that ended (UC-076 R1, R2).
func (d DayNotice) tellAt(ctx context.Context, at time.Time) {
	for _, zone := range zones.All {
		local := at.In(zones.Location(zone.Name))
		due, err := d.database.Queries().DailyNoticesDue(ctx, store.DailyNoticesDueParams{Minute: int64(local.Hour()*60 + local.Minute()), DefaultZone: zones.Riyadh,
			TimeZone: zone.Name})
		if err != nil {
			d.log.Error("a day's notice was not told", "error", err)
			continue
		}
		day := local.Add(-time.Minute).Format(time.DateOnly)
		for _, one := range due {
			if err := d.tell(ctx, one.UserID, one.ProjectID, day, at); err != nil {
				d.log.Error("a day's notice was not told", "error", err)
			}
		}
	}
}

// tell tells userID of projectID's day when the list the notice opens holds an entry they may see (UC-076 R3, BR-31).
func (d DayNotice) tell(ctx context.Context, userID, projectID uuid.UUID, day string, at time.Time) error {
	held, err := d.book.Of(ctx, userID)
	if err != nil {
		return err
	}
	caller := access.Caller{Session: credentials.Session{UserID: userID}, Access: held}
	counted, err := Counted(ctx, d.database.Queries(), projectID, caller, Opens(day))
	if err != nil || counted.Shown == 0 {
		return err
	}
	return d.database.InTx(ctx, func(q *store.Queries) error {
		return notifications.TellOfDay(ctx, q, userID, projectID, day, moment.Of(at))
	})
}
