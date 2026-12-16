// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package push is the one place that names Firebase Cloud Messaging and Huawei Push Kit (redix-api #53 R5, NFR-02): the token each signed-in
// phone keeps, and the senders that reach it. What is pushed, and when, is the courier's (notifications.Courier).
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Service is how a phone is reached: Firebase Cloud Messaging on a phone with Google's services, Huawei Push Kit on one without (R2, D7).
type Service int64

// The services, numbered as lk_push_service numbers them.
const (
	Firebase Service = iota
	Huawei
)

// services are the services' names, as the app sends them.
var services = web.Enum{"firebase", "huawei"}

// Message is what a push shows and carries: the project's name as its title, the bell's words as its text, and the bell row itself as JSON,
// which tapping opens as tapping the row does (D4, D5).
type Message struct {
	Title, Text, Row string
}

// data is what the app reads from a push through either service: the bell row, under row.
func (m Message) data() map[string]string {
	return map[string]string{"row": m.Row}
}

// Sender sends one push to a phone's token; gone says the service no longer knows the token, the app removed or its data cleared (R6).
type Sender interface {
	Send(ctx context.Context, token string, message Message) (gone bool, err error)
}

// Senders are an instance's senders, one for each service, by its number: off where the instance holds no keys for it, so an instance without
// them runs as before (D8).
type Senders [2]Sender

// SendersOf are the senders the settings name: Firebase with a service account's JSON key, Huawei with an app's id and secret. url, when set,
// stands for every address of both services, as the tests' stand-in answers them (R18); "" is the services' own. The error is a key that is
// not a service account's.
func SendersOf(firebaseKey, huaweiApp, huaweiSecret, url string) (Senders, error) {
	at := hosts{googleToken: "https://oauth2.googleapis.com", firebase: "https://fcm.googleapis.com", huaweiToken: "https://oauth-login.cloud.huawei.com",
		huawei: "https://push-api.cloud.huawei.com"}
	if url != "" {
		at = hosts{googleToken: url, firebase: url, huaweiToken: url, huawei: url}
	}
	senders := Senders{off{}, off{}}
	if firebaseKey != "" {
		sender, err := firebaseOf(firebaseKey, at)
		if err != nil {
			return senders, err
		}
		senders[Firebase] = sender
	}
	if huaweiApp != "" && huaweiSecret != "" {
		senders[Huawei] = &huawei{app: huaweiApp, secret: huaweiSecret, hosts: at}
	}
	return senders, nil
}

// hosts are where the services answer: the services' own, or the tests' stand-in for all four.
type hosts struct {
	googleToken, firebase, huaweiToken, huawei string
}

// off sends nothing: a service the instance holds no keys for (D8).
type off struct{}

// Send sends nothing.
func (off) Send(context.Context, string, Message) (bool, error) { return false, nil }

// grant is an access token a service handed, kept until a minute before it runs out, so a push does not ask for one each time. A sender is
// used by the courier's one goroutine, so it needs no lock.
type grant struct {
	token string
	until time.Time
}

// current is the access token, asked again through ask once it has run out.
func (g *grant) current(ctx context.Context, ask func(context.Context) (accessToken, error)) (string, error) {
	if time.Now().Before(g.until) {
		return g.token, nil
	}
	asked, err := ask(ctx)
	if err != nil {
		return "", err
	}
	*g = grant{token: asked.Token, until: time.Now().Add(time.Duration(asked.ExpiresIn)*time.Second - time.Minute)}
	return asked.Token, nil
}

// accessToken is a service's answer to a request for an access token, Google's and Huawei's alike.
type accessToken struct {
	Token     string `json:"access_token"`
	ExpiresIn int64  `json:"expires_in"`
}

// client gives up after 10 seconds, so a slow service holds the courier for no longer (G3).
var client = &http.Client{Timeout: 10 * time.Second}

// post sends body, of contentType, to url, with bearer when it is not "", and reads the JSON answer into answer: the status, and an error the
// network or a refusal gave. Not found is an answer, Firebase's for a token it no longer knows, so its body is not read.
func post(ctx context.Context, url, contentType, bearer string, body []byte, answer any) (int, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	request.Header.Set("Content-Type", contentType)
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusNotFound {
		return response.StatusCode, nil
	}
	if response.StatusCode >= 300 {
		return response.StatusCode, fmt.Errorf("%s answered %d", url, response.StatusCode)
	}
	return response.StatusCode, json.NewDecoder(response.Body).Decode(answer)
}
