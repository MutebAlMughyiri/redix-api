// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth_test

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// The verifier the app keeps while Google's page is open, and the one a stranger holding the code would have to guess.
const (
	verifier      = "the-app-keeps-this-verifier-and-shows-it-only-at-the-end-0123"
	wrongVerifier = "a-stranger-who-caught-the-link-does-not-hold-the-verifier-0123"
)

// refreshTo is the address a page's meta refresh sends the browser on to.
var refreshTo = regexp.MustCompile(`http-equiv="refresh" content="0;url=([^"]*)"`)

// googled is the API set up for Google, the fake Google standing in for it, holding "Manager", whose email is manager@redix.example.
func googled(t *testing.T) (api, *testapi.Google) {
	t.Helper()
	google := testapi.NewGoogle(t, "Manager@Redix.Example")
	a := api{API: testapi.WithGoogle(t, google), t: t}
	a.Exec(`INSERT INTO users (id, username, display_name, mobile, password_hash, must_change_password, failed_sign_ins, locked_until, created_at, email)
		VALUES ('0193a1b2-0000-7000-8000-000000000001', 'Manager', 'مدير المشروع', '', ?, 0, 0, '1900-01-01T00:00:00.0000000Z', '2026-11-01T10:00:00.0000000Z', 'manager@redix.example')`,
		credentials.Hash(password))
	return a, google
}

// throughGoogle is the app's sign-in on the phone's browser, begun with verifier's challenge: the app's own link REDIX's return page sends the
// browser on to, read from its address.
func (a api) throughGoogle(google *testapi.Google) url.Values {
	a.t.Helper()
	phone := a.PhoneBrowser()
	started := phone.Send("GET", "/auth/google/start?"+url.Values{"app": {"com.techdetails.redix.qa"}, "challenge": {auth.ChallengeOf(verifier)},
		"language": {"ar"}}.Encode(), nil)
	if started.Code != 303 {
		a.t.Fatalf("start: %d %s", started.Code, started.Body)
	}
	back := phone.Send("GET", google.Choose(a.t, started.Header().Get("Location")), nil)
	found := refreshTo.FindStringSubmatch(back.Body.String())
	if back.Code != 200 || found == nil {
		a.t.Fatalf("return page: %d %s", back.Code, back.Body)
	}
	link, err := url.Parse(html.UnescapeString(found[1]))
	if err != nil || link.Scheme != "com.techdetails.redix.qa" || link.Path != "/google-signed-in" ||
		!strings.Contains(back.Body.String(), `href="`+found[1]+`"`) {
		a.t.Fatalf("the app's link %q: %v", found[1], err)
	}
	return link.Query()
}

// finish is the app's last step: the code its link brought, with the verifier it shows.
func (a api) finish(link url.Values, shown string) (int, map[string]any) {
	return a.post("/auth/google/finish", `{"userId":"`+link.Get("user")+`","code":"`+link.Get("code")+`","verifier":"`+shown+`"}`, "")
}

// redix-api #188 R1, R2, R3: the app opens Google's page in the phone's browser; the account holding the email Google proved, in any case of its
// letters, signs in as a password would, writing SignIn.
func TestR188_R1_AGoogleAccountSignsInTheAccountHoldingItsEmail(t *testing.T) {
	a, google := googled(t)
	link := a.throughGoogle(google)
	code, answer := a.finish(link, verifier)
	if code != 200 || answer["username"] != "Manager" || answer["email"] != "manager@redix.example" || len(answer["refreshToken"].(string)) != 43 {
		t.Fatalf("%d %v", code, answer)
	}
	if got := a.Count("SELECT count(*) FROM history WHERE action = 'SignIn'"); got != 1 {
		t.Errorf("SignIn lines: %d", got)
	}
}

