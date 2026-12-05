// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
)

// rationed is the API whose rations are one's defaults, changed by change.
func rationed(t *testing.T, change func(rations *environment.Rations)) api {
	t.Helper()
	rations := environment.RationsDefaults
	rations.CodesPerCaller = 100000
	change(&rations)
	return holding(t, testapi.Rationed(t, rations))
}

// asks is the status and code answered when login asks for a code on install, one "status code" each.
func (a api) asks(login, install string) string {
	a.t.Helper()
	status, answer := a.Code(login, install)
	if status == 202 {
		return "202"
	}
	return fmt.Sprintf("%d %v", status, testapi.Field(answer, "code"))
}

// wants reports got unless it is want, named what.
func (a api) wants(what, got, want string) {
	a.t.Helper()
	if got != want {
		a.t.Errorf("%s: %s, want %s", what, got, want)
	}
}

// codeOf is the code of the latest email sent to address.
func (a api) codeOf(address string) string {
	a.t.Helper()
	code := a.Emails.LastCodeTo(address)
	if code == "" {
		a.t.Fatalf("no code was emailed to %s", address)
	}
	return code
}

// tries is the status and code answered when code is typed for login on install.
func (a api) tries(login, code string) string {
	a.t.Helper()
	status, answer := a.Finish(login, phone, code)
	if status == 200 {
		return "200"
	}
	return fmt.Sprintf("%d %v", status, testapi.Field(answer, "code"))
}

// other is a code that is not code.
func other(code string) string {
	number, _ := strconv.Atoi(code)
	return fmt.Sprintf("%04d", (number+1)%10000)
}

// redix-api #190 R5, R6, R18: a code of 4 digits is mailed to any email, in the asker's language, and works once.
func TestR190_R6_R18_ACodeOfFourDigitsWorksOnce(t *testing.T) {
	a := newAPI(t)
	if code, _ := a.AskEachCallFailing("POST", "/auth/email-code", `{"login":" `+manager+` ","install":"phone"}`, ""); code != 202 {
		t.Fatalf("ask: %d", code)
	}
	if got := a.Emails.Count(); got != 1 {
		t.Errorf("%d emails", got)
	}
	code := a.codeOf(manager)
	if len(code) != 4 {
		t.Errorf("the code %q", code)
	}
	a.wants("the code", a.tries(manager, " "+code+" "), "200")
	a.wants("the code again", a.tries(manager, code), "400 codeWrong")
}

// redix-api #190 R6: asking for a code answers the same whoever the login names, so it never says whether an account holds it; an email no account
// holds gets its code, and a mobile none holds gets nothing.
func TestR190_R6_AskingNeverSaysWhetherAnAccountHoldsTheLogin(t *testing.T) {
	a := newAPI(t)
	a.Exec("UPDATE users SET mobile = '0500000001'")
	for login, emails := range map[string]int{manager: 1, "new@example.test": 1, "0500000001": 1, "0500000002": 0} {
		before := a.Emails.Count()
		a.wants(login, a.asks(login, phone), "202")
		if got := a.Emails.Count() - before; got != emails {
			t.Errorf("%s: %d emails, want %d", login, got, emails)
		}
	}
}

// redix-api #190 R2, R16, D3: one field takes an email or a mobile; anything else is refused before anything is made, as is an install with no name
// or too long a one.
func TestR190_R16_OnlyAnEmailOrAMobileAsksForACode(t *testing.T) {
	a := newAPI(t)
	for _, login := range []string{"", "   ", "manager", "manager@", "050 000", "+", strings.Repeat("a", 250) + "@example.test"} {
		a.wants(login, a.asks(login, phone), "400 invalidLogin")
	}
	for _, install := range []string{"", strings.Repeat("a", 65)} {
		a.wants("the install "+install, a.asks(manager, install), "400 badRequest")
	}
	for _, body := range []string{`{"login":1}`, `{"install":"phone"}`} {
		if code, _ := a.Ask("POST", "/auth/email-code", body, ""); code != 400 {
			t.Errorf("%s: %d", body, code)
		}
	}
	if got := a.Emails.Count(); got != 0 {
		t.Errorf("%d emails", got)
	}
}

