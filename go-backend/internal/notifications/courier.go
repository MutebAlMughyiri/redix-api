// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package notifications

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/email"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/push"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// Courier carries each notification beyond the bell once the change that told it has committed (redix-api #124 R1, R11, #53 R10): one goroutine,
// woken after every commit, reading the notifications after its cursor, so a refused change sends nothing and no request waits on a mail
// provider or a push service (#124 G8, #53 G3). It mails each to its person's address and pushes each to their signed-in phones (#53 D2, #124 D8).
type Courier struct {
	database   db.DB
	sender     email.Sender
	notice     email.Kind
	webAddress string
	pushers    push.Senders
	clock      clock.Clock
	wake       chan struct{} // one slot: a wake while it works leaves one more pass
	after      uuid.UUID     // the newest notification already passed; at start the newest there is, so a restart sends nothing older (#124 G4, #53 G1)
	log        *slog.Logger
}

// notChosen is the choice EmailsAfter reads for a kind the person never chose: its default holds (D7).
const notChosen = 2

// NewCourier is the courier of database, mailing through sender as notice's template, its links on webAddress, and pushing through pushers to the
// phones signed in at clock's time, from the newest notification on.
func NewCourier(ctx context.Context, database db.DB, sender email.Sender, notice email.Kind, webAddress string, pushers push.Senders, clock clock.Clock, log *slog.Logger) (*Courier, error) {
	newest, err := database.Queries().NewestNotification(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return &Courier{database: database, sender: sender, notice: notice, webAddress: webAddress, pushers: pushers, clock: clock, wake: make(chan struct{}, 1),
		after: newest, log: log}, nil
}

// Wake asks for one more pass; it is called after each commit, and it never waits.
func (c *Courier) Wake() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Run sends what each wake finds, until ctx ends.
func (c *Courier) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
			c.deliver(ctx)
		}
	}
}

// deliver reads the notifications after the cursor up to the newest, its emails and its pushes alike, then sends them, the bell's words of each
// in the language its reader chose: a person's emails in the one they last signed in with, a phone's pushes in its app's (#124 D4, #53 R12).
// A read that fails leaves the cursor, so the next pass reads them again; a send that fails is logged and not sent again, the bell keeping the row
// (#124 G2, #53 G3).
func (c *Courier) deliver(ctx context.Context) {
	read := c.database.Queries()
	newest, err := read.NewestNotification(ctx)
	if errors.Is(err, sql.ErrNoRows) || err == nil && newest == c.after {
		return
	}
	if err != nil {
		c.log.Error("the notifications waiting were not read", "error", err)
		return
	}
	emails, err := read.EmailsAfter(ctx, store.EmailsAfterParams{After: c.after, UpTo: newest})
	if err != nil {
		c.log.Error("the emails waiting were not read", "error", err)
		return
	}
	pushes, err := read.PushesAfter(ctx, store.PushesAfterParams{After: c.after, UpTo: newest, Now: moment.Of(c.clock.Now())})
	if err != nil {
		c.log.Error("the pushes waiting were not read", "error", err)
		return
	}
	c.after = newest
	said := map[string]map[string]string{}
	textOf := func(kind Kind, language string) (string, error) {
		words, known := said[language]
		if !known {
			var err error
			if words, err = translations.Words(ctx, read, language); err != nil {
				return "", err
			}
			said[language] = words
		}
		return words["notifications."+kind.Name()], nil
	}
	c.mail(ctx, emails, textOf)
	c.push(ctx, pushes, textOf)
}

// mail sends each email row to its person when wanted says so, laid out by the notice template (#124 R5, D4).
func (c *Courier) mail(ctx context.Context, rows []store.EmailsAfterRow, textOf func(Kind, string) (string, error)) {
	for _, row := range rows {
		kind := Kind(row.Kind)
		if !wanted(kind, row.Chosen, row.EmailIsProven) {
			continue
		}
		text, err := textOf(kind, row.Language)
		if err == nil {
			err = c.sender.Deliver(ctx, row.Email, c.notice.Template(row.Language), map[string]string{"TITLE": row.ProjectName, "TEXT": text,
				"LINK": c.webAddress + "/notification/" + row.NotificationID.String() + "/open"})
		}
		if err != nil {
			c.log.Error("an email was not sent", "kind", kind.Name(), "error", err)
		}
	}
}

// push sends each push row to its phone through the phone's service: the project's name as its title, the bell's words as its text, and the bell
// row as GET /notifications answers it, which tapping opens (#53 R3, D4, D5). A token its service calls gone is forgotten, and the person's other
// phones are pushed all the same (R6).
func (c *Courier) push(ctx context.Context, rows []store.PushesAfterRow, textOf func(Kind, string) (string, error)) {
	for _, row := range rows {
		kind := Kind(row.Kind)
		text, err := textOf(kind, row.Language)
		if err != nil {
			c.log.Error("a push was not sent", "kind", kind.Name(), "error", err)
			continue
		}
		data, err := encode.JSON(View{ID: row.ID, Kind: kind, ProjectID: row.ProjectID, ProjectName: row.ProjectName, EntryID: row.EntryID, Day: row.Day, At: row.At})
		if err != nil {
			c.log.Error("a push was not sent", "kind", kind.Name(), "error", err)
			continue
		}
		gone, err := c.pushers[row.Service].Send(ctx, row.Token, push.Message{Title: row.ProjectName, Text: text, Row: string(data)})
		if err != nil {
			c.log.Error("a push was not sent", "kind", kind.Name(), "error", err)
		}
		if gone {
			if err := c.database.InTx(ctx, func(q *store.Queries) error { return q.ForgetPushToken(ctx, row.Token) }); err != nil {
				c.log.Error("a push token its service calls gone was not forgotten", "error", err)
			}
		}
	}
}

// wanted says whether a notification of kind is mailed to a person whose choice for it is chosen, notChosen where they never chose: as they
// chose, else the kind's default; and to an address no code or Google ever reached, only the welcome (R7, R10, D7).
func wanted(kind Kind, chosen int64, isProven bool) bool {
	byEmail := chosen == 1 || chosen == notChosen && kind.EmailsByDefault()
	return byEmail && (isProven || kind == AddedToProject)
}
