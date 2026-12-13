// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// WhatsApp brings a sign-in code back to whoever writes to the instance's WhatsApp number, through Meta's WhatsApp Cloud API only (redix-api #215
// R2, R7, D2): Meta posts each message, signed with the app's secret (R13), and the reply carries the code of the account holding the sender's
// number, which WhatsApp proved (R14). A reply to someone who wrote first is free; nothing else is ever sent, so nothing is ever paid (R5).
type WhatsApp struct {
	token, phoneNumberID, number, appSecret, verifyToken, address string
	client                                                        *http.Client
}

// NewWhatsApp is the WhatsApp number the instance's settings name: WhatsApp__Token, WhatsApp__PhoneNumberId, WhatsApp__Number, WhatsApp__AppSecret
// and WhatsApp__VerifyToken, reached at address, WhatsApp__Url, which the PC's dev points at a stand-in (D10).
func NewWhatsApp(token, phoneNumberID, number, appSecret, verifyToken, address string) WhatsApp {
	return WhatsApp{token: token, phoneNumberID: phoneNumberID, number: number, appSecret: appSecret, verifyToken: verifyToken, address: address,
		client: &http.Client{Timeout: 15 * time.Second}}
}

// Ready says whether the instance has a WhatsApp number: all five of its settings set (D3).
func (w WhatsApp) Ready() bool {
	return w.token != "" && w.phoneNumberID != "" && w.number != "" && w.appSecret != "" && w.verifyToken != ""
}

// Link is a chat with the instance's number with message already written, which the person sends to get their code (D13, step 3).
func (w WhatsApp) Link(message string) string {
	return "https://wa.me/" + strings.TrimPrefix(w.number, "+") + "?text=" + url.QueryEscape(message)
}

// signed says whether body carries Meta's signature, X-Hub-Signature-256, made with the app's secret (R13).
func (w WhatsApp) signed(body []byte, signature string) bool {
	mac := hmac.New(sha256.New, []byte(w.appSecret))
	mac.Write(body)
	return hmac.Equal([]byte(signature), []byte("sha256="+hex.EncodeToString(mac.Sum(nil))))
}

// reply sends text to the number that wrote, as a reply WhatsApp delivers free (D2). The token is no part of an error.
func (w WhatsApp) reply(ctx context.Context, to, text string) error {
	payload, err := json.Marshal(map[string]any{"messaging_product": "whatsapp", "to": to, "type": "text", "text": map[string]string{"body": text}})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, w.address+"/"+w.phoneNumberID+"/messages", bytes.NewReader(payload))
	if err != nil {
		return errors.New("the WhatsApp address is not one")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+w.token)
	response, err := w.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		refusal, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("WhatsApp refused the reply, %d: %s", response.StatusCode, refusal)
	}
	return nil
}

// ConfirmWhatsApp answers Meta's check that this address is the instance's (D6): its challenge when the verify token is the instance's, 403 for
// another; 404 where the instance has no WhatsApp number.
func (c Codes) ConfirmWhatsApp(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	switch {
	case !c.whatsApp.Ready():
		http.NotFound(w, r)
	case query.Get("hub.mode") != "subscribe" ||
		subtle.ConstantTimeCompare([]byte(query.Get("hub.verify_token")), []byte(c.whatsApp.verifyToken)) != 1:
		w.WriteHeader(http.StatusForbidden)
	default:
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(query.Get("hub.challenge")))
	}
}

// whatsAppMessages is what a post from Meta holds of the messages people sent: each one's sender, in international form without its plus.
type whatsAppMessages struct {
	Entry []struct {
		Changes []struct {
			Value struct {
				Messages []struct {
					From string `json:"from"`
				} `json:"messages"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// ReceiveWhatsApp answers each message Meta posts, signed (R13, step 3): its sender gets back a new code for the account holding their number,
// or signIn.noAccountForNumber and no code (G3, D7), in Arabic and then English (D9). 401 for a post without Meta's signature, which makes no code
// (G5); 404 where the instance has no WhatsApp number. Meta hears 200 once a signed post is read, so it sends none again; a reply Meta refuses,
// its free replies of the month used up among them, is logged (G4).
func (c Codes) ReceiveWhatsApp(w http.ResponseWriter, r *http.Request) {
	if !c.whatsApp.Ready() {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil || !c.whatsApp.signed(body, r.Header.Get("X-Hub-Signature-256")) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var posted whatsAppMessages
	if err := json.Unmarshal(body, &posted); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusOK)
	ctx := context.WithoutCancel(r.Context())
	for _, entry := range posted.Entry {
		for _, change := range entry.Changes {
			for _, message := range change.Value.Messages {
				if err := c.answerWhatsApp(ctx, message.From); err != nil {
					c.log.Error("a WhatsApp message was not answered", "error", err)
				}
			}
		}
	}
}

// answerWhatsApp replies to the number from with a new code for the account holding it, or with signIn.noAccountForNumber when none does.
func (c Codes) answerWhatsApp(ctx context.Context, from string) error {
	key, code := "signIn.noAccountForNumber", ""
	err := c.database.InTx(ctx, func(q *store.Queries) error {
		account, err := q.UserWithMobile(ctx, internationalMobile(from))
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		key = "signIn.codeMessage"
		code, err = c.make(ctx, q, account.Email, moment.Of(c.clock.Now()))
		return err
	})
	if err != nil {
		return err
	}
	read := c.database.Queries()
	arabic, err := translations.Words(ctx, read, "ar")
	if err != nil {
		return err
	}
	english, err := translations.Words(ctx, read, "en")
	if err != nil {
		return err
	}
	return c.whatsApp.reply(ctx, from, translations.Fill(arabic[key], code)+"\n\n"+translations.Fill(english[key], code))
}