// redix-api #190 R6, B6: a code has 5 tries, right or wrong, and 15 minutes.
func TestR190_R6_B6_ACodeHasFiveTriesAndFifteenMinutes(t *testing.T) {
	a := newAPI(t)
	a.asks(manager, phone)
	for range 5 {
		a.wants("a wrong code", a.tries(manager, other(a.codeOf(manager))), "400 codeWrong")
	}
	a.wants("the right one after five tries", a.tries(manager, a.codeOf(manager)), "400 codeWrong")
	a.asks(manager, phone)
	a.Clock.Advance(15*time.Minute - time.Second)
	a.wants("a second before 15 minutes", a.tries(manager, a.codeOf(manager)), "200")
	a.asks(manager, phone)
	a.Clock.Advance(15 * time.Minute)
	a.wants("after 15 minutes", a.tries(manager, a.codeOf(manager)), "400 codeWrong")
	a.wants("an email that asked for none", a.tries("new@example.test", "0000"), "400 codeWrong")
}

// redix-api #190 B1: the next code waits a minute after one: asking sooner answers the same and mails nothing; after it a new code is mailed, and
// ends the one before.
func TestR190_B1_OneLiveCodeAndAMinuteBetweenTwo(t *testing.T) {
	a := rationed(t, func(*environment.Rations) {})
	a.asks(manager, phone)
	first := a.codeOf(manager)
	a.Clock.Advance(time.Minute - time.Second)
	a.wants("within the minute", a.asks(manager, phone), "202")
	if got := a.Emails.Count(); got != 1 {
		t.Errorf("%d emails within the minute", got)
	}
	a.wants("the first code still works", a.tries(manager, other(first)), "400 codeWrong")
	a.Clock.Advance(time.Second)
	a.wants("after the minute", a.asks(manager, phone), "202")
	if got := a.Emails.Count(); got != 2 {
		t.Errorf("%d emails after the minute", got)
	}
	if second := a.codeOf(manager); second != first {
		a.wants("the first code after the second", a.tries(manager, first), "400 codeWrong")
	}
	a.wants("the second", a.tries(manager, a.codeOf(manager)), "200")
}

// redix-api #190 B2: one email gets 5 codes an hour and 10 a day, its mobile's among them.
func TestR190_B2_AnEmailGetsFiveCodesAnHourAndTenADay(t *testing.T) {
	a := rationed(t, func(rations *environment.Rations) { rations.CodesWait = 0 })
	a.Exec("UPDATE users SET mobile = '0500000001'")
	for at := range 5 {
		a.wants(fmt.Sprint("code ", at+1), a.asks([]string{manager, "0500000001", strings.ToUpper(manager)}[at%3], phone), "202")
	}
	a.wants("a sixth in the hour", a.asks("0500000001", phone), "429 tooManyCodes")
	a.Clock.Advance(time.Hour)
	for range 5 {
		a.wants("the next hour", a.asks(manager, phone), "202")
	}
	a.Clock.Advance(2 * time.Hour)
	a.wants("an eleventh in the day", a.asks(manager, phone), "429 tooManyCodes")
	a.Clock.Advance(22 * time.Hour)
	a.wants("the next day", a.asks(manager, phone), "202")
}

// redix-api #190 B3: one caller asks for 5 codes an hour, whatever they ask with.
func TestR190_B3_ACallerAsksForFiveCodesAnHour(t *testing.T) {
	a := rationed(t, func(rations *environment.Rations) {
		rations.CodesPerCaller = environment.RationsDefaults.CodesPerCaller
	})
	for at := range 5 {
		a.wants(fmt.Sprint("ask ", at+1), a.asks(fmt.Sprintf("n%d@example.test", at), fmt.Sprint("phone ", at)), "202")
	}
	a.wants("a sixth", a.asks(manager, "another phone"), "429 tooManyCodes")
	a.Clock.Advance(time.Hour)
	a.wants("the next hour", a.asks(manager, "another phone"), "202")
}

// redix-api #190 B4: codes to emails no account holds take at most their part of the day's, so whoever has an account still gets theirs; a mobile
// none holds takes none of it.
func TestR190_B4_NewcomersTakeOnlyTheirPartOfTheDaysEmails(t *testing.T) {
	a := rationed(t, func(rations *environment.Rations) { rations.NewcomerEmailsADay = 2 })
	a.wants("a mobile none holds", a.asks("0500000002", phone), "202")
	for at := range 2 {
		a.wants("a newcomer", a.asks(fmt.Sprintf("n%d@example.test", at), phone), "202")
	}
	a.wants("a third newcomer", a.asks("n3@example.test", phone), "429 codesPaused")
	a.wants("an account's", a.asks(manager, phone), "202")
	a.Clock.Advance(14 * time.Hour)
	a.wants("after midnight UTC", a.asks("n3@example.test", phone), "202")
}

