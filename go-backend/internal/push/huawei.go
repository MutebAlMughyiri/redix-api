// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package push

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
)

// huawei sends through Huawei Push Kit, as the app whose id and secret the instance holds (owner step 2).
type huawei struct {
	app, secret string
	hosts       hosts
	grant       grant
}

// Push Kit's answer codes: sent, and every token unknown (G4).
const (
	huaweiSent      = "80000000"
	huaweiTokenGone = "80300007"
)

// Every push is a work notice its person acts on, so Push Kit is told it is important and of the work scenario, for its banner (UC-036 R9,
// the owner, 28 Dec 2026): without a category its app is approved for, Push Kit files a message as news and marketing, low priority with no banner.
const (
	huaweiImportance = "NORMAL"
	huaweiCategory   = "WORK"
)

// huaweiMessage is the body of messages:send: shown as a notification that opens the app, or handed to the app when it is open (redix-app #52 R13),
// carrying the bell row as its data.
type huaweiMessage struct {
	Message struct {
		Token   []string `json:"token"`
		Data    string   `json:"data"`
		Android struct {
			Category     string `json:"category"`
			Notification struct {
				Title          string         `json:"title"`
				Body           string         `json:"body"`
				ClickAction    map[string]int `json:"click_action"`
				ForegroundShow bool           `json:"foreground_show"`
				Importance     string         `json:"importance"`
			} `json:"notification"`
		} `json:"android"`
	} `json:"message"`
}

// huaweiAnswer is Push Kit's answer: its code says what happened.
type huaweiAnswer struct {
	Code string `json:"code"`
	Msg  string `json:"msg"`
}

// Send pushes message to token; gone when Push Kit says it knows the token no longer.
func (h *huawei) Send(ctx context.Context, token string, message Message) (bool, error) {
	bearer, err := h.grant.current(ctx, h.askToken)
	if err != nil {
		return false, err
	}
	data, err := json.Marshal(message.data())
	if err != nil {
		return false, err
	}
	var body huaweiMessage
	body.Message.Token = []string{token}
	body.Message.Data = string(data)
	body.Message.Android.Notification.Title = message.Title
	body.Message.Android.Notification.Body = message.Text
	body.Message.Android.Notification.ClickAction = map[string]int{"type": 3}
	body.Message.Android.Notification.Importance = huaweiImportance
	body.Message.Android.Category = huaweiCategory
	sent, err := json.Marshal(body)
	if err != nil {
		return false, err
	}
	var answer huaweiAnswer
	if _, err := post(ctx, h.hosts.huawei+"/v1/"+h.app+"/messages:send", "application/json", bearer, sent, &answer); err != nil {
		return false, err
	}
	if answer.Code != huaweiSent && answer.Code != huaweiTokenGone {
		return false, fmt.Errorf("push kit answered %s: %s", answer.Code, answer.Msg)
	}
	return answer.Code == huaweiTokenGone, nil
}

// askToken trades the app's id and secret for an access token.
func (h *huawei) askToken(ctx context.Context) (accessToken, error) {
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {h.app}, "client_secret": {h.secret}}
	var asked accessToken
	_, err := post(ctx, h.hosts.huaweiToken+"/oauth2/v3/token", "application/x-www-form-urlencoded", "", []byte(form.Encode()), &asked)
	return asked, err
}
