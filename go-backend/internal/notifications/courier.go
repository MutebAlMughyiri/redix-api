// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package notifications

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"maps"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/email"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/push"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// Courier carries each notification beyond the bell once the change that told it has committed (redix-api #124 R1, R11, #53 R10): one goroutine,
// woken after every commit, reading the notifications after its cursor, so a refused change sends nothing and no request waits on a mail
// provider or a push service (#124 G8, #53 G3). It mails each to its person's address, pushes each to their signed-in phones, and writes the
// welcome to their linked Telegram chat (#53 D2, #124 D8, #219 R6).
type Courier struct {
	database db.DB
	Channels
	clock clock.Clock
	wake  chan struct{} // one slot: a wake while it works leaves one more pass
	after uuid.UUID     // the newest notification already passed; at start the newest there is, so a restart sends nothing older (#124 G4, #53 G1)
	log   *slog.Logger
}

// Channels are what the courier carries a notification by, and the server's own links the welcome carries (redix-api #219 R10-R12): its web
// address, which every link opens, and the app's page in each store, "" for a store not set.
type Channels struct {
	Sender     email.Sender
	Mails      email.Mails
	Pushers    push.Senders
	Messenger  Messenger
	WebAddress string
	Stores     environment.Stores
}

// Messenger writes to a person's linked Telegram chat: text, and under it rows of buttons each opening its link. It sends nothing on an instance
// that does not hold the bot (redix-api #219 R7).
type Messenger interface {
	Message(ctx context.Context, chat int64, text string, rows [][]Button) error
}

// Button is a button under a Telegram message: its words, and the link it opens.
type Button struct {
	Text, Link string
}

// notChosen is the choice EmailsAfter reads for a kind the person never chose: its default holds (D7).
const notChosen = 2

