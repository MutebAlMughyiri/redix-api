// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package notifications

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/email"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// Courier mails each notification once the change that told it has committed (redix-api #124 R1, R11): one goroutine, woken after every commit,
// reading the notifications after its cursor, so a refused change mails nothing and no request waits on the mail provider (G8). Push
// (redix-api #53) adds its channel beside email (D8).
type Courier struct {
	database   db.DB
	sender     email.Sender
	notice     email.Kind
	webAddress string
	wake       chan struct{} // one slot: a wake while it works leaves one more pass
	after      uuid.UUID     // the newest notification already passed; at start the newest there is, so a restart mails nothing older (G4)
	log        *slog.Logger
}

// notChosen is the choice EmailsAfter reads for a kind the person never chose: its default holds (D7).
const notChosen = 2

// NewCourier is the courier of database, mailing through sender as notice's template, its links on webAddress, from the newest notification on.
func NewCourier(ctx context.Context, database db.DB, sender email.Sender, notice email.Kind, webAddress string, log *slog.Logger) (*Courier, error) {
	newest, err := database.Queries().NewestNotification(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return &Courier{database: database, sender: sender, notice: notice, webAddress: webAddress, wake: make(chan struct{}, 1), after: newest, log: log}, nil
}

// Wake asks for one more pass; it is called after each commit, and it never waits.
func (c *Courier) Wake() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Run mails what each wake finds, until ctx ends.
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

// deliver mails each notification after the cursor to its person when wanted says so: the bell's words in the language they last signed in
// with, laid out by the notice template (R5, D4). A mail that fails is logged and not sent again; the bell keeps the row (G2).
func (c *Courier) deliver(ctx context.Context) {
	read := c.database.Queries()
	rows, err := read.EmailsAfter(ctx, c.after)
	if err != nil {
		c.log.Error("the emails waiting were not read", "error", err)
		return
	}
	for _, row := range rows {
		c.after = row.NotificationID
		kind := Kind(row.Kind)
		if !wanted(kind, row.Chosen, row.EmailIsProven) {
			continue
		}
		words, err := translations.Words(ctx, read, row.Language)
		if err != nil {
			c.log.Error("an email was not sent", "kind", kind.Name(), "error", err)
			continue
		}
		variables := map[string]string{"TITLE": row.ProjectName, "TEXT": words["notifications."+kind.Name()],
			"LINK": c.webAddress + "/notification/" + row.NotificationID.String() + "/open"}
		if err := c.sender.Deliver(ctx, row.Email, c.notice.Template(row.Language), variables); err != nil {
			c.log.Error("an email was not sent", "kind", kind.Name(), "error", err)
		}
	}
}

// wanted says whether a notification of kind is mailed to a person whose choice for it is chosen, notChosen where they never chose: as they
// chose, else the kind's default; and to an address no code or Google ever reached, only the welcome (R7, R10, D7).
func wanted(kind Kind, chosen int64, isProven bool) bool {
	byEmail := chosen == 1 || chosen == notChosen && kind.EmailsByDefault()
	return byEmail && (isProven || kind == AddedToProject)
}
