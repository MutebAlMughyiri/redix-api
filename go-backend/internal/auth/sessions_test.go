// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth_test

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

const (
	manager = "manager@example.test"
	phone   = "phone"
)

// api is the API through testapi, on a fresh database holding "مدير المشروع", who reads manager.
type api struct {
	*testapi.API
	t         *testing.T
	managerID uuid.UUID
}

func newAPI(t *testing.T) api {
	t.Helper()
	return holding(t, testapi.New(t))
}

func holding(t *testing.T, a *testapi.API) api {
	t.Helper()
	return api{API: a, t: t, managerID: a.Reader("مدير المشروع", manager)}
}

func (a api) post(path, body, bearer string) (int, map[string]any) {
	a.t.Helper()
	code, answer := a.Ask("POST", path, body, bearer)
	object, _ := answer.(map[string]any)
	return code, object
}

// session is a session the manager opens, with its new device.
func (a api) session() map[string]any {
	a.t.Helper()
	return a.SignIn(manager).(map[string]any)
}

// AC-01.1, FR-01, redix-api #190 R1: a code sent to the email opens a session, and History says who signed in with it.
func TestAC01_1_R190_R1_TheEmailedCodeOpensASessionAndRecordsIt(t *testing.T) {
	a := newAPI(t)
	a.Exec("UPDATE users SET mobile = '0500000001'")
	a.Code(manager, phone)
	body := `{"login":"` + manager + `","install":"` + phone + `","code":"` + a.codeOf(manager) + `"}`
	code, answer := a.post("/auth/email-code/finish", body, "")
	if code != 200 || answer["userId"] != a.managerID.String() || answer["displayName"] != "مدير المشروع" || answer["email"] != manager ||
		answer["mobile"] != "0500000001" || answer["defaultProjectId"] != "" || answer["accessTokenExpiresAt"] != "2026-11-16T10:15:00Z" ||
		len(answer["refreshToken"].(string)) != 43 || answer["usesBiometrics"] != false {
		t.Errorf("%d %v", code, answer)
	}
	if permissions, ok := answer["permissions"].([]any); !ok || len(permissions) != 0 {
		t.Errorf("permissions %v", answer["permissions"])
	}
	if got := a.Count("SELECT count(*) FROM history WHERE action = 'SignIn' AND user_id = ?", a.managerID); got != 1 {
		t.Errorf("history lines: %d", got)
	}
	if got := a.Count("SELECT count(*) FROM devices WHERE user_id = ? AND install = ?", a.managerID, phone); got != 1 {
		t.Errorf("devices: %d", got)
	}
	for _, refused := range []string{`{"login":1}`, strings.Replace(body, `"`+phone+`"`, `"`+strings.Repeat("a", 65)+`"`, 1)} {
		if code, _ := a.post("/auth/email-code/finish", refused, ""); code != 400 {
			t.Errorf("%.60s: %d", refused, code)
		}
	}
}

// redix-api #190 R2, R16, Q6: a mobile stored for a person finds their account, its code goes to their email, and it is as they typed it or their
// email in any case; a mobile nobody stored opens nothing, whatever is typed.
func TestR190_R16_AMobileSignsInOnlyOnceItIsStoredAndItsCodeGoesToTheEmail(t *testing.T) {
	a := newAPI(t)
	a.asks("0500000001", phone)
	for code := range 5 {
		a.wants("a mobile nobody stored", a.tries("0500000001", strings.Repeat(string(rune('0'+code)), 4)), "400 codeWrong")
	}
	a.Exec("UPDATE users SET mobile = '0500000001'")
	a.asks("0500000001", phone)
	a.wants("a mobile stored", a.tries("0500000001", a.codeOf(manager)), "200")
	a.asks("0500000001", phone)
	a.wants("the email the code went to", a.tries(strings.ToUpper(manager), a.codeOf(manager)), "200")
	if got := a.Count("SELECT count(*) FROM users"); got != 1 {
		t.Errorf("%d accounts", got)
	}
}

// redix-api #190 R6, R16: a mobile nobody holds opens nothing, however right the code: no account is made of a
// mobile.
func TestR190_R16_NoAccountIsMadeOfAMobile(t *testing.T) {
	a := newAPI(t)
	a.asks("0500000002", phone)
	var id string
	if err := a.Database.Read.QueryRow("SELECT id FROM email_codes").Scan(&id); err != nil {
		t.Fatal(err)
	}
	// The code no mail carried, made 0000: what is kept of a code is the hash of its row's id and it.
	a.Exec("UPDATE email_codes SET code_hash = ?", fmt.Sprintf("%X", sha256.Sum256([]byte(id+"0000"))))
	a.wants("the right code", a.tries("0500000002", "0000"), "400 codeWrong")
	if got := a.Count("SELECT count(*) FROM users"); got != 1 {
		t.Errorf("%d accounts", got)
	}
}