// redix-api #190 B5, D8: past the day's emails no code is made until midnight UTC, and every email counts.
func TestR190_B5_PastTheDaysEmailsNoneLeavesUntilMidnight(t *testing.T) {
	a := rationed(t, func(rations *environment.Rations) { rations.EmailsADay = 2 })
	token := a.Token(a.managerID)
	if code, _ := a.Ask("POST", "/me/email", `{"email":"moved@example.test"}`, token); code != 202 {
		t.Fatalf("a new email's code: %d", code)
	}
	a.wants("the second email", a.asks("n1@example.test", phone), "202")
	a.wants("a third", a.asks(manager, phone), "429 codesPaused")
	if code, answer := a.Ask("POST", "/me/email", `{"email":"again@example.test"}`, token); code != 429 || testapi.Field(answer, "code") != "codesPaused" {
		t.Errorf("a third to confirm an email: %d %v", code, answer)
	}
	if got := a.Emails.Count(); got != 2 {
		t.Errorf("%d emails left", got)
	}
	a.Clock.Advance(14 * time.Hour)
	a.wants("after midnight UTC", a.asks(manager, phone), "202")
}

// redix-api #190 B7, D14: a device asks with 5 different emails or mobiles within an hour, an account's or not; with a 6th it is blocked for an hour,
// whatever it asks, and another device is not.
func TestR190_B7_ADeviceThatAsksWithSixLoginsIsBlockedForAnHour(t *testing.T) {
	a := rationed(t, func(rations *environment.Rations) { rations.CodesWait = 0 })
	for _, login := range []string{manager, "0500000002", "n1@example.test", "n2@example.test", "n3@example.test", strings.ToUpper(manager)} {
		a.wants(login, a.asks(login, phone), "202")
	}
	body := `{"login":"n4@example.test","install":"` + phone + `"}`
	if code, answer := a.AskEachCallFailing("POST", "/auth/email-code", body, ""); code != 429 || testapi.Field(answer, "code") != "deviceBlocked" {
		t.Errorf("a sixth login: %d %v", code, answer)
	}
	a.wants("the blocked device, whatever it asks", a.asks(manager, phone), "429 deviceBlocked")
	a.wants("another device", a.asks("n4@example.test", "another phone"), "202")
	a.Clock.Advance(time.Hour - time.Second)
	a.wants("a second before the hour", a.asks(manager, phone), "429 deviceBlocked")
	a.Clock.Advance(time.Second)
	a.wants("after the hour", a.asks(manager, phone), "202")
	for at := range 6 {
		a.asks(fmt.Sprintf("m%d@example.test", at), phone)
	}
	a.wants("blocked again", a.asks(manager, phone), "429 deviceBlocked")
}

// Findings row 426: an emailed code signs in once, and confirms an email once, even when requests carry it at the same moment.
func TestRow426_AnEmailedCodeServesOnceEvenWhenRequestsCarryItAtOnce(t *testing.T) {
	a := newAPI(t)
	a.asks(manager, phone)
	if got := a.AtOnce(5, "POST", "/auth/email-code/finish", `{"login":"`+manager+`","install":"phone","code":"`+a.codeOf(manager)+`"}`, "", 200); got != 1 {
		t.Errorf("sign-ins: %d", got)
	}
	token := a.Token(a.managerID)
	a.Ask("POST", "/me/email", `{"email":"moved@example.test"}`, token)
	body := `{"email":"moved@example.test","code":"` + a.codeOf("moved@example.test") + `"}`
	if got := a.AtOnce(5, "POST", "/me/email/confirm", body, token, 204); got != 1 {
		t.Errorf("confirmations: %d", got)
	}
}

// A code that could not be mailed is logged and nothing more, its answer already out: the asker asks for another.
func TestR127_ACodeThatCouldNotBeMailedIsAnsweredAsAnyOther(t *testing.T) {
	a := newAPI(t)
	a.Exec("DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key = 'email.signInBody')")
	a.wants("the ask", a.asks(manager, phone), "202")
	if got := a.Emails.Count(); got != 0 {
		t.Errorf("%d emails", got)
	}
}

// AC-56.1, UC-010: a new email is the person's once its code is typed, and is how they sign in from then on; whoever went by their email goes by the
// new one (redix-api #190 D12).
func TestAC56_1_ANewEmailIsTheUsersOnceItsCodeIsTyped(t *testing.T) {
	a := newAPI(t)
	a.Exec("UPDATE users SET display_name = ?", manager)
	token := a.Token(a.managerID)
	if code, _ := a.AskEachCallFailing("POST", "/me/email", `{"email":" new@example.test "}`, token); code != 202 {
		t.Fatalf("ask: %d", code)
	}
	if got := a.Count("SELECT count(*) FROM users WHERE email = 'new@example.test'"); got != 0 {
		t.Error("the email changed before its code was typed")
	}
	code := a.codeOf("new@example.test")
	if status, answer := a.Ask("POST", "/me/email/confirm", `{"email":"new@example.test","code":"`+other(code)+`"}`, token); status != 400 ||
		testapi.Field(answer, "code") != "codeWrong" {
		t.Errorf("a wrong code: %d %v", status, answer)
	}
	if status, answer := a.Ask("POST", "/me/email/confirm", `{"email":" new@example.test ","code":"`+code+`"}`, token); status != 204 {
		t.Fatalf("confirm: %d %v", status, answer)
	}
	if session := a.SignIn("new@example.test"); testapi.Field(session, "email") != "new@example.test" || testapi.Field(session, "displayName") != "new@example.test" ||
		testapi.Field(session, "userId") != a.managerID.String() {
		t.Errorf("%v", session)
	}
}

