// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package email sends what REDIX emails - a code to sign in or to confirm an email - in the asker's language (redix-api #127, #190), never more a
// day than the instance may (#190 B5). Sending waits on the network or a file, so it runs after the change that made the code has committed (R14).
package email

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/google/uuid"
)

// Sender delivers one email.
type Sender interface {
	Deliver(ctx context.Context, to, subject, body string) error
}

// Rationed hands each email to Sender, at most Daily of them a UTC day, so the mail service's budget is never spent: the one owner of the day's
// count, which every email passes (redix-api #190 B5, D8).
type Rationed struct {
	Database db.DB
	Clock    clock.Clock
	Sender   Sender
	Daily    int
}

// ErrDailyLimit says the day's emails are all sent.
var ErrDailyLimit = errors.New("email: the day's emails are all sent")

func (r Rationed) day() string { return r.Clock.Now().UTC().Format(time.DateOnly) }

// Paused says whether the day's emails are all sent, as q reads it.
func (r Rationed) Paused(ctx context.Context, q *store.Queries) (bool, error) {
	sent, err := q.EmailsSentOn(ctx, r.day())
	return len(sent) > 0 && sent[0] >= int64(r.Daily), err
}

// Deliver counts the email and hands it to Sender, or refuses it with ErrDailyLimit when the day's emails are all sent.
func (r Rationed) Deliver(ctx context.Context, to, subject, body string) error {
	err := r.Database.InTx(ctx, func(q *store.Queries) error {
		if err := q.StartEmailsDay(ctx, r.day()); err != nil {
			return err
		}
		counted, err := q.CountEmail(ctx, store.CountEmailParams{Day: r.day(), DailyLimit: int64(r.Daily)})
		if err == nil && counted == 0 {
			return ErrDailyLimit
		}
		return err
	})
	if err != nil {
		return err
	}
	return r.Sender.Deliver(ctx, to, subject, body)
}

// SenderOf is the sender the settings name: the mail server at smtpAddress when one is named, otherwise the folder, as on the owner's PC.
func SenderOf(smtpAddress, from, folder string) Sender {
	if smtpAddress != "" {
		return SMTP{Address: smtpAddress, From: from}
	}
	return Folder{Path: folder}
}

// SMTP hands each email to the mail server at Address, sent from the address in From: on the published server, Postfix on that same machine, which
// sends it on (the owner, 17 Nov 2026, redix-api #127 and #145). It listens there alone, so it asks for no password and offers no TLS.
type SMTP struct {
	Address, From string
}

// Deliver sends the email as UTF-8 text, its subject encoded so an Arabic one arrives whole.
func (s SMTP) Deliver(_ context.Context, to, subject, body string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(body))
	var lines []string
	for len(encoded) > 76 {
		lines, encoded = append(lines, encoded[:76]), encoded[76:]
	}
	lines = append(lines, encoded)
	message := "From: " + s.From + "\r\nTo: " + to + "\r\nSubject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\nDate: " +
		time.Now().UTC().Format(time.RFC1123Z) + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + strings.Join(lines, "\r\n") + "\r\n"
	return smtp.SendMail(s.Address, nil, s.From, []string{to}, []byte(message))
}

// Folder keeps each email as a text file instead of sending it, where no mail server is named (FolderEmailSender).
type Folder struct {
	Path string
}

// Deliver writes the email to its own file in the folder.
func (f Folder) Deliver(_ context.Context, to, subject, body string) error {
	if err := os.MkdirAll(f.Path, 0o755); err != nil {
		return err
	}
	name := strings.ReplaceAll(uuid.Must(uuid.NewV7()).String(), "-", "") + ".txt"
	return os.WriteFile(filepath.Join(f.Path, name), []byte("To: "+to+"\nSubject: "+subject+"\n\n"+body+"\n"), 0o644)
}

// Send writes the email whose words are subjectKey and bodyKey in language, with code in the body's {0}, and delivers it to the address to
// (EmailSender.SendAsync).
func Send(ctx context.Context, database db.DB, sender Sender, to, language, subjectKey, bodyKey, code string) error {
	rows, err := database.Queries().WordsOf(ctx, store.WordsOfParams{Language: language, SubjectKey: subjectKey, BodyKey: bodyKey})
	if err != nil {
		return err
	}
	words := map[string]string{}
	for _, row := range rows {
		words[row.Key] = row.Value
	}
	if words[subjectKey] == "" || words[bodyKey] == "" {
		return fmt.Errorf("email: no words %s and %s in %s", subjectKey, bodyKey, language)
	}
	return sender.Deliver(ctx, to, words[subjectKey], translations.Fill(words[bodyKey], code))
}