// redix-api #188 R8: the code REDIX hands the app opens a session once, within 2 minutes, and only with the verifier the app began with: a code
// another app caught from the link opens nothing.
func TestR188_R8_TheHandOffCodeOpensOnceAndOnlyForTheAppThatBegan(t *testing.T) {
	a, google := googled(t)
	link := a.throughGoogle(google)
	if code, answer := a.finish(link, wrongVerifier); code != 401 || answer["code"] != "googleFailed" {
		t.Errorf("another app's verifier: %d %v", code, answer)
	}
	if code, answer := a.finish(link, verifier); code != 200 {
		t.Errorf("the app's own: %d %v", code, answer)
	}
	if code, answer := a.finish(link, verifier); code != 401 || answer["code"] != "googleFailed" {
		t.Errorf("a second time: %d %v", code, answer)
	}
	late := a.throughGoogle(google)
	a.Clock.Advance(2*time.Minute + time.Second)
	if code, answer := a.finish(late, verifier); code != 401 || answer["code"] != "googleFailed" {
		t.Errorf("after 2 minutes: %d %v", code, answer)
	}
}

// Findings row 426: requests that carry the same hand-off code at the same moment open one session between them, never one each.
func TestRow426_AHandOffCodeOpensOnceEvenWhenRequestsCarryItAtOnce(t *testing.T) {
	a, google := googled(t)
	link := a.throughGoogle(google)
	body := `{"userId":"` + link.Get("user") + `","code":"` + link.Get("code") + `","verifier":"` + verifier + `"}`
	if got := a.AtOnce(5, "POST", "/auth/google/finish", body, "", 200); got != 1 {
		t.Errorf("sessions opened: %d", got)
	}
	if got := a.Count("SELECT count(*) FROM devices"); got != 1 {
		t.Errorf("devices: %d", got)
	}
}

// redix-api #188 R4: an email Google proved that no account holds sends the app googleNoAccount and makes no account; an email Google left
// unverified opens nothing.
func TestR188_R4_NoAccountHoldsTheEmailOrGoogleHasNotVerifiedIt(t *testing.T) {
	a, google := googled(t)
	google.Email = "stranger@redix.example"
	if link := a.throughGoogle(google); link.Get("refusal") != "googleNoAccount" || link.Has("code") {
		t.Errorf("no account: %v", link)
	}
	if got := a.Count("SELECT count(*) FROM users"); got != 1 {
		t.Errorf("users: %d", got)
	}
	google.Email, google.Verified = "manager@redix.example", false
	if link := a.throughGoogle(google); link.Get("refusal") != "googleFailed" || link.Has("code") {
		t.Errorf("not verified: %v", link)
	}
}

// redix-api #188 R5: REDIX trades Google's code itself, with its secret and its verifier, and only for the state it began with: a return whose
// state is not REDIX's, or a cancel on Google's page, opens nothing.
func TestR188_R5_TheServerAsksGoogleForTheEmailOnlyForItsOwnState(t *testing.T) {
	a, google := googled(t)
	phone := a.PhoneBrowser()
	started := phone.Send("GET", "/auth/google/start?"+url.Values{"app": {"com.techdetails.redix"}, "challenge": {auth.ChallengeOf(verifier)},
		"language": {"en"}}.Encode(), nil)
	returned, _ := url.Parse(google.Choose(t, started.Header().Get("Location")))
	forged := returned.Query()
	forged.Set("state", "someone-elses-state")
	if back := phone.Send("GET", returned.Path+"?"+forged.Encode(), nil).Body.String(); !strings.Contains(back, "com.techdetails.redix:/google-signed-in?refusal=googleFailed") ||
		!strings.Contains(back, "Signing in with Google did not finish. Try again.") {
		t.Errorf("forged state: %s", back)
	}
	phone.Send("GET", "/auth/google/start?"+url.Values{"app": {"com.techdetails.redix"}, "challenge": {auth.ChallengeOf(verifier)}, "language": {"en"}}.Encode(), nil)
	if back := phone.Send("GET", "/auth/google/callback?error=access_denied", nil).Body.String(); !strings.Contains(back, "refusal=googleFailed") {
		t.Errorf("cancelled: %s", back)
	}
}

