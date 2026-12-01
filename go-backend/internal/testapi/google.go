// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package testapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
)

// The client a test's instance is set up with, which Google holds it to.
const (
	googleClient = "redix-test-client"
	googleSecret = "redix-test-secret"
)

// Google stands in for Google in the tests of signing in with Google (redix-api #188): it answers each sign-in with Email, verified when
// Verified says so, and only to a server that trades the code with the client's secret, the return address the sign-in began with, and the
// verifier whose challenge it sent (R5); Refuses makes it refuse every trade, as Google does a client whose secret changed.
type Google struct {
	Email    string
	Verified bool
	Refuses  bool
	server   *httptest.Server
	lock     sync.Mutex
	begun    map[string]url.Values
	tokens   map[string]bool
}

// NewGoogle is a Google for t whose person holds email, verified.
func NewGoogle(t *testing.T, email string) *Google {
	t.Helper()
	g := &Google{Email: email, Verified: true, begun: map[string]url.Values{}, tokens: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", g.token)
	mux.HandleFunc("GET /userinfo", g.userInfo)
	g.server = httptest.NewServer(mux)
	t.Cleanup(g.server.Close)
	return g
}

// endpoints are where the server asks this Google; Authorize is never fetched, only sent to the browser.
func (g *Google) endpoints() auth.GoogleEndpoints {
	return auth.GoogleEndpoints{Authorize: g.server.URL + "/authorize", Token: g.server.URL + "/token", UserInfo: g.server.URL + "/userinfo"}
}

// Choose is the person choosing their account on the Google page location sends the browser to: the path, on REDIX, Google sends them back
// to, with a code and the state Google was handed.
func (g *Google) Choose(t *testing.T, location string) string {
	t.Helper()
	asked, err := url.Parse(location)
	if err != nil {
		t.Fatalf("Google's page %q: %v", location, err)
	}
	query := asked.Query()
	if query.Get("client_id") != googleClient || query.Get("code_challenge_method") != "S256" || query.Get("scope") != "openid email" {
		t.Fatalf("Google was asked %v", query)
	}
	g.lock.Lock()
	code := "google-code-" + strconv.Itoa(len(g.begun))
	g.begun[code] = query
	g.lock.Unlock()
	back, err := url.Parse(query.Get("redirect_uri"))
	if err != nil {
		t.Fatalf("return address %q: %v", query.Get("redirect_uri"), err)
	}
	return back.Path + "?" + url.Values{"code": {code}, "state": {query.Get("state")}}.Encode()
}

// token trades a code for an access token, as Google's token endpoint does, refusing a wrong secret, return address or verifier.
func (g *Google) token(w http.ResponseWriter, r *http.Request) {
	g.lock.Lock()
	defer g.lock.Unlock()
	begun, known := g.begun[r.PostFormValue("code")]
	if g.Refuses || !known || r.PostFormValue("client_id") != googleClient || r.PostFormValue("client_secret") != googleSecret ||
		r.PostFormValue("redirect_uri") != begun.Get("redirect_uri") || r.PostFormValue("grant_type") != "authorization_code" ||
		auth.ChallengeOf(r.PostFormValue("code_verifier")) != begun.Get("code_challenge") {
		http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
		return
	}
	delete(g.begun, r.PostFormValue("code"))
	token := "google-token-" + strconv.Itoa(len(g.tokens))
	g.tokens[token] = true
	_ = json.NewEncoder(w).Encode(map[string]string{"access_token": token, "token_type": "Bearer"})
}

// userInfo answers who an access token belongs to: Email, and whether Google verified it.
func (g *Google) userInfo(w http.ResponseWriter, r *http.Request) {
	g.lock.Lock()
	defer g.lock.Unlock()
	if !g.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] {
		http.Error(w, "", http.StatusUnauthorized)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"sub": "1", "email": g.Email, "email_verified": g.Verified})
}