// Findings row 440: a new email signs its person out of every other device, since the email is the key to the account; the device that typed its
// code stays signed in.
func TestRow440_ANewEmailSignsItsPersonOutOfEveryOtherDevice(t *testing.T) {
	a := newAPI(t)
	token, other := a.Token(a.managerID), a.Token(a.managerID)
	if code, _ := a.Ask("POST", "/me/email", `{"email":"new@example.test"}`, token); code != 202 {
		t.Fatalf("ask: %d", code)
	}
	if status, answer := a.Ask("POST", "/me/email/confirm", `{"email":"new@example.test","code":"`+a.codeOf("new@example.test")+`"}`, token); status != 204 {
		t.Fatalf("confirm: %d %v", status, answer)
	}
	if code, _ := a.Ask("GET", "/projects", ``, token); code != 200 {
		t.Errorf("the device that changed it: %d", code)
	}
	if code, _ := a.Ask("GET", "/projects", ``, other); code != 401 {
		t.Errorf("another device: %d", code)
	}
}

// AC-56.1: an email that is not one, an empty one included, or that another account holds is refused, when its code is asked for and, taken
// meanwhile, when it is typed.
func TestAC56_1_AnEmailThatIsNotOneOrIsTakenIsRefused(t *testing.T) {
	a := newAPI(t)
	token := a.Token(a.managerID)
	a.Reader("Other", "taken@example.test")
	for email, want := range map[string]string{"not an email": "400 emailInvalid", "": "400 emailInvalid", "TAKEN@example.test": "409 emailTaken"} {
		status, answer := a.Ask("POST", "/me/email", `{"email":"`+email+`"}`, token)
		a.wants(email, fmt.Sprintf("%d %v", status, testapi.Field(answer, "code")), want)
	}
	a.Ask("POST", "/me/email", `{"email":"new@example.test"}`, token)
	code := a.codeOf("new@example.test")
	a.Reader("Another", "new@example.test")
	status, answer := a.Ask("POST", "/me/email/confirm", `{"email":"new@example.test","code":"`+code+`"}`, token)
	a.wants("taken meanwhile", fmt.Sprintf("%d %v", status, testapi.Field(answer, "code")), "409 emailTaken")
	for _, path := range []string{"/me/email", "/me/email/confirm"} {
		if status, _ := a.Ask("POST", path, `{"email":1}`, token); status != 400 {
			t.Errorf("%s: %d", path, status)
		}
	}
}

// redix-api #190 R6: a code lives on a moment only: what is kept of it is its hash, and codes older than a day go as the next is made.
func TestR190_R6_OnlyACodesHashIsKeptAndADaysCodesGo(t *testing.T) {
	a := newAPI(t)
	a.asks(manager, phone)
	var hash string
	if err := a.Database.Read.QueryRow("SELECT code_hash FROM email_codes").Scan(&hash); err != nil || len(hash) != 64 || strings.Contains(hash, a.codeOf(manager)+" ") {
		t.Errorf("kept %q (%v)", hash, err)
	}
	a.Clock.Advance(24*time.Hour + time.Second)
	a.asks("n1@example.test", phone)
	if got := a.Count("SELECT count(*) FROM email_codes"); got != 1 {
		t.Errorf("%d codes kept", got)
	}
}

// redix-api #190 R1, R3, R13: no password, reset or change-password route answers, and Google's answers no one the instance did not set it up for.
func TestR190_R1_R3_NoOtherSignInRouteAnswers(t *testing.T) {
	a := newAPI(t)
	for _, path := range []string{"/auth/sign-in", "/auth/forgot-password", "/auth/reset-with-code", "/auth/change-password", "/auth/google/start"} {
		if code, _ := a.Ask("POST", path, `{}`, ""); !slices.Contains([]int{404, 405}, code) {
			t.Errorf("%s answers %d", path, code)
		}
	}
}