// redix-api #188 R5: Google refusing to trade its code, as it refuses a client whose secret changed, opens nothing.
func TestR188_R5_GoogleRefusingTheTradeOpensNothing(t *testing.T) {
	a, google := googled(t)
	google.Refuses = true
	if link := a.throughGoogle(google); link.Get("refusal") != "googleFailed" || link.Has("code") {
		t.Errorf("%v", link)
	}
}

// redix-api #188 D9: Google's return to a browser that began no sign-in, its cookie lost, has no app to go back to: the page says it did not
// finish, with no button.
func TestR188_D9_AReturnNoSignInBeganHasNowhereToGo(t *testing.T) {
	a, _ := googled(t)
	back := a.PhoneBrowser().Send("GET", "/auth/google/callback?code=some-code&state=some-state", nil)
	if body := back.Body.String(); back.Code != 200 || !strings.Contains(body, "تعذّر الدخول بحساب Google. حاول مرة أخرى.") || strings.Contains(body, "signIn.googleOpenApp") ||
		strings.Contains(body, "http-equiv") {
		t.Errorf("%d %s", back.Code, body)
	}
}

// redix-api #188: Google's return and the app's last step answer a failing database with 500, at every call, never a sign-in.
func TestR188_AFailingDatabaseAnswers500(t *testing.T) {
	a, google := googled(t)
	for n := int64(1); ; n++ {
		phone := a.PhoneBrowser()
		started := phone.Send("GET", "/auth/google/start?"+url.Values{"app": {"com.techdetails.redix"}, "challenge": {auth.ChallengeOf(verifier)}, "language": {"ar"}}.Encode(), nil)
		answered, failed := phone.SendFailing(n, "GET", google.Choose(t, started.Header().Get("Location")), nil)
		if !failed {
			break
		}
		if answered.Code != 500 {
			t.Errorf("the return with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	for n := int64(1); ; n++ {
		link := a.throughGoogle(google)
		answered, failed := a.SendFailing(n, "POST", "/auth/google/finish", `{"userId":"`+link.Get("user")+`","code":"`+link.Get("code")+`","verifier":"`+verifier+`"}`)
		if !failed {
			break
		}
		if answered.Code != 500 {
			t.Errorf("finishing with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

// redix-api #188 R6: a locked account stays locked when Google proves its email.
func TestR188_R6_ALockedAccountStaysLocked(t *testing.T) {
	a, google := googled(t)
	a.Exec("UPDATE users SET locked_until = '2026-11-16T10:10:00.0000000Z'")
	if code, answer := a.finish(a.throughGoogle(google), verifier); code != 401 || answer["code"] != "accountLocked" {
		t.Errorf("%d %v", code, answer)
	}
}

// redix-api #188 R7: only an instance set up for Google offers it: GET /config says so for the app's button, and the steps answer nothing
// elsewhere. An app that is not REDIX, or a challenge that is no S256 one, is refused.
func TestR188_R7_OnlyAnInstanceSetUpForGoogleOffersIt(t *testing.T) {
	plain := testapi.New(t)
	_, config := plain.Ask("GET", "/config", "", "")
	if fmt.Sprint(testapi.Field(config, "googleSignIn")) != "0" {
		t.Errorf("not set up: %v", config)
	}
	if code := plain.PhoneBrowser().Send("GET", "/auth/google/start?app=com.techdetails.redix&challenge="+auth.ChallengeOf(verifier)+"&language=ar", nil).Code; code != 404 {
		t.Errorf("start, not set up: %d", code)
	}
	a, _ := googled(t)
	if _, config := a.Ask("GET", "/config", "", ""); fmt.Sprint(testapi.Field(config, "googleSignIn")) != "1" {
		t.Errorf("set up: %v", config)
	}
	for _, query := range []string{"app=com.other.app&challenge=" + auth.ChallengeOf(verifier) + "&language=ar", "app=com.techdetails.redix&challenge=short&language=ar",
		"app=com.techdetails.redix&challenge=" + auth.ChallengeOf(verifier) + "&language=fr"} {
		if code := a.PhoneBrowser().Send("GET", "/auth/google/start?"+query, nil).Code; code != 400 {
			t.Errorf("%s: %d", query, code)
		}
	}
}