// NewCourier is the courier of database, carrying each notification by channels, pushing to the phones signed in at clock's time, from the newest
// notification on.
func NewCourier(ctx context.Context, database db.DB, channels Channels, clock clock.Clock, log *slog.Logger) (*Courier, error) {
	newest, err := database.Queries().NewestNotification(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	return &Courier{database: database, Channels: channels, clock: clock, wake: make(chan struct{}, 1), after: newest, log: log}, nil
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

// deliver reads the notifications after the cursor up to the newest, its emails, its pushes and its Telegram messages alike, then sends them,
// the bell's words of each in the language its reader chose: a person's emails and messages in the one they last signed in with, a phone's
// pushes in its app's (#124 D4, #53 R12, #219 R8).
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
	messages, err := read.TelegramAfter(ctx, store.TelegramAfterParams{After: c.after, UpTo: newest})
	if err != nil {
		c.log.Error("the Telegram messages waiting were not read", "error", err)
		return
	}
	c.after = newest
	said := map[string]map[string]string{}
	wordsIn := func(language string) (map[string]string, error) {
		words, known := said[language]
		if !known {
			var err error
			if words, err = translations.Words(ctx, read, language); err != nil {
				return nil, err
			}
			said[language] = words
		}
		return words, nil
	}
	c.mail(ctx, emails, wordsIn)
	c.push(ctx, pushes, wordsIn)
	c.message(ctx, messages, wordsIn)
}

// titleOf is what a push or an email of kind about the project named projectName is titled in words: the project's name, or REDIX for a
// rejected request to join, whose project stays hidden (redix-api #202 G6, the owner, 28 Dec 2026).
func titleOf(kind Kind, projectName string, words map[string]string) string {
	return cmp.Or(kind.ProjectNameOf(projectName), words["app.title"])
}

// mail sends each email row to its person when wanted says so, laid out by the notice template (#124 R5, D4); the welcome by its own, with the
// server's links and the stores' badges (#219 R10).
func (c *Courier) mail(ctx context.Context, rows []store.EmailsAfterRow, wordsIn func(string) (map[string]string, error)) {
	for _, row := range rows {
		kind := Kind(row.Kind)
		if !wanted(kind, row.Chosen, row.EmailIsProven) {
			continue
		}
		words, err := wordsIn(row.Language)
		if err == nil {
			variables := map[string]string{"TITLE": titleOf(kind, row.ProjectName, words), "TEXT": kind.EmailTextIn(words, row.EntryNumber), "LINK": c.linkOf(row.NotificationID)}
			if kind.IsWelcome() {
				maps.Copy(variables, c.welcomeLinks())
				err = c.Sender.Deliver(ctx, row.Email, c.Mails.Welcome.Template(row.Language), variables, email.StoreBadges(row.Language)...)
			} else {
				err = c.Sender.Deliver(ctx, row.Email, c.Mails.Notice.Template(row.Language), variables)
			}
		}
		if err != nil {
			c.log.Error("an email was not sent", "kind", kind.Name(), "error", err)
		}
	}
}

// linkOf is the address that opens the notification notificationID: on a computer the web at it, on a phone the page of the app's stores
// (#124 D10, #176).
func (c *Courier) linkOf(notificationID uuid.UUID) string {
	return c.WebAddress + "/notification/" + notificationID.String() + "/open"
}

// welcomeLinks are the server's links the welcome email carries: its web address, and each store's page, the web address for a store not set,
// since a template cannot leave its badge out (#219 R12, R13, G1).
func (c *Courier) welcomeLinks() map[string]string {
	return map[string]string{"WEB": c.WebAddress, "IPHONE": cmp.Or(c.Stores.AppStore, c.WebAddress), "ANDROID": cmp.Or(c.Stores.GooglePlay, c.WebAddress),
		"HUAWEI": cmp.Or(c.Stores.AppGallery, c.WebAddress)}
}

// message writes each Telegram row of a kind that goes by Telegram to its person's chat in their language: the welcome naming its project, and
// under it the web's button and a button for each store set; a store not set has none (#219 R2, R10, R13).
func (c *Courier) message(ctx context.Context, rows []store.TelegramAfterRow, wordsIn func(string) (map[string]string, error)) {
	for _, row := range rows {
		kind := Kind(row.Kind)
		if !kind.ByTelegram() {
			continue
		}
		words, err := wordsIn(row.Language)
		if err == nil {
			text := translations.Fill(words[kind.TelegramWord()], kind.ProjectNameOf(row.ProjectName)) + "\n" + words["notifications.buttonsBelow"]
			err = c.Messenger.Message(ctx, row.TelegramChat, text, [][]Button{{{words["notifications.openOnWeb"], c.linkOf(row.NotificationID)}}, c.appButtons(words)})
		}
		if err != nil {
			c.log.Error("a Telegram message was not sent", "kind", kind.Name(), "error", err)
		}
	}
}

// appButtons are the welcome's buttons for the stores set, in the owner's order: the iPhone's, Android's and Huawei's (#219 R13).
func (c *Courier) appButtons(words map[string]string) []Button {
	var buttons []Button
	for _, app := range []Button{{words["notifications.iphoneApp"], c.Stores.AppStore}, {words["notifications.androidApp"], c.Stores.GooglePlay},
		{words["notifications.huaweiApp"], c.Stores.AppGallery}} {
		if app.Link != "" {
			buttons = append(buttons, app)
		}
	}
	return buttons
}

// push sends each push row to its phone through the phone's service: titleOf as its title, the bell's words as its text, and the bell row as
// GET /notifications answers it, which tapping opens (#53 R3, D4, D5). A token its service calls gone is forgotten, and the person's other phones
// are pushed all the same (R6).
func (c *Courier) push(ctx context.Context, rows []store.PushesAfterRow, wordsIn func(string) (map[string]string, error)) {
	for _, row := range rows {
		kind := Kind(row.Kind)
		words, err := wordsIn(row.Language)
		if err != nil {
			c.log.Error("a push was not sent", "kind", kind.Name(), "error", err)
			continue
		}
		projectName := kind.ProjectNameOf(row.ProjectName)
		data, err := encode.JSON(View{ID: row.ID, Kind: kind, ProjectID: row.ProjectID, ProjectName: projectName, EntryID: row.EntryID, EntryNumber: row.EntryNumber,
			At: row.At})
		if err != nil {
			c.log.Error("a push was not sent", "kind", kind.Name(), "error", err)
			continue
		}
		gone, err := c.Pushers[row.Service].Send(ctx, row.Token, push.Message{Title: titleOf(kind, row.ProjectName, words), Text: kind.TextIn(words, row.EntryNumber),
			Row: string(data)})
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
	return byEmail && (isProven || kind.MailsUnproven())
}
