// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web_test

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// signedIn is a browser in which name, who reads EmailOf, has signed in, and their id.
func signedIn(t *testing.T, api *testapi.API, name string) (*testapi.Browser, string) {
	t.Helper()
	id, _ := api.Person(name)
	browser := api.Browser()
	if answered := browser.SignIn(testapi.EmailOf(id)); answered.Code != http.StatusOK {
		t.Fatalf("sign-in: %d %s", answered.Code, answered.Body)
	}
	return browser, id.String()
}

func has(t *testing.T, body, want string) {
	t.Helper()
	if !strings.Contains(body, want) {
		t.Errorf("the answer lacks %q:\n%s", want, body)
	}
}

func lacks(t *testing.T, body, unwanted string) {
	t.Helper()
	if strings.Contains(body, unwanted) {
		t.Errorf("the answer has %q:\n%s", unwanted, body)
	}
}

func TestWeb_R1_TheRightCodeOpensTheShellWithItsMotion(t *testing.T) {
	api := testapi.New(t)
	browser, _ := signedIn(t, api, "User A")
	answered := browser.Send("GET", "/", nil)
	has(t, answered.Body.String(), `class="shell in"`)
	has(t, answered.Body.String(), "User A")
	browser2 := api.Browser()
	id, _ := api.Person("User B")
	signing := browser2.SignIn(testapi.EmailOf(id))
	if signing.Header().Get("HX-Retarget") != "[id='web.shell']" || signing.Header().Get("HX-Reswap") != "outerHTML" {
		t.Errorf("signing in answers the whole shell in place: %v", signing.Header())
	}
	has(t, signing.Body.String(), `class="shell in arriving"`)
	has(t, signing.Body.String(), `id="myAccount.signOut"`)
}

// redix-api #190 R1, R6, R14: the web asks for a code by email, which the next form takes, telling where it went, whoever the login names; a wrong
// code is refused in the form's own line, the code's form left as it stands; Back goes to the email, as it was typed.
func TestWeb_R190_R1_R6_R14_TheCodeSentToTheEmailSignsInOnTheWeb(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("User A")
	browser, email := api.Browser(), testapi.EmailOf(id)
	sent := browser.Send("POST", "/sign-in", url.Values{"login": {" " + email + " "}})
	if sent.Code != http.StatusOK {
		t.Fatalf("asking: %d %s", sent.Code, sent.Body)
	}
	for _, key := range []string{"signIn.codeForm", "signIn.back", "signIn.codeTitle", "signIn.codeSent", "signIn.codeLogin", "signIn.code", "signIn.message", "signIn.submit",
		"signIn.anotherCode"} {
		has(t, sent.Body.String(), `id="`+key+`"`)
	}
	has(t, sent.Body.String(), "أرسلنا الرمز إلى "+email+". يعمل مرة واحدة خلال 15 دقيقة.")
	code := api.Emails.LastCodeTo(email)
	wrong := "0000"
	if code == wrong {
		wrong = "0001"
	}
	refused := browser.Send("POST", "/sign-in/code", url.Values{"login": {email}, "code": {wrong}})
	if refused.Code != http.StatusUnprocessableEntity || refused.Header().Get("HX-Retarget") != "[id='signIn.message']" {
		t.Errorf("a wrong code: %d %v", refused.Code, refused.Header())
	}
	has(t, refused.Body.String(), `<p id="signIn.message" class="refusal" role="alert">الرمز غير صحيح أو انتهت صلاحيته.</p>`)
	has(t, browser.Send("POST", "/sign-in/back", url.Values{"login": {email}}).Body.String(), `value="`+email+`"`)
	inArabic := strings.NewReplacer("0", "٠", "1", "١", "2", "٢", "3", "٣", "4", "٤", "5", "٥", "6", "٦", "7", "٧", "8", "٨", "9", "٩").Replace(code)
	has(t, browser.Send("POST", "/sign-in/code", url.Values{"login": {email}, "code": {inArabic}}).Body.String(), `id="myAccount.signOut"`)
	if got := api.Count("SELECT count(DISTINCT install) FROM devices WHERE user_id = ? AND install = ?", id, browser.Cookie("redix_install")); got != 1 {
		t.Errorf("the device keeps the browser's install: %d", got)
	}
}

// redix-api #190 R16, Q6, B1: a mobile stored for an account signs in with the code sent to its email, the form saying so without naming it; another
// code waits for the last to be a minute old, which the form counts down.
func TestWeb_R190_R16_B1_AMobileSignsInAndAnotherCodeWaitsAMinute(t *testing.T) {
	api := testapi.Rationed(t, environment.RationsDefaults)
	id, _ := api.Person("User A")
	api.Exec("UPDATE users SET mobile = '0500000001'")
	browser := api.Browser()
	sent := browser.Send("POST", "/sign-in", url.Values{"login": {"٠٥٠٠٠٠٠٠٠١"}}).Body.String()
	has(t, sent, "أرسلنا الرمز إلى بريد الحساب صاحب هذا الرقم إن وُجد. يعمل مرة واحدة خلال 15 دقيقة.")
	has(t, sent, `data-again-in="أرسل رمزًا آخر بعد {0}"`)
	lacks(t, sent, testapi.EmailOf(id))
	browser.Send("POST", "/sign-in", url.Values{"login": {"0500000001"}})
	if got := api.Emails.Count(); got != 1 {
		t.Errorf("%d emails within the minute", got)
	}
	signed := browser.Send("POST", "/sign-in/code", url.Values{"login": {"0500000001"}, "code": {api.Emails.LastCodeTo(testapi.EmailOf(id))}})
	has(t, signed.Body.String(), `id="myAccount.signOut"`)
}

// redix-api #188 R1, R2, R7, #190 R20: the web's sign-in offers Google, under the code's button, only where the instance is set up for it; the account
// holding the email Google proved signs in, made when none holds it, a page sending the browser on to the shell from REDIX's own address; a sign-in
// that did not finish is said on the sign-in form.
func TestWeb_R190_R20_R188_AGoogleAccountSignsInOnTheWeb(t *testing.T) {
	plain := testapi.New(t).Browser()
	lacks(t, plain.Send("GET", "/", nil).Body.String(), `id="signIn.google"`)
	if code := plain.Send("GET", "/google/start", nil).Code; code != http.StatusNotFound {
		t.Errorf("start, not set up: %d", code)
	}
	google := testapi.NewGoogle(t, "User.A@redix.example")
	api := testapi.WithGoogle(t, google)
	api.Reader("User A", "user.a@redix.example")
	for _, email := range []string{"User.A@redix.example", "newcomer@redix.example"} {
		google.Email = email
		browser := api.Browser()
		has(t, browser.Send("GET", "/", nil).Body.String(), `<p id="signIn.or" class="or">أو</p><a id="signIn.google" class="google" href="/google/start">`)
		started := browser.Send("GET", "/google/start", nil)
		back := browser.Send("GET", google.Choose(t, started.Header().Get("Location")), nil)
		has(t, back.Body.String(), `<meta http-equiv="refresh" content="0;url=/">`)
		has(t, browser.Send("GET", "/", nil).Body.String(), `id="myAccount.signOut"`)
	}
	if got := api.Count("SELECT count(*) FROM users"); got != 2 {
		t.Errorf("accounts: %d", got)
	}
	stranger := api.Browser()
	stranger.Send("GET", "/google/start", nil)
	refused := stranger.Send("GET", "/google/callback?error=access_denied", nil).Body.String()
	has(t, refused, `<p id="signIn.message" class="refusal" role="alert">تعذّر الدخول بحساب Google. حاول مرة أخرى.</p>`)
	lacks(t, refused, `id="myAccount.signOut"`)
	for n := int64(1); ; n++ {
		failing := api.Browser()
		started := failing.Send("GET", "/google/start", nil)
		answered, failed := failing.SendFailing(n, "GET", google.Choose(t, started.Header().Get("Location")), nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("Google's return with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

// redix-api #190 R19, R15: an email no account holds signs in too, which makes its account: the projects' list opens, empty, with Register new project.
func TestWeb_R190_R15_R19_ANewcomerSignsInToAnEmptyListWithRegisterNewProject(t *testing.T) {
	api := testapi.New(t)
	arrived := api.Browser().SignIn("new@example.test").Body.String()
	has(t, arrived, `id="projects.title"`)
	has(t, arrived, `id="projects.new"`)
	has(t, arrived, "new@example.test")
}

// redix-api #190 R16, B2 to B5, B7: what an ask is refused for, in the app's words, in the form's own line; the app's asks count with the web's.
func TestWeb_R190_B2_B5_B7_AnAskIsRefusedInTheAppsWords(t *testing.T) {
	rations := environment.RationsDefaults
	rations.CodesWait = 0
	for name, step := range map[string]struct {
		change func(rations *environment.Rations)
		says   string
	}{
		"B3":  {func(rations *environment.Rations) { rations.CodesPerCaller = 1 }, "طلبت رموزًا كثيرة لهذا البريد. حاول لاحقًا."},
		"B2":  {func(rations *environment.Rations) { rations.CodesPerAddressAnHour = 1 }, "طلبت رموزًا كثيرة لهذا البريد. حاول لاحقًا."},
		"B5":  {func(rations *environment.Rations) { rations.EmailsADay = 1 }, "توقف إرسال رموز الدخول حتى الغد. ادخل بطريقة أخرى أو حاول غدًا."},
		"B4":  {func(rations *environment.Rations) { rations.NewcomerEmailsADay = 1 }, "توقف إرسال رموز الدخول حتى الغد. ادخل بطريقة أخرى أو حاول غدًا."},
		"B7":  {func(rations *environment.Rations) { rations.LoginsPerInstall = 1 }, "جرّبت عناوين كثيرة من هذا الجهاز. حاول بعد ساعة."},
		"R16": {func(rations *environment.Rations) {}, "أدخل بريدًا إلكترونيًا أو رقم جوال."},
	} {
		own := rations
		step.change(&own)
		api := testapi.Rationed(t, own)
		browser := api.Browser()
		login := "new@example.test"
		if name == "B7" {
			browser.Send("POST", "/sign-in", url.Values{"login": {"other@example.test"}})
		} else {
			api.Code(login, "phone")
		}
		if name == "R16" {
			login = "new"
		}
		refused := browser.Send("POST", "/sign-in", url.Values{"login": {login}})
		if refused.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", name, refused.Code)
		}
		has(t, refused.Body.String(), step.says)
	}
}

// redix-api #190 R2, R10, R12, R15, R16: the sign-in is one field for an email or a mobile and its button, with no password and no register link;
// under the button, only the agreement line (findings row 441).
func TestWeb_R2_TheSignInFormHasWhatTheAppsHas(t *testing.T) {
	body := testapi.New(t).Browser().Send("GET", "/", nil).Body.String()
	for _, key := range []string{"signIn.login", "signIn.sendCode", "signIn.message", "appVersion.line", "myAccount.arabic", "myAccount.english"} {
		has(t, body, `id="`+key+`"`)
	}
	has(t, body, "الإصدار 1.0.0")
	has(t, body, `<label id="signIn.login.label" for="signIn.login">البريد الإلكتروني أو رقم الجوال</label>`)
	has(t, body, `autocomplete="username" autofocus required maxlength="254"`)
	lacks(t, body, `type="password"`)
	lacks(t, body, `hx-get="/register"`)
	lacks(t, body, `class="side"`)
}

// Findings row 441: one line under Send code, for everyone, says signing in agrees to the terms of use and the privacy policy, each name a link
// to its page in a tab of its own, in either language; once signed in it is gone.
func TestWeb_R441_TheSignInSaysItAgreesToTheTermsAndThePrivacyPolicy(t *testing.T) {
	browser := testapi.New(t).Browser()
	terms, privacy := `<a id="legal.terms" href="/terms" target="_blank" rel="noopener">`, `<a id="legal.privacy" href="/privacy" target="_blank" rel="noopener">`
	has(t, browser.Send("GET", "/", nil).Body.String(), `<p id="signIn.agreement" class="hint agreement">بتسجيل الدخول فإنك توافق على `+terms+`شروط الاستخدام</a> و`+privacy+`سياسة الخصوصية</a>.</p>`)
	browser.Send("GET", "/language/en", nil)
	has(t, browser.Send("GET", "/", nil).Body.String(), `By signing in, you agree to the `+terms+`Terms of use</a> and the `+privacy+`Privacy policy</a>.</p>`)
	signedInBrowser, _ := signedIn(t, testapi.New(t), "User A")
	lacks(t, signedInBrowser.Send("GET", "/", nil).Body.String(), `id="signIn.agreement"`)
}

func TestWeb_R3_TheFirstOpenWeighsUnder100KBWithHtmxTheOneScript(t *testing.T) {
	browser := testapi.New(t).Browser()
	page := browser.Send("GET", "/", nil, "Accept-Encoding", "gzip").Body.String()
	if count := strings.Count(page, "<script"); count != 1 || strings.Contains(page, "<img") {
		t.Errorf("htmx is the one script and the logo the one picture: %d scripts", count)
	}
	has(t, page, `<link rel="icon" href="data:image/svg+xml,`)
	weight := len(page)
	for _, address := range regexp.MustCompile(`/assets/[a-z.]+\.[0-9a-f]{8}\.(css|js)`).FindAllString(page, -1) {
		asset := browser.Send("GET", address, nil, "Accept-Encoding", "gzip")
		if asset.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(asset.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s is sent gzipped and kept a year: %v", address, asset.Header())
		}
		weight += asset.Body.Len()
	}
	if weight > 100*1024 || weight < 10*1024 {
		t.Errorf("the first open weighs %d bytes", weight)
	}
}

func TestWeb_R3_AnAssetUnzippedIsTheFileItself(t *testing.T) {
	browser := testapi.New(t).Browser()
	page := browser.Send("GET", "/", nil).Body.String()
	address := regexp.MustCompile(`/assets/redix\.[0-9a-f]{8}\.css`).FindString(page)
	zipped := browser.Send("GET", address, nil, "Accept-Encoding", "gzip")
	reader, err := gzip.NewReader(zipped.Body)
	if err != nil {
		t.Fatal(err)
	}
	unzipped, _ := io.ReadAll(reader)
	plain := browser.Send("GET", address, nil)
	if string(unzipped) != plain.Body.String() || !strings.HasPrefix(plain.Header().Get("Content-Type"), "text/css") {
		t.Errorf("the stylesheet differs gzipped, or is not CSS: %s", plain.Header().Get("Content-Type"))
	}
	if browser.Send("GET", "/assets/redix.00000000.css", nil).Code != http.StatusNotFound {
		t.Error("an address no file has answers 404")
	}
}

func TestWeb_R5_ATabAnswersItsContentAloneTheFrameStays(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	answered := browser.Send("GET", "/tab/notifications", nil)
	body := answered.Body.String()
	lacks(t, body, `id="shell"`)
	has(t, body, `<h2 id="notifications.title">الإشعارات</h2>`)
	has(t, body, `id="web.tabs" class="tabs" role="tablist" hx-swap-oob="true"`)
	lacks(t, body, `class="tree"`)
	has(t, browser.Send("DELETE", "/tab/notifications", nil).Body.String(), `id="projects.title"`)
	closed := browser.Send("DELETE", "/tab/home", nil).Body.String()
	has(t, closed, "اختر من القائمة الجانبية لتبدأ.")
	lacks(t, closed, `class="tab-title"`)
	if browser.Send("GET", "/tab/nothing", nil).Code != http.StatusNotFound {
		t.Error("a tab no feature opens is not found")
	}
}

func TestWeb_R7_TheSideMenuFoldsWithAKeyboardCharacterAndAlt1(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	body := browser.Send("GET", "/", nil).Body.String()
	has(t, body, `<label id="web.fold" class="fold" for="web.view.sideMenu" data-tip="طيّ القائمة `+"\u2068(Alt+1)\u2069"+`">»</label>`)
	has(t, body, `<label id="web.unfold" class="unfold" for="web.view.sideMenu" data-tip="إظهار القائمة `+"\u2068(Alt+1)\u2069"+`">«</label>`)
	if strings.Count(body, "Digit1") != 1 || strings.Contains(body, "accesskey") {
		t.Error("Alt+1 has one handler, on the page's body")
	}
	browser.Send("GET", "/language/en", nil)
	english := browser.Send("GET", "/", nil).Body.String()
	has(t, english, `data-tip="Collapse `+"\u2068(Alt+1)\u2069"+`">«</label>`)
}

func TestWeb_R9_R18_TheViewMenuHidesTheBarsAndTheServerDrawsThemHidden(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	if answered := browser.Send("POST", "/view", url.Values{"side": {"on"}, "width": {"300"}}); answered.Code != http.StatusNoContent {
		t.Fatalf("keeping the view draws nothing: %d", answered.Code)
	}
	body := browser.Send("GET", "/", nil).Body.String()
	has(t, body, `<input type="checkbox" id="web.view.topBar" name="top">`)
	has(t, body, `<input type="checkbox" id="web.view.statusBar" name="status">`)
	has(t, body, `<button id="web.view" class="view-button" type="button" popovertarget="web.viewMenu" aria-haspopup="menu" aria-label="عرض"><span id="web.view.arrow" class="arrow" aria-hidden="true">»</span></button>`)
	has(t, body, `<input type="checkbox" id="web.view.sideMenu" name="side" checked>`)
	has(t, body, `style="--side-w: 300px; --details-w: 320px;"`)
	browser.Send("POST", "/view", url.Values{"top": {"on"}, "width": {"9000"}})
	has(t, browser.Send("GET", "/", nil).Body.String(), `style="--side-w: 480px; --details-w: 320px;"`)
}

// The details panel's line drags it from 240 to 560 px, as the approved prototype's did, and the width is kept as the side menu's is; a cookie
// kept before it was keeps its side menu and opens the panel at 320 (#161 R10, findings row 304).
func TestWeb_R10_TheDetailsPanelsLineWidensItAndItsWidthIsKept(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	page := browser.Send("GET", "/", nil).Body.String()
	has(t, page, `<div id="web.detailsLine" class="sash details-line" aria-hidden="true" data-within=".main" data-edge="end" data-width="--details-w" `+
		`data-keeps="web.view.detailsWidth" data-least="240" data-most="560"`)
	has(t, page, `<div id="web.sideLine" class="sash side-line" aria-hidden="true" data-within=".shell" data-edge="start" data-width="--side-w" `+
		`data-keeps="web.view.width" data-least="180" data-most="480"`)
	has(t, page, `<input type="hidden" id="web.view.detailsWidth" name="details" value="320">`)
	for _, width := range [][2]string{{"400", "400"}, {"9000", "560"}, {"10", "240"}} {
		browser.Send("POST", "/view", url.Values{"side": {"on"}, "width": {"300"}, "details": {width[0]}})
		has(t, browser.Send("GET", "/", nil).Body.String(), `style="--side-w: 300px; --details-w: `+width[1]+`px;"`)
	}
	browser.Send("POST", "/view", url.Values{"side": {"on"}, "width": {"300"}})
	has(t, browser.Send("GET", "/", nil).Body.String(), `style="--side-w: 300px; --details-w: 240px;"`)
	kept := "redix_access=" + browser.Cookie("redix_access") + "; redix_refresh=" + browser.Cookie("redix_refresh") +
		"; redix_view=top=1&status=1&side=1&summary=1&width=260"
	has(t, browser.Send("GET", "/", nil, "Cookie", kept).Body.String(), `style="--side-w: 260px; --details-w: 320px;"`)
}

func TestWeb_R11_TheLanguageIsInSettingsNotTheTopBar(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	page := browser.Send("GET", "/", nil).Body.String()
	lacks(t, page[:strings.Index(page, `</header>`)], `href="/language/`)
	settings := page[strings.Index(page, `id="web.settingsMenu"`):]
	has(t, settings, `<span id="myAccount.language" class="label">اللغة</span>`)
	has(t, settings, `href="/language/en"`)
}

func TestWeb_R12_R20_TheSignInFormCarriesTheLanguageAndEnglishReadsLeftToRight(t *testing.T) {
	browser := testapi.New(t).Browser()
	arabic := browser.Send("GET", "/", nil).Body.String()
	has(t, arabic, `<html lang="ar" dir="rtl">`)
	has(t, arabic, `href="/language/en"`)
	chose := browser.Send("GET", "/language/en", nil)
	if chose.Code != http.StatusSeeOther || chose.Header().Get("Location") != "/" {
		t.Errorf("choosing a language opens the page again: %d %v", chose.Code, chose.Header())
	}
	english := browser.Send("GET", "/", nil).Body.String()
	has(t, english, `<html lang="en" dir="ltr">`)
	has(t, english, ">Send sign-in code</button>")
	if browser.Send("GET", "/language/fr", nil).Code != http.StatusNotFound {
		t.Error("a language REDIX has no words for is refused")
	}
	asked := testapi.New(t).Browser().Send("GET", "/", nil, "Accept-Language", "en-GB,en;q=0.9")
	has(t, asked.Body.String(), `<html lang="en" dir="ltr">`)
}

func TestWeb_R14_R15_EverySideMenuItemOpensItsTabOnceBuilt(t *testing.T) {
	api := testapi.New(t)
	browser, _ := signedIn(t, api, "User A")
	page := browser.Send("GET", "/", nil).Body.String()
	lacks(t, page, `class="parked"`)
	for _, key := range []string{"home", "entries", "projectInfo", "myPermissions", "documents"} {
		has(t, page, `hx-get="/tab/`+key+`"`)
	}
}

func TestWeb_R16_SignOutEndsThisBrowserAndClearsItsCookies(t *testing.T) {
	api := testapi.New(t)
	browser, _ := signedIn(t, api, "User A")
	open := `SELECT count(*) FROM devices WHERE is_revoked = 0`
	before := api.Count(open)
	answered := browser.Send("POST", "/sign-out", nil)
	has(t, answered.Body.String(), `id="signIn.login"`)
	if browser.Cookie("redix_access") != "" || browser.Cookie("redix_refresh") != "" {
		t.Error("signing out clears the session's cookies")
	}
	if after := api.Count(open); after != before-1 {
		t.Errorf("signing out closes this browser's device, and only it: %d open, then %d", before, after)
	}
	page := browser.Send("GET", "/", nil).Body.String()
	lacks(t, page, "انتهت الجلسة")
}

func TestWeb_R16_AnExpiredAccessTokenIsRenewedInsideTheRequest(t *testing.T) {
	api := testapi.New(t)
	browser, _ := signedIn(t, api, "User A")
	before := browser.Cookie("redix_access")
	api.Clock.Advance(16 * time.Minute)
	has(t, browser.Send("GET", "/", nil).Body.String(), `class="shell in"`)
	if browser.Cookie("redix_access") == before || browser.Cookie("redix_access") == "" {
		t.Error("the access token is renewed and kept")
	}
}

// NFR-09, redix-api #190 Q1: on the web a session ends after 12 hours unused, as on the phone; while in use it never does, each request renewing it.
func TestWeb_R16_TwelveHoursUnusedEndTheSessionAndUseKeepsItOpen(t *testing.T) {
	api := testapi.New(t)
	browser, _ := signedIn(t, api, "User A")
	for range 3 {
		api.Clock.Advance(11 * time.Hour)
		if page := browser.Send("GET", "/", nil).Body.String(); strings.Contains(page, "انتهت الجلسة") {
			t.Fatal("a session in use ended")
		}
	}
	api.Clock.Advance(12 * time.Hour)
	page := browser.Send("GET", "/", nil).Body.String()
	has(t, page, "انتهت الجلسة. سجّل الدخول مرة أخرى.")
	if browser.Cookie("redix_refresh") != "" {
		t.Error("an ended session's cookies are cleared")
	}
	if browser.Send("GET", "/tab/notifications", nil).Header().Get("HX-Retarget") != "[id='web.shell']" {
		t.Error("a tab asked with no session answers the sign-in form in the whole shell")
	}
}

func TestWeb_R17_TheSessionsCookiesAreHiddenFromScriptAndOtherSites(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("User A")
	signing := api.Browser().SignIn(testapi.EmailOf(id))
	for _, cookie := range signing.Result().Cookies() {
		if cookie.Name == "redix_tabs" || cookie.Name == "redix_install" {
			continue // the browser's own, as the look and the language, which signing in sets too (findings row 324, redix-api #190 D14)
		}
		if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
			t.Errorf("%s is HttpOnly, Secure, SameSite=Strict on /: %+v", cookie.Name, cookie)
		}
	}
	elsewhere := api.Browser().Send("POST", "/sign-in", url.Values{"login": {testapi.EmailOf(id)}}, "Origin", "https://elsewhere.example",
		"Sec-Fetch-Site", "cross-site")
	if elsewhere.Code != http.StatusForbidden {
		t.Errorf("a form another site posts is refused: %d", elsewhere.Code)
	}
}

func TestWeb_EveryPageAnswersAFailingDatabaseWith500(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("User A")
	email := testapi.EmailOf(id)
	api.Browser().EachCallFails("POST", "/sign-in", url.Values{"login": {email}})
	api.Browser().EachCallFails("POST", "/sign-in/code", url.Values{"login": {email}, "code": {api.Emails.LastCodeTo(email)}})
	api.Browser().EachCallFails("POST", "/sign-in/back", url.Values{"login": {email}})
	browser, _ := signedIn(t, api, "User B")
	for _, step := range []struct {
		method, path string
		form         url.Values
	}{
		{"GET", "/", nil}, {"GET", "/tab/notifications", nil}, {"DELETE", "/tab/notifications", nil}, {"POST", "/sign-out", nil},
	} {
		for n := int64(1); ; n++ {
			answered, failed := browser.SendFailing(n, step.method, step.path, step.form)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", step.method, step.path, n, answered.Code)
			}
		}
	}
}

// Findings row 374: while no project is chosen, every project's tab shows the project list, and only the person's own tabs show themselves.
func TestWeb_R374_WithNoProjectChosenEveryProjectsTabShowsTheProjectList(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	for _, tab := range []string{"accounts", "suppliers", "contracts", "documents", "projectInfo", "myPermissions", "accountHistory"} {
		has(t, browser.Send("GET", "/tab/"+tab, nil).Body.String(), `id="projects.title"`)
	}
	lacks(t, browser.Send("GET", "/tab/myHistory", nil).Body.String(), `id="projects.title"`)
}

func TestWeb_R5_ClosingATabNotOpenChangesNothing(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	has(t, browser.Send("DELETE", "/tab/notifications", nil).Body.String(), `id="projects.title"`)
}

func TestWeb_EveryElementsIdIsTheOnlyOneOnItsPage(t *testing.T) {
	api := testapi.New(t)
	pages := map[string]string{"signed out": api.Browser().Send("GET", "/", nil).Body.String()}
	browser, _ := signedIn(t, api, "User A")
	browser.Send("GET", "/tab/notifications", nil)
	pages["signed in"] = browser.Send("GET", "/", nil).Body.String()
	signedOut, form, _ := strings.Cut(pages["signed out"], `<form id="signIn.form"`)
	_, after, _ := strings.Cut(form, "</form>")
	pages["signed out, a code sent"] = signedOut + api.Browser().Send("POST", "/sign-in", url.Values{"login": {"nobody@example.test"}}).Body.String() + after
	for name, page := range pages {
		seen := map[string]bool{}
		for _, id := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(page, -1) {
			if seen[id[1]] {
				t.Errorf("%s: the id %q is on two elements", name, id[1])
			}
			seen[id[1]] = true
		}
		if len(seen) < 15 {
			t.Errorf("%s: only %d ids", name, len(seen))
		}
	}
}

func TestWeb_R19_TheCursorWaitsInTheEmailThenInTheCode(t *testing.T) {
	browser := testapi.New(t).Browser()
	has(t, browser.Send("GET", "/", nil).Body.String(), `autocomplete="username" autofocus required`)
	has(t, browser.Send("POST", "/sign-in", url.Values{"login": {"someone@example.test"}}).Body.String(), `autocomplete="one-time-code" autofocus required`)
}

func TestWeb_R18_TheLookAndTheTabsAreKeptApartSoNeitherSaveUndoesTheOther(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	cookies := func(answered interface{ Result() *http.Response }) []string {
		var names []string
		for _, cookie := range answered.Result().Cookies() {
			names = append(names, cookie.Name)
		}
		return names
	}
	if set := cookies(browser.Send("GET", "/tab/notifications", nil)); !slices.Equal(set, []string{"redix_tabs"}) {
		t.Errorf("opening a tab keeps the tabs alone: %v", set)
	}
	if set := cookies(browser.Send("POST", "/view", url.Values{"side": {"on"}, "width": {"300"}})); !slices.Equal(set, []string{"redix_view"}) {
		t.Errorf("the View menu keeps the look alone: %v", set)
	}
	page := browser.Send("GET", "/", nil).Body.String()
	has(t, page, `style="--side-w: 300px; --details-w: 320px;"`)
	has(t, page, `id="web.tab.notifications" class="tab" role="tab" aria-selected="true"`)
}

func TestWeb_R2_TheVersionLineCarriesTheBuildKeptWholeInArabic(t *testing.T) {
	body := testapi.New(t).Browser().Send("GET", "/", nil).Body.String()
	has(t, body, `<span id="appVersion.line" class="version">الإصدار 1.0.0<bdi></bdi></span>`)
	lacks(t, body[:strings.Index(body, `id="web.statusBar"`)], `id="appVersion.line"`)
}

// redix-api #107 D4, R5, R8: the code's field checks what HTML can before sending, its number the API's own: CodeDigits digits, so a code that cannot
// be right spends no try.
func TestWeb_R107_TheCodesFieldHoldsTheBrowserToTheAPIsRules(t *testing.T) {
	code := testapi.New(t).Browser().Send("POST", "/sign-in", url.Values{"login": {"someone@example.test"}}).Body.String()
	has(t, code, `autocomplete="one-time-code" autofocus required maxlength="4" pattern="[0-9٠-٩]{4}"`)
}

// working is a project as its manager works in it on the web: approved, with an item, its table, a bank account and a payment method, and a browser
// the manager signed in on (redix-api #165).
type working struct {
	*testapi.API
	t                                             *testing.T
	browser                                       *testapi.Browser
	manager                                       uuid.UUID
	token, id, path, item, table, account, method string
}

func newWorking(t *testing.T) working {
	t.Helper()
	w := working{API: testapi.New(t), t: t}
	w.manager, w.token = w.Person("User A")
	_, answer := w.Ask("POST", "/projects", `{"name":"مشروع A","startDate":"2026-11-01","units":["A1"]}`, w.token)
	w.id = testapi.Field(answer, "id").(string)
	w.path = "/projects/" + w.id
	w.Ask("POST", w.path+"/approve", ``, w.Admin())
	w.ImportTables(w.token, w.path)
	w.Ask("POST", w.path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, w.token)
	_, category := w.Ask("POST", w.path+"/categories", `{"name":"الحديد","isRevenue":false}`, w.token)
	_, item := w.NewItem(w.token, w.path, testapi.Field(category, "id").(string), "التسليح", "expenses")
	w.item = testapi.Field(item, "id").(string)
	read := w.Database.Read
	for query, into := range map[string]*string{
		"SELECT id FROM item_tables WHERE item_id = '" + w.item + "'": &w.table,
		"SELECT id FROM accounts WHERE project_id = '" + w.id + "'":   &w.account,
	} {
		if err := read.QueryRow(query).Scan(into); err != nil {
			t.Fatal(query, err)
		}
	}
	if code, answer := w.Ask("POST", w.path+"/payment-methods", `{"name":"شبكة","accountIds":["`+w.account+`"]}`, w.token); code >= 300 {
		t.Fatalf("payment method: %d %v", code, answer)
	}
	if err := read.QueryRow("SELECT id FROM payment_methods WHERE project_id = ?", w.id).Scan(&w.method); err != nil {
		t.Fatal(err)
	}
	w.browser = w.Browser()
	if signing := w.browser.SignIn(testapi.EmailOf(w.manager)); signing.Code != http.StatusOK {
		t.Fatalf("sign-in: %d", signing.Code)
	}
	return w
}

// newTable adds a table called name to the working item, with the purchases' columns.
func (w working) newTable(name string) {
	w.t.Helper()
	if code, answer := w.Ask("POST", w.path+"/items/"+w.item+"/tables", `{"name":"`+name+`","setId":"`+w.SetID(w.token, w.path, testapi.PurchasesSet)+`"}`, w.token); code >= 300 {
		w.t.Fatalf("the table: %d %v", code, answer)
	}
}

// UC-019: Quick add in Add entry starts from what the search held - digits the VAT number, anything else the name -, adds the supplier and picks
// it, keeping what was typed; a VAT number another supplier holds names it and offers it instead; whoever does not keep the settings is told the
// supplier waits for approval, and whoever cannot add suppliers is refused.
func TestWeb_UC019_QuickAddAddsTheSupplierAndPicksItAndAVatNumberMayBeShared(t *testing.T) {
	w := newWorking(t)
	w.home()
	byName := w.browser.Send("GET", "/tab/addEntry?quickAdd=1&supplierText=+مورد+ب+", nil).Body.String()
	has(t, byName, `name="quickAddName" value="مورد ب"`)
	has(t, byName, `name="quickAddVatNumber" value=""`)
	lacks(t, byName, `id="addEntry.quickAddPendingHint"`)
	lacks(t, byName, `id="addEntry.quickAddOpen"`)
	has(t, w.browser.Send("GET", "/tab/addEntry?quickAdd=1&supplierText=3001", nil).Body.String(), `name="quickAddVatNumber" value="3001"`)
	typed := url.Values{"table": {w.item + ":" + w.table}, "movement": {"plus"}, "amount": {"150"}, "description": {"حديد"}, "quickAdd": {"1"}, "quickAddName": {"مورد ب"},
		"quickAddVatNumber": {"300000000000003"}}
	added := w.browser.Send("POST", "/entry/supplier", typed)
	var supplier string
	if err := w.Database.Read.QueryRow("SELECT id FROM suppliers WHERE name = 'مورد ب'").Scan(&supplier); err != nil {
		t.Fatal(err)
	}
	if added.Header().Get("HX-Retarget") != "[id='addEntry.form']" {
		t.Error("the supplier added draws the form again")
	}
	has(t, added.Body.String(), `<option id="addEntry.supplier.option.`+supplier+`" value="`+supplier+`" selected>مورد ب</option>`)
	has(t, added.Body.String(), `value="150"`)
	lacks(t, added.Body.String(), `id="addEntry.quickAdd"`)
	typed.Set("quickAddName", "مورد ج")
	shared := w.browser.Send("POST", "/entry/supplier", typed).Body.String()
	has(t, shared, `selected>مورد ج</option>`)
	lacks(t, shared, `id="addEntry.quickAddRefusal"`)
	member := w.member("عضو", "")
	w.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'AddSupplier'), (?, ?, ?, 'RecordEntries')`, uuid.NewString(), w.id,
		member, uuid.NewString(), w.id, member)
	other := w.Browser()
	other.SignIn(testapi.EmailOf(member))
	other.Send("POST", "/project/"+w.id, nil)
	has(t, other.Send("GET", "/tab/addEntry?quickAdd=1", nil).Body.String(), `id="addEntry.quickAddPendingHint"`)
	w.Exec(`DELETE FROM project_permissions WHERE user_id = ? AND permission = 'AddSupplier'`, member)
	if refused := other.Send("POST", "/entry/supplier", url.Values{"quickAddName": {"مورد د"}}); refused.Code != http.StatusForbidden {
		t.Errorf("Quick add without AddSupplier: %d", refused.Code)
	}
	draft := w.drafted(100)
	changing := w.browser.Send("POST", "/entry/supplier", url.Values{"entry": {draft}, "table": {w.item + ":" + w.table}, "quickAddName": {"مورد هـ"}}).Body.String()
	has(t, changing, `<input type="hidden" name="entry" value="`+draft+`">`)
	has(t, changing, `selected>مورد هـ</option>`)
	outside, _ := signedIn(t, w.API, "User B")
	if answered := outside.Send("POST", "/entry/supplier", url.Values{"quickAddName": {"مورد و"}}); answered.Code != http.StatusNotFound {
		t.Errorf("Quick add with no project: %d", answered.Code)
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/entry/supplier", url.Values{"table": {w.item + ":" + w.table}, "quickAddName": {"مورد ز"}})
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("Quick add with the database failing at its call %d answered %d", n, answered.Code)
		}
	}
}

// redix-api #165: choosing a project once the session has ended answers the sign-in form in the whole shell.
func TestWeb_R165_ChoosingAProjectWithTheSessionEndedAnswersTheSignInForm(t *testing.T) {
	w := newWorking(t)
	w.Clock.Advance(13 * time.Hour)
	has(t, w.browser.Send("POST", "/project/"+w.id, nil).Body.String(), `id="signIn.login"`)
}

// redix-api #182: Users says under each person when they last signed in, in the project's time, or that they have not yet, as the app's row.
func TestWeb_R182_UsersSaysWhenEachPersonLastSignedInOrThatTheyHaveNotYet(t *testing.T) {
	w := newWorking(t)
	member := w.member("عضو", "")
	w.Exec(`DELETE FROM devices WHERE user_id = ?`, member)
	w.home()
	page := w.browser.Send("GET", "/tab/users", nil).Body.String()
	has(t, page, `<small id="users.lastSeen.`+member.String()+`" class="hint">لم يدخل بعد</small>`)
	has(t, page, `<small id="users.lastSeen.`+w.manager.String()+`" class="hint">آخر دخول `+w.Clock.Now().In(zones.Location("Asia/Riyadh")).Format("02.01.2006 15:04")+`</small>`)
}

// redix-api #183, the owner, 24 Nov 2026: a list's filters sit behind one «تصفية» button, which says how many narrow the list and stands out
// while any does; its panel holds them one under the other, each opening its choices and saying what is chosen - two by their words, more by
// how many -, then Mine and the entry number; everything applies when the panel closes; Clear shows only while something narrows the list.
func TestWeb_R183_TheFiltersSitBehindOneButtonEachOpeningItsChoices(t *testing.T) {
	w := newWorking(t)
	w.home()
	none := w.browser.Send("GET", "/tab/entries?search=on", nil).Body.String()
	has(t, none, `<button id="entries.filter" class="filter-button" type="button" popovertarget="entries.filter.list" style="anchor-name: --entries-filter;">`)
	has(t, none, `<div id="entries.filter.list" class="filter-list filter-panel" popover style="position-anchor: --entries-filter;">`)
	has(t, none, `<details id="entries.kindChoice" class="filter-group">`)
	has(t, none, `<input id="entries.kind.purchase.input" type="checkbox" name="kinds" value="purchase">`)
	if kinds := strings.Count(none, `name="kinds"`); kinds != 3 { // redix-api #193 D32: purchase, contractorPayment and revenue
		t.Errorf("the kinds to filter by: %d", kinds)
	}
	has(t, none, `id="entries.kindChoice.all"`)
	has(t, none, `<input id="entries.mine.input" type="checkbox" name="mine" value="true">`)
	lacks(t, none, `id="entries.filter.count"`)
	lacks(t, none, `id="entries.kindChoice.chosen"`)
	lacks(t, none, `id="entries.clear"`)
	has(t, none, `hx-trigger="toggle[newState==&#39;closed&#39;] from:.filter-panel`)
	two := w.browser.Send("GET", "/tab/entries?search=on&kinds=purchase&kinds=contractorPayment&from=2026-11-01", nil).Body.String()
	has(t, two, `<button id="entries.filter" class="filter-button on"`)
	has(t, two, `<span id="entries.filter.count" class="count">2</span>`)
	has(t, two, `<span id="entries.kindChoice.chosen" class="chosen">مشتريات · دفعات مقاولين</span>`)
	has(t, two, `<span id="entries.period.chosen" class="chosen">من 01.11.2026</span>`)
	has(t, two, `id="entries.clear"`)
	three := w.browser.Send("GET", "/tab/entries?search=on&statuses=draft&statuses=approved&statuses=rejected&from=2026-11-01&to=2026-11-30&mine=true", nil).Body.String()
	has(t, three, `<span id="entries.statusChoice.chosen" class="chosen">3 مختارة</span>`)
	has(t, three, `<span id="entries.period.chosen" class="chosen">من 01.11.2026 إلى 30.11.2026</span>`)
	has(t, three, `<span id="entries.filter.count" class="count">3</span>`)
	has(t, w.browser.Send("GET", "/tab/entries?search=on&to=2026-11-30", nil).Body.String(), `<span id="entries.period.chosen" class="chosen">إلى 30.11.2026</span>`)
	has(t, w.browser.Send("GET", "/tab/entries?search=on&from=soon", nil).Body.String(), `<span id="entries.period.chosen" class="chosen">من soon</span>`)
	approvals := w.browser.Send("GET", "/tab/approvals?search=on&filter=purchases", nil).Body.String()
	has(t, approvals, `<input id="approvals.purchases.input" type="radio" name="filter" value="purchases" checked>`)
	has(t, approvals, `<button id="approvals.filter" class="filter-button on"`)
	lacks(t, w.browser.Send("GET", "/tab/approvals?search=on", nil).Body.String(), `id="approvals.filterChoice.chosen"`)
}

// Findings rows 369, 370: an action on an entry gone meanwhile says why in the panel, and one on an account the project does not hold is not
// found, never a blank panel or a bare word key.
func TestWeb_R369_AnActionOnSomethingGoneSaysWhyOrIsNotFound(t *testing.T) {
	w := newWorking(t)
	draft := w.drafted(100)
	w.home()
	if code, answer := w.Ask("DELETE", w.path+"/entries/"+draft, ``, w.token); code >= 300 {
		t.Fatalf("removing the draft: %d %v", code, answer)
	}
	gone := w.browser.Send("POST", "/entry/"+draft+"/send", nil).Body.String()
	has(t, gone, `<p id="entry.refusal" class="details-say refusal" role="alert">`)
	lacks(t, gone, `role="alert">entries.</p>`)
	if answered := w.browser.Send("POST", "/account/"+uuid.NewString()+"/disable", nil); answered.Code != http.StatusNotFound {
		t.Errorf("an account the project does not hold: %d", answered.Code)
	}
}

// Findings row 372: a part takes a class of its own, so a rule for another part never styles it - Approvals' tick cells, the reports' folding
// groups.
func TestWeb_R372_ApprovalsTickCellsAndTheReportsGroupsHaveClassesOfTheirOwn(t *testing.T) {
	w := newWorking(t)
	w.sent(30)
	w.home()
	has(t, w.browser.Send("GET", "/tab/approvals", nil).Body.String(), `<th id="approvals.head.tick" class="tick-cell"></th>`)
	has(t, w.browser.Send("GET", "/tab/expenses", nil).Body.String(), `class="fold-group"`)
}

// Findings row 380: a language's words are read at the first page that asks and kept, as only a migration changes them, so a page never reads
// a thousand rows again; a failed read keeps nothing (TestWeb_EveryPageAnswersAFailingDatabaseWith500).
func TestWeb_R380_ALanguagesWordsAreReadOnceAndKept(t *testing.T) {
	w := newWorking(t)
	has(t, w.home(), `المصروفات`)
	w.Exec(`DELETE FROM translations`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `المصروفات`)
}

// The owner, 24 Nov 2026 (findings row 385): a record's actions stand in its panel head's ⋮ menu, none under its details; a menu with no action
// is drawn empty, so the stylesheet hides its ⋮, and choosing an action closes the menu.
func TestWeb_R24Nov_ARecordsActionsStandInItsPanelHeadsMenu(t *testing.T) {
	w := newWorking(t)
	sent := w.sent(30)
	w.home()
	panel := w.browser.Send("GET", "/details/entry/"+sent, nil).Body.String()
	has(t, panel, `<button id="entry.actions" class="x panel-actions" type="button" popovertarget="entry.actionsMenu" aria-label="الإجراءات"`)
	has(t, panel, `class="menu-pop panel-menu" popover hx-on:click="if (event.target.closest('button')) this.hidePopover()"`)
	menu := panel[strings.Index(panel, `id="entry.actionsMenu"`):strings.Index(panel, `id="entry.close"`)]
	has(t, menu, `id="entry.approve"`)
	lacks(t, panel, `details-actions"`)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	has(t, browser.Send("GET", "/details/account/"+w.account, nil).Body.String(), `></div><button id="account.close"`)
}

// Findings row 337 (the owner, 24 Nov 2026): the filters end with «عدد القيود: 12 من 48», asked on its own once the list is drawn, for the same
// search the list shows; outside a project it is not found.
func TestWeb_R337_TheFiltersEndWithTheirCountAskedOnItsOwn(t *testing.T) {
	w := newWorking(t)
	w.sent(30)
	w.sent(40)
	w.home()
	list := w.browser.Send("GET", "/tab/entries?search=on&statuses=approved", nil).Body.String()
	has(t, list, `<p id="entries.count" class="hint filter-count" hx-get="/entries-count?search=on&amp;statuses=approved" hx-trigger="load" hx-target="this"></p>`)
	if counted := w.browser.Send("GET", "/entries-count?statuses=pendingApproval", nil); counted.Code != http.StatusOK || counted.Body.String() != "عدد القيود: 2 من 2" {
		t.Errorf("the count: %d %q", counted.Code, counted.Body.String())
	}
	has(t, w.browser.Send("GET", "/entries-count?statuses=approved", nil).Body.String(), "عدد القيود: 0 من 2")
	stranger := w.Browser()
	someone, _ := w.Person("User C")
	stranger.SignIn(testapi.EmailOf(someone))
	if code := stranger.Send("GET", "/entries-count", nil).Code; code != http.StatusNotFound {
		t.Errorf("outside a project: %d", code)
	}
}

// The owner, 24 Nov 2026 (findings row 416): Entries shows when each entry was entered, its day and time in the project's zone, and its
// panel too; «الأعمدة» hides and shows the
// list's columns, kept for the next visit, the number always shown; a list with no choice of columns is not found.
func TestWeb_R416_EntriesShowWhenTheyWereEnteredAndTheColumnsChosen(t *testing.T) {
	w := newWorking(t)
	sent := w.sent(30)
	w.home()
	entered := w.Clock.Now().In(zones.Location("Asia/Riyadh")).Format("02.01.2006 15:04")
	list := w.browser.Send("GET", "/tab/entries", nil).Body.String()
	has(t, list, `<th id="entries.head.enteredAt" class="">وقت الإدخال</th>`)
	has(t, list, `<td id="entries.enteredAt.`+sent+`">`+entered+`</td>`)
	has(t, list, `<button id="entries.columns" class="quiet-button" type="button" popovertarget="entries.columns.list"`)
	has(t, list, `<input id="entries.column.supplier.input" type="checkbox" name="shown" value="supplier" checked>`)
	has(t, w.browser.Send("GET", "/details/entry/"+sent, nil).Body.String(), `<dd id="entry.enteredAt">`+entered+`</dd>`)
	chosen := w.browser.Send("POST", "/columns/entries", url.Values{"shown": {"date", "item", "status", "amount"}}).Body.String()
	lacks(t, chosen, `id="entries.head.enteredAt"`)
	lacks(t, chosen, `id="entries.head.supplier"`)
	lacks(t, chosen, `id="entries.supplier.`+sent+`"`)
	has(t, chosen, `<td id="entries.number.`+sent+`">`)
	again := w.browser.Send("GET", "/tab/entries", nil).Body.String()
	lacks(t, again, `id="entries.head.enteredAt"`)
	has(t, again, `<input id="entries.column.enteredAt.input" type="checkbox" name="shown" value="enteredAt">`)
	if answered := w.browser.Send("POST", "/columns/nothing", url.Values{"shown": {"date"}}); answered.Code != http.StatusNotFound {
		t.Errorf("a list with no columns to choose: %d", answered.Code)
	}
}

// sent records an entry of amount into the item's table and sends it for approval; it is the entry's id.
func (w working) sent(amount int) string {
	w.t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","movement":"plus","amount":` + strconv.Itoa(amount) + `,"accountId":"` +
		w.account + `","paymentMethodId":"` + w.method + `","description":"","columnValues":{},"submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		w.t.Fatalf("recording: %d %v", code, answer)
	}
	return id
}

// home is the home the manager's browser shows after choosing the project.
func (w working) home() string {
	w.t.Helper()
	chosen := w.browser.Send("POST", "/project/"+w.id, nil)
	if chosen.Code != http.StatusOK {
		w.t.Fatalf("choosing the project: %d", chosen.Code)
	}
	return chosen.Body.String()
}

func TestWeb_R165_WithNoDefaultProjectTheHomeListsTheProjectsAndChoosingOneOpensItsHome(t *testing.T) {
	w := newWorking(t)
	first := w.browser.Send("GET", "/", nil).Body.String()
	has(t, first, `id="projects.card.`+w.id+`"`)
	has(t, first, `hx-post="/project/`+w.id+`"`)
	has(t, first, "اختر المشروع")
	lacks(t, first, `id="home.title"`)
	chosen := w.browser.Send("POST", "/project/"+w.id, nil)
	if chosen.Header().Get("HX-Retarget") != "[id='web.shell']" {
		t.Errorf("choosing a project answers the whole shell: %v", chosen.Header())
	}
	has(t, chosen.Body.String(), `<h2 id="home.title">مشروع A</h2>`)
	lacks(t, chosen.Body.String(), `id="web.sideProject"`)
	if w.browser.Cookie("redix_project") != w.id {
		t.Errorf("the project is kept: %q", w.browser.Cookie("redix_project"))
	}
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<h2 id="home.title">مشروع A</h2>`)
}

func TestWeb_R165_AC37_1_TheDefaultProjectOpensStraightIntoItsHome(t *testing.T) {
	w := newWorking(t)
	if code, _ := w.Ask("POST", w.path+"/default", ``, w.token); code >= 300 {
		t.Fatalf("default: %d", code)
	}
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<h2 id="home.title">مشروع A</h2>`)
}

func TestWeb_R165_UC049_TheSummaryIsTheApps(t *testing.T) {
	w := newWorking(t)
	approved, waiting := w.sent(100), w.sent(50)
	if code, answer := w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+approved+`"]}`, w.token); code != http.StatusOK {
		t.Fatalf("approve: %d %v", code, answer)
	}
	home := w.home()
	_, summary := w.Ask("GET", w.path+"/summary", ``, w.token)
	if testapi.Field(summary, "surplus") != -100.0 {
		t.Fatalf("the app's surplus: %v", testapi.Field(summary, "surplus"))
	}
	has(t, home, `<span id="summary.surplus" class="surplus">(100.00) <span id="summary.surplus.riyal" class="riyal" role="img" aria-label="ر.س">`+"\u20C1"+`</span></span>`)
	has(t, home, `.percent" class="percent" dir="ltr">100.00%</bdi></span>`)
	has(t, home, `<b id="summary.expenses">100.00</b>`)
	has(t, home, `<strong id="summary.pendingCount">بانتظار اعتمادك: 1</strong>`)
	entries := w.browser.Send("GET", "/tab/entries", nil).Body.String()
	has(t, entries, `id="entries.row.`+approved+`"`)
	has(t, entries, `id="entries.row.`+waiting+`"`)
	has(t, home, `id="home.addEntry.`+w.id+`" class="primary small" type="button" title="تسجيل المصروفات" hx-get="/tab/addEntry"`)
}

func TestWeb_R165_AnEmptyProjectShowsNoWaiting(t *testing.T) {
	home := newWorking(t).home()
	lacks(t, home, `id="summary.pending"`)
	has(t, home, `<span id="summary.surplus" class="surplus">0.00 <span id="summary.surplus.riyal" class="riyal" role="img" aria-label="ر.س">`+"\u20C1"+`</span></span>`)
}

func TestWeb_R165_MyCustodyShowsWhatIHold(t *testing.T) {
	w := newWorking(t)
	if code, answer := w.Ask("POST", w.path+"/accounts", `{"name":"عهدة مستخدم أ","type":"cashCustody","custodianId":"`+w.manager.String()+`"}`, w.token); code >= 300 {
		t.Fatalf("custody: %d %v", code, answer)
	}
	var id string
	if err := w.Database.Read.QueryRow("SELECT id FROM accounts WHERE type = 1 AND project_id = ?", w.id).Scan(&id); err != nil {
		t.Fatal(err)
	}
	home := w.home()
	has(t, home, `id="home.custody.`+id+`"`)
	has(t, home, `<b id="home.custodyBalance.`+id+`">0.00 <span id="home.custodyBalance.`+id+`.riyal" class="riyal" role="img" aria-label="ر.س">`+"\u20C1"+`</span></b>`)
	lacks(t, home, `id="home.custody.`+w.account+`"`)
}

func TestWeb_R165_WhatWaitsShowsOnlyToWhoeverMayApprove(t *testing.T) {
	w := newWorking(t)
	w.sent(50)
	member, _ := w.Person("User B")
	if code, answer := w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token); code >= 300 {
		t.Fatalf("adding: %d %v", code, answer)
	}
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	home := browser.Send("POST", "/project/"+w.id, nil).Body.String()
	has(t, home, `id="summary.card"`)
	lacks(t, home, `id="summary.pending"`)
	has(t, w.home(), `id="summary.pending"`)
}

func TestWeb_R165_AProjectOneMayNotOpenIsNotChosen(t *testing.T) {
	w := newWorking(t)
	if code := w.browser.Send("POST", "/project/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a project not theirs: %d", code)
	}
	browser, _ := signedIn(t, w.API, "User B")
	if code := browser.Send("POST", "/project/"+w.id, nil).Code; code != http.StatusNotFound {
		t.Errorf("another's project: %d", code)
	}
}

// The owner's web home (23 Nov 2026, findings row 306): the summary always open, with no Hide details, and no entries, which Entries lists; Add
// entry stays for whoever may enter expenses.
func TestWeb_R306_TheHomeShowsTheSummaryAlwaysAndListsNoEntries(t *testing.T) {
	w := newWorking(t)
	w.sent(100)
	home := w.home()
	has(t, home, `<section id="summary.card" class="card summary">`)
	has(t, home, `<button id="home.addEntry.`+w.id+`" class="primary small" type="button" title="`)
	lacks(t, home, `id="home.addEntry.`+w.id+`" class="primary small" type="button" disabled`)
	for _, gone := range []string{`id="home.collapse"`, `id="web.view.summary"`, `<tr id="entries.row.`, `id="home.entriesHeading.`, `id="home.moreEntries.`} {
		lacks(t, home, gone)
	}
	has(t, w.browser.Send("GET", "/tab/entries", nil).Body.String(), `<tr id="entries.row.`)
}

// The status bar holds the web's version at its start, the host in its middle and My account at its end, which opens My history, Shared
// settings and Sign out; Shared settings leaves the side menu and My history and Sign out the top bar; the status bar is always shown, so
// Sign out always can be reached, whatever an older View menu kept (findings row 306).
func TestWeb_R306_MyAccountInTheStatusBarHoldsMyHistorySharedSettingsAndSignOut(t *testing.T) {
	w := newWorking(t)
	page := w.home()
	host, account := strings.Index(page, `id="web.host"`), strings.Index(page, `id="web.account"`)
	if host < 0 || account < host {
		t.Errorf("the host, then My account: %d, %d", host, account)
	}
	lacks(t, page, `id="appVersion.line"`)
	has(t, page[strings.Index(page, `id="web.settingsMenu"`):], `id="sharedSettings.version"`)
	has(t, page, `<button id="web.account" class="account" type="button" popovertarget="web.accountMenu" aria-haspopup="menu"><span id="web.account.name">حسابي</span>`)
	has(t, page, `<span id="web.account.arrow" class="arrow" aria-hidden="true">»</span>`)
	has(t, page, `<b id="web.accountMenu.name">User A</b>`)
	has(t, page, `<div id="web.accountMenu" class="menu-pop account-menu" popover>`)
	has(t, page, `<button id="web.sharedSettings" class="choice sub-head" type="button" aria-haspopup="menu">`)
	has(t, page, `<button id="myAccount.signOut" class="choice sign-out" type="button" hx-post="/sign-out"`)
	if settings, signOut := strings.Index(page, `id="web.sharedSettings"`), strings.Index(page, `id="myAccount.signOut"`); settings > signOut {
		t.Error("Sign out stands last, apart from the rest")
	}
	top := page[strings.Index(page, `id="web.topBar"`):strings.Index(page, `</header>`)]
	for _, gone := range []string{`id="web.person"`, `id="web.myHistory"`, `id="myAccount.signOut"`} {
		lacks(t, top, gone)
	}
	has(t, top, `id="web.notifications"`)
	lacks(t, page, `id="web.item.settings"`)
	if code := w.browser.Send("GET", "/tab/settings", nil).Code; code != http.StatusNotFound {
		t.Errorf("Settings has no tab of its own now: %d", code)
	}
	kept := "redix_access=" + w.browser.Cookie("redix_access") + "; redix_refresh=" + w.browser.Cookie("redix_refresh") +
		"; redix_project=" + w.browser.Cookie("redix_project") + "; redix_view=top=1&status=0&side=1&summary=0&width=248"
	older := w.browser.Send("GET", "/", nil, "Cookie", kept).Body.String()
	has(t, older, `<input type="checkbox" id="web.view.statusBar" name="status">`)
	has(t, older, `<section id="summary.card" class="card summary">`)
	lacks(t, w.Browser().Send("GET", "/", nil).Body.String(), `id="web.account"`)
}

func TestWeb_R165_TheHomeAnswersAFailingDatabaseWith500(t *testing.T) {
	w := newWorking(t)
	w.sent(50)
	w.home()
	for _, step := range []struct{ method, path string }{{"GET", "/"}, {"GET", "/tab/home"}, {"POST", "/project/" + w.id}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, step.method, step.path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", step.method, step.path, n, answered.Code)
			}
		}
	}
}

func TestWeb_R165_EveryIdOnTheHomeIsTheOnlyOne(t *testing.T) {
	w := newWorking(t)
	w.sent(50)
	w.home()
	page := w.browser.Send("GET", "/", nil).Body.String()
	seen := map[string]bool{}
	for _, id := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(page, -1) {
		if seen[id[1]] {
			t.Errorf("the id %q is on two elements", id[1])
		}
		seen[id[1]] = true
	}
	if len(seen) < 40 {
		t.Errorf("only %d ids", len(seen))
	}
}

// registration is a whole Register new project form, as a person fills it in.
func registration() url.Values {
	return url.Values{"name": {"مشروع د"}, "description": {""}, "startDate": {"2026-11-21"}, "unit": {"A1", "A2"}}
}

// redix-api #190 R15: Register new project is a signed-in person's, from the projects' list alone; whoever is not signed in is asked to.
func TestWeb_R164_R190_R15_RegisterNewProjectIsASignedInPersonsAlone(t *testing.T) {
	api := testapi.New(t)
	has(t, api.Browser().Send("GET", "/tab/registerProject", nil).Body.String(), `id="signIn.login"`)
	has(t, api.Browser().Send("POST", "/register", registration()).Body.String(), `id="signIn.login"`)
	if got := api.Count("SELECT count(*) FROM projects WHERE name = 'مشروع د'"); got != 0 {
		t.Errorf("%d projects", got)
	}
	browser, _ := signedIn(t, api, "User A")
	form := browser.Send("GET", "/tab/registerProject", nil).Body.String()
	for _, key := range []string{"newProject.title", "newProject.name", "newProject.startDate", "newProject.unitName", "newProject.addUnit", "newProject.submit",
		"newProject.cancel"} {
		has(t, form, `id="`+key+`"`)
	}
	has(t, form, `value="2026-11-`)
	lacks(t, form, "artner")
}

// redix-api #107 D4, R5, R8: registration checks what HTML can before sending, its numbers the API's own: the project's name, description and
// units.
func TestWeb_R107_RegistrationHoldsTheBrowserToTheAPIsLimits(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	form := browser.Send("GET", "/tab/registerProject", nil).Body.String()
	has(t, form, `name="name" autofocus required maxlength="100"`)
	has(t, form, `name="description" maxlength="2000"`)
	has(t, form, `name="unitName" maxlength="100"`)
}

func TestWeb_R164_ARefusalAnswersTheFormWithTheAppsWordsAndKeepsWhatWasTyped(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	for _, step := range []struct {
		change func(url.Values)
		says   string
	}{
		{func(form url.Values) { form.Set("name", "") }, "اكتب اسماً من 1 إلى 100 حرف."},
		{func(form url.Values) { form["unit"] = []string{"A1", "A1"} }, "توجد وحدة بهذا الاسم في هذا المشروع."},
	} {
		form := registration()
		step.change(form)
		refused := browser.Send("POST", "/register", form).Body.String()
		has(t, refused, step.says)
		has(t, refused, `<input type="hidden" name="unit" value="A1">`)
	}
}

func TestWeb_R164_AddAndRemoveAnswerTheListAlone(t *testing.T) {
	browser := testapi.New(t).Browser()
	added := browser.Send("POST", "/register/units", url.Values{"unit": {"A1"}, "unitName": {" A2 "}}).Body.String()
	has(t, added, `<fieldset id="newProject.units" class="list-field">`)
	has(t, added, `<input type="hidden" name="unit" value="A1">`)
	has(t, added, `<input type="hidden" name="unit" value="A2">`)
	lacks(t, added, `id="newProject.name"`)
	removed := browser.Send("POST", "/register/units", url.Values{"unit": {"A1", "A2"}, "unitName": {"A3"}, "remove": {"0"}}).Body.String()
	lacks(t, removed, `value="A1"`)
	lacks(t, removed, `value="A3"`)
	has(t, removed, `<span id="newProject.unit.0" class="chip">`)
	blank := browser.Send("POST", "/register/units", url.Values{"unitName": {"  "}}).Body.String()
	lacks(t, blank, `class="chip"`)
	if code := browser.Send("POST", "/register/partners", nil).Code; code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		t.Errorf("a list the form has not: %d", code)
	}
	browser.EachCallFails("POST", "/register/units", url.Values{"unitName": {"A1"}})
}

func TestWeb_R164_EveryIdOnTheRegisterFormIsTheOnlyOneAndNoneIsTheFrames(t *testing.T) {
	form := registration()
	form.Set("name", "")
	browser, _ := signedIn(t, testapi.New(t), "User A")
	fragment := browser.Send("POST", "/register", form).Body.String()
	seen := map[string]bool{}
	for _, id := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(fragment, -1) {
		if seen[id[1]] || strings.HasPrefix(id[1], "web.") || id[1] == "appVersion.line" {
			t.Errorf("the id %q is on two elements", id[1])
		}
		seen[id[1]] = true
	}
	if len(seen) < 15 {
		t.Errorf("only %d ids", len(seen))
	}
}

func TestWeb_R165_AC37_1_TheStarMakesAProjectTheDefaultAndAgainClearsIt(t *testing.T) {
	w := newWorking(t)
	starred := w.browser.Send("POST", "/project/"+w.id+"/default", nil)
	if starred.Code != http.StatusOK {
		t.Fatalf("starring: %d", starred.Code)
	}
	has(t, starred.Body.String(), `aria-pressed="true"`)
	has(t, starred.Body.String(), `<p id="web.projects.notice" class="notice" role="status">مشروع A هو مشروعك الافتراضي الآن، ويُفتح عند الدخول.</p>`)
	lacks(t, starred.Body.String(), `id="web.shell"`)
	again := w.Browser()
	again.SignIn(testapi.EmailOf(w.manager))
	has(t, again.Send("GET", "/", nil).Body.String(), `<h2 id="home.title">مشروع A</h2>`)
	cleared := w.browser.Send("POST", "/project/"+w.id+"/default", nil).Body.String()
	has(t, cleared, `aria-pressed="false"`)
	lacks(t, cleared, `id="web.projects.notice"`)
	if got := w.Count(`SELECT count(*) FROM user_default_projects`); got != 0 {
		t.Errorf("the default is cleared: %d left", got)
	}
	if code := w.browser.Send("POST", "/project/"+uuid.NewString()+"/default", nil).Code; code != http.StatusNotFound {
		t.Errorf("starring a project not theirs: %d", code)
	}
}

func TestWeb_R165_StarringAnswersAFailingDatabaseWith500(t *testing.T) {
	w := newWorking(t)
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/project/"+w.id+"/default", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("starring with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

// approved records an entry of amount and approves it; it is the entry's id.
func (w working) approved(amount int) string {
	w.t.Helper()
	id := w.sent(amount)
	if code, answer := w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+id+`"]}`, w.token); code != http.StatusOK {
		w.t.Fatalf("approve: %d %v", code, answer)
	}
	return id
}

// listed is the Entries tab as the manager's browser asks it with query, after choosing the project.
func (w working) listed(query string) string {
	w.t.Helper()
	answered := w.browser.Send("GET", "/tab/entries"+query, nil)
	if answered.Code != http.StatusOK {
		w.t.Fatalf("the list: %d", answered.Code)
	}
	return answered.Body.String()
}

func TestWeb_R166_UC028_TheListShowsWhatTheCallerSeesAndTheFiltersNarrowIt(t *testing.T) {
	w := newWorking(t)
	approved, waiting := w.approved(100), w.sent(50)
	w.home()
	all := w.listed("")
	has(t, all, `id="entries.row.`+approved+`"`)
	has(t, all, `id="entries.row.`+waiting+`"`)
	lacks(t, all, `id="entries.clear"`)
	onlyApproved := w.listed("?statuses=approved")
	has(t, onlyApproved, `id="entries.row.`+approved+`"`)
	lacks(t, onlyApproved, `id="entries.row.`+waiting+`"`)
	has(t, onlyApproved, `type="checkbox" name="statuses" value="approved" checked>`)
	has(t, onlyApproved, `id="entries.clear"`)
	byAmount := w.listed("?text=50")
	has(t, byAmount, `id="entries.row.`+waiting+`"`)
	lacks(t, byAmount, `id="entries.row.`+approved+`"`)
	has(t, w.listed("?kinds=revenue"), `<p id="entries.empty" class="empty">لا قيود بعد.</p>`)
	has(t, w.listed("?mine=true"), `id="entries.row.`+approved+`"`)
	lacks(t, w.listed("?from=2026-11-11"), `id="entries.row.`)
	has(t, w.listed("?from=2026-11-10&to=2026-11-10"), `id="entries.row.`+waiting+`"`)
}

func TestWeb_R166_ShowMoreAddsAPageWithTheSameFilters(t *testing.T) {
	w := newWorking(t)
	for range 31 {
		w.sent(10)
	}
	w.home()
	first := w.listed("")
	if got := strings.Count(first, `id="entries.row.`); got != 30 {
		t.Errorf("the first page holds %d", got)
	}
	has(t, first, `hx-include="[id='entries.filters']" hx-target="[id='entries.rows']" hx-swap="beforeend"`)
	asked := regexp.MustCompile(`hx-get="/entries-more\?before=([0-9a-f-]+)"`).FindStringSubmatch(first)
	if asked == nil || !strings.Contains(first, `<tr id="entries.row.`+asked[1]+`"`) {
		t.Fatalf("Show more asks after no row shown: %v", asked)
	}
	second := w.browser.Send("GET", "/entries-more?before="+asked[1], nil).Body.String()
	if got := strings.Count(second, `id="entries.row.`); got != 1 {
		t.Errorf("findings row 383: the next page holds %d, not the one entry after those shown", got)
	}
	has(t, second, `<button id="entries.more" hx-swap-oob="delete"></button>`)
	if filtered := w.browser.Send("GET", "/entries-more?before="+asked[1]+"&statuses=approved", nil).Body.String(); strings.Contains(filtered, `id="entries.row.`) {
		t.Error("the next page drops the list's filters")
	}
}

// The list and its next page answer a failing database with 500; with no project the list is the projects, and a next page, as one after an
// entry the project does not hold, is not found.
func TestWeb_R166_TheListAnswersAFailingDatabaseWith500AndWithNoProjectTheProjects(t *testing.T) {
	w := newWorking(t)
	last := w.approved(100)
	has(t, w.listed(""), `id="projects.title"`)
	if code := w.browser.Send("GET", "/entries-more?before="+last, nil).Code; code != http.StatusNotFound {
		t.Errorf("a next page with no project: %d", code)
	}
	w.home()
	if code := w.browser.Send("GET", "/entries-more?before="+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a next page after an entry the project does not hold: %d", code)
	}
	for _, path := range []string{"/tab/entries?statuses=approved", "/entries-more?before=" + last} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "GET", path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", path, n, answered.Code)
			}
		}
	}
}

func TestWeb_R166_ARowOpensItsEntryInTheDetailsPanel(t *testing.T) {
	w := newWorking(t)
	id := w.approved(100)
	w.home()
	list := w.listed("")
	has(t, list, `hx-get="/details/entry/`+id+`" hx-target="[id='web.details']"`)
	has(t, list, `<aside id="web.details" class="details" aria-live="polite" hx-swap-oob="true"></aside>`)
	panel := w.browser.Send("GET", "/details/entry/"+id, nil)
	if panel.Code != http.StatusOK {
		t.Fatalf("the panel: %d", panel.Code)
	}
	has(t, panel.Body.String(), `<h3 id="entry.title">قيد `)
	has(t, panel.Body.String(), `<dd id="entry.amount" class="money">100.00</dd>`)
	has(t, panel.Body.String(), `class="state approved">معتمد</span>`)
	has(t, panel.Body.String(), `أدخله User A`)
	lacks(t, panel.Body.String(), `id="entry.reason"`)
	if code := w.browser.Send("GET", "/details/entry/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("an entry there is none of: %d", code)
	}
}

func TestWeb_R166_ARejectedEntrySaysWhy(t *testing.T) {
	w := newWorking(t)
	id := w.sent(40)
	if code, answer := w.Ask("POST", w.path+"/entries/"+id+"/reject", `{"reason":"الفاتورة غير واضحة"}`, w.token); code >= 300 {
		t.Fatalf("reject: %d %v", code, answer)
	}
	w.home()
	has(t, w.browser.Send("GET", "/details/entry/"+id, nil).Body.String(), `<dd id="entry.reason" class="refused">الفاتورة غير واضحة</dd>`)
}

func TestWeb_R166_AnEntryOfAnotherProjectIsNotShown(t *testing.T) {
	w := newWorking(t)
	id := w.sent(40)
	browser, _ := signedIn(t, w.API, "User B")
	if code := browser.Send("GET", "/details/entry/"+id, nil).Code; code != http.StatusNotFound {
		t.Errorf("another project's entry: %d", code)
	}
}

func TestWeb_R166_ThePanelAnswersAFailingDatabaseWith500(t *testing.T) {
	w := newWorking(t)
	id := w.sent(40)
	w.home()
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/details/entry/"+id, nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("the panel with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

func TestWeb_R166_NewContentIsSettledAtOnceSoItsTriggersHearTheFirstKey(t *testing.T) {
	has(t, testapi.New(t).Browser().Send("GET", "/", nil).Body.String(), `&#34;defaultSettleDelay&#34;:0}`)
}

// drafted records an entry of amount into the item's table as a draft, not sent; it is the entry's id.
func (w working) drafted(amount int) string {
	w.t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","movement":"plus","amount":` + strconv.Itoa(amount) + `,"accountId":"` +
		w.account + `","paymentMethodId":"` + w.method + `","description":"","columnValues":{},"submit":false}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		w.t.Fatalf("drafting: %d %v", code, answer)
	}
	return id
}

// statusOf is the entry's status as kept.
func (w working) statusOf(id string) int {
	w.t.Helper()
	var status int
	if err := w.Database.Read.QueryRow("SELECT status FROM entries WHERE id = ?", id).Scan(&status); err != nil {
		w.t.Fatal(err)
	}
	return status
}

func TestWeb_R166_FR19_TheManagerApprovesFromThePanelAndTheRowFollows(t *testing.T) {
	w := newWorking(t)
	id := w.sent(40)
	w.home()
	panel := w.browser.Send("GET", "/details/entry/"+id, nil).Body.String()
	has(t, panel, `hx-post="/entry/`+id+`/approve"`)
	lacks(t, panel, `id="entry.approve" class="primary small" type="button" disabled`)
	approved := w.browser.Send("POST", "/entry/"+id+"/approve", nil)
	if approved.Code != http.StatusOK {
		t.Fatalf("approving: %d", approved.Code)
	}
	has(t, approved.Body.String(), `class="state approved">معتمد</span>`)
	has(t, approved.Body.String(), `<tr id="entries.row.`+id+`" tabindex="0" aria-selected="false" hx-get="/details/entry/`+id+`" hx-target="[id='web.details']" hx-swap-oob="true">`)
	if w.statusOf(id) != 2 {
		t.Errorf("the entry is approved: %d", w.statusOf(id))
	}
	again := w.browser.Send("POST", "/entry/"+id+"/approve", nil).Body.String()
	has(t, again, `<p id="entry.refusal" class="refusal details-say" role="alert">قرر أحدهم هذا القيد من قبل.</p>`)
}

func TestWeb_R166_ADraftIsSentAndTheRemovedOneLeavesTheList(t *testing.T) {
	w := newWorking(t)
	draft, approved := w.drafted(30), w.approved(70)
	w.home()
	lacks(t, w.browser.Send("GET", "/details/entry/"+approved+"?asking=remove", nil).Body.String(), `id="entry.ask"`)
	if code, answer := w.Ask("POST", w.path+"/users/"+w.manager.String()+"/permissions/RemoveApprovedEntries", ``, w.token); code >= 300 {
		t.Fatalf("ticking: %d %v", code, answer)
	}
	has(t, w.browser.Send("GET", "/details/entry/"+draft, nil).Body.String(), `hx-post="/entry/`+draft+`/send"`)
	sent := w.browser.Send("POST", "/entry/"+draft+"/send", nil).Body.String()
	has(t, sent, `<p id="entry.notice" class="notice details-say" role="status">أُرسل للاعتماد.</p>`)
	has(t, sent, `class="state pendingApproval">بانتظار الاعتماد</span>`)
	asking := w.browser.Send("GET", "/details/entry/"+approved+"?asking=remove", nil).Body.String()
	has(t, asking, "حذف هذا القيد المعتمد؟")
	has(t, asking, `hx-post="/entry/`+approved+`/remove"`)
	removed := w.browser.Send("POST", "/entry/"+approved+"/remove", nil).Body.String()
	has(t, removed, `<h3 id="entry.title">حُذف.</h3>`)
	has(t, removed, `<template><tr id="entries.row.`+approved+`" hx-swap-oob="delete"></tr></template>`)
	if w.statusOf(approved) != 4 {
		t.Errorf("the approved entry is removed softly: %d", w.statusOf(approved))
	}
}

func TestWeb_R166_AnActionIsGatedAsTheAppsRouteIs(t *testing.T) {
	w := newWorking(t)
	id := w.sent(40)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	has(t, browser.Send("GET", "/details/entry/"+id, nil).Body.String(), `id="entry.approve" class="primary small" type="button" disabled`)
	if code := browser.Send("POST", "/entry/"+id+"/approve", nil).Code; code != http.StatusForbidden {
		t.Errorf("approving without the permission: %d", code)
	}
	if w.statusOf(id) != 1 {
		t.Errorf("the entry still waits: %d", w.statusOf(id))
	}
	w.home()
	if code := w.browser.Send("POST", "/entry/"+id+"/archive", nil).Code; code != http.StatusNotFound {
		t.Errorf("an action there is none of: %d", code)
	}
	w.browser.Send("POST", "/entry/"+id+"/approve", nil)
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	has(t, w.browser.Send("POST", "/entry/"+id+"/remove", nil).Body.String(), "هذا المشروع منتهٍ، فلا يمكن تغييره.")
	if w.statusOf(id) != 2 {
		t.Errorf("a finished project's entry stays approved: %d", w.statusOf(id))
	}
}

func TestWeb_R166_AnActionAnswersAFailingDatabaseWith500(t *testing.T) {
	w := newWorking(t)
	id := w.sent(40)
	w.home()
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/entry/"+id+"/approve", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("approving with the database failing at its call %d answers %d", n, answered.Code)
		}
		if w.statusOf(id) != 1 {
			t.Errorf("an approval failing at its call %d keeps nothing: %d", n, w.statusOf(id))
		}
	}
}

// typedEntry is Add entry's form as a person fills it for the item's table, with amount, sent for approval when send is true.
func (w working) typedEntry(amount string, send bool) url.Values {
	submit := "draft"
	if send {
		submit = "send"
	}
	return url.Values{"table": {w.item + ":" + w.table}, "description": {"دفعة"}, "date": {"2026-11-10"}, "movement": {"plus"}, "amount": {amount}, "method": {w.method},
		"account": {w.account}, "submit": {submit}}
}

// entriesKept is how many entries of the project are kept with status.
func (w working) entriesKept(status int) int {
	w.t.Helper()
	var count int
	if err := w.Database.Read.QueryRow("SELECT count(*) FROM entries WHERE project_id = ? AND status = ?", w.id, status).Scan(&count); err != nil {
		w.t.Fatal(err)
	}
	return count
}

func TestWeb_R166_UC022_AddEntryRecordsThroughTheAppsRuleAndShowsTheEntry(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/tab/entries", nil).Body.String(), `hx-get="/tab/addEntry"`)
	form := w.browser.Send("GET", "/tab/addEntry", nil).Body.String()
	has(t, form, `value="`+w.item+":"+w.table+`">التسليح</option>`)
	has(t, form, `id="payment.method.`+w.method+`"`)
	has(t, form, `id="payment.account.`+w.account+`"`)
	has(t, form, `id="addEntry.supplier"`)
	sent := w.browser.Send("POST", "/entry", w.typedEntry("1,200", true)).Body.String()
	has(t, sent, `<p id="addEntry.message" class="notice wide" role="status">أُرسل للاعتماد.</p>`)
	has(t, sent, `<aside id="web.details" class="details" aria-live="polite" hx-swap-oob="true">`)
	has(t, sent, `<dd id="entry.amount" class="money">1,200.00</dd>`)
	lacks(t, sent, `value="1,200"`)
	if w.entriesKept(1) != 1 {
		t.Errorf("one entry waits: %d", w.entriesKept(1))
	}
	has(t, w.browser.Send("POST", "/entry", w.typedEntry("75", false)).Body.String(), "حُفظ كمسودة.")
	if w.entriesKept(0) != 1 {
		t.Errorf("one draft is kept: %d", w.entriesKept(0))
	}
}

func TestWeb_R166_UC022_AddEntrySaysWhyNotAndKeepsWhatWasTyped(t *testing.T) {
	w := newWorking(t)
	w.home()
	for amount, word := range map[string]string{"abc": "أدخل مبلغاً أكبر من صفر", "": "أدخل مبلغاً أكبر من صفر"} {
		refused := w.browser.Send("POST", "/entry", w.typedEntry(amount, true)).Body.String()
		has(t, refused, word)
		has(t, refused, `<input id="addEntry.description" name="description" maxlength="2000" value="دفعة">`)
		has(t, refused, `value="`+amount+`" aria-invalid="true"`)
	}
	early := w.typedEntry("50", true)
	early.Set("date", "2026-10-01")
	has(t, w.browser.Send("POST", "/entry", early).Body.String(), `<p id="addEntry.message" class="refusal wide" role="alert">`)
	if w.entriesKept(0)+w.entriesKept(1) != 0 {
		t.Errorf("a refused entry is not kept: %d", w.entriesKept(0)+w.entriesKept(1))
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	finished := w.browser.Send("POST", "/entry", w.typedEntry("50", true)).Body.String()
	has(t, finished, "هذا المشروع منتهٍ، ولا يمكن تغيير شيء فيه.")
	has(t, w.browser.Send("GET", "/tab/entries", nil).Body.String(), `id="entries.new" class="primary small" type="button" disabled`)
	if w.entriesKept(1) != 0 {
		t.Errorf("a finished project records nothing: %d", w.entriesKept(1))
	}
}

func TestWeb_R166_AddEntryAnswersAFailingDatabaseWith500(t *testing.T) {
	w := newWorking(t)
	w.home()
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/entry", w.typedEntry("40", true))
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("recording with the database failing at its call %d answers %d", n, answered.Code)
		}
		if w.entriesKept(1) != 0 {
			t.Fatalf("an entry failing at its call %d keeps nothing: %d", n, w.entriesKept(1))
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/tab/addEntry", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("drawing Add entry with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

// amountOf is the entry's amount as kept, as the lists write it.
func (w working) amountOf(id string) string {
	w.t.Helper()
	var amount string
	if err := w.Database.Read.QueryRow("SELECT amount FROM entries WHERE id = ?", id).Scan(&amount); err != nil {
		w.t.Fatal(err)
	}
	return amount
}

func TestWeb_R166_UC033_ChangeFillsTheFormAndSavesThroughTheAppsRule(t *testing.T) {
	w := newWorking(t)
	draft := w.drafted(30)
	w.home()
	has(t, w.browser.Send("GET", "/details/entry/"+draft, nil).Body.String(), `hx-get="/tab/changeEntry?entry=`+draft+`"`)
	form := w.browser.Send("GET", "/tab/changeEntry?entry="+draft, nil).Body.String()
	has(t, form, `<h2 id="addEntry.title">تعديل</h2>`)
	has(t, form, `value="`+w.item+":"+w.table+`" selected>التسليح</option>`)
	has(t, form, `<input id="addEntry.amount" name="amount" inputmode="decimal" pattern="[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" value="30">`)
	has(t, form, `hx-post="/entry/`+draft+`"`)
	has(t, form, `type="radio" name="movement" value="plus" checked`)
	lacks(t, form, `type="radio" name="movement" value="minus" checked`)
	changed := w.browser.Send("POST", "/entry/"+draft, w.typedEntry("45", true)).Body.String()
	has(t, changed, "أُرسل للاعتماد.")
	if w.statusOf(draft) != 1 || !strings.HasPrefix(w.amountOf(draft), "45") {
		t.Errorf("the draft is changed and sent: status %d, amount %s", w.statusOf(draft), w.amountOf(draft))
	}
}

// redix-api #193 R47, R48: a new entry's movement type starts empty and is needed, though the amount is typed; what is taken out is kept below zero, and opened to
// change it shows the amount as typed and «سحب مبلغ».
func TestWeb_R193_R47_R48_AddEntryAsksTheMovementTypeAndChangeEntryShowsIt(t *testing.T) {
	w := newWorking(t)
	w.home()
	form := w.browser.Send("GET", "/tab/addEntry?table="+w.item+":"+w.table, nil).Body.String()
	for _, movement := range []string{"plus", "minus"} {
		has(t, form, `<input id="addEntry.movement.`+movement+`.input" type="radio" name="movement" value="`+movement+`"`)
		lacks(t, form, `name="movement" value="`+movement+`" checked`)
	}
	typed := w.typedEntry("45", false)
	typed.Del("movement")
	before := w.Count("SELECT count(*) FROM entries")
	refused := w.browser.Send("POST", "/entry", typed).Body.String()
	has(t, refused, "اختر نوع الحركة: إضافة مبلغ أو سحب مبلغ.")
	has(t, refused, `<fieldset id="addEntry.movement" class="picks wide" aria-invalid="true">`)
	if after := w.Count("SELECT count(*) FROM entries"); after != before {
		t.Errorf("an entry that says no movement was kept: %d", after-before)
	}
	typed.Set("movement", "minus")
	typed.Set("description", "إرجاع حديد")
	has(t, w.browser.Send("POST", "/entry", typed).Body.String(), "حُفظ كمسودة.")
	draft := w.one("SELECT id FROM entries WHERE amount < 0")
	opened := w.browser.Send("GET", "/tab/changeEntry?entry="+draft, nil).Body.String()
	has(t, opened, `value="45"`)
	has(t, opened, `type="radio" name="movement" value="minus" checked`)
}

// Change entry keeps only its entry: pressed again, or after a reload, it opens on the entry as it stands, never on what its form had typed
// (findings row 301).
func TestWeb_R301_ChangeEntryOpensAgainOnItsEntryAsItStands(t *testing.T) {
	w := newWorking(t)
	draft := w.drafted(30)
	w.home()
	typed := w.typedEntry("99", false)
	typed.Set("entry", draft)
	has(t, w.browser.Send("GET", "/tab/changeEntry?"+typed.Encode(), nil).Body.String(), `<input id="addEntry.amount" name="amount" inputmode="decimal" pattern="[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" value="99">`)
	w.browser.Send("GET", "/tab/home", nil)
	again := w.browser.Send("GET", "/tab/changeEntry", nil).Body.String()
	has(t, again, `<h2 id="addEntry.title">تعديل</h2>`)
	has(t, again, `<input id="addEntry.amount" name="amount" inputmode="decimal" pattern="[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" value="30">`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `id="web.tab.changeEntry"`)
}

// An item's report and a periodic report keep what they were opened for: pressed again after another tab, or after a reload, they show the same
// item, contract, table or report, never "تعذر تنفيذ ذلك." (findings row 327); an item's report tab is called by its item (the owner's
// redesign, 23 Nov 2026).
func TestWeb_R327_AReportTabOpensAgainOnWhatItWasOpenedFor(t *testing.T) {
	w := newWorking(t)
	w.funded(1000)
	w.approved(300)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	contract := w.contract(builder, `"value":1000,"isOpenValue":false`)
	w.paid(contract, 200, true)
	w.home()
	w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil)
	w.browser.Send("GET", "/tab/expenses", nil)
	has(t, w.browser.Send("GET", "/tab/itemReport", nil).Body.String(), `<h2 id="itemReport.title">التسليح</h2>`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<h2 id="itemReport.title">التسليح</h2>`)
	w.browser.Send("GET", "/tab/itemReport?contract="+contract, nil)
	w.browser.Send("GET", "/tab/expenses", nil)
	byContract := w.browser.Send("GET", "/tab/itemReport", nil).Body.String()
	has(t, byContract, `itemReport.rows.`+contract)
	lacks(t, byContract, `itemReport.notFound`)
	w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+w.table, nil)
	w.browser.Send("GET", "/tab/expenses", nil)
	has(t, w.browser.Send("GET", "/tab/itemReport", nil).Body.String(), `<h2 id="itemReport.title">التسليح</h2>`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/itemReport" hx-target="[id='web.content']">التسليح</button>`)
	w.browser.Send("POST", "/reports/issue", nil)
	w.browser.Send("GET", "/tab/periodicReport?number=1", nil)
	w.browser.Send("GET", "/tab/reports", nil)
	has(t, w.browser.Send("GET", "/tab/periodicReport", nil).Body.String(), `<h2 id="periodicReport.title">تقرير رقم 1 · `)
}

// UC-033 BR-11: an approved entry is not changed.
func TestWeb_R166_UC033_AnApprovedEntryIsNotChanged(t *testing.T) {
	w := newWorking(t)
	approved := w.approved(70)
	w.home()
	has(t, w.browser.Send("GET", "/tab/changeEntry?entry="+approved, nil).Body.String(), "هذا القيد لم يعد هنا.")
	has(t, w.browser.Send("POST", "/entry/"+approved, w.typedEntry("45", true)).Body.String(), "فلم يُطبَّق تعديلك.")
	if !strings.HasPrefix(w.amountOf(approved), "70") {
		t.Errorf("an approved entry keeps its amount: %s", w.amountOf(approved))
	}
	if code := w.browser.Send("POST", "/entry/"+uuid.NewString(), w.typedEntry("45", true)).Code; code != http.StatusNotFound {
		t.Errorf("changing an entry there is none of: %d", code)
	}
}

func TestWeb_R166_ChangeAnswersAFailingDatabaseWith500(t *testing.T) {
	w := newWorking(t)
	draft := w.drafted(30)
	w.home()
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/tab/changeEntry?entry="+draft, nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("drawing Change with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/entry/"+draft, w.typedEntry("45", true))
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("changing with the database failing at its call %d answers %d", n, answered.Code)
		}
		if w.statusOf(draft) != 0 {
			t.Fatalf("a change failing at its call %d keeps nothing: %d", n, w.statusOf(draft))
		}
	}
}

func TestWeb_R166_UC033_FixFillsARejectedEntryWithItsColumns(t *testing.T) {
	w := newWorking(t)
	id, quantity := uuid.Must(uuid.NewV7()).String(), w.Column(w.token, w.path, testapi.PurchasesSet, "العدد")["key"].(string)
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","movement":"plus","amount":60,"accountId":"` + w.account +
		`","paymentMethodId":"` + w.method + `","description":"","columnValues":{"` + quantity + `":"3"},"submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		t.Fatalf("recording: %d %v", code, answer)
	}
	if code, answer := w.Ask("POST", w.path+"/entries/"+id+"/reject", `{"reason":"الفاتورة غير واضحة"}`, w.token); code >= 300 {
		t.Fatalf("rejecting: %d %v", code, answer)
	}
	w.home()
	form := w.browser.Send("GET", "/tab/changeEntry?entry="+id, nil).Body.String()
	has(t, form, `<h2 id="addEntry.title">تعديل وإعادة إرسال</h2>`)
	has(t, form, `<input id="addEntry.column.`+quantity+`" name="column.`+quantity+`" inputmode="decimal" pattern="[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" value="3">`)
}

// UC-022 BR-04, FR-13: a contract payment shows the contract's value, what is paid and what remains after it, warns past the value and still
// saves; outside the contract it takes nothing from what remains.
func TestWeb_R166_BR04_AContractPaymentShowsTheContractsFiguresAsTheAmountChanges(t *testing.T) {
	w := newWorking(t)
	_, supplier := w.Ask("POST", w.path+"/suppliers", `{"name":"مؤسسة الإتقان"}`, w.token)
	if code, answer := w.Ask("POST", w.path+"/contracts", `{"supplierId":"`+testapi.Field(supplier, "id").(string)+`","itemId":"`+w.item+`","setId":"`+w.SetID(w.token, w.path, testapi.PaymentsSet)+`","value":1000,"isOpenValue":false}`,
		w.token); code >= 300 {
		t.Fatalf("the contract: %d %v", code, answer)
	}
	var contract string
	if err := w.Database.Read.QueryRow("SELECT id FROM contracts").Scan(&contract); err != nil {
		t.Fatal(err)
	}
	w.home()
	table := w.item + ":" + contract
	form := w.browser.Send("GET", "/tab/addEntry?table="+table, nil).Body.String()
	has(t, form, `<dd id="addEntry.value" class="money">1,000.00</dd>`)
	has(t, form, `<dd id="addEntry.remaining" class="money">1,000.00</dd>`)
	has(t, form, `hx-get="/entry-figures"`)
	over := w.browser.Send("GET", "/entry-figures?table="+table+"&movement=plus&amount=1200", nil).Body.String()
	has(t, over, `id="addEntry.overrun"`)
	has(t, over, `<dd id="addEntry.remaining" class="money refused">(200.00)</dd>`)
	has(t, over, `<progress id="addEntry.progress" class="bar" max="100" value="100">`)
	outside := w.browser.Send("GET", "/entry-figures?table="+table+"&movement=plus&amount=1200&outside=true", nil).Body.String()
	has(t, outside, `<dd id="addEntry.remaining" class="money">1,000.00</dd>`)
	lacks(t, outside, `id="addEntry.overrun"`)
	half := w.browser.Send("GET", "/entry-figures?table="+table+"&movement=plus&amount=500", nil).Body.String()
	has(t, half, `<dd id="addEntry.remaining" class="money">500.00</dd>`)
	has(t, half, `value="50"`)
	taken := w.browser.Send("GET", "/entry-figures?table="+table+"&movement=minus&amount=500", nil).Body.String()
	has(t, taken, `<dd id="addEntry.remaining" class="money">1,500.00</dd>`)
	typed := url.Values{"table": {table}, "date": {"2026-11-10"}, "movement": {"plus"}, "amount": {"1200"}, "method": {w.method}, "account": {w.account}, "submit": {"send"}}
	has(t, w.browser.Send("POST", "/entry", typed).Body.String(), "حُفظت، والعقد متجاوَز.")
}

func TestWeb_R167_UC032_ApprovalsListsWhatWaitsFilteredAndSearchedAsTheAppsDo(t *testing.T) {
	w := newWorking(t)
	first, second, decided := w.sent(40), w.sent(70), w.approved(90)
	w.home()
	list := w.browser.Send("GET", "/tab/approvals?search=on", nil).Body.String()
	has(t, list, `id="approvals.card.`+first+`"`)
	has(t, list, `id="approvals.card.`+second+`"`)
	lacks(t, list, `id="approvals.card.`+decided+`"`)
	has(t, list, "الكل · 2")
	has(t, w.browser.Send("GET", "/tab/approvals?filter=contractorPayments", nil).Body.String(), `<p id="approvals.empty" class="empty">لا شيء بانتظار الاعتماد.</p>`)
	searched := w.browser.Send("GET", "/tab/approvals?text=70", nil).Body.String()
	has(t, searched, `id="approvals.card.`+second+`"`)
	lacks(t, searched, `id="approvals.card.`+first+`"`)
}

func TestWeb_R167_FR19_ApproveSelectedApprovesTheTickedOnes(t *testing.T) {
	w := newWorking(t)
	first, second := w.sent(40), w.sent(70)
	w.home()
	w.browser.Send("GET", "/tab/approvals", nil)
	answered := w.browser.Send("POST", "/approvals/approve", url.Values{"entry": {first, uuid.NewString()}})
	if answered.Code != http.StatusOK {
		t.Fatalf("approving the ticked ones: %d", answered.Code)
	}
	lacks(t, answered.Body.String(), `id="approvals.card.`+first+`"`)
	has(t, answered.Body.String(), `id="approvals.card.`+second+`"`)
	if w.statusOf(first) != 2 || w.statusOf(second) != 1 {
		t.Errorf("the ticked one is approved, the other waits: %d %d", w.statusOf(first), w.statusOf(second))
	}
}

func TestWeb_R167_AC19_1_RejectAsksItsReasonAndTheRowLeavesApprovals(t *testing.T) {
	w := newWorking(t)
	id := w.sent(40)
	w.home()
	w.browser.Send("GET", "/tab/approvals", nil)
	has(t, w.browser.Send("GET", "/details/entry/"+id, nil).Body.String(), `hx-get="/details/entry/`+id+`?asking=reject"`)
	asking := w.browser.Send("GET", "/details/entry/"+id+"?asking=reject", nil).Body.String()
	has(t, asking, `id="reasonSheet.reason"`)
	has(t, asking, `value="صورة الفاتورة غير واضحة"`)
	none := w.browser.Send("POST", "/entry/"+id+"/reject", url.Values{"reason": {"  "}}).Body.String()
	has(t, none, "اذكر سبب الرفض.")
	has(t, none, `id="reasonSheet.reason"`)
	rejected := w.browser.Send("POST", "/entry/"+id+"/reject", url.Values{"quick": {"فاتورة مكررة"}}).Body.String()
	has(t, rejected, `<dd id="entry.reason" class="refused">فاتورة مكررة</dd>`)
	has(t, rejected, `<tr id="approvals.card.`+id+`" hx-swap-oob="delete"></tr>`)
	if w.statusOf(id) != 3 {
		t.Errorf("the entry is rejected: %d", w.statusOf(id))
	}
}

func TestWeb_R167_R7_ApprovalsIsLeftOutForWhoeverMayNotApprove(t *testing.T) {
	w := newWorking(t)
	id := w.sent(40)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	shell := browser.Send("POST", "/project/"+w.id, nil).Body.String()
	lacks(t, shell, `id="web.item.approvals"`)
	opened := browser.Send("GET", "/tab/approvals", nil).Body.String()
	lacks(t, opened, `id="approvals.card.`+id+`"`)
	lacks(t, opened, `id="web.tab.approvals"`)
	if code := browser.Send("POST", "/approvals/approve", url.Values{"entry": {id}}).Code; code != http.StatusForbidden {
		t.Errorf("approving the ticked ones without the permission: %d", code)
	}
	if code := browser.Send("POST", "/entry/"+id+"/reject", url.Values{"reason": {"x"}}).Code; code != http.StatusForbidden {
		t.Errorf("rejecting without the permission: %d", code)
	}
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `id="web.item.approvals"`)
}

func TestWeb_R167_ApprovalsAnswersAFailingDatabaseWith500(t *testing.T) {
	w := newWorking(t)
	id := w.sent(40)
	w.home()
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/tab/approvals", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("listing with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/approvals/approve", url.Values{"entry": {id}})
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("approving with the database failing at its call %d answers %d", n, answered.Code)
		}
		if w.statusOf(id) != 1 {
			t.Fatalf("an approval failing at its call %d keeps nothing: %d", n, w.statusOf(id))
		}
	}
}

func TestWeb_R167_TheApprovalHistoryTellsEachDecisionNarrowedAsTheAppsIs(t *testing.T) {
	w := newWorking(t)
	w.approved(90)
	rejected := w.sent(40)
	if code, answer := w.Ask("POST", w.path+"/entries/"+rejected+"/reject", `{"reason":"الفاتورة غير واضحة"}`, w.token); code >= 300 {
		t.Fatalf("rejecting: %d %v", code, answer)
	}
	w.home()
	has(t, w.browser.Send("GET", "/tab/approvals", nil).Body.String(), `hx-get="/tab/approvalHistory"`)
	history := w.browser.Send("GET", "/tab/approvalHistory?search=on", nil).Body.String()
	has(t, history, `class="decision rejected">رفض: التسليح · 40.00، والسبب: الفاتورة غير واضحة</td>`)
	has(t, history, `class="decision approved">اعتماد: التسليح · 90.00</td>`)
	has(t, history, `class="who">اعتمده User A · 16.11.2026 13:00</td>`)
	has(t, history, `id="approvalHistory.person.`+w.manager.String()+`"`)
	searched := w.browser.Send("GET", "/tab/approvalHistory?text=الفاتورة", nil).Body.String()
	lacks(t, searched, "اعتماد: التسليح · 90.00")
	has(t, searched, "رفض: التسليح · 40.00")
	has(t, w.browser.Send("GET", "/tab/approvalHistory?kind=contractorPayment", nil).Body.String(), `<p id="approvalHistory.empty" class="empty">لا شيء بعد.</p>`)
	has(t, w.browser.Send("GET", "/tab/approvalHistory?by="+uuid.NewString(), nil).Body.String(), `id="approvalHistory.empty"`)
	lacks(t, history, `id="approvalHistory.more"`)
}

func TestWeb_R167_ShowMoreAddsTheNextPageOfTheApprovalHistory(t *testing.T) {
	w := newWorking(t)
	var ids []string
	for range 51 {
		ids = append(ids, `"`+w.sent(10)+`"`)
	}
	if code, answer := w.Ask("POST", w.path+"/entries/approve", `{"entryIds":[`+strings.Join(ids, ",")+`]}`, w.token); code != http.StatusOK {
		t.Fatalf("approving: %d %v", code, answer)
	}
	w.home()
	first := w.browser.Send("GET", "/tab/approvalHistory", nil).Body.String()
	if got := strings.Count(first, `id="approvalHistory.line.`); got != 50 {
		t.Fatalf("the first page holds 50 lines: %d", got)
	}
	at := strings.Index(first, `hx-get="/approval-history?`)
	if at < 0 {
		t.Fatal("a full page offers Show more")
	}
	next := first[at+len(`hx-get="`):]
	next = strings.ReplaceAll(next[:strings.Index(next, `"`)], "&amp;", "&")
	more := w.browser.Send("GET", next, nil).Body.String()
	if got := strings.Count(more, `id="approvalHistory.line.`); got != 1 {
		t.Errorf("the next page holds the one line left: %d", got)
	}
	has(t, more, `<button id="approvalHistory.more" hx-swap-oob="delete"></button>`)
}

func TestWeb_R167_TheApprovalHistoryIsLeftOutForWhoeverMayNotApprove(t *testing.T) {
	w := newWorking(t)
	w.approved(90)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	lacks(t, browser.Send("GET", "/tab/approvalHistory", nil).Body.String(), `id="approvalHistory.title"`)
	if code := browser.Send("GET", "/approval-history?before=99", nil).Code; code != http.StatusNotFound {
		t.Errorf("a page of the history without the permission: %d", code)
	}
	w.home()
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/tab/approvalHistory", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("the history with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/approval-history?before=99", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("a page of the history with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

// redix-api #164, #193 R12: a signed-in person registers a project they manage; it starts holding no sheet, and asks no template.
func TestWeb_R164_R193_R12_UC006_ASignedInPersonRegistersAProjectTheyManage(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<a id="projects.new" class="menu-link" href="#" hx-get="/tab/registerProject"`)
	form := w.browser.Send("GET", "/tab/registerProject", nil).Body.String()
	lacks(t, form, "structureSource")
	typed := url.Values{"name": {"مشروع هـ"}, "startDate": {"2026-11-21"}, "unit": {"B1"}}
	created := w.browser.Send("POST", "/register", typed).Body.String()
	has(t, created, `<p id="newProject.notice" class="notice" role="status">مشروع هـ · بانتظار الاعتماد</p>`)
	has(t, created, `<div id="web.projects" hx-swap-oob="innerHTML">`)
	has(t, created, "مشروع هـ")
	if got := w.Count(`SELECT count(*) FROM projects WHERE name = 'مشروع هـ' AND status = 2`); got != 1 {
		t.Errorf("the project waits for the admin: %d", got)
	}
	if got := w.idsIn(`SELECT items.name FROM items JOIN projects ON projects.id = items.project_id WHERE projects.name = 'مشروع هـ'`); len(got) != 0 {
		t.Errorf("it starts holding no sheet: %v", got)
	}
	has(t, w.browser.Send("POST", "/register", url.Values{"name": {" "}, "startDate": {"2026-11-21"}}).Body.String(), "اكتب اسماً من 1 إلى 100 حرف.")
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/register", url.Values{"name": {"مشروع ز"}, "startDate": {"2026-11-21"}})
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("registering with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

func TestWeb_R175_D3_AnEntrysFileIsHandedOverFromItsPanel(t *testing.T) {
	w := newWorking(t)
	code, uploaded := w.AskWithFile(w.path+"/attachments", "invoice-31.pdf", []byte("%PDF-1.4 invoice"), w.token, nil)
	if code >= 300 {
		t.Fatalf("uploading: %d %v", code, uploaded)
	}
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","movement":"plus","amount":60,"accountId":"` + w.account +
		`","paymentMethodId":"` + w.method + `","description":"","columnValues":{},"attachmentId":"` + uploaded["id"].(string) + `","submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		t.Fatalf("recording: %d %v", code, answer)
	}
	w.home()
	panel := w.browser.Send("GET", "/details/entry/"+id, nil).Body.String()
	has(t, panel, `<dt id="entry.file.0.label">فاتورة</dt><dd id="entry.file.0.value"><a id="entry.file.0" class="file" href="/attachment/`+
		uploaded["id"].(string)+`" download="invoice-31.pdf">invoice-31.pdf</a>`)
	lacks(t, panel, `id="entry.file.0.picture"`)
	has(t, panel, `<iframe id="entry.file.0.pdf" class="file-picture file-pdf" src="/attachment/`+uploaded["id"].(string)+`" title="invoice-31.pdf"></iframe>`)
	file := w.browser.Send("GET", "/attachment/"+uploaded["id"].(string), nil)
	if file.Body.String() != "%PDF-1.4 invoice" || !strings.HasPrefix(file.Header().Get("Content-Disposition"), "inline;") ||
		file.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("the entry's file is shown in the page: %d %q %v", file.Code, file.Body.String(), file.Header())
	}
	lacks(t, w.browser.Send("GET", "/details/entry/"+w.sent(40), nil).Body.String(), `id="entry.file.0"`)
}

// accountNamed is the id of the project's account called name.
func (w working) accountNamed(name string) string {
	w.t.Helper()
	var id string
	if err := w.Database.Read.QueryRow("SELECT id FROM accounts WHERE project_id = ? AND name = ?", w.id, name).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func TestWeb_R168_UC015_AccountsListsTheAccountsByTypeWithTheLastCount(t *testing.T) {
	w := newWorking(t)
	w.home()
	list := w.browser.Send("GET", "/tab/accounts", nil).Body.String()
	has(t, list, `<th id="accounts.group.bank" colspan="2">الحسابات البنكية</th>`)
	has(t, list, `<span id="accounts.name.`+w.account+`">حساب المؤسسة</span>`)
	has(t, list, `<p id="reconciliation.never" class="hint">لا مطابقة بعد.</p>`)
	has(t, list, `id="reconciliation.surplus"`)
	panel := w.browser.Send("GET", "/details/account/"+w.account, nil).Body.String()
	has(t, panel, `<h3 id="account.title">حساب المؤسسة</h3>`)
	has(t, panel, `hx-post="/account/`+w.account+`/disable"`)
	if code := w.browser.Send("GET", "/details/account/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("an account not in the project: %d", code)
	}
}

// redix-api #107 D4, R5, R8: Accounts' forms check what HTML can before sending, their numbers the API's own: a name's length, a transfer's day
// within the project, its notes' length.
func TestWeb_R107_AccountsHoldTheBrowserToTheAPIsLimits(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/details/account/new", nil).Body.String(), `name="name" required maxlength="100"`)
	w.Ask("POST", w.path+"/accounts", `{"name":"حساب احتياطي","type":"bank"}`, w.token)
	transfer := w.browser.Send("GET", "/details/transfer", nil).Body.String()
	has(t, transfer, `type="date" required min="2026-11-01" max="`)
	has(t, transfer, `name="notes" maxlength="1000">`)
}

// redix-api #107 D4, R5: every amount field asks moneyField, a number with at most two decimals, a minus only where the API takes one: a count's
// balance, never a transfer.
func TestWeb_R107_AmountsHoldTheBrowserToAtMostTwoDecimalsAndTheirSign(t *testing.T) {
	w := newWorking(t)
	w.Ask("POST", w.path+"/accounts", `{"name":"حساب احتياطي","type":"bank"}`, w.token)
	w.home()
	has(t, w.browser.Send("GET", "/details/transfer", nil).Body.String(), `name="amount" inputmode="decimal" pattern="[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" required`)
	has(t, w.browser.Send("GET", "/tab/reconcile", nil).Body.String(), `inputmode="decimal" pattern="-?[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?"`)
}

func TestWeb_R168_BR15_DisableEnableAndDeleteAsTheAppsRoutes(t *testing.T) {
	w := newWorking(t)
	w.Ask("POST", w.path+"/accounts", `{"name":"حساب احتياطي","type":"bank"}`, w.token)
	spare := w.accountNamed("حساب احتياطي")
	w.sent(40)
	w.home()
	w.browser.Send("GET", "/tab/accounts", nil)
	disabled := w.browser.Send("POST", "/account/"+spare+"/disable", nil).Body.String()
	has(t, disabled, `hx-post="/account/`+spare+`/enable"`)
	has(t, disabled, `<tr id="accounts.row.`+spare+`" class="disabled"`)
	has(t, w.browser.Send("POST", "/account/"+spare+"/enable", nil).Body.String(), `hx-post="/account/`+spare+`/disable"`)
	used := w.browser.Send("GET", "/details/account/"+w.account, nil).Body.String()
	has(t, used, `<p id="accounts.deleteReason" class="hint details-say">مستخدم في قيود أو مطابقات أو تحويلات، فيمكن تعطيله فقط.</p>`)
	has(t, w.browser.Send("POST", "/account/"+w.account+"/delete", nil).Body.String(), `<p id="account.refusal" class="refusal details-say" role="alert">مستخدم في قيود`)
	has(t, w.browser.Send("GET", "/details/account/"+spare+"?asking=delete", nil).Body.String(), "حذف الحساب؟ لا يمكن التراجع عن الحذف.")
	deleted := w.browser.Send("POST", "/account/"+spare+"/delete", nil).Body.String()
	has(t, deleted, `<h3 id="account.title">تم حذف الحساب.</h3>`)
	has(t, deleted, `<template><tr id="accounts.row.`+spare+`" hx-swap-oob="delete"></tr></template>`)
	if got := w.Count("SELECT count(*) FROM accounts WHERE id = ?", spare); got != 0 {
		t.Errorf("the account is deleted: %d", got)
	}
	if code := w.browser.Send("POST", "/account/"+w.account+"/archive", nil).Code; code != http.StatusNotFound {
		t.Errorf("an action there is none of: %d", code)
	}
}

func TestWeb_R168_AnAccountsActionsAreGatedAsTheAppsRoutesAre(t *testing.T) {
	w := newWorking(t)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	lacks(t, browser.Send("GET", "/details/account/"+w.account, nil).Body.String(), `hx-post="/account/`)
	if code := browser.Send("POST", "/account/"+w.account+"/disable", nil).Code; code != http.StatusForbidden {
		t.Errorf("disabling without ManageSettings: %d", code)
	}
	w.home()
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/account/"+w.account+"/disable", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("disabling with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/tab/accounts", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("listing with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	has(t, w.browser.Send("POST", "/account/"+w.account+"/disable", nil).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
}

func TestWeb_R168_UC015_NewAccountAndEditAsTheAppsDialog(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/tab/accounts", nil).Body.String(), `hx-get="/details/account/new"`)
	form := w.browser.Send("GET", "/details/account/new", nil).Body.String()
	has(t, form, `id="accounts.type.cashCustody"`)
	has(t, form, `value="`+w.manager.String()+`">User A</option>`)
	custody := url.Values{"name": {"صندوق الموقع"}, "type": {"cashCustody"}, "custodian": {""}}
	has(t, w.browser.Send("POST", "/account", custody).Body.String(), "العهدة النقدية تحتاج إلى صاحب عهدة.")
	has(t, w.browser.Send("POST", "/account", url.Values{"name": {" "}, "type": {"bank"}}).Body.String(), "أدخل اسماً من 1 إلى 100 حرف.")
	custody.Set("custodian", w.manager.String())
	added := w.browser.Send("POST", "/account", custody).Body.String()
	has(t, added, `<h3 id="account.title">صندوق الموقع</h3>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	has(t, added, `<th id="accounts.group.cashCustody" colspan="2">العهد النقدية</th>`)
	editing := w.browser.Send("GET", "/details/account/"+w.account+"?asking=edit", nil).Body.String()
	has(t, editing, `value="حساب المؤسسة"`)
	lacks(t, editing, `id="accounts.type.bank"`)
	edited := w.browser.Send("POST", "/account/"+w.account+"/edit", url.Values{"name": {"الحساب الجاري"}, "custodian": {""}}).Body.String()
	has(t, edited, `<h3 id="account.title">الحساب الجاري</h3>`)
	if got := w.Count("SELECT count(*) FROM accounts WHERE id = ? AND name = 'الحساب الجاري'", w.account); got != 1 {
		t.Errorf("the account is renamed: %d", got)
	}
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	if code := browser.Send("GET", "/details/account/new", nil).Code; code != http.StatusNotFound {
		t.Errorf("New account without ManageSettings: %d", code)
	}
	if code := browser.Send("POST", "/account", url.Values{"name": {"x"}, "type": {"bank"}}).Code; code != http.StatusForbidden {
		t.Errorf("adding without ManageSettings: %d", code)
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/account", url.Values{"name": {"حساب آخر"}, "type": {"bank"}})
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("adding with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

func TestWeb_R168_TheAccountFormRefusesAndFailsAsTheAppsRoutes(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("POST", "/account", url.Values{"name": {"صندوق"}, "type": {"cashCustody"}, "custodian": {uuid.NewString()}}).Body.String(), "هذا الشخص ليس في هذا المشروع.")
	if code := w.browser.Send("POST", "/account/"+uuid.NewString()+"/edit", url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
		t.Errorf("editing an account not in the project: %d", code)
	}
	for _, path := range []string{"/details/account/new", "/details/account/" + w.account, "/details/account/" + w.account + "?asking=edit"} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "GET", path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", path, n, answered.Code)
			}
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/account/"+w.account+"/edit", url.Values{"name": {"الحساب الجاري"}})
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("editing with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	has(t, w.browser.Send("POST", "/account/"+w.account+"/edit", url.Values{"name": {"بعد الإغلاق"}}).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
	if got := w.Count("SELECT count(*) FROM accounts WHERE name = 'بعد الإغلاق'"); got != 0 {
		t.Errorf("a finished project keeps nothing: %d", got)
	}
}

// funded is the bank account holding amount more, by a revenue recorded into it and approved.
func (w working) funded(amount int) {
	w.t.Helper()
	code, item := w.NewItem(w.token, w.path, "", "بيع الوحدات", "revenue")
	if code >= 300 {
		w.t.Fatalf("the revenue item: %d %v", code, item)
	}
	itemID := testapi.Field(item, "id").(string)
	var table string
	if err := w.Database.Read.QueryRow("SELECT id FROM item_tables WHERE item_id = ?", itemID).Scan(&table); err != nil {
		w.t.Fatal(err)
	}
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + itemID + `","tableId":"` + table + `","date":"2026-11-10","movement":"plus","amount":` + strconv.Itoa(amount) + `,"accountId":"` +
		w.account + `","description":"","columnValues":{},"submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		w.t.Fatalf("the revenue: %d %v", code, answer)
	}
	if code, answer := w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+id+`"]}`, w.token); code != http.StatusOK {
		w.t.Fatalf("approving the revenue: %d %v", code, answer)
	}
}

func TestWeb_R168_FR23_TransferMovesMoneyBetweenTwoActiveAccounts(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/tab/accounts", nil).Body.String(), `id="accounts.transfer" class="quiet-button" type="button" disabled`)
	w.Ask("POST", w.path+"/accounts", `{"name":"حساب احتياطي","type":"bank"}`, w.token)
	spare := w.accountNamed("حساب احتياطي")
	w.funded(500)
	form := w.browser.Send("GET", "/details/transfer", nil).Body.String()
	has(t, form, `<small id="transfer.balanceNow" class="hint">رصيده الآن: 500.00</small>`)
	has(t, form, `value="`+spare+`">حساب احتياطي</option>`)
	typed := url.Values{"from": {w.account}, "to": {spare}, "amount": {"600"}, "date": {"2026-11-15"}, "notes": {""}}
	has(t, w.browser.Send("POST", "/transfer", typed).Body.String(), "المبلغ أكبر من رصيد الحساب الآن.")
	typed.Set("amount", "200")
	for _, date := range []string{"", "2099-01-01"} {
		typed.Set("date", date)
		has(t, w.browser.Send("POST", "/transfer", typed).Body.String(), "يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.")
	}
	typed.Set("date", "2026-11-15")
	typed.Set("amount", "٢٠٠")
	moved := w.browser.Send("POST", "/transfer", typed).Body.String()
	has(t, moved, `<div id="web.content" hx-swap-oob="innerHTML">`)
	has(t, moved, `<td id="accounts.balance.`+spare+`" class="amount">200.00</td>`)
	has(t, moved, `<td id="accounts.balance.`+w.account+`" class="amount">300.00</td>`)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	if code := browser.Send("POST", "/transfer", typed).Code; code != http.StatusForbidden {
		t.Errorf("transferring without MoveMoney: %d", code)
	}
	if code := browser.Send("GET", "/details/transfer", nil).Code; code != http.StatusNotFound {
		t.Errorf("Transfer without MoveMoney: %d", code)
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/details/transfer", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("Transfer with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	typed.Set("amount", "10")
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/transfer", typed)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("transferring with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

// TestWeb_R4_EveryElementATestReadsHasAnId reads every template of the web: each element a test clicks, types into or reads - a label, a field,
// a button, a link, an option, a heading, a line of text, a caption and its value, a table and its cells, a hint - carries an id, so the
// automation finds it at once by it (#80 D13; the owner, 22 Nov 2026). Only layout - a div, a table's body - and a hidden input go without one.
func TestWeb_R4_EveryElementATestReadsHasAnId(t *testing.T) {
	tags := `label|button|input|select|textarea|a|option|h1|h2|h3|h4|p|dt|dd|th|td|legend|small|span|b|strong|kbd|ul|li|table|progress|form|fieldset|section|aside|details|summary`
	element := regexp.MustCompile(`<(` + tags + `)\b([^>]*)>`)
	files, err := filepath.Glob("*.templ")
	if err != nil || len(files) == 0 {
		t.Fatalf("the templates: %v %v", files, err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range element.FindAllSubmatchIndex(text, -1) {
			attributes := string(text[found[4]:found[5]])
			if !strings.Contains(attributes, "id=") && !strings.Contains(attributes, `type="hidden"`) {
				t.Errorf("%s:%d: <%s> has no id", file, bytes.Count(text[:found[0]], []byte("\n"))+1, text[found[2]:found[3]])
			}
		}
	}
}

func TestWeb_R168_FR24_TheCountKeepsTheActualBalancesAndAccountsShowsThem(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/tab/accounts", nil).Body.String(), `hx-get="/tab/reconcile"`)
	page := w.browser.Send("GET", "/tab/reconcile", nil).Body.String()
	has(t, page, `id="reconcile.balance.`+w.account+`" name="balance.`+w.account+`"`)
	has(t, page, `<small id="reconcile.books.`+w.account+`" class="hint">في الدفاتر: 0.00</small>`)
	has(t, w.browser.Send("POST", "/count", url.Values{"balance." + w.account: {""}}).Body.String(), "اكتب رصيد حساب واحد على الأقل.")
	has(t, w.browser.Send("POST", "/count", url.Values{"balance." + w.account: {"كثير"}}).Body.String(), "اكتب كل رصيد رقماً بخانتين عشريتين كحد أقصى.")
	figures := w.browser.Send("GET", "/count-figures?balance."+w.account+"=120", nil).Body.String()
	has(t, figures, `<p id="reconcile.total">مجموع الأرصدة الفعلية: 120.00</p>`)
	has(t, figures, `<p id="reconcile.difference" class="refused">فرق المطابقة: 120.00</p>`)
	kept := w.browser.Send("POST", "/count", url.Values{"balance." + w.account: {"120"}}).Body.String()
	has(t, kept, `<h2 id="accounts.title">الحسابات</h2>`)
	has(t, kept, `<dd id="reconciliation.actualTotal" class="money">120.00</dd>`)
	lacks(t, kept, `id="web.tab.reconcile"`)
	has(t, w.browser.Send("GET", "/tab/reconcile", nil).Body.String(), `value="120"`)
	if got := w.Count("SELECT count(*) FROM reconciliations WHERE project_id = ?", w.id); got != 1 {
		t.Errorf("one check is kept: %d", got)
	}
}

func TestWeb_R168_TheCountIsLeftToWhoeverMayUpdateIt(t *testing.T) {
	w := newWorking(t)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	has(t, browser.Send("GET", "/tab/reconcile", nil).Body.String(), `<p id="reconcile.message" class="hint">`)
	if code := browser.Send("POST", "/count", url.Values{"balance." + w.account: {"5"}}).Code; code != http.StatusForbidden {
		t.Errorf("counting without MoveMoney: %d", code)
	}
	if code := browser.Send("GET", "/count-figures", nil).Code; code != http.StatusNotFound {
		t.Errorf("the figures without MoveMoney: %d", code)
	}
	w.home()
	for _, path := range []string{"/tab/reconcile", "/count-figures?balance." + w.account + "=5"} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "GET", path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", path, n, answered.Code)
			}
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/count", url.Values{"balance." + w.account: {"5"}})
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("counting with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

func TestWeb_R168_TheAccountHistoryTellsEachLineAsTheAppsDoes(t *testing.T) {
	w := newWorking(t)
	w.funded(500)
	w.Ask("POST", w.path+"/accounts", `{"name":"حساب احتياطي","type":"bank"}`, w.token)
	spare := w.accountNamed("حساب احتياطي")
	w.Ask("POST", w.path+"/accounts/"+spare+"/disable", ``, w.token)
	w.home()
	has(t, w.browser.Send("GET", "/tab/accounts", nil).Body.String(), `hx-get="/tab/accountHistory"`)
	history := w.browser.Send("GET", "/tab/accountHistory?search=on", nil).Body.String()
	has(t, history, `class="decision accountDisabled">تعطيل حساب احتياطي</td>`)
	has(t, history, `class="decision accountCreated">إضافة الحساب حساب احتياطي</td>`)
	has(t, history, `class="decision entryIn">إيرادات 500.00 إلى حساب المؤسسة</td>`)
	has(t, history, `class="who">اعتمده User A · 16.11.2026 13:00</td>`)
	has(t, history, `id="accountHistory.account.`+spare+`"`)
	one := w.browser.Send("GET", "/tab/accountHistory?account="+spare, nil).Body.String()
	has(t, one, "تعطيل حساب احتياطي")
	lacks(t, one, "إيرادات 500.00")
	has(t, w.browser.Send("GET", "/tab/accountHistory?account="+uuid.NewString(), nil).Body.String(), `id="accountHistory.empty"`)
	searched := w.browser.Send("GET", "/tab/accountHistory?text=500", nil).Body.String()
	has(t, searched, "إيرادات 500.00")
	lacks(t, searched, "تعطيل حساب احتياطي")
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/tab/accountHistory", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("the account history with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/account-history?before=999999", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("a page of the account history with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

func TestWeb_R168_EveryKindOfAccountLineIsSaidAsTheAppsIs(t *testing.T) {
	w := newWorking(t)
	w.funded(500)
	w.Ask("POST", w.path+"/accounts", `{"name":"حساب احتياطي","type":"bank"}`, w.token)
	spare := w.accountNamed("حساب احتياطي")
	w.Ask("PUT", w.path+"/accounts/"+spare, `{"name":"الحساب الثاني"}`, w.token)
	w.Ask("PUT", w.path+"/accounts/"+spare, `{"name":"الحساب الثاني","custodianId":"`+w.manager.String()+`"}`, w.token)
	w.Ask("PUT", w.path+"/accounts/"+spare, `{"name":"الحساب الثاني"}`, w.token)
	if code, answer := w.Ask("POST", w.path+"/transfers", `{"fromAccountId":"`+w.account+`","toAccountId":"`+spare+`","amount":100,"date":"2026-11-15","notes":""}`, w.token); code >= 300 {
		t.Fatalf("transferring: %d %v", code, answer)
	}
	w.approved(40)
	w.home()
	if code := w.browser.Send("POST", "/count", url.Values{"balance." + w.account: {"360"}, "balance." + spare: {"100"}}).Code; code != http.StatusOK {
		t.Fatalf("counting: %d", code)
	}
	history := w.browser.Send("GET", "/tab/accountHistory", nil).Body.String()
	for _, line := range []string{
		`class="decision accountChanged">تعديل الحساب الثاني: الاسم كان حساب احتياطي</td>`,
		`class="decision custodianChanged">الحساب الثاني أصبح مع User A</td>`,
		`class="decision custodianChanged">الحساب الثاني أصبح مع لا أحد</td>`,
		`class="decision transfer">تحويل 100.00 من حساب المؤسسة إلى الحساب الثاني</td>`,
		`class="decision entryOut">مشتريات 40.00 من حساب المؤسسة</td>`,
		`class="decision check">مطابقة الأرصدة الفعلية: 460.00</td>`,
	} {
		has(t, history, line)
	}
}

// capitalItem is the project's رأس المال sheet; "" while it holds none.
func (w working) capitalItem() string {
	return w.one("SELECT COALESCE((SELECT id FROM items WHERE name = 'رأس المال'), '')")
}

// capitalTable adds a table called name to رأس المال, a revenue sheet that asks the capital's columns, made with its first table; the table's id.
func (w working) capitalTable(name string) string {
	w.t.Helper()
	table := `{"name":"` + name + `","setId":"` + w.SetID(w.token, w.path, testapi.CapitalSet) + `"}`
	path, body := w.path+"/items", `{"name":"رأس المال","type":"revenue","tables":[`+table+`]}`
	if capital := w.capitalItem(); capital != "" {
		path, body = path+"/"+capital+"/tables", table
	}
	if code, answer := w.Ask("POST", path, body, w.token); code >= 300 {
		w.t.Fatalf("the table %s: %d %v", name, code, answer)
	}
	return w.one("SELECT id FROM item_tables WHERE name = '" + name + "'")
}

// capitalIn records amount put into رأس المال's table and the bank account, described as description, and approves it.
func (w working) capitalIn(table string, amount int, description string) {
	w.t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + w.capitalItem() + `","tableId":"` + table + `","date":"2026-11-10","movement":"plus","amount":` + strconv.Itoa(amount) + `,"accountId":"` + w.account +
		`","description":"` + description + `","columnValues":{},"submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		w.t.Fatalf("the movement: %d %v", code, answer)
	}
	if code, answer := w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+id+`"]}`, w.token); code != http.StatusOK {
		w.t.Fatalf("approving the movement: %d %v", code, answer)
	}
}

// redix-api #193 R35: Partners, the partner history and their panels are gone.
func TestWeb_R193_R35_PartnersAreGone(t *testing.T) {
	w := newWorking(t)
	w.home()
	lacks(t, w.browser.Send("GET", "/", nil).Body.String(), "artner")
	for _, path := range []string{"/details/partner/new", "/partner-history"} {
		if code := w.browser.Send("GET", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
}

// redix-api #193 R33, D34: the report of رأس المال, as of any sheet that calculates it, shows each table's share with two decimals.
func TestWeb_R193_R33_D34_ARasAlMalReportShowsEachTablesShareWithTwoDecimals(t *testing.T) {
	w := newWorking(t)
	first, second := w.capitalTable("شريك أ"), w.capitalTable("شريك ب")
	w.Ask("PUT", w.path+"/items/"+w.capitalItem()+"/table-percentages", `{"isOn":true}`, w.token)
	w.capitalIn(first, 200, "")
	w.capitalIn(second, 100, "")
	w.home()
	report := w.browser.Send("GET", "/tab/itemReport?item="+w.capitalItem(), nil).Body.String()
	for table, share := range map[string]string{first: "66.67%", second: "33.33%"} {
		has(t, report, `<span id="itemReport.table.`+table+`.share.percent">`+share+`</span>`)
	}
	has(t, w.browser.Send("GET", "/tab/revenue", nil).Body.String(), `>100.00%</span>`)
}

// supplier adds the supplier body types to the working project through the app's route; it is the supplier's id.
func (w working) supplier(body string) string {
	w.t.Helper()
	code, answer := w.Ask("POST", w.path+"/suppliers", body, w.token)
	if code >= 300 {
		w.t.Fatalf("the supplier: %d %v", code, answer)
	}
	return testapi.Field(answer, "id").(string)
}

func TestWeb_R170_UC017_SuppliersListsTheRegisterAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	steel := w.supplier(`{"name":"مؤسسة الحديد","vatNumber":"300111","mobile":"0500000001"}`)
	gone := w.supplier(`{"name":"مؤسسة قديمة"}`)
	w.Ask("POST", w.path+"/suppliers/"+gone+"/disable", ``, w.token)
	member, memberToken := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/AddSupplier", ``, w.token)
	_, waiting := w.Ask("POST", w.path+"/suppliers", `{"name":"مورد من الموقع"}`, memberToken)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `id="web.item.suppliers"`)
	list := w.browser.Send("GET", "/tab/suppliers", nil).Body.String()
	has(t, list, `<small id="suppliers.details.`+steel+`" class="hint">300111</small>`)
	has(t, list, `<tr id="suppliers.row.`+gone+`" class="disabled"`)
	has(t, list, `<small id="suppliers.details.`+gone+`" class="hint">معطّل</small>`)
	has(t, list, "مورد نقدي عام")
	has(t, list, `<small id="suppliers.details.`+testapi.Field(waiting, "id").(string)+`" class="hint">بانتظار الاعتماد</small>`)
	has(t, list, `<button id="suppliers.add" class="primary small" type="button" title="`)
	found := w.browser.Send("GET", "/tab/suppliers?text=0500000001", nil).Body.String()
	has(t, found, "مؤسسة الحديد")
	lacks(t, found, "مؤسسة قديمة")
	has(t, w.browser.Send("GET", "/tab/suppliers?text=لا+أحد", nil).Body.String(), `<p id="suppliers.empty" class="empty">لا يوجد موردون.</p>`)
	panel := w.browser.Send("GET", "/details/supplier/"+steel, nil).Body.String()
	for _, part := range []string{`<h3 id="supplier.title">مؤسسة الحديد</h3>`, `<dd id="supplier.vatNumber">300111</dd>`, `<dd id="supplier.mobile"><bdi>0500000001</bdi></dd>`,
		`id="suppliers.edit"`, `id="suppliers.disable"`} {
		has(t, panel, part)
	}
	lacks(t, panel, "defaultItem")
	if code := w.browser.Send("GET", "/details/supplier/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a supplier not in the register: %d", code)
	}
}

// UC-017 FR-06, redix-api #107 D1: a supplier is added, edited, disabled and enabled with its name, VAT number and mobile, as the app's dialog,
// and two suppliers may share a VAT number. It has no usual item (findings row 446): the form asks none, and one posted is not read.
func TestWeb_R170_UC017_NewSupplierEditDisableAndEnableAsTheAppsDialog(t *testing.T) {
	w := newWorking(t)
	w.home()
	form := w.browser.Send("GET", "/details/supplier/new", nil).Body.String()
	lacks(t, form, "defaultItem")
	has(t, form, `name="name" required maxlength="100"`)
	has(t, form, `inputmode="numeric" maxlength="20" pattern="[0-9٠-٩]*"`)
	has(t, form, `type="tel" maxlength="20" pattern="[+]?[0-9٠-٩]*"`)
	has(t, w.browser.Send("POST", "/supplier", url.Values{"name": {" "}}).Body.String(), "أدخل اسماً من 1 إلى 100 حرف.")
	has(t, w.browser.Send("POST", "/supplier", url.Values{"name": {"مؤسسة أ"}, "vatNumber": {"30a"}}).Body.String(), "الرقم الضريبي رقم من 20 خانة على الأكثر.")
	added := w.browser.Send("POST", "/supplier", url.Values{"name": {"مؤسسة أ"}, "vatNumber": {"300222"}}).Body.String()
	has(t, added, `<h3 id="supplier.title">مؤسسة أ</h3>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	shared := w.browser.Send("POST", "/supplier", url.Values{"name": {"مؤسسة ب"}, "vatNumber": {"300222"}}).Body.String()
	has(t, shared, `<h3 id="supplier.title">مؤسسة ب</h3>`)
	var first string
	if err := w.Database.Read.QueryRow("SELECT id FROM suppliers WHERE name = ?", "مؤسسة أ").Scan(&first); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("GET", "/details/supplier/"+first+"?asking=edit", nil).Body.String(), `value="300222"`)
	edited := w.browser.Send("POST", "/supplier/"+first+"/edit", url.Values{"name": {"مؤسسة أ الجديدة"}, "vatNumber": {"300222"}, "defaultItem": {w.item}}).Body.String()
	has(t, edited, `<h3 id="supplier.title">مؤسسة أ الجديدة</h3>`)
	lacks(t, edited, "التسليح")
	has(t, w.browser.Send("POST", "/supplier/"+first+"/edit", url.Values{"name": {"مؤسسة أ"}, "mobile": {"x"}}).Body.String(), `<p id="supplier.refusal" class="refusal" role="alert">اكتب رقم الجوال`)
	disabled := w.browser.Send("POST", "/supplier/"+first+"/disable", nil).Body.String()
	has(t, disabled, `<p id="supplier.details" class="hint details-foot">معطّل · 300222</p>`)
	has(t, disabled, `id="suppliers.enable"`)
	has(t, w.browser.Send("POST", "/supplier/"+first+"/enable", nil).Body.String(), `id="suppliers.disable"`)
	var cash string
	if err := w.Database.Read.QueryRow("SELECT id FROM suppliers WHERE is_general_cash").Scan(&cash); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("POST", "/supplier/"+cash+"/disable", nil).Body.String(), `<p id="supplier.refusal" class="refusal details-say" role="alert">يبقى المورد النقدي العام`)
	for _, path := range []string{"/supplier/" + first + "/archive", "/supplier/" + uuid.NewString() + "/edit"} {
		if code := w.browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
}

func TestWeb_R170_ASuppliersChangesAreGatedAsTheAppsRoutesAre(t *testing.T) {
	w := newWorking(t)
	supplier := w.supplier(`{"name":"مؤسسة أ"}`)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	list := browser.Send("GET", "/tab/suppliers", nil).Body.String()
	has(t, list, `<button id="suppliers.add" class="primary small" type="button" disabled`)
	lacks(t, browser.Send("GET", "/details/supplier/"+supplier, nil).Body.String(), `id="suppliers.edit"`)
	if code := browser.Send("GET", "/details/supplier/new", nil).Code; code != http.StatusNotFound {
		t.Errorf("New supplier without ManageSettings: %d", code)
	}
	if code := browser.Send("POST", "/supplier", url.Values{"name": {"x"}}).Code; code != http.StatusForbidden {
		t.Errorf("adding without ManageSettings: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"POST", "/supplier"}, {"POST", "/supplier/" + supplier + "/edit"}, {"POST", "/supplier/" + supplier + "/disable"},
		{"GET", "/details/supplier/" + supplier}, {"GET", "/details/supplier/" + supplier + "?asking=edit"}, {"GET", "/details/supplier/new"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"name": {"مؤسسة ج"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	has(t, w.browser.Send("POST", "/supplier/"+supplier+"/edit", url.Values{"name": {"بعد الإغلاق"}}).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
	lacks(t, w.browser.Send("GET", "/details/supplier/"+supplier, nil).Body.String(), `id="suppliers.edit"`)
}

// contract makes the working item take contractor payments and gives contractor a contract on it of terms; it is the contract's id.
func (w working) contract(contractor, terms string) string {
	w.t.Helper()
	if code, answer := w.Ask("POST", w.path+"/contracts", `{"supplierId":"`+contractor+`","itemId":"`+w.item+`","setId":"`+w.SetID(w.token, w.path, testapi.PaymentsSet)+`",`+terms+`}`, w.token); code >= 300 {
		w.t.Fatalf("the contract: %d %v", code, answer)
	}
	var id string
	if err := w.Database.Read.QueryRow("SELECT id FROM contracts WHERE supplier_id = ?", contractor).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// paid records a payment of amount inside contract, approved or only sent; it is the entry's id.
func (w working) paid(contract string, amount int, approve bool) string {
	w.t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + contract + `","date":"2026-11-10","movement":"plus","amount":` + strconv.Itoa(amount) + `,"accountId":"` +
		w.account + `","paymentMethodId":"` + w.method + `","description":"","columnValues":{},"submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		w.t.Fatalf("the payment: %d %v", code, answer)
	}
	if approve {
		if code, answer := w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+id+`"]}`, w.token); code != http.StatusOK {
			w.t.Fatalf("approving the payment: %d %v", code, answer)
		}
	}
	return id
}

// UC-020 BR-04: Contracts lists each contract's value, what is paid and what remains - the value less the payments inside it -, an overrun in
// brackets and an open value as open.
func TestWeb_R170_UC020_ContractsListsEachContractsValuePaidAndRemaining(t *testing.T) {
	w := newWorking(t)
	w.funded(100000)
	builder, other := w.supplier(`{"name":"مقاول أ"}`), w.supplier(`{"name":"مقاول ب"}`)
	running := w.contract(builder, `"value":1000,"isOpenValue":false,"unitPrice":10,"quantity":100,"notes":"أعمال الأساسات"`)
	open := w.contract(other, `"value":0,"isOpenValue":true`)
	w.paid(running, 1200, true)
	w.paid(running, 300, false)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/contracts"`)
	list := w.browser.Send("GET", "/tab/contracts?search=on", nil).Body.String()
	for _, part := range []string{
		`<td id="contracts.valueOf.` + running + `" class="amount">1,000.00</td>`,
		`<td id="contracts.paid.` + running + `" class="amount">1,200.00</td>`,
		`<td id="contracts.remaining.` + running + `" class="amount minus">(200.00)</td>`,
		`<span id="contracts.standingWord.` + running + `" class="chip warn">تجاوز العقد</span>`,
		`<td id="contracts.valueOf.` + open + `" class="amount">مفتوح</td>`,
		`<td id="contracts.remaining.` + open + `" class="amount">—</td>`,
		`<span id="contracts.standingWord.` + open + `" class="chip">عقد مفتوح القيمة</span>`,
		`الكل · 2`, `متجاوز · 1`, `مفتوح القيمة · 1`,
	} {
		has(t, list, part)
	}
	overrun := w.browser.Send("GET", "/tab/contracts?filter=overrun", nil).Body.String()
	has(t, overrun, `id="contracts.row.`+running+`"`)
	lacks(t, overrun, `id="contracts.row.`+open+`"`)
	found := w.browser.Send("GET", "/tab/contracts?text=الأساسات", nil).Body.String()
	lacks(t, found, `id="contracts.row.`+open+`"`)
	has(t, w.browser.Send("GET", "/tab/contracts?text=لا+شيء", nil).Body.String(), `<p id="contracts.empty" class="empty">لا توجد عقود.</p>`)
	panel := w.browser.Send("GET", "/details/contract/"+running, nil).Body.String()
	for _, part := range []string{`<h3 id="contract.title">مقاول أ</h3>`, `<dd id="contract.terms">10 × 100</dd>`, `<dd id="contract.notes">أعمال الأساسات</dd>`,
		`<p id="contract.pending" class="hint details-say">بانتظار الاعتماد 300.00 · (500.00) بعد الاعتماد</p>`,
		`hx-get="/tab/itemReport?contract=` + running + `"`} {
		has(t, panel, part)
	}
	has(t, w.browser.Send("GET", "/details/contract/"+open, nil).Body.String(), `<p id="contract.standing" class="hint details-foot">عقد مفتوح القيمة</p>`)
	third := w.supplier(`{"name":"مقاول ج"}`)
	steady := w.contract(third, `"value":5000,"isOpenValue":false,"unitPrice":25`)
	w.paid(steady, 1000, true)
	steadyPanel := w.browser.Send("GET", "/details/contract/"+steady, nil).Body.String()
	has(t, steadyPanel, `<p id="contract.standing" class="hint details-foot">جارٍ</p>`)
	has(t, steadyPanel, `<dd id="contract.terms">25</dd>`)
	if code := w.browser.Send("GET", "/details/contract/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a contract not in the project: %d", code)
	}
}

func TestWeb_R170_UC020_NewContractEditDisableAndEnableAsTheAppsDialog(t *testing.T) {
	w := newWorking(t)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	set := w.SetID(w.token, w.path, testapi.PaymentsSet)
	w.home()
	form := w.browser.Send("GET", "/details/contract/new", nil).Body.String()
	has(t, form, `<option id="contracts.item.option.`+w.item+`" value="`+w.item+`">التسليح</option>`)
	has(t, form, `name="notes" rows="3" maxlength="1000"`)
	has(t, form, `id="contracts.contractor.option.`+builder+`"`)
	lacks(t, w.browser.Send("GET", "/details/contract/new?contractorText=لا+أحد&value=", nil).Body.String(), `id="contracts.contractor.option.`+builder+`"`)
	for _, typed := range []string{"12a", "0"} {
		has(t, w.browser.Send("POST", "/contract", url.Values{"contractor": {builder}, "item": {w.item}, "set": {set}, "value": {typed}}).Body.String(), "أدخل قيمة عقد أكبر من صفر")
	}
	has(t, w.browser.Send("POST", "/contract", url.Values{"contractor": {builder}, "item": {w.item}, "set": {set}, "value": {"100"}, "quantity": {"x"}}).Body.String(),
		"أدخل الكمية بالأرقام")
	has(t, w.browser.Send("POST", "/contract", url.Values{"item": {w.item}, "set": {set}, "value": {"100"}}).Body.String(), "اختر مقاولاً من الموردين.")
	added := w.browser.Send("POST", "/contract", url.Values{"contractor": {builder}, "item": {w.item}, "set": {set}, "value": {"5,000"}, "unitPrice": {"50"}, "quantity": {"100"}}).Body.String()
	has(t, added, `<h3 id="contract.title">مقاول أ</h3>`)
	has(t, added, `<dd id="contract.value" class="money">5,000.00</dd>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	var contract string
	if err := w.Database.Read.QueryRow("SELECT id FROM contracts").Scan(&contract); err != nil {
		t.Fatal(err)
	}
	edit := w.browser.Send("GET", "/details/contract/"+contract+"?asking=edit", nil).Body.String()
	has(t, edit, `<input id="contracts.value" name="value" inputmode="decimal" pattern="[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" value="5000">`)
	has(t, edit, `<option id="contracts.contractor.option.none" value="">مقاول أ</option>`)
	opened := w.browser.Send("POST", "/contract/"+contract+"/edit", url.Values{"openValue": {"true"}, "value": {""}, "notes": {"مفتوح الآن"}}).Body.String()
	has(t, opened, `<dd id="contract.value" class="money">مفتوح</dd>`)
	has(t, opened, `<dd id="contract.item">التسليح</dd>`)
	w.paid(contract, 100, false)
	has(t, w.browser.Send("GET", "/details/contract/"+contract+"?asking=edit", nil).Body.String(), `<p id="contracts.parties" class="hint">مقاول أ · التسليح</p>`)
	other := w.supplier(`{"name":"مقاول ب"}`)
	has(t, w.browser.Send("POST", "/contract/"+contract+"/edit", url.Values{"contractor": {other}, "openValue": {"true"}, "value": {""}}).Body.String(),
		"لهذا العقد دفعات، فلا يتغير مقاوله ولا بنده.")
	disabled := w.browser.Send("POST", "/contract/"+contract+"/disable", nil).Body.String()
	has(t, disabled, `<p id="contract.standing" class="hint details-foot">معطّل</p>`)
	has(t, disabled, `id="contracts.enable"`)
	has(t, w.browser.Send("POST", "/contract/"+contract+"/enable", nil).Body.String(), `id="contracts.disable"`)
	for _, path := range []string{"/contract/" + contract + "/archive", "/contract/" + uuid.NewString() + "/edit"} {
		if code := w.browser.Send("POST", path, url.Values{"value": {"1"}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
}

func TestWeb_R170_AContractsChangesAreGatedAsTheAppsRoutesAre(t *testing.T) {
	w := newWorking(t)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	contract := w.contract(builder, `"value":1000,"isOpenValue":false`)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	has(t, browser.Send("GET", "/tab/contracts", nil).Body.String(), `<button id="contracts.add" class="primary small" type="button" disabled`)
	lacks(t, browser.Send("GET", "/details/contract/"+contract, nil).Body.String(), `id="contracts.edit"`)
	if code := browser.Send("GET", "/details/contract/new", nil).Code; code != http.StatusNotFound {
		t.Errorf("New contract without ManageSettings: %d", code)
	}
	if code := browser.Send("POST", "/contract", url.Values{"value": {"1"}}).Code; code != http.StatusForbidden {
		t.Errorf("adding without ManageSettings: %d", code)
	}
	set := w.SetID(w.token, w.path, testapi.PaymentsSet)
	w.home()
	for _, ask := range []struct{ method, path string }{{"POST", "/contract"}, {"POST", "/contract/" + contract + "/edit"}, {"POST", "/contract/" + contract + "/disable"},
		{"GET", "/details/contract/" + contract}, {"GET", "/details/contract/" + contract + "?asking=edit"}, {"GET", "/details/contract/new"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"contractor": {builder}, "item": {w.item}, "set": {set}, "value": {"200"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	has(t, w.browser.Send("POST", "/contract/"+contract+"/edit", url.Values{"value": {"2000"}}).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
	lacks(t, w.browser.Send("GET", "/details/contract/"+contract, nil).Body.String(), `id="contracts.edit"`)
}

func TestWeb_R171_UC053_ReportsListsThePeriodicReportsAndIssuesTheNextAskedFirst(t *testing.T) {
	w := newWorking(t)
	w.funded(1000)
	w.approved(300)
	waiting := w.sent(200)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/reports"`)
	list := w.browser.Send("GET", "/tab/reports", nil).Body.String()
	for _, part := range []string{`>إصدار رقم 1</button>`, `<p id="reports.noneIssued" class="empty">لم يُصدر تقرير بعد.</p>`} {
		has(t, list, part)
	}
	for _, gone := range []string{`id="reports.expenses"`, `id="reports.revenue"`, `id="reports.vat"`} {
		lacks(t, list, gone)
	}
	shell := w.browser.Send("GET", "/", nil).Body.String()
	has(t, shell, `<a id="web.item.expenses" href="#" hx-get="/tab/expenses"`)
	has(t, shell, `<a id="web.item.revenue" href="#" hx-get="/tab/revenue"`)
	more := shell[strings.Index(shell, `id="web.more"`):]
	has(t, more[:strings.Index(more, `</details>`)], `<span id="web.item.vat" class="parked" aria-disabled="true">استرداد ضريبة القيمة المضافة</span>`)
	asking := w.browser.Send("GET", "/tab/reports?asking=issue", nil).Body.String()
	has(t, asking, `<b id="reports.askQuestion">إصدار التقرير رقم 1؟</b>`)
	has(t, asking, `(1)`)
	issued := w.browser.Send("POST", "/reports/issue", nil).Body.String()
	has(t, issued, `<p id="reports.notice" class="notice" role="status">صدر التقرير.</p>`)
	has(t, issued, `<td id="reports.periodic.1.title">تقرير رقم 1</td>`)
	has(t, issued, `>إصدار رقم 2</button>`)
	for _, path := range []string{"/tab/reports", "/tab/reports?asking=issue"} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "GET", path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", path, n, answered.Code)
			}
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/reports/issue", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("issuing with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+waiting+`"]}`, w.token)
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	has(t, w.browser.Send("POST", "/reports/issue", nil).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
}

func TestWeb_R171_UC053_ThePeriodicReportsAreForWhoeverSeesEveryTable(t *testing.T) {
	w := newWorking(t)
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/SeeReports", ``, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	seeing := browser.Send("GET", "/tab/reports", nil).Body.String()
	has(t, seeing, `<p id="reports.noneIssued" class="empty">`)
	has(t, seeing, `<button id="reports.issue" class="primary small" type="button" disabled`)
	if code := browser.Send("POST", "/reports/issue", nil).Code; code != http.StatusForbidden {
		t.Errorf("issuing without GenerateReports: %d", code)
	}
	if code, answer := w.Ask("POST", w.path+"/users/"+member.String()+"/tables", `{"seen":false,"tableIds":["`+w.table+`"]}`, w.token); code >= 300 {
		t.Fatalf("hiding the table: %d %v", code, answer)
	}
	has(t, browser.Send("GET", "/tab/reports", nil).Body.String(), `<p id="reports.periodicNotForYou" class="empty">التقرير الدوري لمن يرى كل الجداول</p>`)
}

// Findings row 328 (the owner, 24 Nov 2026): the side's page names beside each item how many of its tables hold an approved entry and how many
// it holds, and beside each category its items and entries, as an item's own page counts them; the summary sends the counts to the app too.
func TestWeb_R171_R193_R32_UC050_EachSidesItemReportsAndAnItemsOrAContractsReport(t *testing.T) {
	w := newWorking(t)
	w.funded(5000)
	purchase := uuid.NewString()
	if code, answer := w.Ask("POST", w.path+"/entries", `{"id":"`+purchase+`","itemId":"`+w.item+`","tableId":"`+w.table+`","date":"2026-11-10","movement":"plus","amount":300,"accountId":"`+
		w.account+`","paymentMethodId":"`+w.method+`","description":"حديد 16 مم","columnValues":{},"submit":true}`, w.token); code != http.StatusCreated {
		t.Fatalf("the purchase: %d %v", code, answer)
	}
	w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+purchase+`"]}`, w.token)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	contract := w.contract(builder, `"value":1000,"isOpenValue":false`)
	w.paid(contract, 1200, true)
	w.home()
	expenses := w.browser.Send("GET", "/tab/expenses", nil).Body.String()
	has(t, expenses, `<b id="itemReports.total" class="big">1,500.00 <span id="itemReports.total.riyal" class="riyal" role="img" aria-label="ر.س">`+"\u20C1"+`</span></b>`)
	has(t, expenses, `>الحديد</span>`)
	has(t, expenses, `<span id="itemReports.item.`+w.item+`.count" class="hint count">الجداول: 2 · القيود: 2</span>`)
	has(t, expenses, `class="hint count">البنود: 1 · القيود: 2</span>`)
	_, summary := w.Ask("GET", w.path+"/summary", ``, w.token)
	counted := map[string]any{}
	for _, category := range testapi.Field(summary, "categories").([]any) {
		for _, item := range category.(map[string]any)["items"].([]any) {
			if item.(map[string]any)["id"] == w.item {
				counted = item.(map[string]any)
			}
		}
	}
	if counted["entryCount"] != 2.0 || counted["tableCount"] != 2.0 {
		t.Errorf("findings row 328: the summary's item counts %v entries in %v tables, want 2 in 2", counted["entryCount"], counted["tableCount"])
	}
	has(t, expenses, `.share.percent">100.00%</span>`)
	has(t, expenses, `class="fold-group">`)
	has(t, expenses, `hx-get="/tab/itemReport?item=`+w.item+`"`)
	lacks(t, w.browser.Send("GET", "/tab/expenses?text=لا+شيء", nil).Body.String(), `>الحديد</span>`)
	has(t, w.browser.Send("GET", "/tab/expenses?text=التسليح", nil).Body.String(), `class="fold-group" data-open`)
	has(t, w.browser.Send("GET", "/tab/revenue", nil).Body.String(), `>البيع <span id="itemReports.item.`)
	report := w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil).Body.String()
	for _, part := range []string{`<h2 id="itemReport.title">التسليح</h2>`, `<b id="itemReport.total" class="big">1,500.00 <span id="itemReport.total.riyal" class="riyal" role="img" aria-label="ر.س">` + "\u20C1" + `</span></b>`, `القيود: 2`, `>التسليح</td>`,
		`hx-get="/tab/itemReport?item=` + w.item + `&amp;table=` + w.table + `"`, `<a id="itemReport.path.side" href="#" hx-get="/tab/expenses"`,
		`<td id="itemReport.table.` + contract + `.value" class="num">1,000.00</td>`, `<td id="itemReport.table.` + contract + `.remaining" class="num refusal">(200.00)</td>`, `hx-get="/tab/itemReport?item=` + w.item + `&amp;table=` + contract + `"`} {
		has(t, report, part)
	}
	lacks(t, report, `حديد 16 مم`)
	table := w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+w.table, nil).Body.String()
	for _, part := range []string{`<span id="itemReport.path.here">التسليح</span>`, `حديد 16 مم`, `>300.00</td>`,
		`hx-get="/details/entry/` + purchase + `"`, `.foot.total" class="num">300.00</td>`} {
		has(t, table, part)
	}
	lacks(t, table, `مقاول أ`)
	has(t, w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+w.table+"&text=16", nil).Body.String(), `حديد 16 مم`)
	lacks(t, w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+w.table+"&text=لا+شيء", nil).Body.String(), `حديد 16 مم`)
	found := w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&text=16", nil).Body.String()
	has(t, found, `itemReport.table.`+w.table)
	lacks(t, found, `itemReport.table.`+contract)
	byContract := w.browser.Send("GET", "/tab/itemReport?contract="+contract, nil).Body.String()
	for _, part := range []string{`<h2 id="itemReport.title">مقاول أ</h2>`, `قيمة العقد: 1,000.00 · المدفوع: 1,200.00 · المتبقي: (200.00)`, `مدفوع أكثر من العقد`,
		`id="itemReport.rows.` + contract + `.foot.total" class="num">1,200.00</td>`} {
		has(t, byContract, part)
	}
	lacks(t, byContract, `حديد 16 مم`)
	has(t, w.browser.Send("GET", "/details/contract/"+contract, nil).Body.String(), `hx-get="/tab/itemReport?contract=`+contract+`"`)
	has(t, w.browser.Send("GET", "/tab/itemReport?item="+uuid.NewString(), nil).Body.String(), `<p id="itemReport.notFound" class="empty">تعذر تنفيذ ذلك.</p>`)
	gone := w.browser.Send("GET", "/tab/itemReport?contract="+uuid.NewString(), nil).Body.String()
	has(t, gone, `<p id="itemReport.notFound" class="empty">تعذر تنفيذ ذلك.</p>`)
	has(t, gone, `<button id="web.tab.itemReport.title" class="tab-title" type="button" hx-get="/tab/itemReport" hx-target="[id='web.content']">البند</button>`)
	for _, path := range []string{"/tab/expenses", "/tab/itemReport?item=" + w.item, "/tab/itemReport?contract=" + contract, "/tab/itemReport?item=" + w.item + "&table=" + w.table} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "GET", path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", path, n, answered.Code)
			}
		}
	}
}

// #181: a revenue sheet's report goes back to Revenue; an open-value contract says its value is open and has no remaining.
func TestWeb_R181_ARevenueItemGoesBackToRevenueAndAnOpenContractHasNoRemaining(t *testing.T) {
	w := newWorking(t)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	w.paid(w.contract(builder, `"value":0,"isOpenValue":true`), 100, true)
	w.capitalTable("B")
	w.home()
	has(t, w.browser.Send("GET", "/tab/itemReport?item="+w.capitalItem(), nil).Body.String(), `<a id="itemReport.path.side" href="#" hx-get="/tab/revenue"`)
	report := w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil).Body.String()
	has(t, report, `.value" class="num">قيمة مفتوحة</td>`)
	has(t, report, `.remaining" class="num">—</td>`)
}

func TestWeb_R171_UC050_AReportRowSaysItsValuesByColumnAndANamedTableByName(t *testing.T) {
	w := newWorking(t)
	w.funded(5000)
	purchases := w.path + "/column-sets/" + w.SetID(w.token, w.path, testapi.PurchasesSet) + "/columns"
	w.Ask("POST", purchases, `{"name":"المقاس","holds":"text","isRequired":false,"showInReports":true}`, w.token)
	w.Ask("POST", purchases, `{"name":"الخصم","holds":"money","isRequired":false,"showInReports":true}`, w.token)
	w.newTable("الدور الأول")
	var size, discount, floor string
	for query, into := range map[string]*string{
		"SELECT key FROM set_columns WHERE name = 'المقاس'":                                    &size,
		"SELECT key FROM set_columns WHERE name = 'الخصم'":                                     &discount,
		"SELECT id FROM item_tables WHERE item_id = '" + w.item + "' AND name = 'الدور الأول'": &floor,
	} {
		if err := w.Database.Read.QueryRow(query).Scan(into); err != nil {
			t.Fatal(query, err)
		}
	}
	purchase := uuid.NewString()
	if code, answer := w.Ask("POST", w.path+"/entries", `{"id":"`+purchase+`","itemId":"`+w.item+`","tableId":"`+floor+`","date":"2026-11-10","movement":"plus","amount":400,"accountId":"`+
		w.account+`","paymentMethodId":"`+w.method+`","description":"","columnValues":{"`+size+`":"16 مم","`+discount+`":"1250"},"submit":true}`, w.token); code != http.StatusCreated {
		t.Fatalf("the purchase: %d %v", code, answer)
	}
	w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+purchase+`"]}`, w.token)
	w.home()
	has(t, w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil).Body.String(), `>الدور الأول</td>`)
	table := w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+floor, nil).Body.String()
	for _, part := range []string{`<h2 id="itemReport.title">الدور الأول</h2>`, `">2026-11-10</td>`, `">حساب المؤسسة</td>`, `">شبكة</td>`,
		`<td id="itemReport.row.` + purchase + `.10">16 مم</td>`, `<td id="itemReport.row.` + purchase + `.11">1,250.00</td>`, `.head.10">المقاس</th>`} {
		has(t, table, part)
	}
	stranger, _ := signedIn(t, w.API, "User C")
	if code := stranger.Send("POST", "/reports/issue", nil).Code; code != http.StatusNotFound {
		t.Errorf("issuing with no project chosen: %d", code)
	}
}

func TestWeb_R171_UC053_APeriodicReportShowsEachSectionAsIssued(t *testing.T) {
	w := newWorking(t)
	w.funded(1000)
	w.approved(300)
	w.sent(200)
	w.capitalIn(w.capitalTable("شريك أ"), 500, "")
	if code, answer := w.Ask("POST", w.path+"/periodic-reports", ``, w.token); code >= 300 {
		t.Fatalf("issuing: %d %v", code, answer)
	}
	w.approved(50)
	w.home()
	has(t, w.browser.Send("GET", "/tab/reports", nil).Body.String(), `hx-get="/tab/periodicReport?number=1"`)
	report := w.browser.Send("GET", "/tab/periodicReport?number=1", nil).Body.String()
	for _, part := range []string{
		`<h2 id="periodicReport.title">تقرير رقم 1 · `,
		`<dt id="periodicReport.line.accounts.0.label" class="line">حساب المؤسسة</dt>`,
		`<dd id="periodicReport.line.expenses.previous" class="money">0.00</dd>`,
		`<dd id="periodicReport.line.expenses.current" class="money">300.00</dd>`,
		`<dd id="periodicReport.difference" class="money strong">300.00</dd>`,
		`<dt id="periodicReport.line.surplus.pendingExpenses.label" class="line">مصروفات بانتظار الاعتماد (1)</dt>`,
	} {
		has(t, report, part)
	}
	lacks(t, report, "periodicReport.line.partners")
	has(t, w.browser.Send("GET", "/tab/periodicReport?number=9", nil).Body.String(), `<p id="periodicReport.notFound" class="empty">`)
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/tab/periodicReport?number=1", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("the report with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/SeeReports", ``, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/tables", `{"seen":false,"tableIds":["`+w.table+`"]}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	has(t, browser.Send("GET", "/tab/periodicReport?number=1", nil).Body.String(), `<p id="periodicReport.notForYou" class="empty">`)
}

func TestWeb_R171_UC054_EachReportsPdfAsTheAppsRouteHandsIt(t *testing.T) {
	w := newWorking(t)
	w.funded(5000)
	w.approved(300)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	contract := w.contract(builder, `"value":1000,"isOpenValue":false`)
	if code, answer := w.Ask("POST", w.path+"/periodic-reports", ``, w.token); code >= 300 {
		t.Fatalf("issuing: %d %v", code, answer)
	}
	w.home()
	has(t, w.browser.Send("GET", "/tab/periodicReport?number=1", nil).Body.String(), `<a id="periodicReport.file.pdf" class="quiet-button" href="/report-file/periodic/1/pdf">`)
	has(t, w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil).Body.String(), `href="/report-file/item/`+w.item+`/pdf"`)
	has(t, w.browser.Send("GET", "/tab/itemReport?contract="+contract, nil).Body.String(), `href="/report-file/contract/`+contract+`/pdf"`)
	has(t, w.browser.Send("GET", "/details/contract/"+contract, nil).Body.String(), `href="/report-file/contract/`+contract+`/pdf"`)
	for path, name := range map[string]string{"/report-file/periodic/1/pdf": "report-1.pdf", "/report-file/item/" + w.item + "/pdf": "item.pdf",
		"/report-file/contract/" + contract + "/pdf": "contract.pdf"} {
		answered := w.browser.Send("GET", path, nil)
		if answered.Code != http.StatusOK || answered.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(answered.Body.String(), "%PDF") {
			t.Errorf("%s: %d %s", path, answered.Code, answered.Header().Get("Content-Type"))
		}
		has(t, answered.Header().Get("Content-Disposition"), name)
	}
	for _, path := range []string{"/report-file/periodic/9/pdf", "/report-file/item/" + uuid.NewString() + "/pdf", "/report-file/contract/" + uuid.NewString() + "/pdf",
		"/report-file/table/" + w.item + "/pdf"} {
		if code := w.browser.Send("GET", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	for _, path := range []string{"/report-file/periodic/1/pdf", "/report-file/item/" + w.item + "/pdf"} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "GET", path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", path, n, answered.Code)
			}
		}
	}
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/SeeReports", ``, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	has(t, browser.Send("GET", "/tab/periodicReport?number=1", nil).Body.String(),
		`<button id="periodicReport.file.pdf" class="quiet-button" type="button" disabled title="يحتاج صلاحية «يُصدر التقارير».">`)
	if code := browser.Send("GET", "/report-file/item/"+w.item+"/pdf", nil).Code; code != http.StatusForbidden {
		t.Errorf("a PDF without GenerateReports: %d", code)
	}
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/GenerateReports", ``, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/tables", `{"seen":false,"tableIds":["`+w.table+`"]}`, w.token)
	if code := browser.Send("GET", "/report-file/periodic/1/pdf", nil).Code; code != http.StatusForbidden {
		t.Errorf("the periodic PDF without every table: %d", code)
	}
	stranger, _ := signedIn(t, w.API, "User C")
	if code := stranger.Send("GET", "/report-file/periodic/1/pdf", nil).Code; code != http.StatusNotFound {
		t.Errorf("a PDF with no project chosen: %d", code)
	}
}

func TestWeb_R171_UC055_EachReportsWorkbookAndItsReceiptLinkOpenFromTheWeb(t *testing.T) {
	w := newWorking(t)
	w.funded(5000)
	code, uploaded := w.AskWithFile(w.path+"/attachments", "invoice-31.pdf", []byte("%PDF-1.4 invoice"), w.token, nil)
	if code >= 300 {
		t.Fatalf("uploading: %d %v", code, uploaded)
	}
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","movement":"plus","amount":60,"accountId":"` + w.account +
		`","paymentMethodId":"` + w.method + `","description":"","columnValues":{},"attachmentId":"` + uploaded["id"].(string) + `","submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		t.Fatalf("recording: %d %v", code, answer)
	}
	w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+id+`"]}`, w.token)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	contract := w.contract(builder, `"value":1000,"isOpenValue":false`)
	if code, answer := w.Ask("POST", w.path+"/periodic-reports", ``, w.token); code >= 300 {
		t.Fatalf("issuing: %d %v", code, answer)
	}
	w.home()
	has(t, w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil).Body.String(), `<a id="itemReport.file.excel" class="quiet-button" href="/report-file/item/`+w.item+`/xlsx">`)
	for path, name := range map[string]string{"/report-file/periodic/1/xlsx": "report-1.xlsx", "/report-file/item/" + w.item + "/xlsx": "item.xlsx",
		"/report-file/contract/" + contract + "/xlsx": "contract.xlsx"} {
		answered := w.browser.Send("GET", path, nil)
		if answered.Code != http.StatusOK || !strings.HasPrefix(answered.Body.String(), "PK") {
			t.Errorf("%s: %d %s", path, answered.Code, answered.Header().Get("Content-Type"))
		}
		has(t, answered.Header().Get("Content-Disposition"), name)
	}
	if code := w.browser.Send("GET", "/report-file/item/"+w.item+"/docx", nil).Code; code != http.StatusNotFound {
		t.Errorf("a format there is none of: %d", code)
	}
	workbook := w.browser.Send("GET", "/report-file/item/"+w.item+"/xlsx", nil).Body.Bytes()
	opened, err := zip.NewReader(bytes.NewReader(workbook), int64(len(workbook)))
	if err != nil {
		t.Fatal(err)
	}
	link := ""
	for _, file := range opened.File {
		if strings.HasPrefix(file.Name, "xl/worksheets/_rels/") {
			reader, _ := file.Open()
			content, _ := io.ReadAll(reader)
			_ = reader.Close()
			if at := strings.Index(string(content), "/files/"); at >= 0 {
				link = string(content[at:])
				link = link[:strings.IndexByte(link, '"')]
			}
		}
	}
	if link == "" {
		t.Fatal("the workbook links no receipt")
	}
	receipt := w.Browser().Send("GET", link, nil)
	if receipt.Code != http.StatusOK || receipt.Body.String() != "%PDF-1.4 invoice" {
		t.Errorf("the receipt's link opens %d %q", receipt.Code, receipt.Body.String())
	}
	if code := w.Browser().Send("GET", "/files/not-a-link", nil).Code; code != http.StatusNotFound {
		t.Errorf("a link never made: %d", code)
	}
}

func TestWeb_R172_UC069_TheProjectHistoryTellsEachLineAsTheAppsDoes(t *testing.T) {
	w := newWorking(t)
	w.Ask("PUT", w.path+"/items/"+w.item, `{"name":"حديد التسليح"}`, w.token)
	w.supplier(`{"name":"مؤسسة أ"}`)
	w.approved(300)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/projectHistory"`)
	history := w.browser.Send("GET", "/tab/projectHistory?search=on", nil).Body.String()
	for _, part := range []string{`<h2 id="projectHistory.title">سجل المشروع</h2>`, `id="projectHistory.kindChoice"`, `id="projectHistory.personChoice"`,
		`الاسم كان التسليح`, `مؤسسة أ`, `300.00`} {
		has(t, history, part)
	}
	suppliers := w.browser.Send("GET", "/tab/projectHistory?area=suppliers", nil).Body.String()
	has(t, suppliers, `مؤسسة أ`)
	lacks(t, suppliers, `الاسم كان التسليح`)
	has(t, suppliers, `<input id="projectHistory.kind.suppliers.input" type="radio" name="area" value="suppliers" checked>`)
	has(t, suppliers, `<span id="projectHistory.kindChoice.chosen" class="chosen">`)
	has(t, w.browser.Send("GET", "/tab/projectHistory?text=لا+شيء", nil).Body.String(), `<p id="projectHistory.empty" class="empty">لا شيء بعد.</p>`)
	for _, path := range []string{"/tab/projectHistory", "/project-history?before=999999"} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "GET", path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", path, n, answered.Code)
			}
		}
	}
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(member)+`"}`, w.token)
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(member))
	browser.Send("POST", "/project/"+w.id, nil)
	lacks(t, browser.Send("GET", "/", nil).Body.String(), `id="web.item.projectHistory"`)
	if code := browser.Send("GET", "/project-history", nil).Code; code != http.StatusNotFound {
		t.Errorf("the project history without SeeProjectHistory: %d", code)
	}
}

func TestWeb_R172_UC069_MyHistoryTellsEveryLineOfMyOwnLogin(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<button id="web.myHistory" class="choice" type="button" hx-get="/tab/myHistory"`)
	mine := w.browser.Send("GET", "/tab/myHistory?search=on", nil).Body.String()
	has(t, mine, `<h2 id="myHistory.title">سجلي</h2>`)
	has(t, mine, `دخول برمز`)
	has(t, mine, `id="myHistory.kindChoice"`)
	lacks(t, mine, `id="myHistory.personChoice"`)
	has(t, w.browser.Send("GET", "/tab/myHistory?area=biometrics", nil).Body.String(), `<p id="myHistory.empty" class="empty">`)
	stranger, _ := signedIn(t, w.API, "User C")
	has(t, stranger.Send("GET", "/tab/myHistory", nil).Body.String(), `دخول برمز`)
	if code := stranger.Send("GET", "/my-history?before=999999", nil).Code; code != http.StatusOK {
		t.Errorf("the next page of My history with no project chosen: %d", code)
	}
	for _, path := range []string{"/tab/myHistory", "/my-history?before=999999"} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "GET", path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", path, n, answered.Code)
			}
		}
	}
}

// Findings row 293 (the owner, 23 Nov 2026): one details panel, following the tab in front - every selection the panel shows is kept for its tab,
// and a tab coming from /tab/ selects and shows its own again; a row opening a tab of its own is not kept (findings row 326). The browser's
// behavior is proved by redix-web-automation's EntriesTest and ReportsTest.
func TestWeb_D293_TheDetailsPanelFollowsTheTabInFront(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	page := browser.Send("GET", "/", nil).Body.String()
	has(t, page, `hx-on::after-settle="`)
	has(t, page, `if (front &amp;&amp; address.startsWith(&#39;/details/&#39;)) window.selected[front.id] = address`)
	has(t, page, `path.startsWith(&#39;/tab/&#39;)`)
	lacks(t, page, "openInTab")
}

// The side menu's line takes its drag for itself: pressing it starts none of the browser's own mouse actions, which dragged the side menu's link
// beside it and canceled the line's drag after its first step (redix-web-automation WorkInTheShellTest, 23 Nov 2026).
func TestWeb_R10_TheSideLinesPressStartsNoDragOfItsOwn(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	has(t, browser.Send("GET", "/", nil).Body.String(), `hx-on:pointerdown="event.preventDefault(); this.setPointerCapture(event.pointerId);`)
}

// member adds the person called name to the working project as New user does someone already in REDIX, with roleName; it is their id.
func (w working) member(name, roleName string) uuid.UUID {
	w.t.Helper()
	person, _ := w.Person(name)
	if code, answer := w.Ask("POST", w.path+"/users", `{"email":"`+testapi.EmailOf(person)+`"}`, w.token); code >= 300 {
		w.t.Fatalf("adding %s: %d %v", name, code, answer)
	}
	if roleName != "" {
		w.Ask("PUT", w.path+"/users/"+person.String()+"/role-name", `{"roleName":"`+roleName+`"}`, w.token)
	}
	return person
}

func TestWeb_R173_UC008_UsersListsEveryoneAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "مهندس الموقع")
	gone := w.member("User C", "")
	w.Ask("POST", w.path+"/users/"+gone.String()+"/disable", ``, w.token)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/users"`)
	list := w.browser.Send("GET", "/tab/users", nil).Body.String()
	has(t, list, `<small id="users.details.`+builder.String()+`" class="hint">`+testapi.EmailOf(builder)+` · مهندس الموقع</small>`)
	has(t, list, `<small id="users.permissionsLine.`+builder.String()+`" class="hint">الصلاحيات: 1</small>`)
	has(t, list, `<span id="users.status.`+gone.String()+`" class="chip">معطّل</span>`)
	has(t, list, `<button id="users.new" class="primary small" type="button" hx-get="/tab/newUser"`)
	found := w.browser.Send("GET", "/tab/users?text=مهندس", nil).Body.String()
	has(t, found, `id="users.row.`+builder.String()+`"`)
	lacks(t, found, `id="users.row.`+gone.String()+`"`)
	has(t, w.browser.Send("GET", "/tab/users?text=لا+أحد", nil).Body.String(), `<p id="users.empty" class="empty">لا يوجد مستخدم مطابق.</p>`)
	panel := w.browser.Send("GET", "/details/user/"+builder.String(), nil).Body.String()
	has(t, panel, `<h3 id="user.title">User B</h3>`)
	has(t, panel, `<dd id="user.roleName">مهندس الموقع</dd>`)
	has(t, panel, `id="users.disable"`)
	has(t, w.browser.Send("GET", "/details/user/"+gone.String(), nil).Body.String(), `id="users.enable"`)
	if code := w.browser.Send("GET", "/details/user/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("someone not in the project: %d", code)
	}
}

func TestWeb_R173_UC007_EditDisableAndEnableAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	w.home()
	has(t, w.browser.Send("GET", "/details/user/"+builder.String()+"?asking=edit", nil).Body.String(), `<input id="users.editName" name="name" maxlength="100" value="User B" autofocus>`)
	has(t, w.browser.Send("POST", "/user/"+builder.String()+"/edit", url.Values{"name": {"User B"}, "mobile": {"abc"}}).Body.String(),
		`<p id="user.refusal" class="refusal" role="alert">اكتب رقم الجوال`)
	edited := w.browser.Send("POST", "/user/"+builder.String()+"/edit", url.Values{"name": {"المهندس ب"}, "mobile": {""}, "email": {"b@example.com"}, "roleName": {"مشرف"}}).Body.String()
	has(t, edited, `<h3 id="user.title">المهندس ب</h3>`)
	has(t, edited, `<dd id="user.roleName">مشرف</dd>`)
	has(t, w.browser.Send("POST", "/user/"+builder.String()+"/edit", url.Values{"name": {"المهندس ب"}, "email": {"b@example.com"}, "roleName": {strings.Repeat("م", 51)}}).Body.String(),
		"المسمى الوظيفي 50 حرفاً على الأكثر.")
	has(t, w.browser.Send("GET", "/details/user/"+builder.String()+"?asking=disable", nil).Body.String(), "تعطيل هذا المستخدم؟")
	disabled := w.browser.Send("POST", "/user/"+builder.String()+"/disable", nil).Body.String()
	has(t, disabled, `id="users.enable"`)
	has(t, disabled, `<span id="users.status.`+builder.String()+`" class="chip">معطّل</span>`)
	has(t, w.browser.Send("POST", "/user/"+builder.String()+"/enable", nil).Body.String(), `id="users.disable"`)
	has(t, w.browser.Send("POST", "/user/"+w.manager.String()+"/disable", nil).Body.String(), "يحتاج المشروع إلى شخص واحد على الأقل يدير مستخدميه.")
	for _, path := range []string{"/user/" + builder.String() + "/archive", "/user/" + uuid.NewString() + "/edit"} {
		if code := w.browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
}

func TestWeb_R173_UsersAreForWhoeverManagesThem(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(builder))
	browser.Send("POST", "/project/"+w.id, nil)
	lacks(t, browser.Send("GET", "/", nil).Body.String(), `id="web.item.users"`)
	if code := browser.Send("GET", "/details/user/"+builder.String(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a person's panel without ManageUsers: %d", code)
	}
	if code := browser.Send("POST", "/user/"+builder.String()+"/disable", nil).Code; code != http.StatusForbidden {
		t.Errorf("disabling without ManageUsers: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/users"}, {"GET", "/details/user/" + builder.String()}, {"POST", "/user/" + builder.String() + "/edit"},
		{"POST", "/user/" + builder.String() + "/disable"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"name": {"User B2"}, "email": {testapi.EmailOf(builder)}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

func TestWeb_R173_UC008_NewUserAsksWhatTheAppsScreenAsks(t *testing.T) {
	w := newWorking(t)
	other := w.capitalTable("B")
	w.home()
	has(t, w.browser.Send("GET", "/tab/users", nil).Body.String(), `hx-get="/tab/newUser"`)
	form := w.browser.Send("GET", "/tab/newUser", nil).Body.String()
	has(t, form, `<h2 id="newUser.title">مستخدم جديد</h2>`)
	has(t, form, `id="newUser.name.hint"`)
	lacks(t, form, `type="password"`)
	has(t, form, `<input id="newUser.readProject.input" type="checkbox" checked disabled name="permission" value="ReadProject">`)
	lacks(t, form, `seeChosenCapital`)
	lacks(t, form, `seeAllCapital`)
	has(t, form, `<p id="newUser.permissions.reportsGroup" class="section-title">`)
	has(t, form, `<input id="tables.table.`+other+`.input" type="checkbox" checked data-table name="seen" value="`+other+`">`)
	has(t, form, `<input id="tables.table.`+w.table+`.input" type="checkbox" checked data-table name="seen" value="`+w.table+`">`)
	has(t, form, `<input id="tables.item.`+w.item+`.input" type="checkbox" checked data-item>`)
	lacks(t, form, `value="ApproveProjects"`)
}

func TestWeb_R173_UC008_NewUserAddsThePersonWithWhatIsTicked(t *testing.T) {
	w := newWorking(t)
	other := w.capitalTable("B")
	w.home()
	typed := func(name string, permissions ...string) url.Values {
		return url.Values{"name": {"User E"}, "mobile": {""}, "email": {name + "@example.com"}, "roleName": {"محاسب"}, "permission": permissions, "seen": {}}
	}
	refused := w.browser.Send("POST", "/users/new", typed("user.e", "ApproveProjects")).Body.String()
	has(t, refused, `<p id="newUser.message" class="refusal" role="alert">لا تُمنح هذه الصلاحية داخل مشروع.</p>`)
	has(t, refused, `<input id="newUser.email" name="email" type="email" required maxlength="254" value="user.e@example.com" autofocus>`)
	adding := typed("user.e", "RecordEntries", "SeeChosenCapital")
	adding.Set("mobile", "٠٥٠٠٠٠٠٠٠٠")
	added := w.browser.Send("POST", "/users/new", adding).Body.String()
	has(t, added, `<h3 id="user.title">User E</h3>`)
	has(t, added, `<dd id="user.roleName">محاسب</dd>`)
	has(t, added, `<input id="newUser.name" name="name" maxlength="100" value="">`)
	read := w.Database.Read
	var person string
	var mobile string
	if err := read.QueryRow("SELECT id, mobile FROM users WHERE email = 'user.e@example.com'").Scan(&person, &mobile); err != nil {
		t.Fatal(err)
	}
	if mobile != "0500000000" {
		t.Errorf("redix-api #107 R6: a mobile typed in Arabic digits is kept in Western ones, as the app sends it: %q", mobile)
	}
	var permissions, unseenOther, unseen int
	for query, into := range map[string]*int{
		"SELECT count(*) FROM project_permissions WHERE user_id = ?":                              &permissions,
		"SELECT count(*) FROM unticked_tables WHERE user_id = ? AND table_id = '" + other + "'":   &unseenOther,
		"SELECT count(*) FROM unticked_tables WHERE user_id = ? AND table_id = '" + w.table + "'": &unseen,
	} {
		if err := read.QueryRow(query, person).Scan(into); err != nil {
			t.Fatal(query, err)
		}
	}
	if permissions != 2 || unseenOther != 1 || unseen != 1 {
		t.Errorf("the new person holds %d permissions, want 2, a retired one dropped; %d and %d unseen tables", permissions, unseenOther, unseen)
	}
	seen := typed("user.f", "RecordEntries")
	seen.Set("seen", w.table)
	w.browser.Send("POST", "/users/new", seen)
	if err := read.QueryRow("SELECT count(*) FROM unticked_tables JOIN users ON users.id = unticked_tables.user_id WHERE users.email = 'user.f@example.com' AND table_id = ?", w.table).Scan(&unseen); err != nil || unseen != 0 {
		t.Errorf("a table left ticked is seen: %d unseen, %v", unseen, err)
	}
	has(t, w.browser.Send("POST", "/users/new", typed("user.e", "RecordEntries")).Body.String(), "هذا الشخص في المشروع.")
}

func TestWeb_R173_NewUserIsForWhoeverManagesTheUsers(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(builder))
	browser.Send("POST", "/project/"+w.id, nil)
	if code := browser.Send("POST", "/users/new", url.Values{"email": {"x@example.com"}}).Code; code != http.StatusForbidden {
		t.Errorf("New user without ManageUsers: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/newUser"}, {"POST", "/users/new"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"name": {"User G"}, "email": {"g@example.com"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

// tick is how a person's Permissions page draws the tick whose id is id, ticked or not, the rest of its tag cut.
func tick(id string, ticked bool) string {
	if ticked {
		return `<input id="` + id + `.input" type="checkbox" checked `
	}
	return `<input id="` + id + `.input" type="checkbox" hx-post=`
}

func TestWeb_R173_UC008_PermissionsShowWhatThePersonHoldsAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	other := w.capitalTable("B")
	w.Ask("POST", w.path+"/users/"+builder.String()+"/permissions/RecordEntries", ``, w.token)
	w.home()
	has(t, w.browser.Send("GET", "/details/user/"+builder.String(), nil).Body.String(), `hx-get="/tab/userPermissions?user=`+builder.String()+`"`)
	page := w.browser.Send("GET", "/tab/userPermissions?user="+builder.String(), nil).Body.String()
	has(t, page, `<h3 id="userPermissions.name" class="section-title">User B</h3>`)
	has(t, page, `id="userPermissions.hint"`)
	has(t, page, tick("userPermissions.readProject", true))
	has(t, page, tick("userPermissions.recordEntries", true))
	has(t, page, tick("userPermissions.manageUsers", false))
	has(t, page, `hx-post="/user/`+builder.String()+`/permission/RecordEntries"`)
	has(t, page, `hx-post="/user/`+builder.String()+`/tables?table=`+other+`"`)
	has(t, page, `hx-post="/user/`+builder.String()+`/tables?table=`+w.table+`"`)
	has(t, page, tick("tables.table."+w.table, true))
	lacks(t, page, `value="ApproveProjects"`)
	lacks(t, w.browser.Send("GET", "/tab/userPermissions?user="+uuid.NewString(), nil).Body.String(), `id="userPermissions.name"`)
}

func TestWeb_R173_UC008_EachTickIsKeptAtOnceAsTheAppsScreenKeepsIt(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	other := w.capitalTable("B")
	w.newTable("الدور الأول")
	floor := w.one("SELECT id FROM item_tables WHERE name = 'الدور الأول'")
	w.home()
	person := "/user/" + builder.String()
	held := url.Values{"held": {"on"}}
	given := w.browser.Send("POST", person+"/permission/RecordEntries", held).Body.String()
	has(t, given, tick("userPermissions.recordEntries", true))
	has(t, given, `<p id="user.permissionsLine" class="hint details-foot">الصلاحيات: 2</p>`)
	has(t, w.browser.Send("POST", person+"/tables?table="+other, nil).Body.String(), tick("tables.table."+other, false))
	has(t, w.browser.Send("POST", person+"/tables?table="+other, held).Body.String(), tick("tables.table."+other, true))
	between := w.browser.Send("POST", person+"/tables?table="+w.table, nil).Body.String()
	has(t, between, tick("tables.table."+w.table, false))
	has(t, between, tick("tables.table."+floor, true))
	has(t, between, `<input id="tables.item.`+w.item+`.input" type="checkbox" data-partial hx-post=`)
	both := w.browser.Send("POST", person+"/tables?table="+w.table+"&table="+floor, held).Body.String()
	has(t, both, `<input id="tables.item.`+w.item+`.input" type="checkbox" checked hx-post=`)
	taken := w.browser.Send("POST", person+"/permission/RecordEntries", nil).Body.String()
	has(t, taken, tick("userPermissions.recordEntries", false))
	has(t, w.browser.Send("POST", "/user/"+w.manager.String()+"/permission/ManageUsers", nil).Body.String(),
		`<p id="userPermissions.message" class="refusal" role="alert">يحتاج المشروع إلى شخص واحد على الأقل يدير مستخدميه.</p>`)
	has(t, w.browser.Send("POST", person+"/permission/ApproveProjects", held).Body.String(), "لا تُمنح هذه الصلاحية داخل مشروع.")
	out := w.browser.Send("POST", person+"/permission/ReadProject", nil).Body.String()
	lacks(t, out, `id="userPermissions.name"`)
	has(t, out, `<aside id="web.details" class="details" aria-live="polite" hx-swap-oob="true"></aside>`)
	for _, path := range []string{"/user/" + uuid.NewString() + "/permission/RecordEntries", "/user/x/permission/RecordEntries", person + "/permission/SeeAllCapital",
		"/user/" + w.manager.String() + "/tables?table=x"} {
		if code := w.browser.Send("POST", path, held).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
}

func TestWeb_R173_PermissionsAreForWhoeverManagesTheUsers(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(builder))
	browser.Send("POST", "/project/"+w.id, nil)
	if code := browser.Send("POST", "/user/"+builder.String()+"/permission/ManageUsers", url.Values{"held": {"on"}}).Code; code != http.StatusForbidden {
		t.Errorf("a tick without ManageUsers: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/userPermissions?user=" + builder.String()},
		{"POST", "/user/" + builder.String() + "/permission/RecordEntries"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"held": {"on"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

// memberBrowser is a browser signed in as person, in w's project.
func (w working) memberBrowser(person uuid.UUID) *testapi.Browser {
	w.t.Helper()
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(person))
	browser.Send("POST", "/project/"+w.id, nil)
	return browser
}

func TestWeb_R173_R112_MyPermissionsShowsWhatTheCallerHoldsAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	w.Ask("POST", w.path+"/users/"+builder.String()+"/permissions/RecordEntries", ``, w.token)
	browser := w.memberBrowser(builder)
	has(t, browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/myPermissions"`)
	mine := browser.Send("GET", "/tab/myPermissions", nil).Body.String()
	has(t, mine, `<h2 id="myPermissions.title">صلاحياتي</h2>`)
	has(t, mine, `id="myPermissions.hint"`)
	has(t, mine, `<input id="myPermissions.readProject.input" type="checkbox" checked disabled>`)
	has(t, mine, `<input id="myPermissions.recordEntries.input" type="checkbox" checked disabled>`)
	has(t, mine, `<input id="myPermissions.manageUsers.input" type="checkbox" disabled>`)
	has(t, mine, `<input id="tables.table.`+w.table+`.input" type="checkbox" checked disabled>`)
	has(t, mine, `<button id="myPermissions.ask" class="primary small" type="button" hx-get="/tab/permissionRequest" hx-target="[id='web.content']">`)
	lacks(t, mine, `id="myPermissions.request"`)
	lacks(t, mine, `id="tables.heading.hint"`)
	found := browser.Send("GET", "/tab/myPermissions?text=تسجيل", nil).Body.String()
	has(t, found, `id="myPermissions.recordEntries.input"`)
	lacks(t, found, `id="myPermissions.manageUsers.input"`)
	w.home()
	other := w.capitalTable("B")
	w.browser.Send("POST", "/user/"+builder.String()+"/tables?table="+w.table, nil)
	seeing := w.memberBrowser(builder).Send("GET", "/tab/myPermissions", nil).Body.String()
	has(t, seeing, `<p id="tables.heading.hint" class="hint">التقرير الدوري لمن يرى كل الجداول</p>`)
	has(t, seeing, `<input id="tables.table.`+other+`.input" type="checkbox" checked disabled>`)
}

func TestWeb_R173_R112_AskingNeedsAProjectAndAnswersAFailingDatabase(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	outside := w.Browser()
	outside.SignIn(testapi.EmailOf(builder))
	for _, ask := range []struct{ method, path string }{{"GET", "/details/permission-request"}, {"POST", "/permission-request"}, {"POST", "/permission-request/withdraw"}} {
		if code := outside.Send(ask.method, ask.path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s %s with no project: %d", ask.method, ask.path, code)
		}
	}
	browser := w.memberBrowser(builder)
	for _, ask := range []struct{ method, path string }{{"GET", "/details/permission-request?permission=ManageUsers"}, {"POST", "/permission-request"},
		{"POST", "/permission-request/withdraw"}, {"GET", "/tab/permissionRequest"}} {
		for n := int64(1); ; n++ {
			answered, failed := browser.SendFailing(n, ask.method, ask.path, url.Values{"permission": {"ManageUsers"}, "reason": {"أتابع المستخدمين"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

func TestWeb_R173_R112_AskForPermissionsAndWithdrawAsTheAppsScreens(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	w.Ask("POST", w.path+"/users/"+builder.String()+"/permissions/RecordEntries", ``, w.token)
	browser := w.memberBrowser(builder)
	asking := browser.Send("GET", "/tab/permissionRequest", nil).Body.String()
	has(t, asking, `id="permissionRequest.send" class="primary small" type="button" disabled`)
	has(t, asking, `<input id="permissionRequest.readProject.input" type="checkbox" checked disabled name="permission" value="ReadProject">`)
	has(t, asking, `<input id="permissionRequest.recordEntries.input" type="checkbox" checked name="permission" value="RecordEntries">`)
	lacks(t, asking, `seeChosenCapital`)
	wanted := url.Values{"permission": {"ManageUsers", "SeeReports"}}
	dialog := browser.Send("GET", "/details/permission-request?"+wanted.Encode(), nil).Body.String()
	has(t, dialog, `id="permissionRequest.reason"`)
	has(t, dialog, "يُضاف: إدارة المستخدمين، ")
	has(t, dialog, "يُزال: تسجيل المصروفات")
	has(t, browser.Send("POST", "/permission-request", wanted).Body.String(), `<p id="permissionRequest.refusal" class="refusal" role="alert">اذكر السبب</p>`)
	wanted.Set("reason", "أتابع المستخدمين")
	sent := browser.Send("POST", "/permission-request", wanted)
	if sent.Header().Get("HX-Retarget") != "[id='web.content']" {
		t.Errorf("Send brings My permissions to the content area: %q", sent.Header().Get("HX-Retarget"))
	}
	has(t, sent.Body.String(), `<p id="myPermissions.notice" class="notice" role="status">أُرسل طلبك إلى مدير المستخدمين</p>`)
	has(t, sent.Body.String(), "طلبك بانتظار الموافقة\nيُضاف: إدارة المستخدمين")
	has(t, sent.Body.String(), `id="myPermissions.withdraw"`)
	lacks(t, sent.Body.String(), `id="web.tab.permissionRequest"`)
	has(t, sent.Body.String(), `<div id="web.tab.myPermissions" class="tab" role="tab" aria-selected="true">`)
	if waiting := w.Count(`SELECT count(*) FROM permission_requests WHERE user_id = '` + builder.String() + `' AND status = 0`); waiting != 1 {
		t.Errorf("the request waits: %d", waiting)
	}
	withdrawn := browser.Send("POST", "/permission-request/withdraw", nil).Body.String()
	has(t, withdrawn, "سُحب طلبك")
	lacks(t, withdrawn, `id="myPermissions.request"`)
	has(t, browser.Send("POST", "/permission-request/withdraw", nil).Body.String(), `<p id="myPermissions.refusal" class="refusal" role="alert">رُفض الطلب</p>`)
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	closed := w.memberBrowser(builder)
	has(t, closed.Send("GET", "/tab/myPermissions", nil).Body.String(), `hx-get="/tab/permissionRequest" hx-target="[id='web.content']">`)
	has(t, closed.Send("POST", "/permission-request", wanted).Body.String(), "أُرسل طلبك إلى مدير المستخدمين")
}

// redix-api #107 D4, R5, R8: Users' forms check what HTML can before sending, their numbers the API's own: a person's name, mobile, email and role
// name, and a request's reason.
func TestWeb_R107_UsersHoldTheBrowserToTheAPIsLimits(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	if code, answer := w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder)); code != http.StatusCreated {
		t.Fatalf("asking: %d %v", code, answer)
	}
	var asked string
	if err := w.Database.Read.QueryRow("SELECT id FROM permission_requests WHERE user_id = ?", builder).Scan(&asked); err != nil {
		t.Fatal(err)
	}
	w.home()
	newUser := w.browser.Send("GET", "/tab/newUser", nil).Body.String()
	has(t, newUser, `name="name" maxlength="100"`)
	has(t, newUser, `name="roleName" maxlength="50"`)
	has(t, newUser, `type="tel" maxlength="20" pattern="[+]?[0-9٠-٩]*"`)
	has(t, newUser, `type="email" required maxlength="254"`)
	edit := w.browser.Send("GET", "/details/user/"+builder.String()+"?asking=edit", nil).Body.String()
	has(t, edit, `type="email" required maxlength="254"`)
	has(t, edit, `name="roleName" maxlength="50"`)
	has(t, w.memberBrowser(builder).Send("GET", "/details/permission-request?permission=ManageUsers", nil).Body.String(), `required maxlength="500"`)
	has(t, w.browser.Send("GET", "/details/permission-request/"+asked+"/reject", nil).Body.String(), `required maxlength="500"`)
}

func TestWeb_R173_R112_PermissionRequestsApproveAndRejectAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	ask := func() string {
		w.t.Helper()
		if code, answer := w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder)); code != http.StatusCreated {
			t.Fatalf("asking: %d %v", code, answer)
		}
		var id string
		if err := w.Database.Read.QueryRow("SELECT id FROM permission_requests WHERE user_id = ? AND status = 0", builder).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	asked := ask()
	w.home()
	list := w.browser.Send("GET", "/tab/requests", nil).Body.String()
	has(t, list, `<strong id="permissionRequests.row.`+asked+`.title">User B</strong>`)
	has(t, list, "يُضاف: إدارة المستخدمين\nأتابع المستخدمين\n")
	has(t, w.browser.Send("GET", "/details/permission-request/"+asked+"/reject", nil).Body.String(), `<h3 id="permissionRequests.reject.title">رفض طلب User B</h3>`)
	has(t, w.browser.Send("POST", "/permission-request/"+asked+"/reject", nil).Body.String(), `<p id="permissionRequests.rejectRefusal" class="refusal" role="alert">اذكر السبب</p>`)
	rejected := w.browser.Send("POST", "/permission-request/"+asked+"/reject", url.Values{"reason": {"ليس الآن"}}).Body.String()
	has(t, rejected, `<div id="web.content" hx-swap-oob="innerHTML">`)
	has(t, rejected, "رُفض طلب User B")
	has(t, rejected, `<p id="permissionRequests.empty" class="empty">لا طلب بانتظار الموافقة</p>`)
	has(t, w.memberBrowser(builder).Send("GET", "/tab/myPermissions", nil).Body.String(), "رُفض طلبك: ليس الآن")
	asked = ask()
	approved := w.browser.Send("POST", "/permission-request/"+asked+"/approve", nil).Body.String()
	has(t, approved, "اعتُمد طلب User B")
	if held := w.Count(`SELECT count(*) FROM project_permissions WHERE user_id = '` + builder.String() + `' AND permission = 'ManageUsers'`); held != 1 {
		t.Errorf("approving gives what was asked: %d", held)
	}
	for _, path := range []string{"/permission-request/" + asked + "/approve", "/permission-request/" + uuid.NewString() + "/approve", "/permission-request/" + asked + "/archive"} {
		if code := w.browser.Send("POST", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code := w.browser.Send("GET", "/details/permission-request/"+uuid.NewString()+"/reject", nil).Code; code != http.StatusNotFound {
		t.Errorf("rejecting no request: %d", code)
	}
}

func TestWeb_R173_R112_RequestsAreForWhoeverManagesTheUsers(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder))
	var asked string
	if err := w.Database.Read.QueryRow("SELECT id FROM permission_requests WHERE user_id = ?", builder).Scan(&asked); err != nil {
		t.Fatal(err)
	}
	browser := w.memberBrowser(builder)
	lacks(t, browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/requests"`)
	if code := browser.Send("POST", "/permission-request/"+asked+"/approve", nil).Code; code != http.StatusForbidden {
		t.Errorf("approving without ManageUsers: %d", code)
	}
	if code := browser.Send("GET", "/details/permission-request/"+asked+"/reject", nil).Code; code != http.StatusNotFound {
		t.Errorf("Reject's sheet without ManageUsers: %d", code)
	}
	w.home()
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	has(t, w.browser.Send("POST", "/permission-request/"+asked+"/approve", nil).Body.String(), "اعتُمد طلب User B")
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/requests"}, {"GET", "/tab/myPermissions"}, {"GET", "/details/permission-request/" + asked + "/reject"},
		{"POST", "/permission-request/" + asked + "/reject"}, {"POST", "/permission-request/withdraw"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"reason": {"ليس الآن"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

// idsIn is the ids query answers, in its order, joined by commas as a reorder sends them.
func (w working) idsIn(query string, args ...any) []string {
	w.t.Helper()
	rows, err := w.Database.Read.Query(query, args...)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			w.t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestWeb_R174_UC012_CategoriesAndItemsListAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	category := w.categoryOf(w.item)
	w.home()
	list := w.browser.Send("GET", "/tab/categories", nil).Body.String()
	has(t, list, `<h2 id="categories.title">التصنيفات والبنود</h2>`)
	has(t, list, `<button id="categories.add" class="primary small" type="button" hx-get="/details/structure/category/new" hx-target="[id='web.details']">`)
	has(t, list, `<button id="categories.addItem" class="quiet-button" type="button" hx-get="/details/structure/item/new" hx-target="[id='web.details']">إضافة بند</button>`)
	has(t, list, `<p id="categories.hint" class="hint wide">اسحب لتغيير الترتيب، وهو ترتيب التقرير الدوري.</p>`)
	has(t, list, `<tbody id="categories.card.`+category+`" data-id="`+category+`" data-reorder="/structure/category/`+category+`/reorder" draggable="true">`)
	has(t, list, `<strong id="categories.name.`+category+`">الحديد</strong>`)
	has(t, list, `<small id="categories.details.`+category+`" class="hint">البنود: 1</small>`)
	has(t, list, `<span id="categories.itemName.`+w.item+`">التسليح</span>`)
	has(t, list, `<small id="categories.itemDetails.`+w.item+`" class="hint">الجداول: 1</small>`)
	has(t, list, `data-reorder="/structure/reorder"`)
	found := w.browser.Send("GET", "/tab/categories?text=التسليح", nil).Body.String()
	has(t, found, `id="categories.card.`+category+`"`)
	if strings.Count(found, `<tbody id="categories.card.`) != 1 {
		t.Errorf("the search keeps the category whose item it finds: %d", strings.Count(found, `<tbody id="categories.card.`))
	}
	lacks(t, found, `draggable="true"`)
	none := w.browser.Send("GET", "/tab/categories?text=nothing-here", nil).Body.String()
	has(t, none, `<p id="categories.empty.expenses" class="empty">`)
	has(t, none, `<p id="categories.empty.revenue" class="empty">`)
}

// redix-api #193 R18, R19, D19: the report's two sides show apart, each with its own lines: a main category with its items, an empty one saying so,
// and an item standing alone.
func TestWeb_R193_R18_R19_EachSideShowsItsMainCategoriesAndTheItemsStandingAlone(t *testing.T) {
	w := newWorking(t)
	_, empty := w.Ask("POST", w.path+"/categories", `{"name":"المبيعات","isRevenue":true}`, w.token)
	_, alone := w.NewItem(w.token, w.path, "", "بند مستقل", "expenses")
	aloneID, emptyID := testapi.Field(alone, "id").(string), testapi.Field(empty, "id").(string)
	w.home()
	list := w.browser.Send("GET", "/tab/categories", nil).Body.String()
	has(t, list, `<h3 id="categories.sideTitle.expenses" class="section-title">مصروفات</h3>`)
	expenses, revenue, _ := strings.Cut(list, `<h3 id="categories.sideTitle.revenue" class="section-title">إيرادات</h3>`)
	has(t, expenses, `<table id="categories.table.expenses" class="grid structure" data-reorder="/structure/reorder"`)
	has(t, expenses, `id="categories.card.`+w.categoryOf(w.item)+`"`)
	has(t, expenses, `id="categories.item.`+aloneID+`"`)
	lacks(t, expenses, `id="categories.tile.`+aloneID+`"`)
	lacks(t, expenses, emptyID)
	has(t, revenue, `<table id="categories.table.revenue" class="grid structure" data-reorder="/structure/reorder"`)
	has(t, revenue, `<td id="categories.noItems.`+emptyID+`" class="hint">لا توجد بنود بعد.</td>`)
	lacks(t, revenue, aloneID)
	has(t, w.browser.Send("GET", "/details/structure/category/"+emptyID, nil).Body.String(), `<dd id="category.side">إيرادات</dd>`)
	has(t, w.browser.Send("GET", "/details/structure/item/"+aloneID, nil).Body.String(), `<dd id="item.category">بلا تصنيف رئيسي</dd>`)
}

func TestWeb_R174_UC012_CategoriesAndItemsChangeAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/details/structure/category/new", nil).Body.String(), `<form id="category.form" class="details-form" hx-post="/structure/category/new/add"`)
	has(t, w.browser.Send("POST", "/structure/category/new/add", url.Values{"name": {" "}}).Body.String(), `<p id="category.refusal" class="refusal" role="alert">أدخل اسماً من 1 إلى 100 حرف.</p>`)
	added := w.browser.Send("POST", "/structure/category/new/add", url.Values{"name": {"الخرسانة"}, "side": {"expenses"}}).Body.String()
	has(t, added, `<h3 id="category.title">الخرسانة</h3>`)
	has(t, added, `<dd id="category.side">مصروفات</dd>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	category := w.one("SELECT id FROM categories WHERE name = 'الخرسانة'")
	renaming := w.browser.Send("GET", "/details/structure/category/"+category+"?asking=rename", nil).Body.String()
	has(t, renaming, `<input id="category.name" name="name" required maxlength="100" value="الخرسانة" autofocus>`)
	lacks(t, renaming, `id="categories.categorySide"`)
	has(t, w.browser.Send("POST", "/structure/category/"+category+"/rename", url.Values{"name": {"الخرسانة المسلحة"}}).Body.String(), `<h3 id="category.title">الخرسانة المسلحة</h3>`)
	disabled := w.browser.Send("POST", "/structure/category/"+category+"/disable", nil).Body.String()
	has(t, disabled, `<dd id="category.items">معطّل</dd>`)
	has(t, disabled, `id="categories.enable.`+category+`"`)
	has(t, w.browser.Send("POST", "/structure/category/"+category+"/enable", nil).Body.String(), `id="categories.disable.`+category+`"`)
	asking := w.browser.Send("GET", "/details/structure/category/"+category+"?asking=item", nil).Body.String()
	has(t, asking, `<input id="categories.itemSide" type="hidden" name="side" value="expenses">`)
	has(t, asking, `<input id="categories.itemCategory" type="hidden" name="category" value="`+category+`">`)
	lacks(t, asking, `id="categories.side.revenue.input"`)
	purchases := w.SetID(w.token, w.path, testapi.PurchasesSet)
	item := w.browser.Send("POST", "/structure/item/new/add", url.Values{"name": {"الصب"}, "side": {"expenses"}, "category": {category}, "typed": {"on"}, "table": {"0"},
		"name.0": {""}, "set.0": {purchases}}).Body.String()
	has(t, item, `<h3 id="item.title">الصب</h3>`)
	has(t, item, `<dd id="item.tables">الجداول: 1</dd>`)
	has(t, item, `<dd id="item.side">مصروفات</dd>`)
	has(t, item, `<dd id="item.category">الخرسانة المسلحة</dd>`)
	poured := w.one("SELECT id FROM items WHERE name = 'الصب'")
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/rename", url.Values{"name": {"صب الخرسانة"}}).Body.String(), `<h3 id="item.title">صب الخرسانة</h3>`)
	has(t, w.browser.Send("GET", "/details/structure/item/"+poured+"?asking=side", nil).Body.String(),
		`<input id="categories.side.expenses.input" type="radio" name="side" value="expenses" checked>`)
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/side", url.Values{"side": {"revenue"}}).Body.String(),
		`<p id="item.refusal" class="refusal" role="alert">تصنيف المصروفات لبنود المصروفات، وتصنيف الإيرادات لبنود الإيرادات.</p>`)
	w.browser.Send("POST", "/structure/item/"+poured+"/category", url.Values{"category": {""}})
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/side", url.Values{"side": {"revenue"}}).Body.String(), `<dd id="item.side">إيرادات</dd>`)
	w.sent(100)
	has(t, w.browser.Send("POST", "/structure/item/"+w.item+"/side", url.Values{"side": {"revenue"}}).Body.String(), "هذا البند عليه قيود، أو قيود حُذفت بعد اعتمادها، فلا يتغيّر جانبه.")
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/percentages", url.Values{"held": {"on"}}).Body.String(),
		`<input id="categories.tablePercentages.input" type="checkbox" name="held" value="on" checked`)
	if on := w.Count(`SELECT count(*) FROM items WHERE id = '` + poured + `' AND shows_table_percentages = 1`); on != 1 {
		t.Errorf("the table percentages are kept: %d", on)
	}
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/disable", nil).Body.String(), `<dd id="item.tables">معطّل</dd>`)
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/enable", nil).Body.String(), `id="categories.disableItem"`)
	for _, path := range []string{"/structure/item/" + poured + "/archive", "/structure/item/" + uuid.NewString() + "/rename", "/structure/category/" + uuid.NewString() + "/rename",
		"/structure/unit/" + poured + "/rename", "/structure/category/new/rename", "/structure/unit/new/add"} {
		if code := w.browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	for _, path := range []string{"/details/structure/item/" + uuid.NewString(), "/details/structure/category/" + uuid.NewString(), "/details/structure/unit/" + poured} {
		if code := w.browser.Send("GET", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
}

// redix-api #193 R19, D19: a main category is of a side chosen once; it is deleted, asked first, only while it holds no item; an item moves into a
// category of its side and out of it at any time.
func TestWeb_R193_R19_AMainCategoryIsMadeFilledEmptiedAndDeleted(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/details/structure/category/new", nil).Body.String(),
		`<input id="categories.categorySide.revenue.input" type="radio" name="side" value="revenue">`)
	has(t, w.browser.Send("POST", "/structure/category/new/add", url.Values{"name": {""}, "side": {"revenue"}}).Body.String(),
		`<input id="categories.categorySide.revenue.input" type="radio" name="side" value="revenue" checked>`)
	has(t, w.browser.Send("POST", "/structure/category/new/add", url.Values{"name": {"الإيجارات"}, "side": {"revenue"}}).Body.String(), `<dd id="category.side">إيرادات</dd>`)
	w.browser.Send("POST", "/structure/category/new/add", url.Values{"name": {"الواجهات"}, "side": {"expenses"}})
	rents, finishing := w.one("SELECT id FROM categories WHERE name = 'الإيجارات'"), w.one("SELECT id FROM categories WHERE name = 'الواجهات'")
	moving := w.browser.Send("GET", "/details/structure/item/"+w.item+"?asking=category", nil).Body.String()
	has(t, moving, `<option id="categories.itemCategoryOption.none" value="">بلا تصنيف رئيسي</option>`)
	has(t, moving, `<option id="categories.itemCategoryOption.`+finishing+`" value="`+finishing+`">الواجهات</option>`)
	has(t, moving, `<option id="categories.itemCategoryOption.`+w.categoryOf(w.item)+`" value="`+w.categoryOf(w.item)+`" selected>الحديد</option>`)
	lacks(t, moving, rents)
	has(t, w.browser.Send("POST", "/structure/item/"+w.item+"/category", url.Values{"category": {rents}}).Body.String(),
		`<p id="item.refusal" class="refusal" role="alert">تصنيف المصروفات لبنود المصروفات، وتصنيف الإيرادات لبنود الإيرادات.</p>`)
	has(t, w.browser.Send("POST", "/structure/item/"+w.item+"/category", url.Values{"category": {finishing}}).Body.String(), `<dd id="item.category">الواجهات</dd>`)
	has(t, w.browser.Send("GET", "/details/structure/category/"+finishing+"?asking=delete", nil).Body.String(),
		`<p id="category.deleteQuestion.0" class="section-title">حذفه؟</p>`)
	has(t, w.browser.Send("POST", "/structure/category/"+finishing+"/delete", nil).Body.String(),
		`<p id="category.refusal" class="refusal" role="alert">انقل بنوده منه أولًا.</p>`)
	has(t, w.browser.Send("POST", "/structure/item/"+w.item+"/category", url.Values{"category": {""}}).Body.String(), `<dd id="item.category">بلا تصنيف رئيسي</dd>`)
	deleted := w.browser.Send("POST", "/structure/category/"+finishing+"/delete", nil).Body.String()
	has(t, deleted, `<div id="web.content" hx-swap-oob="innerHTML">`)
	lacks(t, deleted, finishing)
	if left := w.Count("SELECT count(*) FROM categories WHERE id = ?", finishing); left != 0 {
		t.Errorf("an empty category is deleted: %d left", left)
	}
}

// redix-api #193 R18, R21, R24, G13: Add item asks the side of an item standing alone and any number of tables, each with its name and its columns, a
// contract's its contractor and value in place of its name; another table, one taken away, a tick and another side draw the tables again as typed; kept,
// the item has them all; refused, what was typed stays.
func TestWeb_R193_R21_R24_R30_AnItemIsAddedWithItsTablesAContractsAmongThem(t *testing.T) {
	w := newWorking(t)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	w.home()
	purchases, payments, revenue := w.SetID(w.token, w.path, testapi.PurchasesSet), w.SetID(w.token, w.path, testapi.PaymentsSet), w.SetID(w.token, w.path, testapi.RevenueSet)
	form := w.browser.Send("GET", "/details/structure/item/new", nil).Body.String()
	for _, part := range []string{`<input id="categories.side.expenses.input" type="radio" name="side" value="expenses" checked hx-get="/details/structure/item/new"`,
		`<p id="categories.tablesHeading" class="section-title">الجداول</p>`, `<span id="item.table.0.number">جدول 1</span>`,
		`<label id="item.table.0.name.label" for="item.table.0.name">اسم الجدول</label>`, `<button id="item.table.add" class="quiet-button" type="button"`,
		`<input id="item.table.0.contract.input" type="checkbox" name="contract.0" value="on" title=`,
		`<option id="item.table.0.set.option.` + purchases + `" value="` + purchases + `" selected>` + testapi.PurchasesSet + `</option>`} {
		has(t, form, part)
	}
	typed := func(changes ...string) url.Values {
		values := url.Values{"typed": {"on"}, "name": {"بنود الدرج"}, "side": {"expenses"}, "table": {"0", "1"}, "name.0": {"مواد"}, "set.0": {purchases}, "set.1": {purchases}}
		for at := 0; at < len(changes); at += 2 {
			values.Set(changes[at], changes[at+1])
		}
		return values
	}
	pressed := func(changes ...string) string {
		return w.browser.Send("GET", "/details/structure/item/new?"+typed(changes...).Encode(), nil).Body.String()
	}
	has(t, pressed("press", "add", "at", "0"), `<span id="item.table.2.number">جدول 3</span>`)
	one := pressed("press", "remove", "at", "0")
	lacks(t, one, `value="مواد"`)
	lacks(t, one, `id="item.table.1.fields"`)
	ticked := pressed("press", "tick", "at", "1", "contract.1", "on")
	has(t, ticked, `<input id="item.table.0.name" name="name.0" maxlength="100" value="مواد" placeholder="">`)
	has(t, ticked, `<input id="item.table.1.value" name="value.1"`)
	has(t, ticked, `<option id="item.table.1.contractor.option.`+builder+`" value="`+builder+`">مقاول أ</option>`)
	lacks(t, ticked, `id="item.table.1.name"`)
	lacks(t, pressed("press", "search", "at", "1", "contract.1", "on", "contractorText.1", "لا أحد"), `id="item.table.1.contractor.option.`+builder+`"`)
	onRevenue := pressed("press", "side", "at", "0", "contract.1", "on", "side", "revenue")
	lacks(t, onRevenue, `id="item.table.0.contract"`)
	has(t, onRevenue, `<option id="item.table.1.set.option.`+revenue+`" value="`+revenue+`" selected>`)
	for _, refused := range [][]string{{"أدخل قيمة عقد أكبر من صفر، بخانتين عشريتين على الأكثر.", "contract.1", "on", "contractor.1", builder, "value.1", "x"},
		{"اختر مقاولاً من الموردين.", "contract.1", "on", "value.1", "1000"}, {"يوجد جدول بهذا الاسم.", "name.1", "مواد"}, {"أدخل اسماً من 1 إلى 100 حرف.", "name", " "}} {
		answered := w.browser.Send("POST", "/structure/item/new/add", typed(refused[1:]...)).Body.String()
		has(t, answered, `<p id="item.refusal" class="refusal" role="alert">`+refused[0]+`</p>`)
		has(t, answered, `value="مواد"`)
	}
	added := w.browser.Send("POST", "/structure/item/new/add", typed("contract.1", "on", "contractor.1", builder, "value.1", "1,000", "set.1", payments)).Body.String()
	has(t, added, `<dd id="item.tables">الجداول: 2</dd>`)
	has(t, added, `<dd id="item.category">بلا تصنيف رئيسي</dd>`)
	has(t, added, `>بنود الدرج</span>`)
	item := w.one("SELECT id FROM items WHERE name = 'بنود الدرج'")
	tables := w.browser.Send("GET", "/tab/itemTables?item="+item, nil).Body.String()
	has(t, tables, `">مواد</span>`)
	has(t, tables, `">مقاول أ</span>`)
	has(t, tables, `class="hint">عقد · المتبقي 1,000.00 · القيود: 0 · `+testapi.PaymentsSet+`</small>`)
	unnamed := w.browser.Send("POST", "/structure/item/new/add", url.Values{"typed": {"on"}, "name": {"الدهان"}, "side": {"expenses"}, "table": {"0"}, "name.0": {" "}, "set.0": {purchases}}).Body.String()
	has(t, unnamed, `<dd id="item.tables">الجداول: 1</dd>`)
	has(t, w.browser.Send("GET", "/tab/itemTables?item="+w.one("SELECT id FROM items WHERE name = 'الدهان'"), nil).Body.String(), `">الدهان</span>`)
	income := w.browser.Send("POST", "/structure/item/new/add", url.Values{"name": {"عوائد الإعلان"}, "side": {"revenue"}, "typed": {"on"}}).Body.String()
	has(t, income, `<dd id="item.tables">الجداول: 0</dd>`)
	_, revenueSide, _ := strings.Cut(income, `id="categories.sideTitle.revenue"`)
	has(t, revenueSide, `>عوائد الإعلان</span>`)
	category := w.browser.Send("GET", "/details/structure/category/"+w.one("SELECT id FROM categories WHERE is_revenue = 1 LIMIT 1")+"?asking=item", nil).Body.String()
	has(t, category, `<input id="categories.itemSide" type="hidden" name="side" value="revenue">`)
	lacks(t, category, `id="item.table.0.contract"`)
}

// redix-api #193 R43, R44: in a new project, which has no column set, Add item offers none and refuses a table, named or a contract, keeping nothing; an
// item without tables is added.
func TestWeb_R193_R43_R44_ATableIsRefusedWhileTheProjectHasNoColumnSet(t *testing.T) {
	w := newWorking(t)
	_, answer := w.Ask("POST", "/projects", `{"name":"مشروع B","startDate":"2026-11-01","units":[]}`, w.token)
	w.id = testapi.Field(answer, "id").(string)
	w.path = "/projects/" + w.id
	w.Ask("POST", w.path+"/approve", ``, w.Admin())
	builder := w.supplier(`{"name":"مقاول أ"}`)
	w.home()
	form := w.browser.Send("GET", "/details/structure/item/new", nil).Body.String()
	has(t, form, "＋ أضف الأعمدة")
	lacks(t, form, `name="set.0"`)
	for _, table := range []url.Values{{"name.0": {"مواد"}}, {"contract.0": {"on"}, "contractor.0": {builder}, "value.0": {"1000"}}} {
		table["typed"], table["name"], table["side"], table["table"] = []string{"on"}, []string{"الحديد"}, []string{"expenses"}, []string{"0"}
		refused := w.browser.Send("POST", "/structure/item/new/add", table).Body.String()
		has(t, refused, `<p id="item.refusal" class="refusal" role="alert">أضف أعمدة هذا الجدول أولًا.</p>`)
	}
	if kept := w.Count("SELECT count(*) FROM items WHERE project_id = ?", w.id); kept != 0 {
		t.Errorf("a refused item was kept: %d", kept)
	}
	added := w.browser.Send("POST", "/structure/item/new/add", url.Values{"typed": {"on"}, "name": {"الحديد"}, "side": {"expenses"}}).Body.String()
	has(t, added, `<dd id="item.tables">الجداول: 0</dd>`)
}

// redix-api #193 D29: a contract's tick is gray for whoever may not keep the settings, and so are Edit and Delete of a contract's table.
func TestWeb_R193_D29_AContractsTickIsGrayForWhoeverMayNotKeepTheSettings(t *testing.T) {
	w := newWorking(t)
	contract := w.contract(w.supplier(`{"name":"مقاول أ"}`), `"value":1000,"isOpenValue":false`)
	shaper := w.member("User B", "")
	w.Ask("POST", w.path+"/users/"+shaper.String()+"/permissions/ManageStructure", ``, w.token)
	browser := w.memberBrowser(shaper)
	has(t, browser.Send("GET", "/details/structure/item/new", nil).Body.String(), `name="contract.0" value="on" disabled title="إدارة الإعدادات"`)
	panel := browser.Send("GET", "/details/tables/"+w.item+"/"+contract, nil).Body.String()
	has(t, panel, `<button id="tables.edit" class="quiet-button" type="button" hx-get="/details/tables/`+w.item+`/`+contract+`?asking=edit" hx-target="[id='web.details']" disabled`)
	has(t, panel, `<button id="tables.delete" class="quiet-button" type="button" hx-get="/details/tables/`+w.item+`/`+contract+`?asking=delete" hx-target="[id='web.details']" disabled`)
	lacks(t, browser.Send("GET", "/details/tables/"+w.item+"/"+w.table, nil).Body.String(), ` disabled`)
	refused := browser.Send("POST", "/tables/"+w.item+"/"+contract+"/delete", nil)
	if w.Count("SELECT count(*) FROM contracts") != 1 {
		t.Errorf("a contract's table is removed without ManageSettings: %d %s", refused.Code, refused.Body)
	}
}

// UC-012 AC-39.1, D1, redix-api #193 R18: an item moves among its category's, and a side's lines among their own, and the order is kept, the order
// the periodic report reads; an order that is not exactly the list's is refused.
func TestWeb_R174_D1_ARowMovesAmongItsOwnAndTheOrderIsKept(t *testing.T) {
	w := newWorking(t)
	category := w.categoryOf(w.item)
	w.NewItem(w.token, w.path, category, "الربط", "expenses")
	_, alone := w.NewItem(w.token, w.path, "", "بند مستقل", "expenses")
	w.home()
	inCategory := "SELECT item_id FROM item_categories JOIN items ON items.id = item_categories.item_id WHERE category_id = ? ORDER BY items.sort_order"
	items := w.idsIn(inCategory, category)
	slices.Reverse(items)
	moved := w.browser.Send("POST", "/structure/category/"+category+"/reorder", url.Values{"ids": {strings.Join(items, ",")}}).Body.String()
	if strings.Index(moved, `id="categories.item.`+items[0]+`"`) > strings.Index(moved, `id="categories.item.`+items[1]+`"`) {
		t.Error("the items show in the order kept")
	}
	if again := w.idsIn(inCategory, category); !slices.Equal(again, items) {
		t.Errorf("the items' order is kept: %v", again)
	}
	lines := append(w.idsIn("SELECT id FROM categories WHERE project_id = ? AND is_revenue = 0 ORDER BY sort_order", w.id), testapi.Field(alone, "id").(string))
	slices.Reverse(lines)
	first := w.browser.Send("POST", "/structure/reorder", url.Values{"ids": {strings.Join(lines, ",")}}).Body.String()
	for at := range lines[1:] {
		if strings.Index(first, `id="categories.card.`+lines[at]+`"`) > strings.Index(first, `id="categories.card.`+lines[at+1]+`"`) {
			t.Errorf("a side's lines show in the order kept: %s before %s", lines[at+1], lines[at])
		}
	}
	has(t, w.browser.Send("POST", "/structure/reorder", url.Values{"ids": {lines[0]}}).Body.String(),
		`<p id="categories.refusal" class="refusal wide" role="alert">تغيّرت القائمة. حاول مرة أخرى.</p>`)
	if code := w.browser.Send("POST", "/structure/category/x/reorder", nil).Code; code != http.StatusNotFound {
		t.Errorf("a category that is no id: %d", code)
	}
}

func TestWeb_R174_StructureIsForWhoeverShapesItAndAFinishedProjectChangesNothing(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.memberBrowser(builder)
	lacks(t, browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/categories"`)
	if code := browser.Send("POST", "/structure/item/"+w.item+"/rename", url.Values{"name": {"x"}}).Code; code != http.StatusForbidden {
		t.Errorf("renaming without ManageStructure: %d", code)
	}
	if code := browser.Send("POST", "/structure/reorder", nil).Code; code != http.StatusForbidden {
		t.Errorf("reordering without ManageStructure: %d", code)
	}
	if code := browser.Send("GET", "/details/structure/item/"+w.item, nil).Code; code != http.StatusNotFound {
		t.Errorf("an item's panel without ManageStructure: %d", code)
	}
	w.home()
	w.eachCallFails(url.Values{"name": {"البند"}, "ids": {w.item}}, "GET /tab/categories", "GET /details/structure/item/"+w.item, "POST /structure/item/"+w.item+"/rename",
		"POST /structure/category/new/add", "POST /structure/reorder")
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	finished := w.browser.Send("GET", "/tab/categories", nil).Body.String()
	has(t, finished, `hx-target="[id='web.details']" disabled>`)
	lacks(t, finished, `id="categories.hint"`)
	lacks(t, finished, `draggable="true"`)
	lacks(t, w.browser.Send("GET", "/details/structure/item/"+w.item, nil).Body.String(), `id="categories.item.rename"`)
	has(t, w.browser.Send("POST", "/structure/item/"+w.item+"/rename", url.Values{"name": {"x"}}).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
	has(t, w.browser.Send("POST", "/structure/reorder", nil).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
}

// categoryOf is the main category item is in.
func (w working) categoryOf(item string) string {
	w.t.Helper()
	return w.one("SELECT category_id FROM item_categories WHERE item_id = ?", item)
}

// one is the one text query answers.
func (w working) one(query string, args ...any) string {
	w.t.Helper()
	var text string
	if err := w.Database.Read.QueryRow(query, args...).Scan(&text); err != nil {
		w.t.Fatal(query, err)
	}
	return text
}

// eachCallFails asks each page with typed, every call of its to the database made to fail in turn, and wants 500 each time.
func (w working) eachCallFails(typed url.Values, pages ...string) {
	w.t.Helper()
	for _, page := range pages {
		method, path, _ := strings.Cut(page, " ")
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, method, path, typed)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				w.t.Errorf("%s with the database failing at its call %d answers %d", page, n, answered.Code)
			}
		}
	}
}

// UC-013, redix-api #193 R11: the project's column sets and lists are each a list of their own, made, renamed and deleted alike; one in use is
// kept, and a name is used once.
func TestWeb_R193_R11_R9_ColumnSetsAndListsAreMadeRenamedAndDeleted(t *testing.T) {
	w := newWorking(t)
	w.home()
	frame := w.browser.Send("GET", "/", nil).Body.String()
	for kind, said := range map[string]struct{ title, tab, opens, used, usedSaid, takenSaid, line string }{
		"columnSets": {"مجموعات الأعمدة", "/tab/columnSets", "/tab/setColumns?set=", testapi.PurchasesSet, "تستخدمها جداول. اختر لها مجموعة أخرى أولًا.", "توجد مجموعة بهذا الاسم.",
			"الأعمدة: 4 · الجداول: 0"},
		"lists": {"القوائم", "/tab/lists", "/tab/listChoices?list=", "نوع القيد", "يستخدمها عمود.", "توجد قائمة بهذا الاسم.", "أول · ثان"},
	} {
		has(t, frame, `hx-get="`+said.tab+`"`)
		list := w.browser.Send("GET", said.tab, nil).Body.String()
		has(t, list, `<h2 id="`+kind+`.title">`+said.title+`</h2>`)
		has(t, list, `>`+said.used+`</span>`)
		lacks(t, list, `draggable="true"`)
		has(t, w.browser.Send("GET", "/details/named/"+kind+"/new", nil).Body.String(), `<form id="`+kind+`.form" class="details-form" hx-post="/named/`+kind+`/new/add"`)
		has(t, w.browser.Send("POST", "/named/"+kind+"/new/add", url.Values{"name": {" "}}).Body.String(),
			`<p id="`+kind+`.form.refusal" class="refusal" role="alert">أدخل اسماً من 1 إلى 100 حرف.</p>`)
		made := w.browser.Send("POST", "/named/"+kind+"/new/add", url.Values{"name": {"جديد أ"}, "choice": {"أول", "", "ثان"}}).Body.String()
		has(t, made, `<h3 id="`+kind+`.panel.title">جديد أ</h3>`)
		has(t, made, `<p id="`+kind+`.line" class="hint">`+said.line+`</p>`)
		has(t, made, `<div id="web.content" hx-swap-oob="innerHTML">`)
		has(t, w.browser.Send("POST", "/named/"+kind+"/new/add", url.Values{"name": {"جديد أ"}}).Body.String(), said.takenSaid)
		table := map[string]string{"columnSets": "column_sets", "lists": "lists"}[kind]
		id := w.one("SELECT id FROM " + table + " WHERE name = 'جديد أ'")
		if choices := w.Count("SELECT count(*) FROM list_choices WHERE list_id = ?", id); choices != map[string]int{"columnSets": 0, "lists": 2}[kind] {
			t.Errorf("%s starts with %d choices", kind, choices)
		}
		has(t, made, `<button id="`+kind+`.open" class="primary small" type="button" hx-get="`+said.opens+id+`"`)
		has(t, w.browser.Send("GET", "/details/named/"+kind+"/"+id+"?asking=rename", nil).Body.String(), `value="جديد أ" autofocus>`)
		has(t, w.browser.Send("POST", "/named/"+kind+"/"+id+"/rename", url.Values{"name": {"جديد ب"}}).Body.String(), `<h3 id="`+kind+`.panel.title">جديد ب</h3>`)
		has(t, w.browser.Send("POST", "/named/"+kind+"/"+id+"/rename", url.Values{"name": {said.used}}).Body.String(), said.takenSaid)
		has(t, w.browser.Send("GET", "/details/named/"+kind+"/"+id+"?asking=delete", nil).Body.String(), `<p id="`+kind+`.deleteQuestion.0" class="section-title">حذفه؟</p>`)
		lacks(t, w.browser.Send("POST", "/named/"+kind+"/"+id+"/delete", nil).Body.String(), id)
		used := w.one("SELECT id FROM "+table+" WHERE name = ?", said.used)
		has(t, w.browser.Send("POST", "/named/"+kind+"/"+used+"/delete", nil).Body.String(), `<p id="`+kind+`.panel.refusal" class="refusal" role="alert">`+said.usedSaid+`</p>`)
		for _, path := range []string{"/named/" + kind + "/" + used + "/archive", "/named/" + kind + "/new/rename", "/named/" + kind + "/" + used + "/add",
			"/named/" + kind + "/" + uuid.NewString() + "/rename", "/named/units/new/add"} {
			if code := w.browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
				t.Errorf("%s: %d", path, code)
			}
		}
		for _, path := range []string{"/details/named/units/new", "/details/named/" + kind + "/" + uuid.NewString()} {
			if code := w.browser.Send("GET", path, nil).Code; code != http.StatusNotFound {
				t.Errorf("%s: %d", path, code)
			}
		}
		w.eachCallFails(url.Values{"name": {"جديد ج " + kind}}, "GET "+said.tab, "GET /details/named/"+kind+"/"+used, "POST /named/"+kind+"/new/add")
	}
}

// UC-013 AC-41.1, redix-api #193 R45, R51, R55, R56, R59: a set's columns list as the app's page does, in their order, each with what it holds; the four
// fixed ones say so and have no switch and no ✕; what the set holds already is gray among what a tap adds; the table stands as a report prints it.
func TestWeb_R174_UC013_R193_R45_ColumnsListAsTheAppsPage(t *testing.T) {
	w := newWorking(t)
	w.home()
	set := w.SetID(w.token, w.path, testapi.PurchasesSet)
	has(t, w.browser.Send("GET", "/details/tables/"+w.item+"/"+w.table, nil).Body.String(), `hx-get="/tab/setColumns?set=`+set+`"`)
	list := w.browser.Send("GET", "/tab/setColumns?set="+set, nil).Body.String()
	has(t, list, `<h2 id="columns.title">الأعمدة · `+testapi.PurchasesSet+`</h2>`)
	has(t, list, `<p id="columns.hint" class="hint wide">اسحب لتغيير الترتيب.</p>`)
	has(t, list, `<p id="columns.usedBy" class="hint wide">الجداول التي تستخدمها: `+strconv.Itoa(w.Count("SELECT count(*) FROM item_tables WHERE set_id = ?", set))+`. أي تغيير هنا يغيّرها.</p>`)
	has(t, list, `<tbody id="columns.rows" data-reorder="/column-set/`+set+`/reorder">`)
	for name, line := range map[string]string{"الوصف": "الوصف", "المورد": "الموردون", "سعر الحبة": "مبلغ", "نوع القيد": "قائمة اختيار: نوع القيد", "طريقة الدفع": "طرق الدفع"} {
		id := w.Column(w.token, w.path, testapi.PurchasesSet, name)["id"].(string)
		has(t, list, `<button id="columns.name.`+id+`" class="name-button" type="button" title="إعادة تسمية" hx-get="/column-set/`+set+`?naming=`+id+`">`+name+`</button>`)
		has(t, list, `<small id="columns.details.`+id+`" class="hint">`+line+`</small>`)
		has(t, list, `<input id="columns.required.`+id+`.input" type="checkbox" name="required" value="on" hx-post="/column-set/`+set+`/`+id+`/edit" hx-trigger="change">`)
		has(t, list, `<input id="columns.reports.`+id+`.input" type="checkbox" name="reports" value="on" checked hx-post="/column-set/`+set+`/`+id+`/edit" hx-trigger="change">`)
		has(t, list, `<button id="columns.delete.`+id+`" class="remove" type="button"`)
		lacks(t, list, `id="columns.chip.`+id+`"`)
	}
	for _, name := range []string{"التاريخ", "نوع الحركة", "الحساب", "التكلفة"} {
		id := w.Column(w.token, w.path, testapi.PurchasesSet, name)["id"].(string)
		has(t, list, `<span id="columns.chip.`+id+`" class="chip" title="التاريخ ونوع الحركة والحساب والمبلغ لا تُحذف.">ثابت</span>`)
		lacks(t, list, `id="columns.required.`+id+`"`)
		lacks(t, list, `id="columns.delete.`+id+`"`)
	}
	has(t, list, `<button id="columns.add.supplier" class="quiet-button" type="submit" disabled title="في المجموعة عمود يحمله.">المورد</button>`)
	has(t, list, `<button id="columns.add.agreement" class="quiet-button" type="submit">`)
	lacks(t, list, `id="columns.add.account"`)
	kinds := w.one("SELECT id FROM lists WHERE name = 'نوع القيد'")
	has(t, list, `<button id="columns.add.`+kinds+`" class="quiet-button" type="submit" disabled title="في المجموعة عمود يحمله.">نوع القيد</button>`)
	for movement, amount := range map[string]string{"plus": "100.00", "minus": "(100.00)"} {
		row := list[strings.Index(list, `id="columns.printedRow.`+movement+`"`):]
		row = row[:strings.Index(row, "</tr>")]
		has(t, row, map[string]string{"plus": "إضافة مبلغ", "minus": "سحب مبلغ"}[movement])
		if !strings.HasSuffix(row, `>`+amount+`</td>`) {
			t.Errorf("the printed %s: %s", movement, row)
		}
	}
	missing := w.browser.Send("GET", "/tab/setColumns?set="+uuid.NewString(), nil).Body.String()
	has(t, missing, `<h2 id="columns.title">`)
	lacks(t, missing, `id="columns.page"`)
}

// UC-013 AC-41.1, AC-41.2, BR-20, redix-api #193 R7, R51, R52, R54, R56: one tap adds a part of the entry under its own name or one of the project's lists; a
// value asks its name alone; a name and the two switches change in the row; a column is deleted once asked, but a fixed one; each is refused saying why.
func TestWeb_R174_UC013_R193_R51_R52_R56_AColumnIsAddedRenamedSwitchedAndDeletedInItsPage(t *testing.T) {
	w := newWorking(t)
	w.home()
	set := w.SetID(w.token, w.path, testapi.PurchasesSet)
	tab, page := "/tab/setColumns?set="+set, "/column-set/"+set
	_, list := w.Ask("POST", w.path+"/lists", `{"name":"الدرجة","choices":["أولى"]}`, w.token)
	grades := testapi.Field(list, "id").(string)
	has(t, w.browser.Send("GET", tab, nil).Body.String(), `<button id="columns.add.`+grades+`" class="quiet-button" type="submit">الدرجة</button>`)
	asking := w.browser.Send("GET", page+"?adding=text", nil).Body.String()
	has(t, asking, `<form id="columns.addForm" class="pair" hx-post="`+page+`/new/add">`)
	has(t, asking, `<input type="hidden" name="holds" value="text">`)
	lacks(t, asking, `id="web.details"`)
	if code := w.browser.Send("GET", "/column-set/"+uuid.NewString()+"?adding=text", nil).Code; code != http.StatusNotFound {
		t.Errorf("a set the project does not hold: %d", code)
	}
	refused := w.browser.Send("POST", page+"/new/add", url.Values{"name": {" "}, "holds": {"number"}}).Body.String()
	has(t, refused, `<p id="columns.refusal" class="refusal" role="alert">أدخل اسماً من 1 إلى 100 حرف.</p>`)
	has(t, refused, `<input type="hidden" name="holds" value="number">`)
	has(t, w.browser.Send("POST", page+"/new/add", url.Values{"name": {"مورد ثانٍ"}, "holds": {"supplier"}}).Body.String(), "في المجموعة عمود يحمله.")
	taken := w.browser.Send("POST", page+"/new/add", url.Values{"name": {"المورد"}, "holds": {"text"}}).Body.String()
	has(t, taken, "يوجد عمود بهذا الاسم.")
	has(t, taken, `<input id="columns.newName" name="name" required maxlength="100" value="المورد"`)
	added := w.browser.Send("POST", page+"/new/add", url.Values{"name": {"الملاحظة"}, "holds": {"text"}, "reports": {"on"}}).Body.String()
	lacks(t, added, `id="columns.addForm"`)
	note, amount := w.Column(w.token, w.path, testapi.PurchasesSet, "الملاحظة")["id"].(string), w.Column(w.token, w.path, testapi.PurchasesSet, "التكلفة")["id"].(string)
	if at, last := strings.Index(added, `id="columns.row.`+note+`"`), strings.Index(added, `id="columns.row.`+amount+`"`); at < 0 || at > last {
		t.Errorf("the new column goes before the amount, the last: %d, %d", at, last)
	}
	naming := w.browser.Send("GET", page+"?naming="+note, nil).Body.String()
	has(t, naming, `<input id="columns.name" name="name" required maxlength="100" value="الملاحظة" aria-label="اسم العمود" autofocus>`)
	renamed := w.browser.Send("POST", page+"/"+note+"/edit", url.Values{"name": {"ملاحظة"}, "required": {"on"}}).Body.String()
	has(t, renamed, `>ملاحظة</button>`)
	has(t, renamed, `<input id="columns.required.`+note+`.input" type="checkbox" name="required" value="on" checked hx-post`)
	has(t, renamed, `<input id="columns.reports.`+note+`.input" type="checkbox" name="reports" value="on" hx-post`)
	lacks(t, renamed, `id="columns.printedHead.`+note+`"`)
	has(t, w.browser.Send("POST", page+"/"+note+"/edit", url.Values{"name": {"المورد"}}).Body.String(), `<p id="columns.refusal" class="refusal" role="alert">يوجد عمود بهذا الاسم.</p>`)
	w.browser.Send("POST", page+"/new/add", url.Values{"name": {"الدرجة"}, "holds": {grades}, "reports": {"on"}})
	if linked := w.Column(w.token, w.path, testapi.PurchasesSet, "الدرجة"); linked["listId"] != grades {
		t.Errorf("the list's column: %v", linked)
	}
	question := w.browser.Send("GET", page+"?deleting="+note, nil).Body.String()
	has(t, question, `<p id="column.deleteQuestion.0" class="section-title">حذف «ملاحظة»؟ يُحذف من الجداول (`+strconv.Itoa(w.Count("SELECT count(*) FROM item_tables WHERE set_id = ?", set))+`)، وتُحذف قيمته من القيود (0). يبقى ما كان في السجل.</p>`)
	has(t, question, `<button id="column.deleteCancel" class="quiet-button" type="button" hx-get="`+page+`" hx-target="[id=&#39;web.content&#39;]">`)
	lacks(t, w.browser.Send("POST", page+"/"+note+"/delete", nil).Body.String(), `id="columns.row.`+note+`"`)
	supplier := w.Column(w.token, w.path, testapi.PurchasesSet, "المورد")["id"].(string)
	has(t, w.browser.Send("GET", page+"?deleting="+supplier, nil).Body.String(),
		`<p id="column.deleteQuestion.0" class="section-title">حذف «المورد»؟ لن يُسأل عنه ولن يُطبع. القيود المسجلة (0) تبقى على حالها.</p>`)
	for _, name := range []string{"التاريخ", "نوع الحركة", "الحساب", "التكلفة"} {
		fixed := w.Column(w.token, w.path, testapi.PurchasesSet, name)["id"].(string)
		has(t, w.browser.Send("POST", page+"/"+fixed+"/delete", nil).Body.String(), `<p id="columns.refusal" class="refusal" role="alert">التاريخ ونوع الحركة والحساب والمبلغ لا تُحذف.</p>`)
		has(t, w.browser.Send("POST", page+"/"+fixed+"/edit", url.Values{"name": {name + " ٢"}}).Body.String(), `>`+name+` ٢</button>`)
	}
	if kept := w.Count("SELECT count(*) FROM set_columns WHERE set_id = ? AND holds IN (5, 6, 9, 13) AND is_required = 1 AND show_in_reports = 1", set); kept != 4 {
		t.Errorf("the fixed columns, renamed, still asked and printed: %d", kept)
	}
	inOrder := "SELECT id FROM set_columns WHERE set_id = ? ORDER BY sort_order"
	columns := w.idsIn(inOrder, set)
	slices.Reverse(columns)
	w.browser.Send("POST", page+"/reorder", url.Values{"ids": {strings.Join(columns, ",")}})
	if again := w.idsIn(inOrder, set); !slices.Equal(again, columns) {
		t.Errorf("the set's columns keep their new order: %v", again)
	}
	has(t, w.browser.Send("POST", page+"/reorder", url.Values{"ids": {columns[0]}}).Body.String(), `<p id="columns.refusal" class="refusal" role="alert">تغيّرت القائمة. حاول مرة أخرى.</p>`)
	for _, path := range []string{page + "/" + supplier + "/archive", page + "/" + uuid.NewString() + "/edit", "/column-set/" + uuid.NewString() + "/new/add",
		"/column-set/x/new/add", page + "/new/edit", page + "/" + supplier + "/add", "/column-set/" + uuid.NewString() + "/reorder", "/column-set/" + uuid.NewString() + "/list"} {
		if code := w.browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
}

// redix-api #193 R53: a list is made where its column is added, with its choices, the list and the column kept together or neither; its form adds one
// more choice and keeps what was typed when refused.
func TestWeb_R193_R53_AListIsMadeWithItsChoicesWhereItsColumnIsAdded(t *testing.T) {
	w := newWorking(t)
	w.home()
	set := w.SetID(w.token, w.path, testapi.PurchasesSet)
	path := "/column-set/" + set + "/list"
	form := w.browser.Send("GET", "/column-set/"+set+"?adding=list", nil).Body.String()
	has(t, form, `<form id="columns.listForm" class="details-form" hx-post="`+path+`">`)
	has(t, form, `<input id="columns.list.choice.1" name="choice" maxlength="100" value="" aria-label="اسم الخيار">`)
	lacks(t, form, `id="columns.list.choice.2"`)
	more := w.browser.Send("GET", "/list-choice?form=columns.list&choice=a&choice=b", nil).Body.String()
	has(t, more, `<input id="columns.list.choice.2" name="choice" maxlength="100" value="" aria-label="اسم الخيار">`)
	lists, columns := w.Count("SELECT count(*) FROM lists"), w.Count("SELECT count(*) FROM set_columns")
	for _, refused := range []struct {
		typed url.Values
		said  string
	}{{url.Values{"name": {" "}, "choice": {"أولى"}}, "أدخل اسماً من 1 إلى 100 حرف."}, {url.Values{"name": {"نوع القيد"}, "choice": {"أولى"}}, "توجد قائمة بهذا الاسم."},
		{url.Values{"name": {"الدرجة"}, "choice": {"أولى", "أولى"}}, "يوجد خيار بهذا الاسم."}, {url.Values{"name": {"المورد"}, "choice": {"أولى"}}, "يوجد عمود بهذا الاسم."}} {
		answer := w.browser.Send("POST", path, refused.typed).Body.String()
		has(t, answer, `<p id="columns.refusal" class="refusal" role="alert">`+refused.said+`</p>`)
		has(t, answer, `<input id="columns.list.choice.0" name="choice" maxlength="100" value="أولى" aria-label="اسم الخيار">`)
	}
	if w.Count("SELECT count(*) FROM lists") != lists || w.Count("SELECT count(*) FROM set_columns") != columns {
		t.Error("a refused list or column was kept")
	}
	added := w.browser.Send("POST", path, url.Values{"name": {"الدرجة"}, "choice": {"أولى", "  ", "ثانية"}}).Body.String()
	lacks(t, added, `id="columns.listForm"`)
	list := w.one("SELECT id FROM lists WHERE name = 'الدرجة'")
	if column := w.Column(w.token, w.path, testapi.PurchasesSet, "الدرجة"); column["listId"] != list || column["showInReports"] != true || column["isRequired"] != false {
		t.Errorf("its column: %v", column)
	}
	if got := w.idsIn("SELECT name FROM list_choices WHERE list_id = ? ORDER BY sort_order", list); !slices.Equal(got, []string{"أولى", "ثانية"}) {
		t.Errorf("its choices: %q", got)
	}
	w.eachCallFails(url.Values{"name": {"لون"}, "choice": {"أحمر"}}, "POST "+path)
}

// redix-api #193 R46, R57, R58: where a table is asked its columns a set is added in place, its name offered - the table's, else its item's -, the set
// chosen and its Columns open beside the form; with no set at all the button says so, and a refused name says why and stays typed.
func TestWeb_R193_R46_R57_R58_ASetIsAddedWhereATableIsAskedItsColumns(t *testing.T) {
	w := newWorking(t)
	w.home()
	form := w.browser.Send("GET", "/details/structure/item/new", nil).Body.String()
	has(t, form, `<button id="item.table.0.set.new" class="quiet-button" type="button" hx-get="/set-field?naming=on" hx-include="closest form"`)
	has(t, form, "＋ أعمدة جديدة")
	typed := url.Values{"field": {"item.table.0.set"}, "of": {"set.0"}, "offered": {""}, "name": {"الحديد"}, "name.0": {""}, "set.0": {w.SetID(w.token, w.path, testapi.RevenueSet)}}
	naming := w.browser.Send("GET", "/set-field?naming=on&"+typed.Encode(), nil).Body.String()
	has(t, naming, `<input id="item.table.0.set.newName" name="newSet" maxlength="100" value="الحديد" aria-label="`)
	has(t, naming, `value="`+typed.Get("set.0")+`" selected>`)
	typed.Set("name.0", "مستودع")
	has(t, w.browser.Send("GET", "/set-field?naming=on&"+typed.Encode(), nil).Body.String(), `value="مستودع" aria-label="`)
	back := w.browser.Send("GET", "/set-field?"+typed.Encode(), nil).Body.String()
	has(t, back, `<button id="item.table.0.set.new"`)
	has(t, back, `value="`+typed.Get("set.0")+`" selected>`)
	unnamed := url.Values{"field": {"table.0.set"}, "of": {"set.0"}, "offered": {"التسليح"}, "name.0": {"مستودع"}}
	has(t, w.browser.Send("GET", "/set-field?"+unnamed.Encode(), nil).Body.String(), `&#34;offered&#34;:&#34;التسليح&#34;`)
	unnamed.Set("name.0", "")
	has(t, w.browser.Send("GET", "/set-field?naming=on&"+unnamed.Encode(), nil).Body.String(), `value="التسليح" aria-label="`)
	typed.Set("newSet", testapi.PurchasesSet)
	refused := w.browser.Send("POST", "/set-field", typed).Body.String()
	has(t, refused, `<p id="item.table.0.set.refusal" class="refusal" role="alert">توجد مجموعة بهذا الاسم.</p>`)
	has(t, refused, `value="`+testapi.PurchasesSet+`" aria-label="`)
	typed.Set("newSet", "أعمدة الحديد")
	added := w.browser.Send("POST", "/set-field", typed).Body.String()
	set := w.SetID(w.token, w.path, "أعمدة الحديد")
	has(t, added, `value="`+set+`" selected>أعمدة الحديد</option>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	has(t, added, `<h2 id="columns.title">الأعمدة · أعمدة الحديد</h2>`)
	for _, name := range []string{"التاريخ", "نوع الحركة", "الحساب", "المبلغ"} {
		has(t, added, `>`+name+`</button>`)
	}
	lacks(t, added, `id="columns.usedBy"`)
	w.eachCallFails(url.Values{"field": {"item.table.0.set"}, "of": {"set.0"}, "newSet": {"أخرى"}}, "POST /set-field")
	w.eachCallFails(nil, "GET /set-field?field=item.table.0.set&of=set.0")
	contract := w.browser.Send("GET", "/details/contract/new", nil).Body.String()
	has(t, contract, `<button id="contracts.set.new" class="quiet-button" type="button"`)
	chosen := url.Values{"field": {"contracts.set"}, "of": {"set"}, "item": {w.item}}
	has(t, w.browser.Send("GET", "/set-field?naming=on&"+chosen.Encode(), nil).Body.String(), `name="newSet" maxlength="100" value="التسليح"`)
	settings := w.member("User B", "")
	w.Ask("POST", w.path+"/users/"+settings.String()+"/permissions/ManageSettings", ``, w.token)
	reader := w.memberBrowser(settings)
	has(t, reader.Send("GET", "/details/contract/new", nil).Body.String(), `<button id="contracts.set.new" class="quiet-button" type="button" hx-get="/set-field?naming=on" hx-include="closest form" disabled`)
	if code := reader.Send("POST", "/set-field", typed).Code; code != http.StatusForbidden {
		t.Errorf("a set added without ManageStructure: %d", code)
	}
}

// redix-api #193 R9, R49, D4: a list's choices are named, renamed, stopped and offered again, never deleted, and keep their order.
func TestWeb_R193_R9_AListsChoicesAreAddedChangedStoppedAndOffered(t *testing.T) {
	w := newWorking(t)
	w.home()
	_, made := w.Ask("POST", w.path+"/lists", `{"name":"نوع الحركة ٢"}`, w.token)
	list := testapi.Field(made, "id").(string)
	page := "/list/" + list
	empty := w.browser.Send("GET", "/tab/listChoices?list="+list, nil).Body.String()
	has(t, empty, `<h2 id="choices.title">القوائم · نوع الحركة ٢</h2>`)
	has(t, empty, `<p id="choices.empty" class="empty">`)
	lacks(t, w.browser.Send("GET", "/details"+page+"/new", nil).Body.String(), `name="sign"`)
	refused := w.browser.Send("POST", page+"/new/add", url.Values{"name": {""}}).Body.String()
	has(t, refused, `<p id="choice.refusal" class="refusal" role="alert">أدخل اسماً من 1 إلى 100 حرف.</p>`)
	added := w.browser.Send("POST", page+"/new/add", url.Values{"name": {"سحب مبلغ"}}).Body.String()
	has(t, added, `<h3 id="choice.title">سحب مبلغ</h3>`)
	has(t, added, `<p id="choice.line" class="hint"></p>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	w.browser.Send("POST", page+"/new/add", url.Values{"name": {"إضافة مبلغ"}})
	has(t, w.browser.Send("POST", page+"/new/add", url.Values{"name": {"إضافة مبلغ"}}).Body.String(), "يوجد خيار بهذا الاسم.")
	choices := w.idsIn("SELECT id FROM list_choices WHERE list_id = ? ORDER BY sort_order", list)
	out := choices[0]
	has(t, w.browser.Send("GET", "/details"+page+"/"+out+"?asking=edit", nil).Body.String(), `<input id="choice.name" name="name" required maxlength="100" value="سحب مبلغ" autofocus>`)
	has(t, w.browser.Send("POST", page+"/"+out+"/edit", url.Values{"name": {"سحب"}}).Body.String(), `<h3 id="choice.title">سحب</h3>`)
	stopped := w.browser.Send("POST", page+"/"+out+"/stop", nil).Body.String()
	has(t, stopped, `<p id="choice.line" class="hint">موقوف</p>`)
	has(t, stopped, `<button id="choices.offer"`)
	offered := w.browser.Send("POST", page+"/"+out+"/offer", nil).Body.String()
	has(t, offered, `<p id="choice.line" class="hint"></p>`)
	has(t, offered, `<button id="choices.stop"`)
	lacks(t, offered, `hx-post="`+page+`/`+out+`/delete"`)
	slices.Reverse(choices)
	has(t, w.browser.Send("POST", page+"/reorder", url.Values{"ids": {strings.Join(choices, ",")}}).Body.String(), `<tbody id="choices.rows" data-reorder="`+page+`/reorder">`)
	if again := w.idsIn("SELECT id FROM list_choices WHERE list_id = ? ORDER BY sort_order", list); !slices.Equal(again, choices) {
		t.Errorf("the choices keep their new order: %v", again)
	}
	has(t, w.browser.Send("POST", page+"/reorder", url.Values{"ids": {choices[0]}}).Body.String(), `<p id="choices.refusal" class="refusal wide" role="alert">تغيّرت القائمة. حاول مرة أخرى.</p>`)
	for _, path := range []string{page + "/" + out + "/delete", page + "/new/edit", page + "/" + out + "/add", page + "/" + uuid.NewString() + "/edit",
		"/list/" + uuid.NewString() + "/new/add", "/list/" + uuid.NewString() + "/reorder"} {
		if code := w.browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code := w.browser.Send("GET", "/details"+page+"/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a choice of none: %d", code)
	}
	has(t, w.browser.Send("GET", "/tab/listChoices?list="+uuid.NewString(), nil).Body.String(), `<p id="choices.empty" class="empty">`)
	w.eachCallFails(url.Values{"name": {"خيار"}, "ids": {strings.Join(choices, ",")}}, "GET /tab/listChoices?list="+list, "GET /details"+page+"/"+out, "POST "+page+"/new/add",
		"POST "+page+"/reorder")
}

func TestWeb_R174_UC013_ColumnsAreForWhoeverShapesTheStructure(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.memberBrowser(builder)
	set, list := w.SetID(w.token, w.path, testapi.PurchasesSet), w.one("SELECT id FROM lists WHERE name = 'نوع القيد'")
	column, choice := w.Column(w.token, w.path, testapi.PurchasesSet, "المورد")["id"].(string), w.one("SELECT id FROM list_choices WHERE name = 'شراء'")
	changes := []string{"/column-set/" + set + "/new/add", "/column-set/" + set + "/list", "/column-set/" + set + "/reorder", "/set-field", "/list/" + list + "/new/add", "/list/" + list + "/reorder", "/named/lists/new/add"}
	for _, path := range changes {
		if code := browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusForbidden {
			t.Errorf("%s without ManageStructure: %d", path, code)
		}
	}
	for _, path := range []string{"/set-field", "/list-choice", "/details/list/" + list + "/new", "/details/named/lists/new"} {
		if code := browser.Send("GET", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s without ManageStructure: %d", path, code)
		}
	}
	w.home()
	w.eachCallFails(url.Values{"name": {"الملاحظة"}, "holds": {"text"}, "ids": {w.item}}, "GET /tab/setColumns?set="+set, "GET /column-set/"+set+"?deleting="+column,
		"POST /column-set/"+set+"/new/add", "POST /column-set/"+set+"/reorder", "POST /column-set/"+set+"/"+column+"/delete")
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	for _, page := range []string{"/tab/setColumns?set=" + set, "/tab/listChoices?list=" + list, "/tab/columnSets", "/tab/lists"} {
		finished := w.browser.Send("GET", page, nil).Body.String()
		lacks(t, finished, `draggable="true"`)
		has(t, finished, ` disabled>`)
	}
	lacks(t, w.browser.Send("GET", "/details/list/"+list+"/"+choice, nil).Body.String(), `id="choices.edit"`)
	lacks(t, w.browser.Send("GET", "/details/named/lists/"+list, nil).Body.String(), `id="lists.rename"`)
	for _, path := range append(changes, "/list/"+list+"/"+choice+"/stop") {
		has(t, w.browser.Send("POST", path, url.Values{"name": {"x"}, "holds": {"text"}}).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
	}
}

func TestWeb_R174_UC012_TablesListAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	w.sent(100)
	w.home()
	has(t, w.browser.Send("GET", "/details/structure/item/"+w.item, nil).Body.String(), `hx-get="/tab/itemTables?item=`+w.item+`"`)
	tables := w.browser.Send("GET", "/tab/itemTables?item="+w.item, nil).Body.String()
	has(t, tables, `<h2 id="tables.title">جداول البند · التسليح</h2>`)
	has(t, tables, `<p id="tables.hint" class="hint wide">`)
	has(t, tables, `<button id="tables.add" class="primary small" type="button" hx-get="/details/tables/`+w.item+`/new" hx-target="[id='web.details']">`)
	has(t, tables, `<tr id="tables.row.`+w.table+`" data-id="`+w.table+`" draggable="true"`)
	has(t, tables, `<span id="tables.name.`+w.table+`">التسليح</span>`)
	has(t, tables, `<small id="tables.details.`+w.table+`" class="hint">القيود: 0 · `+testapi.PurchasesSet+`</small>`)
	has(t, tables, `data-reorder="/tables/`+w.item+`/reorder"`)
	searched := w.browser.Send("GET", "/tab/itemTables?item="+w.item+"&text=nothing-here", nil).Body.String()
	has(t, searched, `<p id="tables.empty" class="empty">لا يوجد جدول مطابق.</p>`)
	lacks(t, w.browser.Send("GET", "/tab/itemTables?item="+w.item+"&text=التسليح", nil).Body.String(), `draggable="true"`)
	other := w.capitalTable("B")
	capital := w.capitalItem()
	listed := w.browser.Send("GET", "/tab/itemTables?item="+capital, nil).Body.String()
	has(t, listed, `<button id="tables.add" class="primary small" type="button" hx-get="/details/tables/`+capital+`/new" hx-target="[id='web.details']">`)
	has(t, listed, `<span id="tables.name.`+other+`">B</span>`)
	has(t, listed, `class="hint">القيود: 0 · `+testapi.CapitalSet+`</small>`)
	panel := w.browser.Send("GET", "/details/tables/"+capital+"/"+other, nil).Body.String()
	has(t, panel, `id="tables.edit"`)
	has(t, panel, `id="tables.delete"`)
	has(t, w.browser.Send("GET", "/details/tables/"+capital+"/"+other+"?asking=edit", nil).Body.String(), `id="table.0.name"`)
	lacks(t, w.browser.Send("GET", "/tab/itemTables?item="+uuid.NewString(), nil).Body.String(), `id="tables.hint"`)
}

// redix-api #193 R22, R23, R24, R30, D30: Add table asks a name, columns and whether it is a contract; Edit changes them, a table turned into a contract
// and back while nothing is recorded in it; its columns open, or become its own; Delete is asked first.
func TestWeb_R193_R22_R23_R24_ATableIsAddedChangedMovedAndRemovedAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	w.home()
	page := "/tables/" + w.item
	purchases, payments := w.SetID(w.token, w.path, testapi.PurchasesSet), w.SetID(w.token, w.path, testapi.PaymentsSet)
	typed := func(changes ...string) url.Values {
		values := url.Values{"typed": {"on"}, "table": {"0"}, "name.0": {"الدور الأول"}, "set.0": {purchases}}
		for at := 0; at < len(changes); at += 2 {
			values.Set(changes[at], changes[at+1])
		}
		return values
	}
	asking := w.browser.Send("GET", "/details/tables/"+w.item+"/new", nil).Body.String()
	has(t, asking, `<form id="table.form" class="details-form" hx-post="/tables/`+w.item+`/new/add"`)
	has(t, asking, `<input id="table.0.name" name="name.0" maxlength="100" value="" placeholder="التسليح">`)
	lacks(t, asking, `id="table.add"`)
	lacks(t, asking, `id="table.0.number"`)
	has(t, w.browser.Send("POST", page+"/new/add", typed("name.0", " ")).Body.String(), `<p id="table.refusal" class="refusal" role="alert">يوجد جدول بهذا الاسم.</p>`)
	added := w.browser.Send("POST", page+"/new/add", typed()).Body.String()
	has(t, added, `<h3 id="table.title">الدور الأول</h3>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	floor := w.one("SELECT id FROM item_tables WHERE name = 'الدور الأول'")
	one := page + "/" + floor
	has(t, added, `<button id="tables.edit" class="quiet-button" type="button" hx-get="/details`+one+`?asking=edit"`)
	has(t, w.browser.Send("GET", "/details"+one+"?asking=edit", nil).Body.String(), `<input id="table.0.name" name="name.0" maxlength="100" value="الدور الأول" placeholder="التسليح">`)
	has(t, w.browser.Send("POST", one+"/edit", typed("name.0", "الدور الثاني", "set.0", payments)).Body.String(), `<span id="table.columns.name">`+testapi.PaymentsSet+`</span>`)
	has(t, w.browser.Send("GET", "/details"+one, nil).Body.String(), `<button id="table.columns.open" class="quiet-button" type="button" hx-get="/tab/setColumns?set=`+payments+`" hx-target="[id='web.content']">إعداد الأعمدة</button>`)
	own := w.browser.Send("POST", one+"/own", nil).Body.String()
	has(t, own, `<span id="table.columns.name">الدور الثاني</span>`)
	has(t, w.browser.Send("POST", one+"/edit", typed("name.0", "التسليح")).Body.String(), "يوجد جدول بهذا الاسم.")
	has(t, w.browser.Send("POST", one+"/edit", typed("contract.0", "on", "contractor.0", builder)).Body.String(), "أدخل قيمة عقد أكبر من صفر")
	agreed := w.browser.Send("POST", one+"/edit", typed("contract.0", "on", "contractor.0", builder, "value.0", "1000")).Body.String()
	has(t, agreed, `<h3 id="table.title">مقاول أ</h3>`)
	has(t, agreed, `<dd id="table.holds">عقد · المتبقي 1,000.00 · القيود: 0</dd>`)
	contractForm := w.browser.Send("GET", "/details"+one+"?asking=edit", nil).Body.String()
	has(t, contractForm, `name="contract.0" value="on" checked`)
	has(t, contractForm, `<option id="table.0.contractor.option.none" value="">مقاول أ</option>`)
	has(t, contractForm, `value="1000"`)
	has(t, w.browser.Send("POST", one+"/edit", typed("contract.0", "on", "openValue.0", "on")).Body.String(), `<dd id="table.holds">عقد مفتوح القيمة · القيود: 0</dd>`)
	has(t, w.browser.Send("POST", one+"/edit", typed("name.0", "الدور الثاني")).Body.String(), `<h3 id="table.title">الدور الثاني</h3>`)
	w.sent(100)
	has(t, w.browser.Send("POST", page+"/"+w.table+"/edit", typed("contract.0", "on", "contractor.0", builder, "value.0", "1000")).Body.String(), "في هذا الجدول قيود")
	has(t, w.browser.Send("POST", page+"/"+w.table+"/delete", nil).Body.String(), `<p id="table.refusal" class="refusal" role="alert">في هذا الجدول قيود، أو قيود حُذفت بعد اعتمادها، فلا يُحذف ولا يتحوّل إلى عقد أو العكس.`)
	order := w.idsIn("SELECT id FROM item_tables WHERE item_id = ? ORDER BY sort_order", w.item)
	slices.Reverse(order)
	w.browser.Send("POST", page+"/reorder", url.Values{"ids": {strings.Join(order, ",")}})
	if again := w.idsIn("SELECT id FROM item_tables WHERE item_id = ? ORDER BY sort_order", w.item); !slices.Equal(again, order) {
		t.Errorf("the tables keep their new order: %v", again)
	}
	has(t, w.browser.Send("POST", page+"/reorder", url.Values{"ids": {order[0]}}).Body.String(), `<p id="tables.refusal" class="refusal wide" role="alert">تغيّرت القائمة. حاول مرة أخرى.</p>`)
	has(t, w.browser.Send("GET", "/details/tables/"+w.item+"/"+floor+"?asking=delete", nil).Body.String(), `<p id="table.deleteQuestion.0" class="section-title">حذفه؟</p>`)
	deleted := w.browser.Send("POST", page+"/"+floor+"/delete", nil).Body.String()
	lacks(t, deleted, `id="tables.row.`+floor+`"`)
	has(t, deleted, `<div id="web.content" hx-swap-oob="innerHTML">`)
	for _, path := range []string{page + "/" + w.table + "/archive", page + "/" + uuid.NewString() + "/edit", "/tables/" + uuid.NewString() + "/new/add", "/tables/x/new/add",
		page + "/new/edit"} {
		if code := w.browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	for _, path := range []string{"/details/tables/" + w.item + "/" + uuid.NewString(), "/details/tables/" + uuid.NewString() + "/new", "/details/tables/x/new"} {
		if code := w.browser.Send("GET", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code := w.browser.Send("POST", "/tables/x/reorder", nil).Code; code != http.StatusNotFound {
		t.Errorf("an item that is no id: %d", code)
	}
}

func TestWeb_R174_UC012_TablesAreForWhoeverShapesTheStructure(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.memberBrowser(builder)
	if code := browser.Send("POST", "/tables/"+w.item+"/new/add", url.Values{"name": {"x"}}).Code; code != http.StatusForbidden {
		t.Errorf("a new table without ManageStructure: %d", code)
	}
	if code := browser.Send("POST", "/tables/"+w.item+"/reorder", nil).Code; code != http.StatusForbidden {
		t.Errorf("an order without ManageStructure: %d", code)
	}
	if code := browser.Send("GET", "/details/tables/"+w.item+"/new", nil).Code; code != http.StatusNotFound {
		t.Errorf("a table's form without ManageStructure: %d", code)
	}
	set := w.SetID(w.token, w.path, testapi.PurchasesSet)
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/itemTables?item=" + w.item}, {"GET", "/details/tables/" + w.item + "/new"},
		{"POST", "/tables/" + w.item + "/new/add"}, {"POST", "/tables/" + w.item + "/reorder"}, {"POST", "/tables/" + w.item + "/" + w.table + "/own"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"typed": {"on"}, "table": {"0"}, "name.0": {"الدور الأول"}, "set.0": {set}, "ids": {w.table}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	finished := w.browser.Send("GET", "/tab/itemTables?item="+w.item, nil).Body.String()
	lacks(t, finished, `draggable="true"`)
	has(t, finished, `hx-target="[id='web.details']" disabled>`)
	has(t, w.browser.Send("POST", "/tables/"+w.item+"/new/add", url.Values{"name": {"x"}}).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
	has(t, w.browser.Send("POST", "/tables/"+w.item+"/reorder", nil).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
}

func TestWeb_R174_ATabOpenedForOneRecordShowsItAgain(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/tab/itemTables?item="+w.item, nil).Body.String(), `<h2 id="tables.title">جداول البند · التسليح</h2>`)
	w.browser.Send("GET", "/tab/home", nil)
	has(t, w.browser.Send("GET", "/tab/itemTables", nil).Body.String(), `<h2 id="tables.title">جداول البند · التسليح</h2>`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<h2 id="tables.title">جداول البند · التسليح</h2>`)
	w.browser.Send("DELETE", "/tab/itemTables", nil)
	has(t, w.browser.Send("GET", "/tab/itemTables", nil).Body.String(), `<h2 id="tables.title">جداول البند</h2>`)
	w.browser.Send("GET", "/tab/users?text=nobody", nil)
	lacks(t, w.browser.Send("GET", "/tab/users", nil).Body.String(), `value="nobody"`)
}

func TestWeb_R174_UC014_PaymentMethodsListAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	var name string
	if err := w.Database.Read.QueryRow("SELECT name FROM payment_methods WHERE id = ?", w.method).Scan(&name); err != nil {
		t.Fatal(err)
	}
	w.home()
	list := w.browser.Send("GET", "/tab/paymentMethods", nil).Body.String()
	has(t, list, `<h2 id="paymentMethods.title">طرق الدفع</h2>`)
	has(t, list, `<button id="paymentMethods.add" class="primary small" type="button" hx-get="/details/payment-method/new" hx-target="[id='web.details']">`)
	has(t, list, `<span id="paymentMethods.name.`+w.method+`">`+name+`</span>`)
	has(t, list, `<small id="paymentMethods.paysFrom.`+w.method+`" class="hint">يدفع من: حساب المؤسسة</small>`)
}

func TestWeb_R174_UC014_PaymentMethodsChangeAsTheAppsDialog(t *testing.T) {
	w := newWorking(t)
	w.sent(100)
	w.home()
	asking := w.browser.Send("GET", "/details/payment-method/new", nil).Body.String()
	has(t, asking, `<input id="paymentMethods.accountTick.`+w.account+`.input" type="checkbox" name="account" value="`+w.account+`" checked>`)
	has(t, w.browser.Send("POST", "/payment-method/new/add", url.Values{"name": {" "}, "account": {w.account}}).Body.String(), `<p id="paymentMethod.refusal" class="refusal" role="alert">أدخل اسماً من 1 إلى 100 حرف.</p>`)
	has(t, w.browser.Send("POST", "/payment-method/new/add", url.Values{"name": {"تحويل"}}).Body.String(), "اختر حسابًا واحدًا على الأقل تدفع منه هذه الطريقة")
	added := w.browser.Send("POST", "/payment-method/new/add", url.Values{"name": {"تحويل"}, "account": {w.account}}).Body.String()
	has(t, added, `<h3 id="paymentMethod.title">تحويل</h3>`)
	has(t, added, `<p id="paymentMethod.paysFrom" class="hint">يدفع من: حساب المؤسسة</p>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	var transfer string
	if err := w.Database.Read.QueryRow("SELECT id FROM payment_methods WHERE project_id = ? AND name = 'تحويل'", w.id).Scan(&transfer); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("GET", "/details/payment-method/"+transfer+"?asking=rename", nil).Body.String(), `<input id="paymentMethod.name" name="name" required maxlength="100" value="تحويل" autofocus>`)
	has(t, w.browser.Send("POST", "/payment-method/"+transfer+"/rename", url.Values{"name": {"تحويل بنكي"}, "account": {w.account}}).Body.String(), `<h3 id="paymentMethod.title">تحويل بنكي</h3>`)
	disabled := w.browser.Send("POST", "/payment-method/"+transfer+"/disable", nil).Body.String()
	has(t, disabled, `<p id="paymentMethod.disabled" class="hint">معطّلة</p>`)
	has(t, disabled, `id="paymentMethods.enable"`)
	has(t, w.browser.Send("POST", "/payment-method/"+transfer+"/enable", nil).Body.String(), `id="paymentMethods.disable"`)
	has(t, w.browser.Send("GET", "/details/payment-method/"+transfer+"?asking=delete", nil).Body.String(), `<p id="paymentMethod.deleteQuestion" class="section-title">حذفه؟</p>`)
	lacks(t, w.browser.Send("POST", "/payment-method/"+transfer+"/delete", nil).Body.String(), `id="paymentMethods.row.`+transfer+`"`)
	has(t, w.browser.Send("POST", "/payment-method/"+w.method+"/delete", nil).Body.String(), "دُفع بهذه الطريقة مصروف، فلا تُحذف. عطّلها بدلاً من ذلك.")
	for _, path := range []string{"/payment-method/" + w.method + "/archive", "/payment-method/" + uuid.NewString() + "/rename", "/payment-method/new/rename"} {
		if code := w.browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code := w.browser.Send("GET", "/details/payment-method/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a method the project does not hold: %d", code)
	}
}

func TestWeb_R174_UC014_PaymentMethodsAreForWhoeverManagesTheSettings(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.memberBrowser(builder)
	lacks(t, browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/paymentMethods"`)
	if code := browser.Send("POST", "/payment-method/"+w.method+"/disable", nil).Code; code != http.StatusForbidden {
		t.Errorf("disabling without ManageSettings: %d", code)
	}
	if code := browser.Send("GET", "/details/payment-method/"+w.method, nil).Code; code != http.StatusNotFound {
		t.Errorf("a method's panel without ManageSettings: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/paymentMethods"}, {"GET", "/details/payment-method/new"}, {"GET", "/details/payment-method/" + w.method},
		{"POST", "/payment-method/new/add"}, {"POST", "/payment-method/" + w.method + "/rename"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"name": {"تحويل"}, "account": {w.account}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	has(t, w.browser.Send("GET", "/tab/paymentMethods", nil).Body.String(), `hx-target="[id='web.details']" disabled>`)
	lacks(t, w.browser.Send("GET", "/details/payment-method/"+w.method, nil).Body.String(), `id="paymentMethods.rename"`)
	has(t, w.browser.Send("POST", "/payment-method/"+w.method+"/disable", nil).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
}

func TestWeb_R175_UC006_MoreInfoShowsTheProjectAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `hx-get="/tab/projectInfo"`)
	info := w.browser.Send("GET", "/tab/projectInfo", nil).Body.String()
	has(t, info, `<h2 id="projectInfo.title">معلومات المشروع</h2>`)
	has(t, info, `<h3 id="projectInfo.name" class="section-title">مشروع A</h3>`)
	has(t, info, `<small id="projectInfo.details" class="hint">تاريخ البدء 01.11.2026</small>`)
	has(t, info, `id="projectInfo.timeZone"`)
	has(t, info, `>A1</span>`)
	has(t, info, `id="projectInfo.rename"`)
	has(t, info, `<textarea id="projectInfo.description" name="value" aria-labelledby="projectInfo.descriptionHeading" rows="4" maxlength="2000"></textarea>`)
	has(t, w.browser.Send("GET", "/details/project-info/rename", nil).Body.String(), `name="value" required maxlength="100"`)
	builder := w.member("User B", "")
	reader := w.memberBrowser(builder).Send("GET", "/tab/projectInfo", nil).Body.String()
	lacks(t, reader, `id="projectInfo.rename"`)
	has(t, reader, `<p id="projectInfo.descriptionText" class="hint">لا يوجد وصف بعد.</p>`)
}

func TestWeb_R175_UC006_MoreInfoChangesAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/details/project-info/rename", nil).Body.String(), `<input id="projectInfo.field" name="value" required maxlength="100" value="مشروع A" autofocus>`)
	has(t, w.browser.Send("POST", "/project-info/rename", url.Values{"value": {" "}}).Body.String(), `<p id="projectInfo.formRefusal" class="refusal" role="alert">اكتب اسماً من 1 إلى 100 حرف.</p>`)
	renamed := w.browser.Send("POST", "/project-info/rename", url.Values{"value": {"مشروع B"}}).Body.String()
	has(t, renamed, `<h3 id="projectInfo.name" class="section-title">مشروع B</h3>`)
	lacks(t, renamed, `id="web.sideProject"`)
	has(t, renamed, `id="web.project"`)
	has(t, w.browser.Send("GET", "/details/project-info/timeZone", nil).Body.String(), `id="projectInfo.timeZoneOption.Asia/Riyadh.input"`)
	has(t, w.browser.Send("POST", "/project-info/timeZone", url.Values{"value": {"Mars/Olympus"}}).Body.String(), "هذه المنطقة الزمنية غير متاحة")
	w.browser.Send("POST", "/project-info/timeZone", url.Values{"value": {"Asia/Dubai"}})
	has(t, w.browser.Send("POST", "/project-info/timeZone", url.Values{"value": {"Asia/Dubai"}}).Body.String(), `<h3 id="projectInfo.name" class="section-title">مشروع B</h3>`)
	if kept := w.Count(`SELECT count(*) FROM project_time_zones WHERE project_id = '` + w.id + `' AND time_zone = 'Asia/Dubai'`); kept != 1 {
		t.Errorf("the time zone is kept: %d", kept)
	}
	has(t, w.browser.Send("POST", "/project-info/unit", url.Values{"value": {"A1"}}).Body.String(), "توجد وحدة بهذا الاسم في هذا المشروع.")
	has(t, w.browser.Send("POST", "/project-info/unit", url.Values{"value": {"A2"}}).Body.String(), `>A2</span>`)
	var unit string
	if err := w.Database.Read.QueryRow("SELECT id FROM units WHERE project_id = ? AND name = 'A2'", w.id).Scan(&unit); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("GET", "/details/project-info/unit?unit="+unit, nil).Body.String(), `value="A2"`)
	has(t, w.browser.Send("POST", "/project-info/unit", url.Values{"unit": {unit}, "value": {"B2"}}).Body.String(), `>B2</span>`)
	has(t, w.browser.Send("GET", "/details/project-info/deleteUnit?unit="+unit, nil).Body.String(), "B2 - حذفه؟")
	lacks(t, w.browser.Send("POST", "/project-info/deleteUnit", url.Values{"unit": {unit}}).Body.String(), `>B2</span>`)
	has(t, w.browser.Send("POST", "/project-info/describe", url.Values{"value": {strings.Repeat("و", 2001)}}).Body.String(), "اكتب 2000 حرف على الأكثر.")
	has(t, w.browser.Send("POST", "/project-info/describe", url.Values{"value": {"فلل سكنية"}}).Body.String(), `<p id="projectInfo.notice" class="notice" role="status">تم حفظ الوصف.</p>`)
	w.sent(100)
	has(t, w.browser.Send("GET", "/details/project-info/close", nil).Body.String(), `<p id="projectInfo.question" class="section-title">إغلاق هذا المشروع؟</p>`)
	has(t, w.browser.Send("POST", "/project-info/close", nil).Body.String(), "في هذا المشروع قيود بانتظار الاعتماد.")
	for _, path := range []string{"/project-info/archive", "/project-info/deleteUnit"} {
		if code := w.browser.Send("POST", path, url.Values{"unit": {uuid.NewString()}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code := w.browser.Send("GET", "/details/project-info/unit?unit="+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a unit the project does not have: %d", code)
	}
}

func TestWeb_R175_UC006_ClosingTheProjectLeavesItReadOnly(t *testing.T) {
	w := newWorking(t)
	w.home()
	closed := w.browser.Send("POST", "/project-info/close", nil).Body.String()
	has(t, closed, `<small id="projectInfo.details" class="hint">تاريخ البدء 01.11.2026 · للقراءة فقط</small>`)
	lacks(t, closed, `id="projectInfo.close"`)
	has(t, w.browser.Send("GET", "/details/project-info/rename", nil).Body.String(), `id="projectInfo.field"`)
	has(t, w.browser.Send("POST", "/project-info/rename", url.Values{"value": {"مشروع C"}}).Body.String(), "هذا المشروع منتهٍ، فلا يمكن تغييره.")
	has(t, w.browser.Send("POST", "/project-info/timeZone", url.Values{"value": {"Asia/Dubai"}}).Body.String(), "هذا المشروع منتهٍ، فلا يمكن تغييره.")
}

func TestWeb_R175_MoreInfoChangesAreForWhoeverManagesTheProject(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.memberBrowser(builder)
	if code := browser.Send("POST", "/project-info/rename", url.Values{"value": {"x"}}).Code; code != http.StatusForbidden {
		t.Errorf("renaming without ManageProject: %d", code)
	}
	if code := browser.Send("GET", "/details/project-info/rename", nil).Code; code != http.StatusNotFound {
		t.Errorf("Rename's form without ManageProject: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/projectInfo"}, {"GET", "/details/project-info/timeZone"}, {"POST", "/project-info/rename"},
		{"POST", "/project-info/describe"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"value": {"مشروع B"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

func TestWeb_R175_UC036_NotificationsListWhatThePersonWasToldAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder))
	var notice, approved string
	for kind, into := range map[int]*string{5: &notice, 3: &approved} {
		if err := w.Database.Read.QueryRow("SELECT id FROM notifications WHERE user_id = ? AND kind = ?", w.manager, kind).Scan(into); err != nil {
			t.Fatal(kind, err)
		}
	}
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<span id="web.notifications.count" class="chip" hidden hx-get="/notifications/count" hx-trigger="load" hx-target="this" hx-swap="outerHTML"></span>`)
	has(t, w.browser.Send("GET", "/notifications/count", nil).Body.String(), `<span id="web.notifications.count" class="chip" aria-label="الإشعارات">2</span>`)
	list := w.browser.Send("GET", "/tab/notifications", nil).Body.String()
	has(t, list, `<h2 id="notifications.title">الإشعارات</h2>`)
	has(t, list, `<tr id="notifications.row.`+notice+`" class="unread"`)
	has(t, list, `<span id="notifications.row.`+notice+`.title">طلب تغيير صلاحيات بانتظار موافقتك</span>`)
	has(t, list, `<small id="notifications.row.`+notice+`.subtitle" class="hint">مشروع A · `)
	has(t, w.browser.Send("GET", "/tab/notifications?text=nothing-here", nil).Body.String(), `<p id="notifications.empty" class="empty">لا جديد.</p>`)
	opened := w.browser.Send("GET", "/notification/"+notice+"/open", nil)
	if opened.Header().Get("HX-Retarget") != "[id='web.shell']" {
		t.Errorf("a notification opens what it is about in the whole shell: %q", opened.Header().Get("HX-Retarget"))
	}
	has(t, opened.Body.String(), `<div id="web.tab.requests" class="tab" role="tab" aria-selected="true">`)
	has(t, w.browser.Send("GET", "/notifications/count", nil).Body.String(), `<span id="web.notifications.count" class="chip" aria-label="الإشعارات">1</span>`)
	lacks(t, w.browser.Send("GET", "/tab/notifications", nil).Body.String(), `<tr id="notifications.row.`+notice+`" class="unread"`)
	has(t, w.browser.Send("GET", "/notification/"+approved+"/open", nil).Body.String(), `<div id="web.tab.home" class="tab" role="tab" aria-selected="true">`)
	has(t, w.browser.Send("GET", "/notifications/count", nil).Body.String(), `<span id="web.notifications.count" class="chip" hidden aria-label="الإشعارات">0</span>`)
	if code := w.browser.Send("GET", "/notification/"+uuid.NewString()+"/open", nil).Code; code != http.StatusNotFound {
		t.Errorf("a notification that is not theirs: %d", code)
	}
}

func TestWeb_R175_UC036_AnEntrysNotificationOpensItBesideEntries(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	for _, permission := range []string{"RecordEntries", "ChargeAnyAccount"} {
		w.Ask("POST", w.path+"/users/"+builder.String()+"/permissions/"+permission, ``, w.token)
	}
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","movement":"plus","amount":100,"accountId":"` + w.account +
		`","paymentMethodId":"` + w.method + `","description":"","columnValues":{},"submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.Token(builder)); code != http.StatusCreated {
		t.Fatalf("recording: %d %v", code, answer)
	}
	if code, answer := w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+id+`"]}`, w.token); code != http.StatusOK {
		t.Fatalf("approve: %d %v", code, answer)
	}
	var notice string
	if err := w.Database.Read.QueryRow("SELECT id FROM notifications WHERE user_id = ?", builder).Scan(&notice); err != nil {
		t.Fatal(err)
	}
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(builder))
	opened := browser.Send("GET", "/notification/"+notice+"/open", nil).Body.String()
	has(t, opened, `<div id="web.tab.entries" class="tab" role="tab" aria-selected="true">`)
	has(t, opened, `<h3 id="entry.title">`)
	lacks(t, opened, `id="web.sideProject"`)
}

func TestWeb_R175_NotificationsAnswerAFailingDatabase(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder))
	var notice string
	if err := w.Database.Read.QueryRow("SELECT id FROM notifications WHERE user_id = ?", w.manager).Scan(&notice); err != nil {
		t.Fatal(err)
	}
	w.home()
	for _, path := range []string{"/tab/notifications", "/notifications/count", "/notification/" + notice + "/open"} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "GET", path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", path, n, answered.Code)
			}
		}
	}
}

// Settings is a list beside My account's menu, opened on hover or focus, where the app has a screen; its items do what the app's screen does
// (findings row 321).
func TestWeb_R175_R321_SettingsIsAListInMyAccount(t *testing.T) {
	w := newWorking(t)
	page := w.home()
	settings := page[strings.Index(page, `<div id="web.settingsMenu" class="submenu">`):]
	settings = settings[:strings.Index(settings, `<hr class="menu-line">`)]
	lacks(t, settings, `id="sharedSettings.switchProject"`)
	lacks(t, settings, `id="sharedSettings.defaultProject"`)
	has(t, settings, `<a id="legal.terms" class="choice" href="/terms" target="_blank" rel="noopener">`)
	has(t, settings, `id="myAccount.language"`)
	has(t, settings, `<a id="sharedSettings.theme.system" href="/theme/system" aria-current="true">`)
	lacks(t, settings, `id="sharedSettings.entriesShown"`)
	has(t, settings, `hx-get="/details/my-details"`)
	has(t, settings, `hx-get="/details/my-email"`)
	has(t, settings, `<a id="legal.privacy" class="choice" href="/privacy" target="_blank" rel="noopener">`)
	has(t, settings, `id="sharedSettings.version"`)
	lacks(t, settings, `id="sharedSettings.registered"`)
	if privacy := w.browser.Send("GET", "/privacy", nil); privacy.Code != http.StatusOK || !strings.Contains(privacy.Header().Get("Content-Type"), "text/html") {
		t.Errorf("the web serves the privacy policy: %d %s", privacy.Code, privacy.Header().Get("Content-Type"))
	}
	if code := w.browser.Send("GET", "/theme/blue", nil).Code; code != http.StatusNotFound {
		t.Errorf("an appearance Settings does not offer: %d", code)
	}
	if code := w.browser.Send("GET", "/theme/dark", nil).Code; code != http.StatusSeeOther {
		t.Errorf("choosing an appearance opens the page again: %d", code)
	}
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<html lang="ar" dir="rtl" data-theme="dark">`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<a id="sharedSettings.theme.dark" href="/theme/dark" aria-current="true">`)
	w.browser.Send("GET", "/theme/system", nil)
	lacks(t, w.browser.Send("GET", "/", nil).Body.String(), `data-theme=`)
}

// redix-api #190 R2, D12, R17: Settings' My name and mobile keeps both, My account showing the name at once; a mobile another account holds is refused,
// and a name left empty is the email again.
func TestWeb_R190_R2_D12_MyNameAndMobileAreKeptFromSettings(t *testing.T) {
	w := newWorking(t)
	other := w.member("User B", "")
	w.Exec("UPDATE users SET mobile = '0500000009' WHERE id = ?", other)
	w.home()
	form := w.browser.Send("GET", "/details/my-details", nil).Body.String()
	has(t, form, `<input id="myDetails.name" name="name" autocomplete="name" maxlength="100" value="User A" autofocus>`)
	has(t, form, `<input id="myDetails.mobile" name="mobile" type="tel" autocomplete="tel" maxlength="20" pattern="[+]?[0-9٠-٩]*" value="">`)
	kept := w.browser.Send("POST", "/my-details", url.Values{"name": {"المدير أ"}, "mobile": {"٠٥٠٠٠٠٠٠٠١"}}).Body.String()
	has(t, kept, `<small id="sharedSettings.myDetails.subtitle" class="hint" hx-swap-oob="true">المدير أ · 0500000001</small>`)
	has(t, kept, `<b id="web.accountMenu.name">المدير أ</b>`)
	has(t, w.browser.Send("POST", "/my-details", url.Values{"name": {"المدير أ"}, "mobile": {"0500000009"}}).Body.String(),
		`<p id="myDetails.refusal" class="refusal" role="alert">رقم الجوال لشخص آخر.</p>`)
	w.browser.Send("POST", "/my-details", url.Values{"name": {" "}, "mobile": {""}})
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<small id="sharedSettings.myDetails.subtitle" class="hint">`+testapi.EmailOf(w.manager)+`</small>`)
	w.browser.EachCallFails("GET", "/details/my-details", nil)
	w.browser.EachCallFails("POST", "/my-details", url.Values{"name": {"المدير أ"}})
	has(t, w.Browser().Send("GET", "/details/my-details", nil).Body.String(), `id="signIn.login"`)
	has(t, w.Browser().Send("POST", "/my-details", nil).Body.String(), `id="signIn.login"`)
}

func TestWeb_R175_UC010_MyEmailIsConfirmedWithTheEmailedCodeAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	w.home()
	other := w.member("User B", "")
	email := testapi.EmailOf(w.manager)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<small id="sharedSettings.myEmail.subtitle" class="hint">`+email+`</small>`)
	has(t, w.browser.Send("GET", "/details/my-email", nil).Body.String(), `<input id="myEmail.email" name="email" type="email" required maxlength="254" value="" autofocus>`)
	has(t, w.browser.Send("POST", "/my-email", url.Values{"email": {"not-an-email"}}).Body.String(), `<p id="myEmail.refusal" class="refusal" role="alert">`)
	sent := w.browser.Send("POST", "/my-email", url.Values{"email": {"a.new@example.com"}}).Body.String()
	has(t, sent, `<p id="myEmail.sentTo" class="hint">أدخل الرمز المرسل إلى a.new@example.com.</p>`)
	has(t, w.browser.Send("POST", "/my-email/confirm", url.Values{"email": {"a.new@example.com"}, "code": {"00000"}}).Body.String(), "الرمز غير صحيح أو انتهت صلاحيته.")
	confirmed := w.browser.Send("POST", "/my-email/confirm", url.Values{"email": {"a.new@example.com"}, "code": {w.Emails.LastCodeTo("a.new@example.com")}}).Body.String()
	has(t, confirmed, `<small id="sharedSettings.myEmail.subtitle" class="hint" hx-swap-oob="true">a.new@example.com</small>`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<small id="sharedSettings.myEmail.subtitle" class="hint">a.new@example.com</small>`)
	w.Exec(`UPDATE users SET email = 'b@example.com' WHERE id = ?`, other)
	w.browser.Send("POST", "/my-email", url.Values{"email": {"c@example.com"}})
	code := w.Emails.LastCodeTo("c@example.com")
	w.Exec(`UPDATE users SET email = 'c@example.com' WHERE id = ?`, other)
	has(t, w.browser.Send("POST", "/my-email/confirm", url.Values{"email": {"c@example.com"}, "code": {code}}).Body.String(), "هذا البريد لحساب آخر.")
	for _, ask := range []struct{ method, path string }{{"POST", "/my-email"}, {"POST", "/my-email/confirm"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"email": {"d@example.com"}, "code": {"00000"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

func TestWeb_R175_UC006_RegisteredProjectsAreApprovedOrRejectedAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	var admin uuid.UUID
	if err := w.Database.Read.QueryRow("SELECT user_id FROM system_permissions WHERE permission = 'ApproveProjects'").Scan(&admin); err != nil {
		t.Fatal(err)
	}
	waiting := func(name string) string {
		t.Helper()
		_, answer := w.Ask("POST", "/projects", `{"name":"`+name+`","startDate":"2026-11-01","units":["B1","B2"],"description":"فلل"}`, w.token)
		return testapi.Field(answer, "id").(string)
	}
	first, second := waiting("مشروع C"), waiting("مشروع D")
	browser := w.Browser()
	browser.SignIn(testapi.EmailOf(admin))
	has(t, browser.Send("GET", "/", nil).Body.String(), `<button id="sharedSettings.registered" class="choice" type="button" hx-get="/tab/registered"`)
	list := browser.Send("GET", "/tab/registered", nil).Body.String()
	has(t, list, `<strong id="registered.name.`+first+`">مشروع C</strong>`)
	has(t, list, `<small id="registered.details.`+first+`" class="hint">01.11.2026 · B1 · B2</small>`)
	has(t, list, `<small id="registered.manager.`+first+`" class="hint">User A · `+testapi.EmailOf(w.manager)+`</small>`)
	has(t, list, `<p id="registered.description.`+first+`" class="lines">فلل</p>`)
	rejecting := browser.Send("GET", "/details/registered/"+first+"/reject", nil).Body.String()
	has(t, rejecting, `<p id="registered.about" class="hint">مشروع C</p>`)
	has(t, rejecting, `name="reason" rows="3" required maxlength="500"`)
	has(t, browser.Send("POST", "/registered/"+first+"/reject", url.Values{"reason": {" "}}).Body.String(), "اذكر سبب الرفض.")
	rejected := browser.Send("POST", "/registered/"+first+"/reject", url.Values{"reason": {"لا وثائق"}}).Body.String()
	var told string
	if err := w.Database.Read.QueryRow("SELECT id FROM notifications WHERE user_id = ? AND kind = 4", w.manager).Scan(&told); err != nil {
		t.Fatal(err)
	}
	w.home()
	has(t, w.browser.Send("GET", "/notification/"+told+"/open", nil).Body.String(), `<h2 id="notifications.title">الإشعارات</h2>`)
	lacks(t, rejected, `id="registered.card.`+first+`"`)
	has(t, rejected, `<div id="web.content" hx-swap-oob="innerHTML">`)
	approved := browser.Send("POST", "/registered/"+second+"/approve", nil).Body.String()
	has(t, approved, `<p id="registered.empty" class="empty">لا مشاريع بانتظار الاعتماد.</p>`)
	for id, status := range map[string]int{first: 3, second: 0} {
		if kept := w.Count(`SELECT count(*) FROM projects WHERE id = ? AND status = ?`, id, status); kept != 1 {
			t.Errorf("the project %s holds status %d: %d", id, status, kept)
		}
	}
	for _, path := range []string{"/registered/" + second + "/approve", "/registered/" + uuid.NewString() + "/approve", "/registered/" + second + "/archive"} {
		if code := browser.Send("POST", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code := browser.Send("GET", "/details/registered/"+uuid.NewString()+"/reject", nil).Code; code != http.StatusNotFound {
		t.Errorf("rejecting no project waiting: %d", code)
	}
	third := waiting("مشروع E")
	w.home()
	has(t, w.browser.Send("GET", "/tab/registered", nil).Body.String(), `<p id="registered.empty" class="empty">`)
	if code := w.browser.Send("POST", "/registered/"+third+"/approve", nil).Code; code != http.StatusForbidden {
		t.Errorf("approving without ApproveProjects: %d", code)
	}
	if code := w.browser.Send("GET", "/details/registered/"+third+"/reject", nil).Code; code != http.StatusNotFound {
		t.Errorf("Reject's sheet without ApproveProjects: %d", code)
	}
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/registered"}, {"GET", "/details/registered/" + third + "/reject"},
		{"POST", "/registered/" + third + "/reject"}} {
		for n := int64(1); ; n++ {
			answered, failed := browser.SendFailing(n, ask.method, ask.path, url.Values{"reason": {"لا وثائق"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

func TestWeb_R174_UC012_TablesNameAContractAsTheApps(t *testing.T) {
	w := newWorking(t)
	contractor := w.supplier(`{"name":"مقاول أ"}`)
	contract := w.contract(contractor, `"value":1000,"isOpenValue":false`)
	w.home()
	has(t, w.browser.Send("GET", "/tab/itemTables?item="+w.item, nil).Body.String(), `<small id="tables.details.`+contract+`" class="hint">عقد · المتبقي 1,000.00 · القيود: 0 · `+testapi.PaymentsSet+`</small>`)
}

func TestWeb_R175_SettingsFormsNeedASessionAndAnswerAFailingDatabase(t *testing.T) {
	w := newWorking(t)
	outside := w.Browser()
	for _, ask := range []struct{ method, path string }{{"GET", "/details/my-email"}, {"POST", "/my-email"}, {"POST", "/my-email/confirm"}} {
		has(t, outside.Send(ask.method, ask.path, url.Values{"count": {"6"}}).Body.String(), `id="signIn.login"`)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/details/my-email"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"count": {"6"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

func TestWeb_R175_UC064_DocumentsAreListedKeptDownloadedAndRemovedAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	picture := append([]byte{0x89, 0x50, 0x4E, 0x47}, []byte("a picture")...)
	pdf := append([]byte{0x25, 0x50, 0x44, 0x46}, []byte("a contract")...)
	w.home()
	empty := w.browser.Send("GET", "/tab/documents", nil).Body.String()
	has(t, empty, `<p id="documents.empty" class="empty">لا توجد مستندات بعد.</p>`)
	has(t, empty, `<button id="documents.add" class="primary small" type="button" hx-get="/details/document/new"`)
	documentForm := w.browser.Send("GET", "/details/document/new", nil).Body.String()
	has(t, documentForm, `hx-encoding="multipart/form-data"`)
	has(t, documentForm, `name="name" required maxlength="200"`)
	has(t, documentForm, `list="documentForm.groups" maxlength="100"`)
	has(t, documentForm, `name="file" type="file" required>`)
	has(t, w.browser.Send("POST", "/document/new/add", url.Values{"name": {"عقد"}}).Body.String(), "اختر ملف المستند أولاً.")
	has(t, w.browser.SendFile("/document/new/add", "plan.png", picture, map[string]string{"name": " "}).Body.String(), "اكتب اسم المستند في 200 حرف على الأكثر.")
	has(t, w.browser.SendFile("/document/new/add", "plan.png", picture, map[string]string{"name": "مخطط", "group": strings.Repeat("ت", 101)}).Body.String(),
		"اكتب التصنيف في 100 حرف على الأكثر.")
	saved := w.browser.SendFile("/document/new/add", "plan.png", picture, map[string]string{"name": " مخطط الدور ", "group": "مخططات"}).Body.String()
	has(t, saved, `<p id="document.notice" class="notice details-say" role="status">تم حفظ المستند.</p>`)
	has(t, saved, `<h3 id="document.title">مخطط الدور</h3>`)
	has(t, saved, `<p id="document.group" class="hint">`)
	has(t, saved, `<img id="document.picture" class="details-picture" src="/attachment/`)
	has(t, saved, `id="web.content" hx-swap-oob="innerHTML"`)
	w.browser.SendFile("/document/new/add", "contract.pdf", pdf, map[string]string{"name": "عقد المقاول"})
	has(t, w.browser.SendFile("/document/new/add", "again.pdf", pdf, map[string]string{"name": "نسخة"}).Body.String(), "تم حفظ المستند.")
	var planID, planFile, contractID string
	if err := w.Database.Read.QueryRow("SELECT id, attachment_id FROM documents WHERE project_id = ? AND name = 'مخطط الدور'", w.id).Scan(&planID, &planFile); err != nil {
		t.Fatal(err)
	}
	if err := w.Database.Read.QueryRow("SELECT id FROM documents WHERE project_id = ? AND name = 'عقد المقاول'", w.id).Scan(&contractID); err != nil {
		t.Fatal(err)
	}
	list := w.browser.Send("GET", "/tab/documents", nil).Body.String()
	if ungrouped, grouped := strings.Index(list, `id="documents.document.`+contractID+`"`), strings.Index(list, `id="documents.document.`+planID+`"`); ungrouped < 0 || grouped < ungrouped {
		t.Errorf("a document in no group lists first, then each group: %d, %d", ungrouped, grouped)
	}
	has(t, list, `<tr class="group"><th id="documents.groupHeading.`+planID+`">مخططات</th></tr>`)
	has(t, list, `<small id="documents.file.`+planID+`" class="hint">plan.png · `)
	searched := w.browser.Send("GET", "/tab/documents?text=PLAN", nil).Body.String()
	has(t, searched, `id="documents.document.`+planID+`"`)
	lacks(t, searched, `id="documents.document.`+contractID+`"`)
	has(t, w.browser.Send("GET", "/details/document/new", nil).Body.String(), `<option id="documentForm.groupOption.0" value="مخططات"></option>`)
	panel := w.browser.Send("GET", "/details/document/"+contractID, nil).Body.String()
	has(t, panel, `<a id="document.download" class="quiet-button" href="/attachment/`)
	has(t, panel, `download="contract.pdf"`)
	lacks(t, panel, `id="document.picture"`)
	has(t, panel, `<iframe id="document.pdf" class="details-picture file-pdf" src="/attachment/`)
	file := w.browser.Send("GET", "/attachment/"+planFile, nil)
	if file.Code != http.StatusOK || !bytes.Equal(file.Body.Bytes(), picture) || !strings.Contains(file.Header().Get("Content-Disposition"), "plan.png") ||
		!strings.HasPrefix(file.Header().Get("Content-Disposition"), "inline;") {
		t.Errorf("the document's file: %d %q %q", file.Code, file.Header().Get("Content-Disposition"), file.Body.Bytes())
	}
	for _, path := range []string{"/attachment/" + uuid.Must(uuid.NewV7()).String(), "/attachment/not-an-id", "/details/document/" + uuid.Must(uuid.NewV7()).String()} {
		if code := w.browser.Send("GET", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("GET %s: %d", path, code)
		}
	}
	reader := w.memberBrowser(w.member("User B", ""))
	read := reader.Send("GET", "/tab/documents", nil).Body.String()
	has(t, read, `<button id="documents.add" class="primary small" type="button" disabled hx-get="/details/document/new"`)
	readPanel := reader.Send("GET", "/details/document/"+contractID, nil).Body.String()
	has(t, readPanel, `id="document.download"`)
	lacks(t, readPanel, `id="document.remove"`)
	if code := reader.Send("GET", "/details/document/new", nil).Code; code != http.StatusNotFound {
		t.Errorf("Add document without ManageProject: %d", code)
	}
	if code := reader.Send("GET", "/attachment/"+planFile, nil).Code; code != http.StatusOK {
		t.Errorf("a reader's document file: %d", code)
	}
	for _, path := range []string{"/document/new/add", "/document/" + contractID + "/remove"} {
		if code := reader.Send("POST", path, nil).Code; code != http.StatusForbidden {
			t.Errorf("POST %s without ManageProject: %d", path, code)
		}
	}
	has(t, w.browser.Send("GET", "/details/document/"+contractID+"?asking=remove", nil).Body.String(), `<form id="document.removeForm" class="details-form" hx-post="/document/`+contractID+`/remove"`)
	if code := w.browser.Send("POST", "/document/"+uuid.Must(uuid.NewV7()).String()+"/remove", nil).Code; code != http.StatusNotFound {
		t.Errorf("removing a document the project does not hold: %d", code)
	}
	removed := w.browser.Send("POST", "/document/"+contractID+"/remove", nil).Body.String()
	lacks(t, removed, `id="documents.document.`+contractID+`"`)
	has(t, removed, `id="documents.document.`+planID+`"`)
	if kept := w.Count("SELECT count(*) FROM documents WHERE project_id = ?", w.id); kept != 2 {
		t.Errorf("documents kept after the removal: %d", kept)
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	w.home()
	has(t, w.browser.Send("GET", "/tab/documents", nil).Body.String(), `<button id="documents.add" class="primary small" type="button" disabled`)
	has(t, w.browser.SendFile("/document/new/add", "late.pdf", pdf, map[string]string{"name": "متأخر"}).Body.String(), "هذا المشروع مغلق.")
	has(t, w.browser.Send("POST", "/document/"+planID+"/remove", nil).Body.String(), "هذا المشروع مغلق.")
}

func TestWeb_R175_UC064_DocumentsNeedASessionAndAnswerAFailingDatabase(t *testing.T) {
	w := newWorking(t)
	outside := w.Browser()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/documents"}, {"GET", "/details/document/new"}, {"POST", "/document/new/add"},
		{"POST", "/document/x/remove"}, {"GET", "/attachment/x"}} {
		has(t, outside.Send(ask.method, ask.path, nil).Body.String(), `id="signIn.login"`)
	}
	w.home()
	w.browser.SendFile("/document/new/add", "plan.pdf", []byte("%PDF plan"), map[string]string{"name": "مخطط"})
	var documentID, attachmentID string
	if err := w.Database.Read.QueryRow("SELECT id, attachment_id FROM documents WHERE project_id = ?", w.id).Scan(&documentID, &attachmentID); err != nil {
		t.Fatal(err)
	}
	person, _ := w.Person("User C")
	elsewhere := w.Browser()
	elsewhere.SignIn(testapi.EmailOf(person))
	for _, ask := range []struct{ method, path string }{{"GET", "/details/document/" + documentID}, {"POST", "/document/new/add"},
		{"POST", "/document/" + documentID + "/remove"}, {"GET", "/attachment/" + attachmentID}} {
		if code := elsewhere.Send(ask.method, ask.path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s %s with no project open: %d", ask.method, ask.path, code)
		}
	}
	var storagePath string
	if err := w.Database.Read.QueryRow("SELECT storage_path FROM attachments WHERE id = ?", attachmentID).Scan(&storagePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(w.AttachmentsFolder, filepath.FromSlash(storagePath))); err != nil {
		t.Fatal(err)
	}
	if code := w.browser.Send("GET", "/attachment/"+attachmentID, nil).Code; code != http.StatusNotFound {
		t.Errorf("a file not kept on disk: %d", code)
	}
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/documents"}, {"GET", "/details/document/new"}, {"GET", "/details/document/" + documentID},
		{"GET", "/attachment/" + attachmentID}, {"POST", "/document/" + documentID + "/remove"}, {"POST", "/document/new/add"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

// projectFile is a project file adding one column set, and holding one actual balance of the working project's account, written as balance.
func projectFile(balance string) []byte {
	return fmt.Appendf(nil, `{"format":"redix.project","version":4,"project":"مشروع A","report":{"number":0},
		"columnSets":[{"name":"أعمدة الموقع","columns":[{"name":"التاريخ","holds":"entryDate"},{"name":"المبلغ","holds":"entryAmount"}]}],
		"accounts":[{"name":"حساب المؤسسة","type":"bank","actualBalance":%s}]}`, balance)
}

// Findings row 342 (the owner, 24 Nov 2026), redix-api #193 R13: «ملفات المشروع» alone exports the tables and imports a file of them; one that brings
// money in also needs every table and the permissions of what it does, and is refused without them, nothing saved.
func TestWeb_R342_AFileThatBringsMoneyInNeedsThePermissionsOfWhatItDoes(t *testing.T) {
	w := newWorking(t)
	loader := w.member("User B", "")
	w.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ManageProjectFiles')`, uuid.NewString(), w.id, loader)
	browser := w.memberBrowser(loader)
	browser.Send("GET", "/", nil)
	has(t, browser.Send("GET", "/tab/loadFile", nil).Body.String(), `<input id="loadFile.file" name="file" type="file" accept=".json">`)
	has(t, browser.SendFile("/load-file/import", "project.json", projectFile(`10.5`), nil).Body.String(),
		`<p id="loadFile.refusal" class="refusal" role="alert">تحميل ملف المشروع يسجل قيوده ويصرفها من حسابات المشروع ويعتمدها`)
	if kept := w.Count("SELECT count(*) FROM column_sets WHERE project_id = ? AND name = 'أعمدة الموقع'", w.id); kept != 0 {
		t.Errorf("sets kept after a refusal: %d", kept)
	}
	tables := browser.Send("GET", "/project-file/tables", nil)
	if tables.Code != http.StatusOK || !strings.Contains(tables.Header().Get("Content-Disposition"), url.PathEscape("مشروع A - الجداول.json")) {
		t.Fatalf("the tables' file: %d %q", tables.Code, tables.Header().Get("Content-Disposition"))
	}
	has(t, browser.SendFile("/load-file/import", "tables.json", tables.Body.Bytes(), nil).Body.String(),
		`<p id="loadFile.done" class="notice" role="status">في المشروع كل ما في هذا الملف.</p>`)
}

// UC-071, AC-57.3, AC-57.5, AC-58.8, redix-api #193 R13: Import a file asks first, saying what the file would add and saving nothing; importing it
// adds that and enters its balances, and once more adds nothing; every refused row is listed with its owner's words, nothing saved; a project
// holding entries takes no file that brings money in; without ManageProjectFiles no route of the project's files answers.
func TestWeb_R193_UC071_ImportAsksWhatItAddsThenAddsItAndListsEveryRefusedRowAsTheApp(t *testing.T) {
	w := newWorking(t)
	page := w.home()
	has(t, page, `hx-get="/tab/loadFile"`)
	has(t, page, `<a id="web.item.exportTables" href="/project-file/tables" download>`)
	has(t, page, `<a id="web.item.archive" href="/project-file/archive" download>`)
	has(t, page, `hx-get="/tab/retrieve"`)
	tab := w.browser.Send("GET", "/tab/loadFile", nil).Body.String()
	has(t, tab, `<p id="loadFile.what" class="hint">تُضاف الأعمدة والقوائم والتصنيفات والبنود والجداول الناقصة.`)
	has(t, tab, `hx-post="/load-file/preview" hx-encoding="multipart/form-data" hx-target="[id='loadFile.answer']" hx-trigger="change"`)
	lacks(t, tab, `id="loadFile.gray"`)
	has(t, w.browser.Send("POST", "/load-file/preview", nil).Body.String(), "اختر ملف المستند أولاً.")
	has(t, w.browser.SendFile("/load-file/preview", "project.json", []byte(`{"format":"other"}`), nil).Body.String(), `id="loadFile.refusal"`)
	refused := w.browser.SendFile("/load-file/preview", "project.json", projectFile(`"ten"`), nil).Body.String()
	has(t, refused, "لم يُحفظ شيء. صحّح هذه الأسطر في الملف ثم حمّله مرة أخرى:")
	has(t, refused, `<small id="loadFile.reason.0" class="hint">اكتب كل رصيد رقماً بخانتين عشريتين كحد أقصى.</small>`)
	adds := "يضيف إلى «مشروع A»: مجموعات الأعمدة 1 · الأعمدة 4 · الأرصدة الفعلية 1. لا يُحذف شيء ولا يتغيّر."
	asked := w.browser.SendFile("/load-file/preview", "project.json", projectFile(`10.5`), nil).Body.String()
	has(t, asked, `<p id="loadFile.question" class="section-title">`+adds+`</p>`)
	has(t, asked, `<button id="loadFile.confirm" class="primary small" type="button" hx-post="/load-file/import"`)
	kept := func(sets, balances int) {
		t.Helper()
		if held := w.Count("SELECT count(*) FROM column_sets WHERE project_id = ? AND name = 'أعمدة الموقع'", w.id); held != sets {
			t.Errorf("sets kept: %d, want %d", held, sets)
		}
		if held := w.Count("SELECT count(*) FROM reconciliations WHERE project_id = ?", w.id); held != balances {
			t.Errorf("reconciliations kept: %d, want %d", held, balances)
		}
	}
	kept(0, 0)
	has(t, w.browser.SendFile("/load-file/import", "project.json", projectFile(`10.5`), nil).Body.String(),
		`<p id="loadFile.done" class="notice" role="status">`+adds+`</p>`)
	kept(1, 1)
	w.sent(100)
	has(t, w.browser.SendFile("/load-file/import", "project.json", projectFile(`10.5`), nil).Body.String(),
		`<p id="loadFile.refusal" class="refusal" role="alert">في المشروع قيود، فلا يُحمّل فيه ملف.</p>`)
	kept(1, 1)
	reader := w.memberBrowser(w.member("User B", ""))
	read := reader.Send("GET", "/", nil).Body.String()
	for _, item := range []string{"loadFile", "exportTables", "archive", "retrieve"} {
		lacks(t, read, `id="web.item.`+item+`"`)
	}
	for _, path := range []string{"/project-file/archive", "/project-file/tables"} {
		if code := reader.Send("GET", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s without ManageProjectFiles: %d", path, code)
		}
	}
	for _, path := range []string{"/load-file/preview", "/load-file/import", "/retrieve/preview"} {
		if code := reader.Send("POST", path, nil).Code; code != http.StatusForbidden {
			t.Errorf("POST %s without ManageProjectFiles: %d", path, code)
		}
	}
}

// Findings row 447: a file that records entries says how many, in how many tables, and the report it issued; the actual balances are named only
// among what it adds, so a file that enters none never mentions them.
func TestWeb_R447_AFileOfEntriesWithNoBalanceSaysNothingOfBalances(t *testing.T) {
	w := newWorking(t)
	w.home()
	w.Ask("POST", w.path+"/suppliers", `{"name":"شركة النخيل","vatNumber":"388107183989343","mobile":""}`, w.token)
	written, err := os.ReadFile(filepath.Join("..", "internal", "projectfile", "testdata", "project.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(written, &file); err != nil {
		t.Fatal(err)
	}
	for _, account := range file["accounts"].([]any) {
		delete(account.(map[string]any), "actualBalance")
	}
	withoutBalances, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	done := w.browser.SendFile("/load-file/import", "project.json", withoutBalances, nil).Body.String()
	has(t, done, "حُمّل الملف: 8 قيدًا في 6 جدولًا، والتقرير 7.")
	lacks(t, done, "الأرصدة الفعلية")
}

func TestWeb_R175_UC073_ArchiveHandsTheFileOverAndRetrievePreviewsThenRetrievesIt(t *testing.T) {
	w := newWorking(t)
	w.home()
	archived := w.browser.Send("GET", "/project-file/archive", nil)
	if archived.Code != http.StatusOK || !strings.Contains(archived.Header().Get("Content-Disposition"), url.PathEscape("مشروع A - أرشيف 2026-11-16 13.00.json")) {
		t.Fatalf("the archive: %d %q", archived.Code, archived.Header().Get("Content-Disposition"))
	}
	if lines := w.Count("SELECT count(*) FROM history WHERE action = 'Archive'"); lines != 1 {
		t.Errorf("History lines for the archive: %d", lines)
	}
	archive := archived.Body.Bytes()
	w.sent(100)
	has(t, w.browser.Send("GET", "/tab/retrieve", nil).Body.String(), `hx-post="/retrieve/preview" hx-encoding="multipart/form-data" hx-target="[id='retrieve.answer']" hx-trigger="change"`)
	has(t, w.browser.Send("POST", "/retrieve/preview", nil).Body.String(), "اختر ملف المستند أولاً.")
	has(t, w.browser.SendFile("/retrieve/preview", "other.json", []byte(`{}`), nil).Body.String(), "هذا الملف ليس أرشيف مشروع؛ لم يُسترجع شيء")
	var other map[string]any
	if err := json.Unmarshal(archive, &other); err != nil {
		t.Fatal(err)
	}
	other["project"] = map[string]any{"id": uuid.Must(uuid.NewV7()).String(), "name": "مشروع آخر"}
	otherArchive, err := json.Marshal(other)
	if err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.SendFile("/retrieve/preview", "other.json", otherArchive, nil).Body.String(), "هذا أرشيف مشروع مشروع آخر، لا هذا المشروع؛ لم يُسترجع شيء")
	preview := w.browser.SendFile("/retrieve/preview", "archive.json", archive, nil).Body.String()
	has(t, preview, `<p id="retrieve.question" class="section-title">استرجاع مشروع A من أرشيف 16.11.2026 13:00؟</p>`)
	has(t, preview, `<p id="retrieve.takenBy" class="hint">أخذه User A.</p>`)
	has(t, preview, `<li id="retrieve.part.entries">القيود: الآن 1 · بعد الاسترجاع 0</li>`)
	has(t, preview, `<button id="retrieve.confirm" class="primary small" type="button" hx-post="/retrieve/archive"`)
	if kept := w.Count("SELECT count(*) FROM entries WHERE project_id = ?", w.id); kept != 1 {
		t.Errorf("entries after the preview: %d", kept)
	}
	done := w.browser.SendFile("/retrieve/archive", "archive.json", archive, nil).Body.String()
	has(t, done, `<p id="retrieve.done" class="notice" role="status">استُرجع المشروع من أرشيف 16.11.2026 13:00: 0 قيد`)
	if kept := w.Count("SELECT count(*) FROM entries WHERE project_id = ?", w.id); kept != 0 {
		t.Errorf("entries after the retrieve: %d", kept)
	}
	if code := w.browser.SendFile("/retrieve/other", "archive.json", archive, nil).Code; code != http.StatusNotFound {
		t.Errorf("a step there is none of: %d", code)
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	w.home()
	finished := w.browser.Send("GET", "/tab/retrieve", nil).Body.String()
	has(t, finished, `<input id="retrieve.file" name="file" type="file" accept=".json" disabled>`)
	has(t, finished, `<p id="retrieve.gray" class="hint">المشروع منتهٍ فلا يُسترجع</p>`)
	has(t, w.browser.SendFile("/retrieve/archive", "archive.json", archive, nil).Body.String(), "المشروع منتهٍ فلا يُسترجع")
	importing := w.browser.Send("GET", "/tab/loadFile", nil).Body.String()
	has(t, importing, `<input id="loadFile.file" name="file" type="file" accept=".json" disabled>`)
	has(t, importing, `<p id="loadFile.gray" class="hint">المشروع منتهٍ فلا يُحمّل إليه شيء</p>`)
	has(t, w.browser.SendFile("/load-file/import", "project.json", projectFile(`10.5`), nil).Body.String(), "المشروع منتهٍ فلا يُحمّل إليه شيء")
	for _, path := range []string{"/project-file/archive", "/project-file/tables"} {
		if code := w.browser.Send("GET", path, nil).Code; code != http.StatusOK {
			t.Errorf("a finished project's %s: %d", path, code)
		}
	}
}

func TestWeb_R175_ProjectFilesNeedASessionAndAnswerAFailingDatabase(t *testing.T) {
	w := newWorking(t)
	outside := w.Browser()
	asks := []struct{ method, path string }{{"POST", "/load-file/preview"}, {"GET", "/project-file/archive"}, {"GET", "/project-file/tables"}, {"POST", "/retrieve/preview"}}
	for _, ask := range asks {
		has(t, outside.Send(ask.method, ask.path, nil).Body.String(), `id="signIn.login"`)
	}
	person, _ := w.Person("User C")
	elsewhere := w.Browser()
	elsewhere.SignIn(testapi.EmailOf(person))
	for _, ask := range asks {
		if code := elsewhere.Send(ask.method, ask.path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s %s with no project open: %d", ask.method, ask.path, code)
		}
	}
	w.home()
	for _, ask := range asks {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, nil)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answers %d", ask.method, ask.path, n, answered.Code)
			}
		}
	}
}

func TestWeb_R175_D3_AContractsDocumentsAndAMovementsReceiptAreHandedOverFromTheirPanels(t *testing.T) {
	w := newWorking(t)
	picture := append([]byte{0x89, 0x50, 0x4E, 0x47}, []byte("a receipt")...)
	code, receipt := w.AskWithFile(w.path+"/attachments", "receipt.png", picture, w.token, nil)
	if code >= 300 {
		t.Fatalf("uploading the receipt: %d %v", code, receipt)
	}
	other := w.capitalTable("B")
	movement := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + movement + `","itemId":"` + w.capitalItem() + `","tableId":"` + other + `","date":"2026-11-10","movement":"plus","amount":500,"accountId":"` + w.account +
		`","description":"","columnValues":{},"attachmentId":"` + receipt["id"].(string) + `","submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		t.Fatalf("the movement: %d %v", code, answer)
	}
	if code, answer := w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+movement+`"]}`, w.token); code != http.StatusOK {
		t.Fatalf("approving the movement: %d %v", code, answer)
	}
	code, document := w.AskWithFile(w.path+"/attachments/document", "terms.docx", []byte("the terms"), w.token, nil)
	if code >= 300 {
		t.Fatalf("uploading the contract's document: %d %v", code, document)
	}
	contract := w.contract(w.supplier(`{"name":"مقاول أ"}`), `"value":1000,"isOpenValue":false,"attachmentIds":["`+document["id"].(string)+`"]`)
	w.home()
	movementPanel := w.browser.Send("GET", "/details/entry/"+movement, nil).Body.String()
	has(t, movementPanel, `<a id="entry.file.0" class="file" href="/attachment/`+receipt["id"].(string)+`" download="receipt.png">receipt.png</a>`)
	has(t, movementPanel, `<img id="entry.file.0.picture" class="file-picture" src="/attachment/`+receipt["id"].(string)+`" alt="receipt.png">`)
	contractPanel := w.browser.Send("GET", "/details/contract/"+contract, nil).Body.String()
	has(t, contractPanel, `<a id="contract.document.`+document["id"].(string)+`" class="file" href="/attachment/`+document["id"].(string)+`" download="terms.docx">terms.docx</a>`)
	lacks(t, contractPanel, `id="contract.document.`+document["id"].(string)+`.pdf"`)
	file := w.browser.Send("GET", "/attachment/"+document["id"].(string), nil)
	if file.Body.String() != "the terms" || !strings.HasPrefix(file.Header().Get("Content-Disposition"), "attachment;") {
		t.Errorf("a document that is no picture or PDF is only kept, never shown in the page: %d %q %v", file.Code, file.Body.String(), file.Header())
	}
}

// typedFields is typedEntry as a file's form sends its fields beside the file.
func typedFields(typed url.Values) map[string]string {
	fields := map[string]string{}
	for key := range typed {
		fields[key] = typed.Get(key)
	}
	return fields
}

// Findings row 357 (24 Nov 2026): the accounts an entry may name have one owner (accounts.Offered), the picker's and recording's: a revenue
// entry is offered the active accounts recording takes, never a disabled one, with no check of the form's own beside it.
func TestWeb_R357_ARevenueEntryOffersTheActiveAccountsRecordingTakes(t *testing.T) {
	w := newWorking(t)
	var item, table string
	if err := w.Database.Read.QueryRow(`SELECT items.id, item_tables.id FROM items
		JOIN item_tables ON item_tables.item_id = items.id WHERE items.project_id = ? AND items.name = 'البيع'`, w.id).Scan(&item, &table); err != nil {
		t.Fatal(err)
	}
	if code, answer := w.Ask("POST", w.path+"/accounts", `{"name":"حساب مغلق","type":"bank"}`, w.token); code >= 300 {
		t.Fatalf("the account: %d %v", code, answer)
	}
	var closed string
	if err := w.Database.Read.QueryRow("SELECT id FROM accounts WHERE project_id = ? AND name = 'حساب مغلق'", w.id).Scan(&closed); err != nil {
		t.Fatal(err)
	}
	if code, answer := w.Ask("POST", w.path+"/accounts/"+closed+"/disable", ``, w.token); code >= 300 {
		t.Fatalf("disabling: %d %v", code, answer)
	}
	w.home()
	form := w.browser.Send("GET", "/tab/addEntry?table="+url.QueryEscape(item+":"+table), nil).Body.String()
	has(t, form, `id="payment.account.`+w.account+`"`)
	lacks(t, form, `id="payment.account.`+closed+`"`)
}

func TestWeb_R175_D3_AddEntryKeepsTheFileItTakesAsTheAppsInvoiceSection(t *testing.T) {
	w := newWorking(t)
	w.home()
	form := w.browser.Send("GET", "/tab/addEntry", nil).Body.String()
	has(t, form, `hx-post="/entry" hx-encoding="multipart/form-data"`)
	has(t, form, `<label id="addEntry.file.label" for="addEntry.file" class="">المرفق</label> <input id="addEntry.file" form="addEntry.form" name="file" type="file" accept="image/jpeg,image/png,application/pdf">`)
	has(t, w.browser.SendFile("/entry", "notes.txt", []byte("not an invoice"), typedFields(w.typedEntry("60", true))).Body.String(), "يمكن حفظ صورة أو ملف PDF فقط.")
	picture := append([]byte{0x89, 0x50, 0x4E, 0x47}, []byte("an invoice")...)
	undated := w.typedEntry("60", true)
	undated.Set("date", "")
	refused := w.browser.SendFile("/entry", "invoice.png", picture, typedFields(undated)).Body.String()
	has(t, refused, `<p id="addEntry.message" class="refusal wide" role="alert">`)
	has(t, refused, `<small id="addEntry.fileKept" class="hint">invoice.png</small>`)
	var kept string
	if err := w.Database.Read.QueryRow("SELECT id FROM attachments WHERE project_id = ? AND file_name = 'invoice.png'", w.id).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	has(t, refused, `<input form="addEntry.form" type="hidden" name="attachment" value="`+kept+`">`)
	carried := w.typedEntry("60", true)
	carried.Set("attachment", kept)
	saved := w.browser.Send("POST", "/entry", carried).Body.String()
	has(t, saved, `id="addEntry.message" class="notice wide"`)
	lacks(t, saved, `id="addEntry.fileKept"`)
	if held := w.Count("SELECT count(*) FROM entry_attachments WHERE attachment_id = ?", kept); held != 1 {
		t.Errorf("entries holding the kept file: %d", held)
	}
	has(t, saved, `<a id="entry.file.0" class="file" href="/attachment/`+kept+`" download="invoice.png">invoice.png</a>`)
	member := w.member("User B", "")
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/RecordEntries", ``, w.token)
	reader := w.memberBrowser(member)
	lacks(t, reader.Send("GET", "/tab/addEntry", nil).Body.String(), `id="addEntry.file"`)
}

func TestWeb_R175_D3_NewContractKeepsTheDocumentsItTakesAsTheAppsDialog(t *testing.T) {
	w := newWorking(t)
	contractor := w.supplier(`{"name":"مقاول أ"}`)
	w.home()
	form := w.browser.Send("GET", "/details/contract/new", nil).Body.String()
	has(t, form, `hx-post="/contract" hx-encoding="multipart/form-data"`)
	has(t, form, `<input id="contracts.documents" name="file" type="file" multiple>`)
	refused := w.browser.SendFile("/contract", "terms.docx", []byte("the terms"), map[string]string{"item": w.item, "set": w.SetID(w.token, w.path, testapi.PaymentsSet), "value": "1000"}).Body.String()
	has(t, refused, `id="contract.refusal"`)
	var kept string
	if err := w.Database.Read.QueryRow("SELECT id FROM attachments WHERE project_id = ? AND file_name = 'terms.docx'", w.id).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	has(t, refused, `<input type="hidden" name="document" value="`+kept+`"> <small id="contracts.added.`+kept+`" class="hint">terms.docx</small>`)
	saved := w.browser.Send("POST", "/contract", url.Values{"contractor": {contractor}, "item": {w.item}, "set": {w.SetID(w.token, w.path, testapi.PaymentsSet)}, "value": {"1000"}, "document": {kept}}).Body.String()
	has(t, saved, `<a id="contract.document.`+kept+`" class="file" href="/attachment/`+kept+`" download="terms.docx">terms.docx</a>`)
	var contract string
	if err := w.Database.Read.QueryRow("SELECT id FROM contracts WHERE supplier_id = ?", contractor).Scan(&contract); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("GET", "/details/contract/"+contract+"?asking=edit", nil).Body.String(),
		`<a id="contracts.document.`+kept+`" class="file" href="/attachment/`+kept+`" download="terms.docx">terms.docx</a>`)
	if held := w.Count("SELECT count(*) FROM contract_attachments WHERE contract_id = ?", contract); held != 1 {
		t.Errorf("documents the contract holds: %d", held)
	}
}

// redix-api #193 R7: the file is a column of the set the table points at: Add entry names it as the column is named, and asks none where the set has
// none.
func TestWeb_R193_AddEntryAsksTheFileAsItsColumnIsNamedAndNoneWhereTheSetHasNone(t *testing.T) {
	w := newWorking(t)
	contract := w.contract(w.supplier(`{"name":"مقاول أ"}`), `"value":1000,"isOpenValue":false`)
	file := w.Column(w.token, w.path, testapi.PaymentsSet, "المرفق")
	column := w.path + "/column-sets/" + w.SetID(w.token, w.path, testapi.PaymentsSet) + "/columns/" + file["id"].(string)
	w.home()
	asked := func() string {
		return w.browser.Send("GET", "/tab/addEntry?table="+url.QueryEscape(w.item+":"+contract), nil).Body.String()
	}
	has(t, asked(), `<label id="addEntry.file.label" for="addEntry.file" class="">المرفق</label>`)
	if code, answer := w.Ask("PUT", column, `{"name":"سند الاستلام","isRequired":true,"showInReports":false}`, w.token); code >= 300 {
		t.Fatalf("renaming the column: %d %v", code, answer)
	}
	has(t, asked(), `<label id="addEntry.file.label" for="addEntry.file" class="required">سند الاستلام</label>`)
	if code, answer := w.Ask("DELETE", column, ``, w.token); code >= 300 {
		t.Fatalf("deleting the column: %d %v", code, answer)
	}
	lacks(t, asked(), `id="addEntry.file"`)
}

// The side menu's items used now and then fold under More, closed until it is clicked, and open with the page when the tab in front is one of
// them (the owner, 23 Nov 2026, findings row 307).
func TestWeb_R307_TheItemsUsedNowAndThenFoldUnderMore(t *testing.T) {
	w := newWorking(t)
	page := w.home()
	has(t, page, `<li id="web.tree.more"><details id="web.more" class="more"><summary id="web.more.toggle" aria-label="المزيد"><span id="web.more.arrow" class="arrow" aria-hidden="true">»</span></summary><ul id="web.moreItems" class="tree">`)
	more := page[strings.Index(page, `id="web.more"`):]
	more = more[:strings.Index(more, `</details>`)]
	for _, folded := range []string{"requests", "categories", "columnSets", "lists", "paymentMethods", "exportTables", "loadFile", "archive", "retrieve", "projectInfo", "myPermissions", "documents"} {
		has(t, more, `id="web.item.`+folded+`"`)
	}
	lacks(t, more, `id="web.item.entries"`)
	w.browser.Send("GET", "/tab/documents", nil)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<details id="web.more" class="more" open>`)
}

// Alt+W closes the tab in front from anywhere, by the key's place, and the front tab's close button names it (findings row 308).
func TestWeb_R308_AltWClosesTheTabInFront(t *testing.T) {
	w := newWorking(t)
	w.home()
	w.browser.Send("GET", "/tab/entries", nil)
	page := w.browser.Send("GET", "/", nil).Body.String()
	has(t, page, `event.altKey &amp;&amp; event.code === &#39;KeyW&#39;`)
	has(t, page, `<button id="web.tab.entries.close" class="close" type="button" hx-delete="/tab/entries" hx-target="[id='web.content']" aria-label="إغلاق" data-tip="إغلاق `+"\u2068(Alt+W)\u2069"+`">`)
	has(t, page, `<button id="web.tab.home.close" class="close" type="button" hx-delete="/tab/home" hx-target="[id='web.content']" aria-label="إغلاق" data-tip="إغلاق">`)
}

// Signing in brings Home to the front, whatever tab was in front before, the tabs left open staying behind it (findings row 324).
func TestWeb_R324_SigningInOpensHome(t *testing.T) {
	api := testapi.New(t)
	browser, id := signedIn(t, api, "User A")
	browser.Send("GET", "/tab/notifications", nil)
	browser.Send("POST", "/sign-out", nil)
	again := browser.SignIn(id + "@example.test").Body.String()
	has(t, again, `id="web.tab.home" class="tab" role="tab" aria-selected="true"`)
	has(t, again, `id="web.tab.notifications" class="tab" role="tab" aria-selected="false"`)
	has(t, browser.Send("GET", "/", nil).Body.String(), `id="web.tab.home" class="tab" role="tab" aria-selected="true"`)
}

// Every page's search is folded when the page opens; «بحث» opens it, its field taking the cursor; typing keeps it open; closing it clears its
// filters; a page opened with a filter shows its search; / clicks the front tab's toggle (the owner, 23 Nov 2026, #180).
func TestWeb_R180_EveryPagesSearchIsFoldedUntilAskedFor(t *testing.T) {
	w := newWorking(t)
	w.sent(30)
	w.sent(40)
	w.home()
	for _, tab := range []string{"entries", "approvals", "approvalHistory", "accountHistory", "projectHistory", "myHistory", "contracts",
		"suppliers", "users", "categories", "documents", "notifications", "myPermissions", "expenses"} {
		closed := w.browser.Send("GET", "/tab/"+tab, nil).Body.String()
		lacks(t, closed, `class="filters"`)
		has(t, closed, `class="quiet-button search-toggle" type="button" aria-expanded="false"`)
		has(t, closed, `?search=on&amp;opened=1"`)
		has(t, w.browser.Send("GET", "/tab/"+tab+"?search=on&opened=1", nil).Body.String(), `type="hidden" name="search" value="on">`)
	}
	opened := w.browser.Send("GET", "/tab/entries?search=on&opened=1", nil).Body.String()
	has(t, opened, `<input id="entries.search" class="search" autofocus type="search" name="text"`)
	has(t, opened, `<button id="entries.searchToggle" class="quiet-button search-toggle" type="button" aria-expanded="true" data-tip="بحث `+"\u2068(/)\u2069"+`" hx-get="/tab/entries"`)
	typing := w.browser.Send("GET", "/tab/entries?search=on&text=", nil).Body.String()
	has(t, typing, `id="entries.filters"`)
	lacks(t, typing, `autofocus type="search"`)
	if rows := strings.Count(w.browser.Send("GET", "/tab/entries?search=on&number=1", nil).Body.String(), `<tr id="entries.row.`); rows != 1 {
		t.Errorf("an open search filters: %d rows", rows)
	}
	cleared := w.browser.Send("GET", "/tab/entries", nil).Body.String()
	if rows := strings.Count(cleared, `<tr id="entries.row.`); rows != 2 {
		t.Errorf("closing the search clears its filters: %d rows", rows)
	}
	has(t, w.browser.Send("GET", "/tab/entries?number=1", nil).Body.String(), `id="entries.filters"`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `.search-toggle[aria-expanded=&#34;false&#34;]`)
}

// Closing the details panel - its ✕, a form's Cancel, Esc - goes through one closeDetails. It forgets the row the tab in front had selected,
// so the panel stops following it until a row is chosen again (the owner, 23 Nov 2026, findings row 325).
func TestWeb_R325_ClosingThePanelStopsItFollowingTheSelection(t *testing.T) {
	w := newWorking(t)
	sent := w.sent(30)
	w.home()
	panel := w.browser.Send("GET", "/details/entry/"+sent, nil).Body.String()
	has(t, panel, `<button id="entry.close" class="x" type="button" aria-label="إغلاق" hx-on:click="document.getElementById(&#39;web.details&#39;).replaceChildren(); const shut`)
	has(t, panel, `delete window.selected[shut.id]`)
	lacks(t, panel, `hx-on:click="document.getElementById(&#39;web.details&#39;).replaceChildren()"`)
	page := w.browser.Send("GET", "/", nil).Body.String()
	has(t, page, `if (event.key === &#39;Escape&#39;`)
	has(t, page, `delete window.selected[shut.id]`)
}

// An item's report keeps its item when its search opens and closes: «بحث» goes to the report's own address, with the item and its search
// asked for (#180).
func TestWeb_R180_AnItemReportsSearchKeepsItsItem(t *testing.T) {
	w := newWorking(t)
	w.approved(100)
	w.home()
	report := w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil).Body.String()
	has(t, report, `hx-get="/tab/itemReport?contract=&amp;item=`+w.item+`&amp;table=&amp;search=on&amp;opened=1"`)
	has(t, w.browser.Send("GET", "/tab/itemReport?contract=&item="+w.item+"&table=&search=on&opened=1", nil).Body.String(), `id="itemReport.filters"`)
}

// redix-api #193 R38: the entries list names each entry by its table with its sheet in brackets, as Add entry does, and one name when they are the same.
func TestWeb_R193_R38_AnEntryIsNamedByItsTable(t *testing.T) {
	w := newWorking(t)
	w.capitalIn(w.capitalTable("شريك أ"), 500, "دفعة")
	w.sent(30)
	w.home()
	listed := w.browser.Send("GET", "/tab/entries", nil).Body.String()
	has(t, listed, `>شريك أ (رأس المال)</td>`)
	has(t, listed, `>التسليح</td>`)
}

// Confirming a new email with the database failing after the code is taken answers 500, the email kept (UC-010).
func TestWeb_R175_UC010_ConfirmingAnEmailAnswersAFailingDatabaseWith500(t *testing.T) {
	w := newWorking(t)
	w.home()
	for n := int64(1); ; n++ {
		w.browser.Send("POST", "/my-email", url.Values{"email": {"f@example.com"}})
		code := w.Emails.LastCodeTo("f@example.com")
		answered, failed := w.browser.SendFailing(n, "POST", "/my-email/confirm", url.Values{"email": {"f@example.com"}, "code": {code}})
		if !failed {
			has(t, answered.Body.String(), `<small id="sharedSettings.myEmail.subtitle" class="hint" hx-swap-oob="true">f@example.com</small>`)
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("confirming with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

// #184 D2 (the owner, 24 Nov 2026): on a person's Permissions, every table stands gray for someone who manages the users, the hint saying why: they see
// them whatever is ticked.
func TestWeb_R184_ThePermissionsOfAManagerShowTheTablesTheyAlwaysSeeGray(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	other := w.capitalTable("B")
	w.home()
	page := w.browser.Send("GET", "/tab/userPermissions?user="+builder.String(), nil).Body.String()
	has(t, page, `hx-post="/user/`+builder.String()+`/tables?table=`+other+`"`)
	w.Ask("POST", w.path+"/users/"+builder.String()+"/permissions/ManageUsers", ``, w.token)
	managing := w.browser.Send("GET", "/tab/userPermissions?user="+builder.String(), nil).Body.String()
	has(t, managing, `<input id="tables.table.`+other+`.input" type="checkbox" checked disabled>`)
	has(t, managing, "من يدير المستخدمين يرى كل الجداول.")
}

// redix-api #107 D4, R5 (the owner's rule of 23 Nov 2026): Add entry holds the browser to the API's own limits before anything is sent - a
// description of 2,000 letters at most, a date from the project's start to its today, a required column filled - and Save as draft skips the
// checks, as the API refuses a required column only on sending.
func TestWeb_R107_AddEntryHoldsTheBrowserToTheAPIsLimits(t *testing.T) {
	w := newWorking(t)
	columns := w.path + "/column-sets/" + w.SetID(w.token, w.path, testapi.PurchasesSet) + "/columns"
	if code, answer := w.Ask("POST", columns, `{"name":"المقاس","holds":"text","isRequired":true,"showInReports":true}`, w.token); code >= 300 {
		t.Fatalf("the required column: %d %v", code, answer)
	}
	w.home()
	form := w.browser.Send("GET", "/tab/addEntry?table="+w.item+":"+w.table, nil).Body.String()
	has(t, form, `maxlength="2000"`)
	has(t, form, `type="date" min="2026-11-01" max="`)
	has(t, form, `" required maxlength="1000" value="">`)
	has(t, form, `value="draft" formnovalidate>`)
}
