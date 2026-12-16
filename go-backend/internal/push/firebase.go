// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package push

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// firebase sends through Firebase Cloud Messaging's HTTP v1 API, as the service account whose key the instance holds, which may send pushes and
// nothing else (owner step 3).
type firebase struct {
	account serviceAccount
	key     *rsa.PrivateKey
	hosts   hosts
	grant   grant
}

// serviceAccount is what sending needs of a Google service account's JSON key.
type serviceAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
}

// firebaseOf is the sender of the service account whose JSON key is key, reaching the services at hosts.
func firebaseOf(key string, hosts hosts) (*firebase, error) {
	var account serviceAccount
	if err := json.Unmarshal([]byte(key), &account); err != nil {
		return nil, err
	}
	private, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(account.PrivateKey))
	return &firebase{account: account, key: private, hosts: hosts}, err
}

// firebaseMessage is the body of messages:send to one phone, named by its Firebase installation ID: shown as a notification by Android, carrying the
// bell row as its data.
type firebaseMessage struct {
	Message struct {
		Fid          string            `json:"fid"`
		Notification map[string]string `json:"notification"`
		Data         map[string]string `json:"data"`
		Android      map[string]string `json:"android"`
	} `json:"message"`
}

// Send pushes message to token; gone when Firebase answers not found, its UNREGISTERED (G4).
func (f *firebase) Send(ctx context.Context, token string, message Message) (bool, error) {
	bearer, err := f.grant.current(ctx, f.askToken)
	if err != nil {
		return false, err
	}
	var body firebaseMessage
	body.Message.Fid = token
	body.Message.Notification = map[string]string{"title": message.Title, "body": message.Text}
	body.Message.Data = message.data()
	body.Message.Android = map[string]string{"priority": "HIGH"}
	sent, err := json.Marshal(body)
	if err != nil {
		return false, err
	}
	status, err := post(ctx, f.hosts.firebase+"/v1/projects/"+f.account.ProjectID+"/messages:send", "application/json", bearer, sent, &struct{}{})
	return status == http.StatusNotFound, err
}

// askToken trades a JWT the service account signs for an access token that may send pushes, for an hour.
func (f *firebase) askToken(ctx context.Context) (accessToken, error) {
	audience := f.hosts.googleToken + "/token"
	now := time.Now()
	assertion, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{"iss": f.account.ClientEmail, "aud": audience,
		"scope": "https://www.googleapis.com/auth/firebase.messaging", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix()}).SignedString(f.key)
	if err != nil {
		return accessToken{}, err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	var asked accessToken
	_, err = post(ctx, audience, "application/x-www-form-urlencoded", "", []byte(form.Encode()), &asked)
	return asked, err
}