// redix-api #190 R19, D12, D13: a code to an email no account holds makes the account when the code is typed, never when it is asked for: called by
// its email, in no project, recorded as made by its own; the next code signs in to the same one.
func TestR190_R19_AnEmailNoAccountHoldsBecomesOneWhenItsCodeIsTyped(t *testing.T) {
	a := newAPI(t)
	a.Code("New@example.test", phone)
	if got := a.Count("SELECT count(*) FROM users"); got != 1 {
		t.Fatalf("%d accounts before the code was typed", got)
	}
	code, answer := a.AskEachCallFailing("POST", "/auth/email-code/finish", `{"login":"New@example.test","install":"phone","code":"`+a.codeOf("New@example.test")+`"}`, "")
	if code != 200 || testapi.Field(answer, "displayName") != "New@example.test" || testapi.Field(answer, "mobile") != "" {
		t.Fatalf("%d %v", code, answer)
	}
	token := testapi.Field(answer, "accessToken").(string)
	if code, projects := a.Ask("GET", "/projects", "", token); code != 200 || len(projects.([]any)) != 0 {
		t.Errorf("their projects: %d %v", code, projects)
	}
	if again := a.SignIn("new@EXAMPLE.test"); testapi.Field(again, "userId") != testapi.Field(answer, "userId") {
		t.Errorf("signed in again: %v", again)
	}
	if got := a.Count("SELECT count(*) FROM history WHERE action = 'Create' AND table_name = 'Users' AND user_id = record_id"); got != 1 {
		t.Errorf("%d Create lines", got)
	}
}

// NFR-09: a refresh token renews once and lasts 12 hours unused.
func TestNFR09_ARefreshTokenRenewsOnceAndLastsTwelveHoursUnused(t *testing.T) {
	a := newAPI(t)
	first := a.session()["refreshToken"].(string)
	code, renewed := a.post("/auth/refresh", `{"refreshToken":"`+first+`"}`, "")
	if code != 200 || renewed["refreshToken"] == first {
		t.Fatalf("renewal: %d %v", code, renewed)
	}
	if code, answer := a.post("/auth/refresh", `{"refreshToken":"`+first+`"}`, ""); code != 401 || answer["code"] != "sessionExpired" {
		t.Errorf("the replaced token: %d %v", code, answer)
	}
	if code, _ := a.AskEachCallFailing("POST", "/auth/refresh", `{"refreshToken":"`+renewed["refreshToken"].(string)+`"}`, ""); code != 200 {
		t.Errorf("another renewal: %d", code)
	}
	last := a.session()["refreshToken"].(string)
	a.Clock.Advance(12 * time.Hour)
	if code, answer := a.post("/auth/refresh", `{"refreshToken":"`+last+`"}`, ""); code != 401 || answer["code"] != "sessionExpired" {
		t.Errorf("after 12 hours: %d %v", code, answer)
	}
	if code, _ := a.post("/auth/refresh", `{"refreshToken":1}`, ""); code != 400 {
		t.Errorf("a token that is no text: %d", code)
	}
}

// UC-011, AC-11.1, redix-api #190 R8: a phone that uses biometrics stays signed in past 12 hours, and a session that had ended, which its
// fingerprint or face opens again, is recorded as a sign-in by it, while a renewal of one still open is not.
func TestUC011_R190_R8_APhoneThatUsesBiometricsStaysSignedInAndHistorySaysSo(t *testing.T) {
	a := newAPI(t)
	code, answer := a.AskEachCallFailing("POST", "/auth/biometrics", `{"on":true}`, a.session()["accessToken"].(string))
	if code != 200 || testapi.Field(answer, "usesBiometrics") != true {
		t.Fatalf("%d %v", code, answer)
	}
	lines := func() int {
		return a.Count("SELECT count(*) FROM history WHERE action = 'SignInByFingerprint' AND user_id = ?", a.managerID)
	}
	a.Clock.Advance(11 * time.Hour)
	_, answer = a.Ask("POST", "/auth/refresh", `{"refreshToken":"`+testapi.Field(answer, "refreshToken").(string)+`"}`, "")
	if lines() != 0 {
		t.Error("a renewal of an open session was recorded as a sign-in")
	}
	a.Clock.Advance(13 * time.Hour)
	code, answer = a.AskEachCallFailing("POST", "/auth/refresh", `{"refreshToken":"`+testapi.Field(answer, "refreshToken").(string)+`"}`, "")
	if code != 200 || lines() != 1 {
		t.Errorf("after 13 hours: %d %v, %d lines", code, answer, lines())
	}
	code, answer = a.post("/auth/biometrics", `{"on":false}`, testapi.Field(answer, "accessToken").(string))
	if code != 200 {
		t.Fatalf("off: %d", code)
	}
	if code, _ := a.post("/auth/biometrics", `{"on":1}`, testapi.Field(answer, "accessToken").(string)); code != 400 {
		t.Errorf("a switch that is neither: %d", code)
	}
	a.Clock.Advance(12 * time.Hour)
	if code, _ := a.Ask("POST", "/auth/refresh", `{"refreshToken":"`+testapi.Field(answer, "refreshToken").(string)+`"}`, ""); code != 401 {
		t.Errorf("12 hours after turning it off: %d", code)
	}
}

// UC-062: signing out ends this session only.
func TestUC062_SigningOutEndsThisSessionOnly(t *testing.T) {
	a := newAPI(t)
	other := a.session()["accessToken"].(string)
	this := a.session()["accessToken"].(string)
	if code, _ := a.AskEachCallFailing("POST", "/auth/sign-out", ``, this); code != 204 {
		t.Fatalf("sign-out: %d", code)
	}
	if code, _ := a.post("/auth/biometrics", `{"on":false}`, this); code != 401 {
		t.Errorf("the signed-out session: %d", code)
	}
	if code, _ := a.post("/auth/biometrics", `{"on":false}`, other); code != 200 {
		t.Errorf("the other session: %d", code)
	}
}
