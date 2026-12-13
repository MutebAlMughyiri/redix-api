// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// Telegram carries sign-in codes through the instance's own bot, free (redix-api #215 R1, R6, D1): it reads the bot's messages by long polling,
// which needs no open port (D5), links the chat of whoever shares their own number to the account holding it (R14), and sends that chat its
// codes. Telegram hands a bot's messages to one reader, so one instance at a time holds the bot's token (R20, G7).
type Telegram struct {
	token, bot, address string
	database            db.DB
	client              *http.Client
	log                 *slog.Logger
}

// pollSeconds is how long one read of the bot's messages waits for a message before Telegram answers with none.
const pollSeconds = 50

// NewTelegram is the bot the instance's settings name, Telegram__Token and Telegram__Bot, reached at address, Telegram__Url, which the PC's dev
// points at a stand-in (D10); a failed call is logged to log.
func NewTelegram(token, bot, address string, database db.DB, log *slog.Logger) Telegram {
	return Telegram{token: token, bot: bot, address: address, database: database,
		client: &http.Client{Timeout: (pollSeconds + 10) * time.Second}, log: log}
}

// Ready says whether the instance has a bot: both its settings set (D3). Where it has none, no bot runs and a mobile's code goes to its account's
// email (R17).
func (t Telegram) Ready() bool {
	return t.token != "" && t.bot != ""
}

// Link is the bot's own address, which the app and the web open for the first-time steps (D13).
func (t Telegram) Link() string {
	return "https://t.me/" + t.bot
}

// Listen answers the bot's messages until ctx ends (step 1). Telegram keeps a message until a read names the one after it, so a message the server
// stopped before answering is read again (G6); a failed read is logged and tried again after a pause.
func (t Telegram) Listen(ctx context.Context) {
	next := int64(0)
	for ctx.Err() == nil {
		var updates []telegramUpdate
		asked := map[string]any{"offset": next, "timeout": pollSeconds, "allowed_updates": []string{"message"}}
		if err := t.call(ctx, "getUpdates", asked, &updates); err != nil {
			t.log.Warn("the Telegram bot's messages were not read", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
			}
			continue
		}
		for _, update := range updates {
			t.answer(ctx, update.Message)
			next = update.ID + 1
		}
	}
}

// telegramUpdate is one of the bot's messages, as getUpdates gives it.
type telegramUpdate struct {
	ID      int64           `json:"update_id"`
	Message telegramMessage `json:"message"`
}

// telegramMessage is what the bot reads of a message: who sent it, in which language, from which chat, and the contact it shares, if any.
type telegramMessage struct {
	From struct {
		ID           int64  `json:"id"`
		LanguageCode string `json:"language_code"`
	} `json:"from"`
	Chat struct {
		ID int64 `json:"id"`
	} `json:"chat"`
	Contact struct {
		PhoneNumber string `json:"phone_number"`
		UserID      int64  `json:"user_id"`
	} `json:"contact"`
}

// answer answers one message in its sender's Telegram language, English for en and Arabic for any other (D9), with the word replyTo chooses: with
// Telegram's own «شارك رقمي» button until a number is linked, and without it once one is.
func (t Telegram) answer(ctx context.Context, message telegramMessage) {
	language := "ar"
	if message.From.LanguageCode == "en" {
		language = "en"
	}
	words, err := translations.Words(ctx, t.database.Queries(), language)
	if err != nil {
		t.log.Error("a Telegram message was not answered", "error", err)
		return
	}
	key, err := t.replyTo(ctx, message)
	if err != nil {
		t.log.Error("a Telegram message was not answered", "error", err)
		return
	}
	buttons := any(map[string]any{"keyboard": [][]map[string]any{{{"text": words["telegram.shareNumber"], "request_contact": true}}},
		"resize_keyboard": true})
	if key == "telegram.linked" {
		buttons = map[string]bool{"remove_keyboard": true}
	}
	t.send(ctx, message.Chat.ID, words[key], buttons)
}

// replyTo is the word that answers message (R14, D7): a contact its sender shares as their own links their chat to the account holding that number,
// telegram.linked, or signIn.noAccountForNumber when none holds it; someone else's contact links nothing, telegram.shareYourOwn; anything else,
// /start among it, asks for the number, telegram.start.
func (t Telegram) replyTo(ctx context.Context, message telegramMessage) (string, error) {
	contact := message.Contact
	if contact.UserID == 0 {
		return "telegram.start", nil
	}
	if contact.UserID != message.From.ID {
		return "telegram.shareYourOwn", nil
	}
	var linked int64
	err := t.database.InTx(ctx, func(q *store.Queries) error {
		var err error
		linked, err = q.LinkTelegram(ctx, store.LinkTelegramParams{Chat: message.Chat.ID, Mobile: internationalMobile(contact.PhoneNumber)})
		return err
	})
	if err != nil {
		return "", err
	}
	if linked == 0 {
		return "signIn.noAccountForNumber", nil
	}
	return "telegram.linked", nil
}

// sendCode sends code to chat in language, as signIn.codeMessage (R1, R8); nothing to no chat, as a number with no Telegram linked yet has (G1).
// A failure is logged, since the sign-in's answer is already out.
func (t Telegram) sendCode(ctx context.Context, chat int64, code, language string) {
	if chat == 0 {
		return
	}
	words, err := translations.Words(ctx, t.database.Queries(), language)
	if err != nil {
		t.log.Error("a code was not sent", "error", err)
		return
	}
	t.send(ctx, chat, translations.Fill(words["signIn.codeMessage"], code), map[string]bool{"remove_keyboard": true})
}

// send sends text to chat with buttons under it, logging a failure.
func (t Telegram) send(ctx context.Context, chat int64, text string, buttons any) {
	if err := t.call(ctx, "sendMessage", map[string]any{"chat_id": chat, "text": text, "reply_markup": buttons}, nil); err != nil {
		t.log.Error("a Telegram message was not sent", "error", err)
	}
}

// call calls the Bot API's method with body, and reads its result into result unless it is nil. The address holds the bot's token, which no log
// may hold (R11), so an error never carries it.
func (t Telegram) call(ctx context.Context, method string, body, result any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, t.address+"/bot"+t.token+"/"+method, bytes.NewReader(payload))
	if err != nil {
		return errors.New("the Telegram address is not one")
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := t.client.Do(request)
	var failed *url.Error
	if errors.As(err, &failed) {
		return failed.Err
	}
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	var answered struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(response.Body).Decode(&answered); err != nil {
		return err
	}
	if !answered.OK {
		return errors.New("Telegram refused " + method + ": " + answered.Description)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(answered.Result, result)
}

// internationalMobile is a number as Telegram or WhatsApp gives it, with or without its plus, in the one form REDIX keeps a mobile in (R15).
func internationalMobile(number string) string {
	return users.MobileOf("+" + strings.TrimPrefix(number, "+"))
}
