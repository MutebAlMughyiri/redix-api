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

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// password is the password testapi.Person gives everyone.
const password = "Patrol-chosen-2"

// signedIn is a browser in which name has signed in, and their username.
func signedIn(t *testing.T, api *testapi.API, name string) (*testapi.Browser, string) {
	t.Helper()
	id, _ := api.Person(name)
	browser := api.Browser()
	answered := browser.Send("POST", "/sign-in", url.Values{"username": {id.String()}, "password": {password}})
	if answered.Code != http.StatusOK {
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

func TestWeb_R1_TheRightPasswordOpensTheShellWithItsMotion(t *testing.T) {
	api := testapi.New(t)
	browser, _ := signedIn(t, api, "User A")
	answered := browser.Send("GET", "/", nil)
	has(t, answered.Body.String(), `class="shell in"`)
	has(t, answered.Body.String(), "User A")
	browser2 := api.Browser()
	id, _ := api.Person("User B")
	signing := browser2.Send("POST", "/sign-in", url.Values{"username": {id.String()}, "password": {password}})
	if signing.Header().Get("HX-Retarget") != "[id='web.shell']" || signing.Header().Get("HX-Reswap") != "outerHTML" {
		t.Errorf("signing in answers the whole shell in place: %v", signing.Header())
	}
	has(t, signing.Body.String(), `class="shell in arriving"`)
	has(t, signing.Body.String(), `id="myAccount.signOut"`)
}

// redix-api #91 R1, R3: the web signs a person in with their email where the username goes, through the rule the app's sign-in shares.
func TestWeb_R91_APersonSignsInWithTheirEmail(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("User A")
	api.Exec("UPDATE users SET email = 'user.a@redix.example' WHERE id = ?", id.String())
	browser := api.Browser()
	signing := browser.Send("POST", "/sign-in", url.Values{"username": {"User.A@redix.example"}, "password": {password}})
	if signing.Code != http.StatusOK {
		t.Fatalf("sign-in by email: %d %s", signing.Code, signing.Body)
	}
	has(t, signing.Body.String(), `id="myAccount.signOut"`)
}

// redix-api #188 R1, R2, R4, R7: the web's sign-in offers Google only where the instance is set up for it; the account holding the email Google
// proved signs in, a page sending the browser on to the shell from REDIX's own address; an email no account holds is said on the sign-in form.
func TestWeb_R188_AGoogleAccountSignsInOnTheWeb(t *testing.T) {
	plain := testapi.New(t).Browser()
	lacks(t, plain.Send("GET", "/", nil).Body.String(), `id="signIn.google"`)
	if code := plain.Send("GET", "/google/start", nil).Code; code != http.StatusNotFound {
		t.Errorf("start, not set up: %d", code)
	}
	google := testapi.NewGoogle(t, "User.A@redix.example")
	api := testapi.WithGoogle(t, google)
	id, _ := api.Person("User A")
	api.Exec("UPDATE users SET email = 'user.a@redix.example' WHERE id = ?", id.String())
	browser := api.Browser()
	has(t, browser.Send("GET", "/", nil).Body.String(), `<p id="signIn.or" class="or">أو</p><a id="signIn.google" class="google" href="/google/start">`)
	started := browser.Send("GET", "/google/start", nil)
	back := browser.Send("GET", google.Choose(t, started.Header().Get("Location")), nil)
	has(t, back.Body.String(), `<meta http-equiv="refresh" content="0;url=/">`)
	has(t, browser.Send("GET", "/", nil).Body.String(), `id="myAccount.signOut"`)
	google.Email = "stranger@redix.example"
	stranger := api.Browser()
	started = stranger.Send("GET", "/google/start", nil)
	refused := stranger.Send("GET", google.Choose(t, started.Header().Get("Location")), nil).Body.String()
	has(t, refused, `<p id="signIn.message" class="refusal" role="alert">لا يوجد حساب في REDIX بهذا البريد. اطلب من مدير مشروعك إضافته.</p>`)
	lacks(t, refused, `id="myAccount.signOut"`)
	for n := int64(1); ; n++ {
		failing := api.Browser()
		started = failing.Send("GET", "/google/start", nil)
		answered, failed := failing.SendFailing(n, "GET", google.Choose(t, started.Header().Get("Location")), nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("Google's return with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

func TestWeb_R1_AWrongPasswordAnswersTheFormWithTheAppsWords(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("User A")
	answered := api.Browser().Send("POST", "/sign-in", url.Values{"username": {id.String()}, "password": {"wrong-1"}})
	if answered.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a refusal answers 422, which htmx is told to swap: %d", answered.Code)
	}
	has(t, answered.Body.String(), "اسم المستخدم أو البريد أو كلمة المرور غير صحيح.")
	has(t, answered.Body.String(), `value="`+id.String()+`"`)
	unknown := api.Browser().Send("POST", "/sign-in", url.Values{"username": {"nobody"}, "password": {"wrong-1"}})
	has(t, unknown.Body.String(), "اسم المستخدم أو البريد أو كلمة المرور غير صحيح.")
}

func TestWeb_R1_TheFifthWrongPasswordLocksAsOnThePhone(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("User A")
	browser := api.Browser()
	for range 5 {
		browser.Send("POST", "/sign-in", url.Values{"username": {id.String()}, "password": {"wrong-1"}})
	}
	answered := browser.Send("POST", "/sign-in", url.Values{"username": {id.String()}, "password": {password}})
	if answered.Code != http.StatusUnprocessableEntity {
		t.Fatalf("a locked account refuses the right password: %d", answered.Code)
	}
	has(t, answered.Body.String(), "محاولات خاطئة كثيرة. حاول مرة أخرى لاحقاً.")
}

func TestWeb_R2_TheSignInFormHasWhatTheAppsHas(t *testing.T) {
	body := testapi.New(t).Browser().Send("GET", "/", nil).Body.String()
	for _, key := range []string{"signIn.username", "signIn.password", "signIn.submit", "signIn.registerProject", "auth.forgotPassword", "signIn.message",
		"appVersion.line", "myAccount.arabic", "myAccount.english"} {
		has(t, body, `id="`+key+`"`)
	}
	has(t, body, "الإصدار 1.0.0")
	has(t, body, `autocomplete="username"`)
	has(t, body, `autocomplete="current-password"`)
	has(t, body, "autofocus")
	lacks(t, body, `class="side"`)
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
	has(t, english, ">Sign in</button>")
	if browser.Send("GET", "/language/fr", nil).Code != http.StatusNotFound {
		t.Error("a language REDIX has no words for is refused")
	}
	asked := testapi.New(t).Browser().Send("GET", "/", nil, "Accept-Language", "en-GB,en;q=0.9")
	has(t, asked.Body.String(), `<html lang="en" dir="ltr">`)
}

func TestWeb_R13_ATemporaryPasswordIsChangedBeforeAnythingElse(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("User A")
	api.Exec(`UPDATE users SET must_change_password = 1 WHERE id = ?`, id)
	browser := api.Browser()
	signing := browser.Send("POST", "/sign-in", url.Values{"username": {id.String()}, "password": {password}}).Body.String()
	has(t, signing, `id="changePassword.current"`)
	lacks(t, signing, `class="side"`)
	if browser.Send("GET", "/tab/notifications", nil).Header().Get("HX-Retarget") != "[id='web.shell']" {
		t.Error("a tab answers the change-password form in the whole shell while the password is temporary")
	}
	mismatch := browser.Send("POST", "/change-password", url.Values{"current": {password}, "new": {"Chosen-new-3"}, "confirm": {"Chosen-new-4"}})
	if mismatch.Code != http.StatusUnprocessableEntity {
		t.Fatalf("two new passwords that differ are refused: %d", mismatch.Code)
	}
	has(t, mismatch.Body.String(), "كلمتا المرور الجديدتان غير متطابقتين.")
	weak := browser.Send("POST", "/change-password", url.Values{"current": {password}, "new": {"short"}, "confirm": {"short"}})
	has(t, weak.Body.String(), "استخدم 8 أحرف على الأقل")
	wrong := browser.Send("POST", "/change-password", url.Values{"current": {"wrong-1"}, "new": {"Chosen-new-3"}, "confirm": {"Chosen-new-3"}})
	has(t, wrong.Body.String(), "كلمة المرور الحالية غير صحيحة.")
	changed := browser.Send("POST", "/change-password", url.Values{"current": {password}, "new": {"Chosen-new-3"}, "confirm": {"Chosen-new-3"}})
	has(t, changed.Body.String(), `class="shell in arriving"`)
	has(t, browser.Send("GET", "/", nil).Body.String(), `class="shell in"`)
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
	has(t, answered.Body.String(), `id="signIn.username"`)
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
	api.Clock.Advance(6 * time.Minute)
	has(t, browser.Send("GET", "/", nil).Body.String(), `class="shell in"`)
	if browser.Cookie("redix_access") == before || browser.Cookie("redix_access") == "" {
		t.Error("the access token is renewed and kept")
	}
}

// NFR-09 (the owner, 25 Nov 2026): on the web a session ends after 10 minutes unused, the phone's 12 hours not its own; while in use it never
// does, each request renewing it.
func TestWeb_R16_TenMinutesUnusedEndTheSessionAndUseKeepsItOpen(t *testing.T) {
	api := testapi.New(t)
	browser, _ := signedIn(t, api, "User A")
	for range 8 {
		api.Clock.Advance(4 * time.Minute)
		if page := browser.Send("GET", "/", nil).Body.String(); strings.Contains(page, "انتهت الجلسة") {
			t.Fatal("a session in use ended")
		}
	}
	api.Clock.Advance(11 * time.Minute)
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
	signing := api.Browser().Send("POST", "/sign-in", url.Values{"username": {id.String()}, "password": {password}})
	for _, cookie := range signing.Result().Cookies() {
		if cookie.Name == "redix_tabs" {
			continue // a choice of the person's, as the look and the language, which signing in sets too (findings row 324)
		}
		if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
			t.Errorf("%s is HttpOnly, Secure, SameSite=Strict on /: %+v", cookie.Name, cookie)
		}
	}
	elsewhere := api.Browser().Send("POST", "/sign-in", url.Values{"username": {id.String()}, "password": {password}}, "Origin", "https://elsewhere.example",
		"Sec-Fetch-Site", "cross-site")
	if elsewhere.Code != http.StatusForbidden {
		t.Errorf("a form another site posts is refused: %d", elsewhere.Code)
	}
}

func TestWeb_EveryPageAnswersAFailingDatabaseWith500(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("User A")
	if answered, _ := api.Browser().SendFailing(1, "POST", "/forgot-password", url.Values{"login": {"nobody"}}); answered.Code != http.StatusInternalServerError {
		t.Errorf("asking for a code with the words' first read failing answers %d", answered.Code)
	}
	for n := int64(1); ; n++ {
		answered, failed := api.Browser().SendFailing(n, "POST", "/sign-in", url.Values{"username": {id.String()}, "password": {password}})
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("signing in with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	browser, _ := signedIn(t, api, "User B")
	for _, step := range []struct {
		method, path string
		form         url.Values
	}{
		{"GET", "/", nil}, {"GET", "/tab/notifications", nil}, {"DELETE", "/tab/notifications", nil}, {"GET", "/sign-in", nil}, {"GET", "/forgot-password", nil},
		{"POST", "/reset-with-code", url.Values{"login": {"nobody"}, "code": {"000000"}, "new": {"Reset-chosen-4"}, "confirm": {"Reset-chosen-4"}}},
		{"POST", "/change-password", url.Values{"current": {password}, "new": {"Chosen-new-3"}, "confirm": {"Chosen-new-3"}}}, {"POST", "/sign-out", nil},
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
	for _, tab := range []string{"accounts", "partners", "suppliers", "contracts", "documents", "projectInfo", "myPermissions", "accountHistory", "partnerHistory"} {
		has(t, browser.Send("GET", "/tab/"+tab, nil).Body.String(), `id="projects.title"`)
	}
	lacks(t, browser.Send("GET", "/tab/myHistory", nil).Body.String(), `id="projects.title"`)
}

func TestWeb_R5_ClosingATabNotOpenChangesNothing(t *testing.T) {
	browser, _ := signedIn(t, testapi.New(t), "User A")
	has(t, browser.Send("DELETE", "/tab/notifications", nil).Body.String(), `id="projects.title"`)
}

func TestWeb_R13_ChangingAPasswordWithNoSessionAnswersTheSignInForm(t *testing.T) {
	answered := testapi.New(t).Browser().Send("POST", "/change-password", url.Values{"current": {password}, "new": {"Chosen-new-3"}, "confirm": {"Chosen-new-3"}})
	if answered.Header().Get("HX-Retarget") != "[id='web.shell']" {
		t.Errorf("no session answers the whole shell: %v", answered.Header())
	}
	has(t, answered.Body.String(), `id="signIn.username"`)
}

func TestWeb_EveryElementsIdIsTheOnlyOneOnItsPage(t *testing.T) {
	api := testapi.New(t)
	pages := map[string]string{"signed out": api.Browser().Send("GET", "/", nil).Body.String()}
	browser, _ := signedIn(t, api, "User A")
	browser.Send("GET", "/tab/notifications", nil)
	pages["signed in"] = browser.Send("GET", "/", nil).Body.String()
	pages["forgot password, a code sent"] = pages["signed out"] + api.Browser().Send("POST", "/forgot-password", url.Values{"login": {"nobody"}}).Body.String()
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

func TestWeb_R19_AfterAWrongPasswordTheCursorWaitsInPassword(t *testing.T) {
	api := testapi.New(t)
	id, _ := api.Person("User A")
	browser := api.Browser()
	has(t, browser.Send("GET", "/", nil).Body.String(), `autocomplete="username" autofocus required`)
	refused := browser.Send("POST", "/sign-in", url.Values{"username": {id.String()}, "password": {"wrong-1"}}).Body.String()
	has(t, refused, `autocomplete="current-password" autofocus required`)
	lacks(t, refused, `autocomplete="username" autofocus`)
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

// withEmail gives name an account with address as its email, as confirming one would, and is their username.
func withEmail(t *testing.T, api *testapi.API, name, address string) string {
	t.Helper()
	id, _ := api.Person(name)
	api.Exec("UPDATE users SET email = ? WHERE username = ?", address, id.String())
	return id.String()
}

func TestWeb_AC02_6_ForgotPasswordOpensFromTheSignInAndCancelGoesBack(t *testing.T) {
	browser := testapi.New(t).Browser()
	has(t, browser.Send("GET", "/", nil).Body.String(), `<a id="auth.forgotPassword" href="#" hx-get="/forgot-password"`)
	form := browser.Send("GET", "/forgot-password", nil).Body.String()
	for _, key := range []string{"forgotPassword.title", "forgotPassword.login", "forgotPassword.send", "forgotPassword.message", "forgotPassword.cancel"} {
		has(t, form, `id="`+key+`"`)
	}
	has(t, form, "اسم المستخدم أو البريد")
	lacks(t, form, `id="forgotPassword.code"`)
	has(t, browser.Send("GET", "/sign-in", nil).Body.String(), `id="signIn.username"`)
}

func TestWeb_AC02_6_AForgottenPasswordIsResetWithTheEmailedCodeThenTheSignInSaysSo(t *testing.T) {
	api := testapi.New(t)
	username := withEmail(t, api, "User A", "a@example.com")
	browser := api.Browser()
	sent := browser.Send("POST", "/forgot-password", url.Values{"login": {" a@example.com "}})
	if sent.Code != http.StatusOK {
		t.Fatalf("send: %d", sent.Code)
	}
	for _, key := range []string{"forgotPassword.sent", "forgotPassword.code", "forgotPassword.new", "forgotPassword.confirm", "forgotPassword.reset"} {
		has(t, sent.Body.String(), `id="`+key+`"`)
	}
	has(t, sent.Body.String(), "إن كان للحساب بريد، أرسلنا إليه رمزًا صالحًا 15 دقيقة.")
	code := api.Emails.LastCodeTo("a@example.com")
	inArabic := strings.NewReplacer("0", "٠", "1", "١", "2", "٢", "3", "٣", "4", "٤", "5", "٥", "6", "٦", "7", "٧", "8", "٨", "9", "٩").Replace(code)
	reset := browser.Send("POST", "/reset-with-code", url.Values{"login": {"a@example.com"}, "code": {inArabic}, "new": {"Reset-chosen-4"}, "confirm": {"Reset-chosen-4"}})
	has(t, reset.Body.String(), `<p id="signIn.notice" class="notice" role="status">تغيّرت كلمة المرور. سجّل الدخول.</p>`)
	if signing := api.Browser().Send("POST", "/sign-in", url.Values{"username": {username}, "password": {"Reset-chosen-4"}}); signing.Code != http.StatusOK {
		t.Errorf("the new password signs in: %d", signing.Code)
	}
	again := browser.Send("POST", "/reset-with-code", url.Values{"login": {"a@example.com"}, "code": {code}, "new": {"Reset-chosen-5"}, "confirm": {"Reset-chosen-5"}})
	if again.Code != http.StatusUnprocessableEntity {
		t.Errorf("a used code is refused: %d", again.Code)
	}
	has(t, again.Body.String(), "الرمز غير صحيح أو انتهت صلاحيته.")
}

func TestWeb_AC02_7_AnUnknownLoginIsAnsweredAsAKnownOneAndNothingIsSent(t *testing.T) {
	api := testapi.New(t)
	answered := api.Browser().Send("POST", "/forgot-password", url.Values{"login": {"nobody"}})
	if answered.Code != http.StatusOK || api.Emails.Count() != 0 {
		t.Errorf("%d, %d emails", answered.Code, api.Emails.Count())
	}
	has(t, answered.Body.String(), `id="forgotPassword.sent"`)
}

func TestWeb_AC02_8_OneLoginAsksFiveTimesAnHourTheAppsAsksCountedWithTheWebs(t *testing.T) {
	api := testapi.New(t)
	for range 4 {
		api.Send("POST", "/auth/forgot-password", `{"login":"someone"}`)
	}
	browser := api.Browser()
	if fifth := browser.Send("POST", "/forgot-password", url.Values{"login": {"SOMEONE"}}); fifth.Code != http.StatusOK {
		t.Fatalf("the fifth ask: %d", fifth.Code)
	}
	sixth := browser.Send("POST", "/forgot-password", url.Values{"login": {"someone"}, "sent": {"true"}})
	if sixth.Code != http.StatusUnprocessableEntity {
		t.Fatalf("the sixth ask is refused: %d", sixth.Code)
	}
	has(t, sixth.Body.String(), "طلبات كثيرة. حاول بعد قليل.")
	has(t, sixth.Body.String(), `id="forgotPassword.code"`)
}

// redix-api #107 D4, R5, R8: the sign-in forms check what HTML can before sending, their numbers the API's own: a code's CodeDigits digits, so a
// code that cannot be right spends no try, and a new password at the instance's shortest, with a letter and a digit.
func TestWeb_R107_SignInFormsHoldTheBrowserToTheAPIsRules(t *testing.T) {
	api := testapi.New(t)
	code := api.Browser().Send("POST", "/forgot-password", url.Values{"login": {"someone"}}).Body.String()
	has(t, code, `autocomplete="one-time-code" autofocus required maxlength="6" pattern="[0-9٠-٩]{6}"`)
	has(t, code, `id="forgotPassword.new" name="new" type="password" autocomplete="new-password" required minlength="8" pattern="(?=.*\p{L})(?=.*\p{Nd}).*"`)
}

func TestWeb_AC02_6_AResetIsRefusedWithTheAppsWords(t *testing.T) {
	api := testapi.New(t)
	withEmail(t, api, "User A", "a@example.com")
	browser := api.Browser()
	browser.Send("POST", "/forgot-password", url.Values{"login": {"a@example.com"}})
	code := api.Emails.LastCodeTo("a@example.com")
	for _, step := range []struct {
		form url.Values
		says string
	}{
		{url.Values{"code": {code}, "new": {"Reset-chosen-4"}, "confirm": {"Reset-chosen-5"}}, "كلمتا المرور الجديدتان غير متطابقتين."},
		{url.Values{"code": {code}, "new": {"short"}, "confirm": {"short"}}, "استخدم 8 أحرف على الأقل فيها حرف ورقم، وليست اسم المستخدم."},
		{url.Values{"code": {"000000"}, "new": {"Reset-chosen-4"}, "confirm": {"Reset-chosen-4"}}, "الرمز غير صحيح أو انتهت صلاحيته."},
	} {
		step.form.Set("login", "a@example.com")
		answered := browser.Send("POST", "/reset-with-code", step.form)
		if answered.Code != http.StatusUnprocessableEntity {
			t.Errorf("%q: %d", step.says, answered.Code)
		}
		has(t, answered.Body.String(), step.says)
		has(t, answered.Body.String(), `value="a@example.com"`)
	}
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
	w.manager = uuid.Must(uuid.NewV7())
	admin := uuid.Must(uuid.NewV7())
	for _, id := range []uuid.UUID{w.manager, admin} {
		w.Exec(`INSERT INTO users (id, username, display_name, mobile, password_hash, must_change_password, failed_sign_ins, locked_until, created_at, email)
			VALUES (?, ?, 'User A', '', ?, 0, 0, '1900-01-01T00:00:00.0000000Z', '2026-11-01T10:00:00.0000000Z', '')`, id, id.String(), credentials.Hash(password))
	}
	w.Exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), admin)
	w.token = w.Token(w.manager, false)
	_, answer := w.Ask("POST", "/projects", `{"name":"مشروع A","startDate":"2026-11-01","units":["A1"]}`, w.token)
	w.id = testapi.Field(answer, "id").(string)
	w.path = "/projects/" + w.id
	w.Ask("POST", w.path+"/approve", ``, w.Token(admin, false))
	w.Ask("POST", w.path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, w.token)
	_, category := w.Ask("POST", w.path+"/categories", `{"name":"الحديد"}`, w.token)
	_, item := w.Ask("POST", w.path+"/categories/"+testapi.Field(category, "id").(string)+"/items", `{"name":"التسليح","type":"purchases"}`, w.token)
	w.item = testapi.Field(item, "id").(string)
	read := w.Database.Read
	for query, into := range map[string]*string{
		"SELECT id FROM subgroups WHERE item_id = '" + w.item + "'": &w.table,
		"SELECT id FROM accounts WHERE project_id = '" + w.id + "'": &w.account,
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
	if signing := w.browser.Send("POST", "/sign-in", url.Values{"username": {w.manager.String()}, "password": {password}}); signing.Code != http.StatusOK {
		t.Fatalf("sign-in: %d", signing.Code)
	}
	return w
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
	typed := url.Values{"table": {w.item + ":" + w.table}, "amount": {"150"}, "description": {"حديد"}, "quickAdd": {"1"}, "quickAddName": {"مورد ب"},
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
	other.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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

// redix-api #169: a partner's panel, and keeping or editing a partner, answer 500 when the database fails at any of their calls.
func TestWeb_R169_PartnersAnswerAFailingDatabaseWith500(t *testing.T) {
	w := newWorking(t)
	partner := w.partner("الشريك A", "")
	w.home()
	for _, step := range []struct {
		method, path string
		form         url.Values
	}{
		{"GET", "/details/partner/" + partner, nil}, {"POST", "/partner", url.Values{"name": {"الشريك B"}}},
		{"POST", "/partner/" + partner + "/edit", url.Values{"name": {"الشريك C"}}},
	} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, step.method, step.path, step.form)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s %s with the database failing at its call %d answered %d", step.method, step.path, n, answered.Code)
			}
		}
	}
}

// redix-api #165: choosing a project once the session has ended answers the sign-in form in the whole shell.
func TestWeb_R165_ChoosingAProjectWithTheSessionEndedAnswersTheSignInForm(t *testing.T) {
	w := newWorking(t)
	w.Clock.Advance(13 * time.Hour)
	has(t, w.browser.Send("POST", "/project/"+w.id, nil).Body.String(), `id="signIn.username"`)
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	stranger.Send("POST", "/sign-in", url.Values{"username": {someone.String()}, "password": {password}})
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
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","amount":` + strconv.Itoa(amount) + `,"accountId":"` +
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
	has(t, home, `.percent" class="percent" dir="ltr">100%</bdi></span>`)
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
	if code, answer := w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token); code >= 300 {
		t.Fatalf("adding: %d %v", code, answer)
	}
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
func registration(username string) url.Values {
	return url.Values{"name": {"مشروع د"}, "description": {""}, "startDate": {"2026-11-21"}, "unit": {"A1", "A2"}, "partner": {"شريك أ"},
		"displayName": {"مدير د"}, "username": {username}, "mobile": {"0500000000"}, "password": {"Chosen-passw0rd-1"}}
}

func TestWeb_R164_TheSignInsRegisterLinkOpensItsFormAndCancelGoesBack(t *testing.T) {
	browser := testapi.New(t).Browser()
	has(t, browser.Send("GET", "/", nil).Body.String(), `<a id="signIn.registerProject" href="#" hx-get="/register"`)
	form := browser.Send("GET", "/register", nil).Body.String()
	for _, key := range []string{"newProject.title", "newProject.hint", "newProject.name", "newProject.startDate", "newProject.unitName", "newProject.addUnit",
		"newProject.partnerName", "newProject.addPartner", "newProject.managerName", "newProject.username", "newProject.mobile", "newProject.password",
		"legal.agreement", "newProject.submit", "newProject.cancel"} {
		has(t, form, `id="`+key+`"`)
	}
	has(t, form, `value="2026-11-`)
	has(t, browser.Send("GET", "/sign-in", nil).Body.String(), `id="signIn.username"`)
}

// redix-api #107 D4, R5, R8: registration checks what HTML can before sending, its numbers the API's own: the project's name, description, units
// and partners, its manager's name, username, mobile and password.
func TestWeb_R107_RegistrationHoldsTheBrowserToTheAPIsLimits(t *testing.T) {
	form := testapi.New(t).Browser().Send("GET", "/register", nil).Body.String()
	has(t, form, `name="name" autofocus required maxlength="100"`)
	has(t, form, `name="description" maxlength="2000"`)
	has(t, form, `name="unitName" maxlength="100"`)
	has(t, form, `name="partnerName" maxlength="100"`)
	has(t, form, `name="displayName" required maxlength="100"`)
	has(t, form, `name="username" autocomplete="username" required maxlength="50"`)
	has(t, form, `type="tel" autocomplete="tel" maxlength="20" pattern="[+]?[0-9٠-٩]*"`)
	has(t, form, `autocomplete="new-password" required minlength="8"`)
}

func TestWeb_R164_UC066_ARegistrationWaitsForTheAdminAndTheSignInSaysSo(t *testing.T) {
	api := testapi.New(t)
	answered := api.Browser().Send("POST", "/register", registration("manager.d"))
	if answered.Code != http.StatusOK {
		t.Fatalf("register: %d %s", answered.Code, answered.Body)
	}
	has(t, answered.Body.String(), `<p id="signIn.notice" class="notice" role="status">أُرسل للاعتماد. سجّل الدخول لمتابعته.</p>`)
	if got := api.Count(`SELECT count(*) FROM projects WHERE name = 'مشروع د' AND status = 2`); got != 1 {
		t.Errorf("the project waits for the admin: %d", got)
	}
	if got := api.Count(`SELECT count(*) FROM units JOIN projects ON projects.id = units.project_id WHERE projects.name = 'مشروع د'`); got != 2 {
		t.Errorf("its units: %d", got)
	}
	signing := api.Browser().Send("POST", "/sign-in", url.Values{"username": {"manager.d"}, "password": {"Chosen-passw0rd-1"}})
	if signing.Code != http.StatusOK {
		t.Errorf("the manager signs in with their own password: %d", signing.Code)
	}
}

func TestWeb_R164_ARefusalAnswersTheFormWithTheAppsWordsAndKeepsWhatWasTyped(t *testing.T) {
	api := testapi.New(t)
	api.Browser().Send("POST", "/register", registration("manager.d"))
	for _, step := range []struct {
		change func(url.Values)
		says   string
	}{
		{func(form url.Values) { form.Set("name", "") }, "اكتب اسماً من 1 إلى 100 حرف."},
		{func(form url.Values) { form.Set("password", "short") }, "استخدم 8 أحرف على الأقل فيها حرف ورقم، وليست اسم المستخدم."},
		{func(form url.Values) { form["unit"] = []string{"A1", "A1"} }, "لا يصح أن تحمل وحدتان الاسم نفسه."},
		{func(form url.Values) { form.Set("username", "manager.d") }, "اسم المستخدم هذا مستخدم. إن كان لك، سجّل الدخول وسجّل المشروع من مشاريعك."},
	} {
		form := registration("manager.e")
		step.change(form)
		answered := api.Browser().Send("POST", "/register", form)
		if answered.Code != http.StatusUnprocessableEntity {
			t.Errorf("%q: %d", step.says, answered.Code)
		}
		has(t, answered.Body.String(), step.says)
		has(t, answered.Body.String(), `<input type="hidden" name="partner" value="شريك أ">`)
		lacks(t, answered.Body.String(), "Chosen-passw0rd-1")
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
	blank := browser.Send("POST", "/register/partners", url.Values{"partnerName": {"  "}}).Body.String()
	lacks(t, blank, `class="chip"`)
	if code := browser.Send("POST", "/register/people", nil).Code; code != http.StatusNotFound {
		t.Errorf("a list the form has not: %d", code)
	}
}

func TestWeb_R164_RegisteringAnswersAFailingDatabaseWith500(t *testing.T) {
	api := testapi.New(t)
	for _, step := range []struct {
		path string
		form url.Values
	}{{"/register", nil}, {"/register/units", url.Values{"unitName": {"A1"}}}} {
		for n := int64(1); ; n++ {
			answered, failed := api.Browser().SendFailing(n, "POST", step.path, step.form)
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", step.path, n, answered.Code)
			}
		}
	}
	for n := int64(1); ; n++ {
		answered, failed := api.Browser().SendFailing(n, "POST", "/register", registration("manager.f"))
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("registering with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
}

func TestWeb_R164_EveryIdOnTheRegisterFormIsTheOnlyOneAndNoneIsTheFrames(t *testing.T) {
	form := registration("manager.h")
	form.Set("name", "")
	fragment := testapi.New(t).Browser().Send("POST", "/register", form).Body.String()
	seen := map[string]bool{}
	for _, id := range regexp.MustCompile(` id="([^"]+)"`).FindAllStringSubmatch(fragment, -1) {
		if seen[id[1]] || strings.HasPrefix(id[1], "web.") || id[1] == "appVersion.line" {
			t.Errorf("the id %q is on two elements", id[1])
		}
		seen[id[1]] = true
	}
	if len(seen) < 25 {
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
	again.Send("POST", "/sign-in", url.Values{"username": {w.manager.String()}, "password": {password}})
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
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","amount":` + strconv.Itoa(amount) + `,"accountId":"` +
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	return url.Values{"table": {w.item + ":" + w.table}, "description": {"دفعة"}, "date": {"2026-11-10"}, "amount": {amount}, "method": {w.method},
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
	has(t, form, `<input id="addEntry.amount" name="amount" inputmode="decimal" pattern="-?[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" value="30">`)
	has(t, form, `hx-post="/entry/`+draft+`"`)
	changed := w.browser.Send("POST", "/entry/"+draft, w.typedEntry("45", true)).Body.String()
	has(t, changed, "أُرسل للاعتماد.")
	if w.statusOf(draft) != 1 || !strings.HasPrefix(w.amountOf(draft), "45") {
		t.Errorf("the draft is changed and sent: status %d, amount %s", w.statusOf(draft), w.amountOf(draft))
	}
}

// Change entry keeps only its entry: pressed again, or after a reload, it opens on the entry as it stands, never on what its form had typed
// (findings row 301).
func TestWeb_R301_ChangeEntryOpensAgainOnItsEntryAsItStands(t *testing.T) {
	w := newWorking(t)
	draft := w.drafted(30)
	w.home()
	typed := w.typedEntry("99", false)
	typed.Set("entry", draft)
	has(t, w.browser.Send("GET", "/tab/changeEntry?"+typed.Encode(), nil).Body.String(), `<input id="addEntry.amount" name="amount" inputmode="decimal" pattern="-?[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" value="99">`)
	w.browser.Send("GET", "/tab/home", nil)
	again := w.browser.Send("GET", "/tab/changeEntry", nil).Body.String()
	has(t, again, `<h2 id="addEntry.title">تعديل</h2>`)
	has(t, again, `<input id="addEntry.amount" name="amount" inputmode="decimal" pattern="-?[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" value="30">`)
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
	w.paid(contract, builder, 200, true)
	w.home()
	w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil)
	w.browser.Send("GET", "/tab/expenses", nil)
	has(t, w.browser.Send("GET", "/tab/itemReport", nil).Body.String(), `<h2 id="itemReport.title">التسليح</h2>`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<h2 id="itemReport.title">التسليح</h2>`)
	w.browser.Send("GET", "/tab/itemReport?contract="+contract, nil)
	w.browser.Send("GET", "/tab/expenses", nil)
	byContract := w.browser.Send("GET", "/tab/itemReport", nil).Body.String()
	has(t, byContract, `itemReport.payments.`+contract)
	lacks(t, byContract, `itemReport.notFound`)
	w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+w.table, nil)
	w.browser.Send("GET", "/tab/expenses", nil)
	has(t, w.browser.Send("GET", "/tab/itemReport", nil).Body.String(), `<h2 id="itemReport.title">عام</h2>`)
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
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","amount":60,"accountId":"` + w.account +
		`","paymentMethodId":"` + w.method + `","description":"","columnValues":{"quantity":"3"},"submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		t.Fatalf("recording: %d %v", code, answer)
	}
	if code, answer := w.Ask("POST", w.path+"/entries/"+id+"/reject", `{"reason":"الفاتورة غير واضحة"}`, w.token); code >= 300 {
		t.Fatalf("rejecting: %d %v", code, answer)
	}
	w.home()
	form := w.browser.Send("GET", "/tab/changeEntry?entry="+id, nil).Body.String()
	has(t, form, `<h2 id="addEntry.title">تعديل وإعادة إرسال</h2>`)
	has(t, form, `<input id="addEntry.column.quantity" name="column.quantity" inputmode="decimal" pattern="[0-9٠-٩,٬]+([.٫][0-9٠-٩]{1,2}[0٠]*)?" value="3">`)
}

// UC-022 BR-04, FR-13: a contract payment shows the contract's value, what is paid and what remains after it, warns past the value and still
// saves; outside the contract it takes nothing from what remains.
func TestWeb_R166_BR04_AContractPaymentShowsTheContractsFiguresAsTheAmountChanges(t *testing.T) {
	w := newWorking(t)
	_, supplier := w.Ask("POST", w.path+"/suppliers", `{"name":"مؤسسة الإتقان"}`, w.token)
	w.Ask("PUT", w.path+"/items/"+w.item+"/type", `{"type":"both"}`, w.token)
	if code, answer := w.Ask("POST", w.path+"/contracts", `{"supplierId":"`+testapi.Field(supplier, "id").(string)+`","itemId":"`+w.item+`","value":1000,"isOpenValue":false}`,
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
	over := w.browser.Send("GET", "/entry-figures?table="+table+"&amount=1200", nil).Body.String()
	has(t, over, `id="addEntry.overrun"`)
	has(t, over, `<dd id="addEntry.remaining" class="money refused">(200.00)</dd>`)
	has(t, over, `<progress id="addEntry.progress" class="bar" max="100" value="100">`)
	outside := w.browser.Send("GET", "/entry-figures?table="+table+"&amount=1200&outside=true", nil).Body.String()
	has(t, outside, `<dd id="addEntry.remaining" class="money">1,000.00</dd>`)
	lacks(t, outside, `id="addEntry.overrun"`)
	half := w.browser.Send("GET", "/entry-figures?table="+table+"&amount=500", nil).Body.String()
	has(t, half, `<dd id="addEntry.remaining" class="money">500.00</dd>`)
	has(t, half, `value="50"`)
	typed := url.Values{"table": {table}, "date": {"2026-11-10"}, "amount": {"1200"}, "method": {w.method}, "account": {w.account}, "submit": {"send"}}
	has(t, w.browser.Send("POST", "/entry", typed).Body.String(), "حُفظت، والعقد متجاوَز.")
}

func TestWeb_R290_ForgotPasswordAndRegisterShareTheAppsPerAddressWindows(t *testing.T) {
	api := testapi.Limited(t, 2)
	api.Send("POST", "/auth/forgot-password", `{"login":"someone"}`)
	browser := api.Browser()
	if second := browser.Send("POST", "/forgot-password", url.Values{"login": {"another"}}); second.Code != http.StatusOK {
		t.Fatalf("the second ask from the address: %d", second.Code)
	}
	third := browser.Send("POST", "/forgot-password", url.Values{"login": {"a third"}})
	if third.Code != http.StatusUnprocessableEntity {
		t.Fatalf("the third ask from the address is refused: %d", third.Code)
	}
	has(t, third.Body.String(), "طلبات كثيرة. حاول بعد قليل.")
	for _, username := range []string{"manager.e", "manager.f"} {
		browser.Send("POST", "/register", registration(username))
	}
	refused := browser.Send("POST", "/register", registration("manager.g"))
	if refused.Code != http.StatusUnprocessableEntity {
		t.Fatalf("the third registration from the address is refused: %d", refused.Code)
	}
	has(t, refused.Body.String(), "محاولات كثيرة. حاول مرة أخرى لاحقاً.")
	if got := api.Count(`SELECT count(*) FROM users WHERE username = 'manager.g'`); got != 0 {
		t.Errorf("a refused registration keeps nothing: %d", got)
	}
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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

// redix-api #164, #111 D1: a signed-in person registers a project they manage, its structure from the default template or one of their own; an
// earlier project is no source.
func TestWeb_R164_UC006_ASignedInPersonRegistersAProjectTheyManage(t *testing.T) {
	w := newWorking(t)
	w.home()
	_, saved := w.Ask("POST", w.path+"/save-as-template", `{"name":"قالب A"}`, w.token)
	template := testapi.Field(saved, "id").(string)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<a id="projects.new" class="menu-link" href="#" hx-get="/tab/registerProject"`)
	form := w.browser.Send("GET", "/tab/registerProject", nil).Body.String()
	has(t, form, `<option id="newProject.structureSource.option.none" value="">`)
	has(t, form, `value="`+template+`">قالب A</option>`)
	lacks(t, form, `value="`+w.id+`"`)
	lacks(t, form, `id="newProject.managerHeading"`)
	lacks(t, form, `id="newProject.password"`)
	typed := url.Values{"name": {"مشروع هـ"}, "startDate": {"2026-11-21"}, "unit": {"B1"}, "structureSource": {template}}
	created := w.browser.Send("POST", "/register", typed).Body.String()
	has(t, created, `<p id="newProject.notice" class="notice" role="status">مشروع هـ · بانتظار الاعتماد</p>`)
	has(t, created, `<div id="web.projects" hx-swap-oob="innerHTML">`)
	has(t, created, "مشروع هـ")
	if got := w.Count(`SELECT count(*) FROM projects WHERE name = 'مشروع هـ' AND status = 2`); got != 1 {
		t.Errorf("the project waits for the admin: %d", got)
	}
	if got := w.Count(`SELECT count(*) FROM project_structure_sources JOIN projects ON projects.id = project_structure_sources.project_id WHERE projects.name = 'مشروع هـ'`); got != 1 {
		t.Errorf("its structure comes from the template chosen: %d", got)
	}
	has(t, w.browser.Send("POST", "/register", url.Values{"name": {" "}, "startDate": {"2026-11-21"}}).Body.String(), "اكتب اسماً من 1 إلى 100 حرف.")
	for _, source := range []string{uuid.NewString(), w.id} {
		has(t, w.browser.Send("POST", "/register", url.Values{"name": {"مشروع و"}, "startDate": {"2026-11-21"}, "structureSource": {source}}).Body.String(),
			"اختر القالب الافتراضي أو أحد قوالبك")
	}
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
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","amount":60,"accountId":"` + w.account +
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	_, category := w.Ask("POST", w.path+"/categories", `{"name":"الإيرادات"}`, w.token)
	code, item := w.Ask("POST", w.path+"/categories/"+testapi.Field(category, "id").(string)+"/items", `{"name":"البيع","type":"sale"}`, w.token)
	if code >= 300 {
		w.t.Fatalf("the revenue item: %d %v", code, item)
	}
	itemID := testapi.Field(item, "id").(string)
	var table string
	if err := w.Database.Read.QueryRow("SELECT id FROM subgroups WHERE item_id = ?", itemID).Scan(&table); err != nil {
		w.t.Fatal(err)
	}
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + itemID + `","tableId":"` + table + `","date":"2026-11-10","amount":` + strconv.Itoa(amount) + `,"accountId":"` +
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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

// partner adds a partner called name, with login as their own login when it is not empty; it is the partner's id.
func (w working) partner(name, login string) string {
	w.t.Helper()
	body := `{"name":"` + name + `"}`
	if login != "" {
		body = `{"name":"` + name + `","userId":"` + login + `"}`
	}
	if code, answer := w.Ask("POST", w.path+"/partners", body, w.token); code >= 300 {
		w.t.Fatalf("the partner: %d %v", code, answer)
	}
	var id string
	if err := w.Database.Read.QueryRow("SELECT id FROM partners WHERE project_id = ? AND name = ?", w.id, name).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// capitalIn records amount the partner partnerID puts into the bank account, described as description, and approves it.
func (w working) capitalIn(partnerID string, amount int, description string) {
	w.t.Helper()
	var item string
	if err := w.Database.Read.QueryRow("SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.type = 6", w.id).Scan(&item); err != nil {
		w.t.Fatal(err)
	}
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + item + `","tableId":"` + partnerID + `","date":"2026-11-10","amount":` + strconv.Itoa(amount) + `,"accountId":"` + w.account +
		`","description":"` + description + `","columnValues":{},"submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.token); code != http.StatusCreated {
		w.t.Fatalf("the movement: %d %v", code, answer)
	}
	if code, answer := w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+id+`"]}`, w.token); code != http.StatusOK {
		w.t.Fatalf("approving the movement: %d %v", code, answer)
	}
}

// UC-016 BR-05, BR-28: Partners lists the capital and each partner's share, unrounded and shown with ten decimals, and balance.
func TestWeb_R169_UC040_PartnersListsTheCapitalAndEachPartnersShare(t *testing.T) {
	w := newWorking(t)
	first, second := w.partner("شريك أ", w.manager.String()), w.partner("شريك ب", "")
	w.capitalIn(first, 750, "دفعة أولى")
	w.capitalIn(second, 250, "")
	w.home()
	list := w.browser.Send("GET", "/tab/partners", nil).Body.String()
	has(t, list, `<dd id="partners.total" class="money">1,000.00 <span id="partners.total.riyal" class="riyal" role="img" aria-label="ر.س">`+"\u20C1"+`</span></dd>`)
	has(t, list, `<span id="partners.name.`+first+`">شريك أ</span>`)
	has(t, list, `<small id="partners.details.`+first+`" class="hint">User A</small>`)
	has(t, list, `<small id="partners.details.`+second+`" class="hint">بدون حساب دخول</small>`)
	has(t, list, `<td id="partners.share.`+first+`">75.0000000000%</td>`)
	has(t, list, `<td id="partners.balance.`+second+`" class="amount">250.00</td>`)
	if strings.Index(list, `partners.row.`+first) > strings.Index(list, `partners.row.`+second) {
		t.Error("the largest balance comes first")
	}
	panel := w.browser.Send("GET", "/details/partner/"+first, nil).Body.String()
	has(t, panel, `<h3 id="partner.title">شريك أ</h3>`)
	has(t, panel, `class="money">750.00 <span id="partner.balance.riyal" class="riyal" role="img" aria-label="ر.س">`+"\u20C1"+`</span></b>`)
	lacks(t, panel, "دفعة أولى")
	lacks(t, panel, `id="partner.movements`)
	has(t, w.browser.Send("GET", "/tab/partners", nil).Body.String(), `hx-get="/details/partner/`+second+`"`)
	if code := w.browser.Send("GET", "/details/partner/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a partner not in the project: %d", code)
	}
	for _, path := range []string{"/tab/partners", "/details/partner/" + first} {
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

func TestWeb_R169_UC016_NewPartnerEditAndDeleteAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	holding := w.partner("شريك أ", "")
	w.capitalIn(holding, 300, "")
	w.home()
	has(t, w.browser.Send("GET", "/tab/partners", nil).Body.String(), `hx-get="/details/partner/new"`)
	form := w.browser.Send("GET", "/details/partner/new", nil).Body.String()
	has(t, form, `<option id="partners.login.option.`+w.manager.String()+`" value="`+w.manager.String()+`">User A</option>`)
	has(t, w.browser.Send("POST", "/partner", url.Values{"name": {" "}}).Body.String(), "أدخل اسماً من 1 إلى 100 حرف.")
	added := w.browser.Send("POST", "/partner", url.Values{"name": {"شريك ج"}, "login": {w.manager.String()}}).Body.String()
	has(t, added, `<h3 id="partner.title">شريك ج</h3>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	has(t, w.browser.Send("POST", "/partner", url.Values{"name": {"شريك د"}, "login": {w.manager.String()}}).Body.String(), "حساب الدخول هذا لشريك آخر في هذا المشروع.")
	newcomer := w.partnerNamed("شريك ج")
	has(t, w.browser.Send("GET", "/details/partner/"+newcomer+"?asking=edit", nil).Body.String(), `value="شريك ج"`)
	has(t, w.browser.Send("POST", "/partner/"+newcomer+"/edit", url.Values{"name": {"شريك ج الجديد"}, "login": {""}}).Body.String(), `<h3 id="partner.title">شريك ج الجديد</h3>`)
	held := w.browser.Send("GET", "/details/partner/"+holding, nil).Body.String()
	has(t, held, `id="partners.delete" class="quiet-button" type="button" disabled`)
	has(t, held, "لا يُحذف الشريك إلا ورأس ماله صفر ولا ينتظر له قيد.")
	has(t, w.browser.Send("GET", "/details/partner/"+newcomer+"?asking=delete", nil).Body.String(), "حذف الشريك؟")
	deleted := w.browser.Send("POST", "/partner/"+newcomer+"/delete", nil).Body.String()
	has(t, deleted, `<h3 id="partner.title">تم حذف الشريك.</h3>`)
	lacks(t, deleted, `id="partners.row.`+newcomer+`"`)
	has(t, w.browser.Send("POST", "/partner/"+holding+"/delete", nil).Body.String(), `<p id="partner.refusal" class="refusal details-say" role="alert">لا يُحذف الشريك`)
	if code := w.browser.Send("POST", "/partner/"+holding+"/archive", nil).Code; code != http.StatusNotFound {
		t.Errorf("an action there is none of: %d", code)
	}
	if code := w.browser.Send("POST", "/partner/"+uuid.NewString()+"/edit", url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
		t.Errorf("a partner not in the project: %d", code)
	}
}

// partnerNamed is the id of the project's partner called name.
func (w working) partnerNamed(name string) string {
	w.t.Helper()
	var id string
	if err := w.Database.Read.QueryRow("SELECT id FROM partners WHERE project_id = ? AND name = ?", w.id, name).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func TestWeb_R169_APartnersChangesAreGatedAsTheAppsRoutesAre(t *testing.T) {
	w := newWorking(t)
	partner := w.partner("شريك أ", "")
	member, _ := w.Person("User B")
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
	browser.Send("POST", "/project/"+w.id, nil)
	if code := browser.Send("GET", "/details/partner/new", nil).Code; code != http.StatusNotFound {
		t.Errorf("New partner without ManageSettings: %d", code)
	}
	if code := browser.Send("POST", "/partner", url.Values{"name": {"x"}}).Code; code != http.StatusForbidden {
		t.Errorf("adding without ManageSettings: %d", code)
	}
	w.home()
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "POST", "/partner", url.Values{"name": {"شريك ب"}})
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("adding with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	for _, action := range []string{"edit", "delete"} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, "POST", "/partner/"+partner+"/"+action, url.Values{"name": {"شريك أ"}})
			if !failed {
				break
			}
			if answered.Code != http.StatusInternalServerError {
				t.Errorf("%s with the database failing at its call %d answers %d", action, n, answered.Code)
			}
		}
	}
	partner = w.partner("شريك ب", "")
	for n := int64(1); ; n++ {
		answered, failed := w.browser.SendFailing(n, "GET", "/details/partner/"+partner+"?asking=edit", nil)
		if !failed {
			break
		}
		if answered.Code != http.StatusInternalServerError {
			t.Errorf("Edit with the database failing at its call %d answers %d", n, answered.Code)
		}
	}
	if code, answer := w.Ask("POST", w.path+"/close", ``, w.token); code >= 300 {
		t.Fatalf("closing: %d %v", code, answer)
	}
	has(t, w.browser.Send("POST", "/partner/"+partner+"/edit", url.Values{"name": {"بعد الإغلاق"}}).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
}

func TestWeb_R169_ThePartnerHistoryTellsEachLineAsTheAppsDoes(t *testing.T) {
	w := newWorking(t)
	first, second := w.partner("شريك أ", ""), w.partner("شريك ب", "")
	w.Ask("PUT", w.path+"/partners/"+first, `{"name":"الشريك الأول"}`, w.token)
	w.Ask("PUT", w.path+"/partners/"+first, `{"name":"الشريك الأول","userId":"`+w.manager.String()+`"}`, w.token)
	w.capitalIn(first, 600, "")
	w.Ask("DELETE", w.path+"/partners/"+second, ``, w.token)
	w.home()
	has(t, w.browser.Send("GET", "/tab/partners", nil).Body.String(), `hx-get="/tab/partnerHistory"`)
	history := w.browser.Send("GET", "/tab/partnerHistory", nil).Body.String()
	for _, line := range []string{
		`class="decision partnerCreated">إضافة الشريك شريك ب</td>`,
		`class="decision partnerChanged">تعديل الشريك الشريك الأول: الاسم كان شريك أ</td>`,
		`class="decision partnerAccount">حساب الشريك الشريك الأول: User A</td>`,
		`class="decision capitalIn">رأس مال 600.00 من الشريك الأول إلى حساب المؤسسة</td>`,
		`class="decision partnerDeleted">حذف الشريك شريك ب</td>`,
		`class="who">اعتمده User A · 16.11.2026 13:00</td>`,
	} {
		has(t, history, line)
	}
	one := w.browser.Send("GET", "/tab/partnerHistory?partner="+first, nil).Body.String()
	has(t, one, "رأس مال 600.00")
	lacks(t, one, "شريك ب")
	has(t, w.browser.Send("GET", "/tab/partnerHistory?partner="+uuid.NewString(), nil).Body.String(), `id="partnerHistory.empty"`)
	for _, path := range []string{"/tab/partnerHistory", "/partner-history?before=999999"} {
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
	steel := w.supplier(`{"name":"مؤسسة الحديد","vatNumber":"300111","mobile":"0500000001","defaultItemId":"` + w.item + `"}`)
	gone := w.supplier(`{"name":"مؤسسة قديمة"}`)
	w.Ask("POST", w.path+"/suppliers/"+gone+"/disable", ``, w.token)
	member, memberToken := w.Person("User B")
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/AddSupplier", ``, w.token)
	_, waiting := w.Ask("POST", w.path+"/suppliers", `{"name":"مورد من الموقع"}`, memberToken)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `id="web.item.suppliers"`)
	list := w.browser.Send("GET", "/tab/suppliers", nil).Body.String()
	has(t, list, `<small id="suppliers.details.`+steel+`" class="hint">300111 · التسليح</small>`)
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
		`<dd id="supplier.defaultItem">التسليح</dd>`, `id="suppliers.edit"`, `id="suppliers.disable"`} {
		has(t, panel, part)
	}
	has(t, w.browser.Send("GET", "/details/supplier/"+gone, nil).Body.String(), `<dd id="supplier.defaultItem">بدون بند افتراضي</dd>`)
	if code := w.browser.Send("GET", "/details/supplier/"+uuid.NewString(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a supplier not in the register: %d", code)
	}
}

// UC-017 FR-06, redix-api #107 D1: a supplier is added, edited, disabled and enabled with its name, VAT number, mobile and default item, as
// the app's dialog, and two suppliers may share a VAT number.
func TestWeb_R170_UC017_NewSupplierEditDisableAndEnableAsTheAppsDialog(t *testing.T) {
	w := newWorking(t)
	w.home()
	form := w.browser.Send("GET", "/details/supplier/new", nil).Body.String()
	has(t, form, `<option id="suppliers.defaultItem.option.`+w.item+`" value="`+w.item+`">التسليح</option>`)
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
	has(t, edited, `<dd id="supplier.defaultItem">التسليح</dd>`)
	has(t, w.browser.Send("POST", "/supplier/"+first+"/edit", url.Values{"name": {"مؤسسة أ"}, "mobile": {"x"}}).Body.String(), `<p id="supplier.refusal" class="refusal" role="alert">اكتب رقم الجوال`)
	disabled := w.browser.Send("POST", "/supplier/"+first+"/disable", nil).Body.String()
	has(t, disabled, `<p id="supplier.details" class="hint details-foot">معطّل · 300222 · التسليح</p>`)
	has(t, disabled, `id="suppliers.enable"`)
	has(t, w.browser.Send("POST", "/supplier/"+first+"/enable", nil).Body.String(), `id="suppliers.disable"`)
	var cash string
	if err := w.Database.Read.QueryRow("SELECT id FROM suppliers WHERE is_general_cash").Scan(&cash); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("POST", "/supplier/"+cash+"/disable", nil).Body.String(), `<p id="supplier.refusal" class="refusal details-say" role="alert">يبقى المورد النقدي العام`)
	w.Ask("POST", w.path+"/items/"+w.item+"/disable", ``, w.token)
	kept := w.browser.Send("GET", "/details/supplier/"+first+"?asking=edit", nil).Body.String()
	has(t, kept, `<option id="suppliers.defaultItem.option.`+w.item+`" value="`+w.item+`" selected>التسليح</option>`)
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	w.Ask("PUT", w.path+"/items/"+w.item+"/type", `{"type":"both"}`, w.token)
	if code, answer := w.Ask("POST", w.path+"/contracts", `{"supplierId":"`+contractor+`","itemId":"`+w.item+`",`+terms+`}`, w.token); code >= 300 {
		w.t.Fatalf("the contract: %d %v", code, answer)
	}
	var id string
	if err := w.Database.Read.QueryRow("SELECT id FROM contracts WHERE supplier_id = ?", contractor).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return id
}

// paid records a payment of amount to contractor inside contract, approved or only sent; it is the entry's id.
func (w working) paid(contract, contractor string, amount int, approve bool) string {
	w.t.Helper()
	id := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + contract + `","date":"2026-11-10","amount":` + strconv.Itoa(amount) + `,"accountId":"` +
		w.account + `","paymentMethodId":"` + w.method + `","supplierId":"` + contractor + `","description":"","columnValues":{},"submit":true}`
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
	w.paid(running, builder, 1200, true)
	w.paid(running, builder, 300, false)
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
	w.paid(steady, third, 1000, true)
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
	w.Ask("PUT", w.path+"/items/"+w.item+"/type", `{"type":"both"}`, w.token)
	w.home()
	form := w.browser.Send("GET", "/details/contract/new", nil).Body.String()
	has(t, form, `<option id="contracts.item.option.`+w.item+`" value="`+w.item+`">التسليح</option>`)
	has(t, form, `name="notes" rows="3" maxlength="1000"`)
	has(t, form, `id="contracts.contractor.option.`+builder+`"`)
	lacks(t, w.browser.Send("GET", "/details/contract/new?contractorText=لا+أحد&value=", nil).Body.String(), `id="contracts.contractor.option.`+builder+`"`)
	for _, typed := range []string{"12a", "0"} {
		has(t, w.browser.Send("POST", "/contract", url.Values{"contractor": {builder}, "item": {w.item}, "value": {typed}}).Body.String(), "أدخل قيمة عقد أكبر من صفر")
	}
	has(t, w.browser.Send("POST", "/contract", url.Values{"contractor": {builder}, "item": {w.item}, "value": {"100"}, "quantity": {"x"}}).Body.String(),
		"أدخل الكمية بالأرقام")
	has(t, w.browser.Send("POST", "/contract", url.Values{"item": {w.item}, "value": {"100"}}).Body.String(), "اختر مقاولاً من الموردين.")
	added := w.browser.Send("POST", "/contract", url.Values{"contractor": {builder}, "item": {w.item}, "value": {"5,000"}, "unitPrice": {"50"}, "quantity": {"100"}}).Body.String()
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
	w.paid(contract, builder, 100, false)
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
	browser.Send("POST", "/project/"+w.id, nil)
	has(t, browser.Send("GET", "/tab/contracts", nil).Body.String(), `<button id="contracts.add" class="primary small" type="button" disabled`)
	lacks(t, browser.Send("GET", "/details/contract/"+contract, nil).Body.String(), `id="contracts.edit"`)
	if code := browser.Send("GET", "/details/contract/new", nil).Code; code != http.StatusNotFound {
		t.Errorf("New contract without ManageSettings: %d", code)
	}
	if code := browser.Send("POST", "/contract", url.Values{"value": {"1"}}).Code; code != http.StatusForbidden {
		t.Errorf("adding without ManageSettings: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"POST", "/contract"}, {"POST", "/contract/" + contract + "/edit"}, {"POST", "/contract/" + contract + "/disable"},
		{"GET", "/details/contract/" + contract}, {"GET", "/details/contract/" + contract + "?asking=edit"}, {"GET", "/details/contract/new"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"contractor": {builder}, "item": {w.item}, "value": {"200"}})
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/SeeReports", ``, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
func TestWeb_R171_UC050_EachSidesItemReportsAndAnItemsOrAContractsReport(t *testing.T) {
	w := newWorking(t)
	w.funded(5000)
	purchase := uuid.NewString()
	if code, answer := w.Ask("POST", w.path+"/entries", `{"id":"`+purchase+`","itemId":"`+w.item+`","tableId":"`+w.table+`","date":"2026-11-10","amount":300,"accountId":"`+
		w.account+`","paymentMethodId":"`+w.method+`","description":"حديد 16 مم","columnValues":{},"submit":true}`, w.token); code != http.StatusCreated {
		t.Fatalf("the purchase: %d %v", code, answer)
	}
	w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+purchase+`"]}`, w.token)
	builder := w.supplier(`{"name":"مقاول أ"}`)
	contract := w.contract(builder, `"value":1000,"isOpenValue":false`)
	w.paid(contract, builder, 1200, true)
	w.home()
	expenses := w.browser.Send("GET", "/tab/expenses", nil).Body.String()
	has(t, expenses, `<b id="itemReports.total" class="big">1,500.00 <span id="itemReports.total.riyal" class="riyal" role="img" aria-label="ر.س">`+"\u20C1"+`</span></b>`)
	has(t, expenses, `>الحديد</span>`)
	has(t, expenses, `<span id="itemReports.item.`+w.item+`.count" class="hint count">الجداول: 1 · القيود: 2</span>`)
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
	if counted["entryCount"] != 2.0 || counted["tableCount"] != 1.0 {
		t.Errorf("findings row 328: the summary's item counts %v entries in %v tables, want 2 in 1", counted["entryCount"], counted["tableCount"])
	}
	has(t, expenses, `.share.percent">100%</span>`)
	has(t, expenses, `class="fold-group">`)
	has(t, expenses, `hx-get="/tab/itemReport?item=`+w.item+`"`)
	lacks(t, w.browser.Send("GET", "/tab/expenses?text=لا+شيء", nil).Body.String(), `>الحديد</span>`)
	has(t, w.browser.Send("GET", "/tab/expenses?text=التسليح", nil).Body.String(), `class="fold-group" data-open`)
	has(t, w.browser.Send("GET", "/tab/revenue", nil).Body.String(), `>البيع <span id="itemReports.item.`)
	report := w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil).Body.String()
	for _, part := range []string{`<h2 id="itemReport.title">التسليح</h2>`, `<b id="itemReport.total" class="big">1,500.00 <span id="itemReport.total.riyal" class="riyal" role="img" aria-label="ر.س">` + "\u20C1" + `</span></b>`, `القيود: 2`, `>عام</td>`,
		`hx-get="/tab/itemReport?item=` + w.item + `&amp;table=` + w.table + `"`, `<a id="itemReport.path.side" href="#" hx-get="/tab/expenses"`,
		`<td id="itemReport.contractor.` + contract + `">مقاول أ</td>`, `class="num refusal">(200.00)</td>`, `hx-get="/tab/itemReport?contract=` + contract + `"`} {
		has(t, report, part)
	}
	lacks(t, report, `حديد 16 مم`)
	table := w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+w.table, nil).Body.String()
	for _, part := range []string{`<h2 id="itemReport.title">عام</h2>`, `<span id="itemReport.path.here">عام</span>`, `حديد 16 مم`, `>300.00</td>`,
		`hx-get="/details/entry/` + purchase + `"`, `.foot.total" class="num">300.00</td>`} {
		has(t, table, part)
	}
	lacks(t, table, `مقاول أ`)
	has(t, w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+w.table+"&text=16", nil).Body.String(), `حديد 16 مم`)
	lacks(t, w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+w.table+"&text=لا+شيء", nil).Body.String(), `حديد 16 مم`)
	found := w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&text=16", nil).Body.String()
	has(t, found, `itemReport.table.`+w.table)
	lacks(t, found, `itemReport.contractCard.`+contract)
	byContract := w.browser.Send("GET", "/tab/itemReport?contract="+contract, nil).Body.String()
	for _, part := range []string{`<h2 id="itemReport.title">مقاول أ</h2>`, `قيمة العقد: 1,000.00 · المدفوع: 1,200.00 · المتبقي: (200.00)`, `مدفوع أكثر من العقد`,
		`id="itemReport.payments.` + contract + `.foot.total" class="num">1,200.00</td>`} {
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

// #181: the capital item's report goes back to Revenue; an open-value contract says its value is open and has no remaining.
func TestWeb_R181_ARevenueItemGoesBackToRevenueAndAnOpenContractHasNoRemaining(t *testing.T) {
	w := newWorking(t)
	w.partner("الشريك A", "")
	builder := w.supplier(`{"name":"مقاول أ"}`)
	w.paid(w.contract(builder, `"value":0,"isOpenValue":true`), builder, 100, true)
	var capital string
	if err := w.Database.Read.QueryRow("SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.type = 6", w.id).Scan(&capital); err != nil {
		t.Fatal(err)
	}
	w.home()
	partners := w.browser.Send("GET", "/tab/itemReport?item="+capital, nil).Body.String()
	has(t, partners, `<a id="itemReport.path.side" href="#" hx-get="/tab/revenue"`)
	report := w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil).Body.String()
	has(t, report, `.value" class="num">قيمة مفتوحة</td>`)
	has(t, report, `.remaining" class="num">—</td>`)
}

func TestWeb_R171_UC050_AReportRowSaysItsValuesByColumnAndANamedTableByName(t *testing.T) {
	w := newWorking(t)
	w.funded(5000)
	w.Ask("POST", w.path+"/items/"+w.item+"/columns", `{"name":"المقاس","dataType":"text","isRequired":false,"showInReports":true,"choices":[]}`, w.token)
	w.Ask("POST", w.path+"/items/"+w.item+"/columns", `{"name":"الخصم","dataType":"amount","isRequired":false,"showInReports":true,"choices":[]}`, w.token)
	w.Ask("POST", w.path+"/items/"+w.item+"/subgroups", `{"name":"الدور الأول"}`, w.token)
	var size, discount, floor string
	for query, into := range map[string]*string{
		"SELECT key FROM item_columns WHERE item_id = '" + w.item + "' AND name = 'المقاس'":  &size,
		"SELECT key FROM item_columns WHERE item_id = '" + w.item + "' AND name = 'الخصم'":   &discount,
		"SELECT id FROM subgroups WHERE item_id = '" + w.item + "' AND name = 'الدور الأول'": &floor,
	} {
		if err := w.Database.Read.QueryRow(query).Scan(into); err != nil {
			t.Fatal(query, err)
		}
	}
	purchase := uuid.NewString()
	if code, answer := w.Ask("POST", w.path+"/entries", `{"id":"`+purchase+`","itemId":"`+w.item+`","tableId":"`+floor+`","date":"2026-11-10","amount":400,"accountId":"`+
		w.account+`","paymentMethodId":"`+w.method+`","description":"","columnValues":{"`+size+`":"16 مم","`+discount+`":"1250"},"submit":true}`, w.token); code != http.StatusCreated {
		t.Fatalf("the purchase: %d %v", code, answer)
	}
	w.Ask("POST", w.path+"/entries/approve", `{"entryIds":["`+purchase+`"]}`, w.token)
	w.home()
	has(t, w.browser.Send("GET", "/tab/itemReport?item="+w.item, nil).Body.String(), `>الدور الأول</td>`)
	table := w.browser.Send("GET", "/tab/itemReport?item="+w.item+"&table="+floor, nil).Body.String()
	for _, part := range []string{`<h2 id="itemReport.title">الدور الأول</h2>`, `">2026-11-10</td>`, `">حساب المؤسسة</td>`, `">شبكة</td>`,
		`<td id="itemReport.row.` + purchase + `.` + size + `">16 مم</td>`, `<td id="itemReport.row.` + purchase + `.` + discount + `">1,250.00</td>`, `>المقاس</th>`} {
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
	partner := w.partner("شريك أ", "")
	w.capitalIn(partner, 500, "")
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
		`<dt id="periodicReport.line.partners.0.label" class="line">شريك أ · 100.0000000000%</dt>`,
		`<dd id="periodicReport.line.partners.total" class="money strong">500.00</dd>`,
	} {
		has(t, report, part)
	}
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/SeeReports", ``, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/tables", `{"seen":false,"tableIds":["`+w.table+`"]}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	w.Ask("POST", w.path+"/users/"+member.String()+"/permissions/SeeReports", ``, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","amount":60,"accountId":"` + w.account +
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
	w.Ask("POST", w.path+"/users/existing", `{"username":"`+member.String()+`"}`, w.token)
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {member.String()}, "password": {password}})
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
	has(t, mine, `تسجيل الدخول`)
	has(t, mine, `id="myHistory.kindChoice"`)
	lacks(t, mine, `id="myHistory.personChoice"`)
	has(t, w.browser.Send("GET", "/tab/myHistory?area=password", nil).Body.String(), `<p id="myHistory.empty" class="empty">`)
	stranger, _ := signedIn(t, w.API, "User C")
	has(t, stranger.Send("GET", "/tab/myHistory", nil).Body.String(), `تسجيل الدخول`)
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

// member adds the person called name to the working project as the app's Add an existing user does, with roleName; it is their id.
func (w working) member(name, roleName string) uuid.UUID {
	w.t.Helper()
	person, _ := w.Person(name)
	if code, answer := w.Ask("POST", w.path+"/users/existing", `{"username":"`+person.String()+`"}`, w.token); code >= 300 {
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
	has(t, list, `<small id="users.details.`+builder.String()+`" class="hint">`+builder.String()+` · مهندس الموقع</small>`)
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

func TestWeb_R173_UC007_EditResetDisableEnableAndAddExistingAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	newcomer, _ := w.Person("User D")
	w.home()
	has(t, w.browser.Send("GET", "/details/user/existing", nil).Body.String(), `id="users.existingUsername"`)
	has(t, w.browser.Send("POST", "/user", url.Values{"username": {"nobody-here"}}).Body.String(), "لا يوجد مستخدم بهذا الاسم.")
	added := w.browser.Send("POST", "/user", url.Values{"username": {newcomer.String()}}).Body.String()
	has(t, added, `<h3 id="user.title">User D</h3>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	has(t, w.browser.Send("GET", "/details/user/"+builder.String()+"?asking=edit", nil).Body.String(), `<input id="users.editName" name="name" required maxlength="100" value="User B" autofocus>`)
	has(t, w.browser.Send("POST", "/user/"+builder.String()+"/edit", url.Values{"name": {"User B"}, "mobile": {"abc"}}).Body.String(),
		`<p id="user.refusal" class="refusal" role="alert">اكتب رقم الجوال`)
	edited := w.browser.Send("POST", "/user/"+builder.String()+"/edit", url.Values{"name": {"المهندس ب"}, "mobile": {""}, "email": {"b@example.com"}, "roleName": {"مشرف"}}).Body.String()
	has(t, edited, `<h3 id="user.title">المهندس ب</h3>`)
	has(t, edited, `<dd id="user.roleName">مشرف</dd>`)
	has(t, w.browser.Send("POST", "/user/"+builder.String()+"/edit", url.Values{"name": {"المهندس ب"}, "email": {"b@example.com"}, "roleName": {strings.Repeat("م", 51)}}).Body.String(),
		"المسمى الوظيفي 50 حرفاً على الأكثر.")
	has(t, w.browser.Send("GET", "/details/user/"+builder.String()+"?asking=reset", nil).Body.String(), `id="users.resetPasswordField"`)
	has(t, w.browser.Send("POST", "/user/"+builder.String()+"/reset", url.Values{"password": {"short"}}).Body.String(), "استخدم 8 أحرف على الأقل")
	has(t, w.browser.Send("POST", "/user/"+builder.String()+"/reset", url.Values{"password": {"Temporary-77"}}).Body.String(), `<h3 id="user.title">المهندس ب</h3>`)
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
	browser.Send("POST", "/sign-in", url.Values{"username": {builder.String()}, "password": {password}})
	browser.Send("POST", "/project/"+w.id, nil)
	lacks(t, browser.Send("GET", "/", nil).Body.String(), `id="web.item.users"`)
	if code := browser.Send("GET", "/details/user/"+builder.String(), nil).Code; code != http.StatusNotFound {
		t.Errorf("a person's panel without ManageUsers: %d", code)
	}
	if code := browser.Send("POST", "/user", url.Values{"username": {"x"}}).Code; code != http.StatusForbidden {
		t.Errorf("adding without ManageUsers: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/users"}, {"GET", "/details/user/" + builder.String()}, {"POST", "/user/" + builder.String() + "/edit"},
		{"POST", "/user/" + builder.String() + "/disable"}, {"POST", "/user"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"name": {"User B2"}, "username": {builder.String()}})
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
	partner := w.partner("الشريك A", "")
	w.home()
	has(t, w.browser.Send("GET", "/tab/users", nil).Body.String(), `hx-get="/tab/newUser"`)
	form := w.browser.Send("GET", "/tab/newUser", nil).Body.String()
	has(t, form, `<h2 id="newUser.title">مستخدم جديد</h2>`)
	has(t, form, `id="newUser.name.hint"`)
	has(t, form, `id="newUser.password.hint"`)
	has(t, form, `<input id="newUser.readProject.input" type="checkbox" checked disabled name="permission" value="ReadProject">`)
	lacks(t, form, `seeChosenCapital`)
	lacks(t, form, `seeAllCapital`)
	has(t, form, `<p id="newUser.permissions.reportsGroup" class="section-title">`)
	has(t, form, `<input id="tables.table.`+partner+`.input" type="checkbox" checked data-table name="seen" value="`+partner+`">`)
	has(t, form, `<input id="tables.table.`+w.table+`.input" type="checkbox" checked data-table name="seen" value="`+w.table+`">`)
	has(t, form, `<input id="tables.item.`+w.item+`.input" type="checkbox" checked data-item>`)
	lacks(t, form, `value="ApproveProjects"`)
}

func TestWeb_R173_UC008_NewUserAddsThePersonWithWhatIsTicked(t *testing.T) {
	w := newWorking(t)
	partner := w.partner("الشريك A", "")
	w.home()
	typed := func(username string, permissions ...string) url.Values {
		return url.Values{"name": {"User E"}, "username": {username}, "mobile": {""}, "email": {username + "@example.com"}, "password": {"Temporary-77"},
			"roleName": {"محاسب"}, "permission": permissions, "seen": {}}
	}
	refused := w.browser.Send("POST", "/users/new", typed("user.e", "ApproveProjects")).Body.String()
	has(t, refused, `<p id="newUser.message" class="refusal" role="alert">لا تُمنح هذه الصلاحية داخل مشروع.</p>`)
	has(t, refused, `<input id="newUser.username" name="username" required maxlength="50" autocomplete="off" value="user.e">`)
	has(t, refused, `<input id="newUser.password" name="password" type="password" autocomplete="new-password" required minlength="8" pattern="(?=.*\p{L})(?=.*\p{Nd}).*">`)
	adding := typed("user.e", "RecordEntries", "SeeChosenCapital")
	adding.Set("mobile", "٠٥٠٠٠٠٠٠٠٠")
	added := w.browser.Send("POST", "/users/new", adding).Body.String()
	has(t, added, `<h3 id="user.title">User E</h3>`)
	has(t, added, `<dd id="user.roleName">محاسب</dd>`)
	has(t, added, `<input id="newUser.name" name="name" required maxlength="100" value="" autofocus>`)
	read := w.Database.Read
	var person string
	var mobile string
	if err := read.QueryRow("SELECT id, mobile FROM users WHERE username = 'user.e'").Scan(&person, &mobile); err != nil {
		t.Fatal(err)
	}
	if mobile != "0500000000" {
		t.Errorf("redix-api #107 R6: a mobile typed in Arabic digits is kept in Western ones, as the app sends it: %q", mobile)
	}
	var permissions, unseenPartner, unseen int
	for query, into := range map[string]*int{
		"SELECT count(*) FROM project_permissions WHERE user_id = ?":                                &permissions,
		"SELECT count(*) FROM unseen_partners WHERE user_id = ? AND partner_id = '" + partner + "'": &unseenPartner,
		"SELECT count(*) FROM unseen_groups WHERE user_id = ? AND subgroup_id = '" + w.table + "'":  &unseen,
	} {
		if err := read.QueryRow(query, person).Scan(into); err != nil {
			t.Fatal(query, err)
		}
	}
	if permissions != 2 || unseenPartner != 1 || unseen != 1 {
		t.Errorf("the new person holds %d permissions, want 2, a retired one dropped; %d unseen partner, %d unseen table", permissions, unseenPartner, unseen)
	}
	seen := typed("user.f", "RecordEntries")
	seen.Set("seen", w.table)
	w.browser.Send("POST", "/users/new", seen)
	if err := read.QueryRow("SELECT count(*) FROM unseen_groups JOIN users ON users.id = unseen_groups.user_id WHERE users.username = 'user.f' AND subgroup_id = ?", w.table).Scan(&unseen); err != nil || unseen != 0 {
		t.Errorf("a table left ticked is seen: %d unseen, %v", unseen, err)
	}
	has(t, w.browser.Send("POST", "/users/new", typed("user.e", "RecordEntries")).Body.String(), "اسم المستخدم هذا مستخدم. اختر غيره.")
}

func TestWeb_R173_NewUserIsForWhoeverManagesTheUsers(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.Browser()
	browser.Send("POST", "/sign-in", url.Values{"username": {builder.String()}, "password": {password}})
	browser.Send("POST", "/project/"+w.id, nil)
	if code := browser.Send("POST", "/users/new", url.Values{"username": {"x"}}).Code; code != http.StatusForbidden {
		t.Errorf("New user without ManageUsers: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/newUser"}, {"POST", "/users/new"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"name": {"User G"}, "username": {"user.g"}, "email": {"g@example.com"},
				"password": {"Temporary-77"}})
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
	partner := w.partner("الشريك A", "")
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
	has(t, page, `hx-post="/user/`+builder.String()+`/tables?table=`+partner+`"`)
	has(t, page, `hx-post="/user/`+builder.String()+`/tables?table=`+w.table+`"`)
	has(t, page, tick("tables.table."+w.table, true))
	lacks(t, page, `value="ApproveProjects"`)
	lacks(t, w.browser.Send("GET", "/tab/userPermissions?user="+uuid.NewString(), nil).Body.String(), `id="userPermissions.name"`)
}

func TestWeb_R173_UC008_EachTickIsKeptAtOnceAsTheAppsScreenKeepsIt(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	partner := w.partner("الشريك A", "")
	w.Ask("POST", w.path+"/items/"+w.item+"/subgroups", `{"name":"الدور الأول"}`, w.token)
	var floor string
	if err := w.Database.Read.QueryRow("SELECT id FROM subgroups WHERE item_id = ? AND name = 'الدور الأول'", w.item).Scan(&floor); err != nil {
		t.Fatal(err)
	}
	w.home()
	person := "/user/" + builder.String()
	held := url.Values{"held": {"on"}}
	given := w.browser.Send("POST", person+"/permission/RecordEntries", held).Body.String()
	has(t, given, tick("userPermissions.recordEntries", true))
	has(t, given, `<p id="user.permissionsLine" class="hint details-foot">الصلاحيات: 2</p>`)
	has(t, w.browser.Send("POST", person+"/tables?table="+partner, nil).Body.String(), tick("tables.table."+partner, false))
	has(t, w.browser.Send("POST", person+"/tables?table="+partner, held).Body.String(), tick("tables.table."+partner, true))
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
	browser.Send("POST", "/sign-in", url.Values{"username": {builder.String()}, "password": {password}})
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
	browser.Send("POST", "/sign-in", url.Values{"username": {person.String()}, "password": {password}})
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
	partner := w.partner("الشريك A", "")
	w.browser.Send("POST", "/user/"+builder.String()+"/tables?table="+w.table, nil)
	seeing := w.memberBrowser(builder).Send("GET", "/tab/myPermissions", nil).Body.String()
	has(t, seeing, `<p id="tables.heading.hint" class="hint">التقرير الدوري لمن يرى كل الجداول</p>`)
	has(t, seeing, `<input id="tables.table.`+partner+`.input" type="checkbox" checked disabled>`)
}

func TestWeb_R173_R112_AskingNeedsAProjectAndAnswersAFailingDatabase(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	outside := w.Browser()
	outside.Send("POST", "/sign-in", url.Values{"username": {builder.String()}, "password": {password}})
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

// redix-api #107 D4, R5, R8: Users' forms check what HTML can before sending, their numbers the API's own: a person's name, username, mobile,
// email and role name, a new password's policy at the instance's shortest, and a request's reason.
func TestWeb_R107_UsersHoldTheBrowserToTheAPIsLimits(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	if code, answer := w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder, false)); code != http.StatusCreated {
		t.Fatalf("asking: %d %v", code, answer)
	}
	var asked string
	if err := w.Database.Read.QueryRow("SELECT id FROM permission_requests WHERE user_id = ?", builder).Scan(&asked); err != nil {
		t.Fatal(err)
	}
	w.home()
	newUser := w.browser.Send("GET", "/tab/newUser", nil).Body.String()
	has(t, newUser, `name="name" required maxlength="100"`)
	has(t, newUser, `name="username" required maxlength="50"`)
	has(t, newUser, `name="roleName" maxlength="50"`)
	has(t, newUser, `type="tel" maxlength="20" pattern="[+]?[0-9٠-٩]*"`)
	has(t, newUser, `type="email" required maxlength="254"`)
	has(t, newUser, `required minlength="8" pattern="(?=.*\p{L})(?=.*\p{Nd}).*"`)
	edit := w.browser.Send("GET", "/details/user/"+builder.String()+"?asking=edit", nil).Body.String()
	has(t, edit, `type="email" required maxlength="254"`)
	has(t, edit, `name="roleName" maxlength="50"`)
	has(t, w.browser.Send("GET", "/details/user/"+builder.String()+"?asking=reset", nil).Body.String(), `required minlength="8"`)
	has(t, w.browser.Send("GET", "/details/user/existing", nil).Body.String(), `name="username" required maxlength="50"`)
	has(t, w.memberBrowser(builder).Send("GET", "/details/permission-request?permission=ManageUsers", nil).Body.String(), `required maxlength="500"`)
	has(t, w.browser.Send("GET", "/details/permission-request/"+asked+"/reject", nil).Body.String(), `required maxlength="500"`)
}

func TestWeb_R173_R112_PermissionRequestsApproveAndRejectAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	ask := func() string {
		w.t.Helper()
		if code, answer := w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder, false)); code != http.StatusCreated {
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
	w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder, false))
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
	var category string
	if err := w.Database.Read.QueryRow("SELECT category_id FROM items WHERE id = ?", w.item).Scan(&category); err != nil {
		t.Fatal(err)
	}
	w.home()
	list := w.browser.Send("GET", "/tab/categories", nil).Body.String()
	has(t, list, `<h2 id="categories.title">التصنيفات والبنود</h2>`)
	has(t, list, `<button id="categories.add" class="primary small" type="button" hx-get="/details/structure/category/new" hx-target="[id='web.details']">`)
	has(t, list, `<p id="categories.hint" class="hint wide">اسحب لتغيير الترتيب، وهو ترتيب التقرير الدوري.</p>`)
	has(t, list, `<tbody id="categories.card.`+category+`" data-id="`+category+`" data-reorder="/structure/category/`+category+`/reorder" draggable="true">`)
	has(t, list, `<strong id="categories.name.`+category+`">الحديد</strong>`)
	has(t, list, `<small id="categories.details.`+category+`" class="hint">البنود: 1</small>`)
	has(t, list, `<span id="categories.itemName.`+w.item+`">التسليح</span>`)
	has(t, list, `<small id="categories.itemDetails.`+w.item+`" class="hint">مشتريات</small>`)
	has(t, list, `data-reorder="/structure/reorder"`)
	found := w.browser.Send("GET", "/tab/categories?text=التسليح", nil).Body.String()
	has(t, found, `id="categories.card.`+category+`"`)
	if strings.Count(found, `<tbody id="categories.card.`) != 1 {
		t.Errorf("the search keeps the category whose item it finds: %d", strings.Count(found, `<tbody id="categories.card.`))
	}
	has(t, w.browser.Send("GET", "/tab/categories?text=nothing-here", nil).Body.String(), `<p id="categories.empty" class="empty">`)
}

func TestWeb_R174_UC012_CategoriesAndItemsChangeAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	w.partner("الشريك A", "")
	w.home()
	has(t, w.browser.Send("GET", "/details/structure/category/new", nil).Body.String(), `<form id="category.form" class="details-form" hx-post="/structure/category/new/add"`)
	has(t, w.browser.Send("POST", "/structure/category/new/add", url.Values{"name": {" "}}).Body.String(), `<p id="category.refusal" class="refusal" role="alert">أدخل اسماً من 1 إلى 100 حرف.</p>`)
	added := w.browser.Send("POST", "/structure/category/new/add", url.Values{"name": {"الخرسانة"}}).Body.String()
	has(t, added, `<h3 id="category.title">الخرسانة</h3>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	var category string
	if err := w.Database.Read.QueryRow("SELECT id FROM categories WHERE name = 'الخرسانة'").Scan(&category); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("GET", "/details/structure/category/"+category+"?asking=rename", nil).Body.String(), `<input id="category.name" name="name" required maxlength="100" value="الخرسانة" autofocus>`)
	has(t, w.browser.Send("POST", "/structure/category/"+category+"/rename", url.Values{"name": {"الخرسانة المسلحة"}}).Body.String(), `<h3 id="category.title">الخرسانة المسلحة</h3>`)
	disabled := w.browser.Send("POST", "/structure/category/"+category+"/disable", nil).Body.String()
	has(t, disabled, `<dd id="category.items">معطّل</dd>`)
	has(t, disabled, `id="categories.enable.`+category+`"`)
	has(t, w.browser.Send("POST", "/structure/category/"+category+"/enable", nil).Body.String(), `id="categories.disable.`+category+`"`)
	asking := w.browser.Send("GET", "/details/structure/category/"+category+"?asking=item", nil).Body.String()
	has(t, asking, `<input id="categories.itemType.both.input" type="radio" name="type" value="both" data-side="expenses" checked>`)
	has(t, asking, `<input id="categories.side.false.input" type="radio" name="side" value="expenses" checked>`)
	item := w.browser.Send("POST", "/structure/category/"+category+"/item", url.Values{"name": {"الصب"}, "type": {"purchases"}}).Body.String()
	has(t, item, `<h3 id="item.title">الصب</h3>`)
	has(t, item, `<dd id="item.type">مشتريات</dd>`)
	has(t, item, `<dd id="item.category">الخرسانة المسلحة</dd>`)
	var poured string
	if err := w.Database.Read.QueryRow("SELECT id FROM items WHERE name = 'الصب'").Scan(&poured); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("POST", "/structure/category/"+category+"/item", url.Values{"name": {"رأس مال ثانٍ"}, "type": {"capital"}}).Body.String(),
		`<p id="item.refusal" class="refusal" role="alert">لهذا المشروع بند رأس المال بالفعل.</p>`)
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/rename", url.Values{"name": {"صب الخرسانة"}}).Body.String(), `<h3 id="item.title">صب الخرسانة</h3>`)
	has(t, w.browser.Send("GET", "/details/structure/item/"+poured+"?asking=type", nil).Body.String(), `<input id="categories.itemType.purchases.input" type="radio" name="type" value="purchases" data-side="expenses" checked>`)
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/type", url.Values{"type": {"contractorPayments"}}).Body.String(), `<dd id="item.type">دفعات مقاولين</dd>`)
	w.sent(100)
	has(t, w.browser.Send("POST", "/structure/item/"+w.item+"/type", url.Values{"type": {"sale"}}).Body.String(), "هذا البند عليه قيود، فلا يتغير نوعه.")
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/percentages", url.Values{"held": {"on"}}).Body.String(),
		`<input id="categories.tablePercentages.input" type="checkbox" name="held" value="on" checked`)
	if on := w.Count(`SELECT count(*) FROM items WHERE id = '` + poured + `' AND shows_table_percentages = 1`); on != 1 {
		t.Errorf("the table percentages are kept: %d", on)
	}
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/disable", nil).Body.String(), `<dd id="item.type">معطّل</dd>`)
	has(t, w.browser.Send("POST", "/structure/item/"+poured+"/enable", nil).Body.String(), `id="categories.disableItem"`)
	for _, path := range []string{"/structure/item/" + poured + "/archive", "/structure/item/" + uuid.NewString() + "/rename", "/structure/category/" + uuid.NewString() + "/rename",
		"/structure/unit/" + poured + "/rename", "/structure/category/new/rename"} {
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

// UC-012 AC-39.1, D1: a category or an item moves among its own and the order is kept, the order the periodic report reads; an order that is
// not exactly the list's is refused.
func TestWeb_R174_D1_ARowMovesAmongItsOwnAndTheOrderIsKept(t *testing.T) {
	w := newWorking(t)
	var category string
	if err := w.Database.Read.QueryRow("SELECT category_id FROM items WHERE id = ?", w.item).Scan(&category); err != nil {
		t.Fatal(err)
	}
	w.Ask("POST", w.path+"/categories/"+category+"/items", `{"name":"الربط","type":"purchases"}`, w.token)
	w.home()
	items := w.idsIn("SELECT id FROM items WHERE category_id = ? ORDER BY sort_order", category)
	slices.Reverse(items)
	moved := w.browser.Send("POST", "/structure/category/"+category+"/reorder", url.Values{"ids": {strings.Join(items, ",")}}).Body.String()
	if strings.Index(moved, `id="categories.item.`+items[0]+`"`) > strings.Index(moved, `id="categories.item.`+items[1]+`"`) {
		t.Error("the items show in the order kept")
	}
	if again := w.idsIn("SELECT id FROM items WHERE category_id = ? ORDER BY sort_order", category); !slices.Equal(again, items) {
		t.Errorf("the items' order is kept: %v", again)
	}
	categories := w.idsIn("SELECT id FROM categories WHERE project_id = ? ORDER BY sort_order", w.id)
	slices.Reverse(categories)
	w.browser.Send("POST", "/structure/reorder", url.Values{"ids": {strings.Join(categories, ",")}})
	if again := w.idsIn("SELECT id FROM categories WHERE project_id = ? ORDER BY sort_order", w.id); !slices.Equal(again, categories) {
		t.Errorf("the categories' order is kept: %v", again)
	}
	has(t, w.browser.Send("POST", "/structure/reorder", url.Values{"ids": {categories[0]}}).Body.String(),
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
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/categories"}, {"GET", "/details/structure/item/" + w.item}, {"POST", "/structure/item/" + w.item + "/rename"},
		{"POST", "/structure/category/new/add"}, {"POST", "/structure/reorder"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"name": {"البند"}, "ids": {w.item}})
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
	finished := w.browser.Send("GET", "/tab/categories", nil).Body.String()
	has(t, finished, `hx-target="[id='web.details']" disabled>`)
	lacks(t, finished, `id="categories.hint"`)
	lacks(t, finished, `draggable="true"`)
	lacks(t, w.browser.Send("GET", "/details/structure/item/"+w.item, nil).Body.String(), `id="categories.renameItem"`)
	has(t, w.browser.Send("POST", "/structure/item/"+w.item+"/rename", url.Values{"name": {"x"}}).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
	has(t, w.browser.Send("POST", "/structure/reorder", nil).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
}

func TestWeb_R174_UC013_ColumnsListAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/details/structure/item/"+w.item, nil).Body.String(), `hx-get="/tab/itemColumns?item=`+w.item+`"`)
	own := w.browser.Send("GET", "/tab/itemColumns?item="+w.item, nil).Body.String()
	has(t, own, `<h2 id="columns.title">الأعمدة · التسليح</h2>`)
	has(t, own, `<p id="columns.itemDetails" class="hint wide">الحديد · مشتريات</p>`)
	has(t, own, `<button id="columns.thisItem" type="button" aria-pressed="true"`)
	has(t, own, `data-reorder="/columns/`+w.item+`/item/reorder"`)
	core := w.idsIn("SELECT id FROM item_columns WHERE item_id = ? AND is_core = 1 ORDER BY sort_order", w.item)
	if len(core) == 0 {
		t.Fatal("a purchases item has core columns")
	}
	has(t, own, `<span id="columns.core.`+core[0]+`" class="chip"`)
	template := w.browser.Send("GET", "/tab/itemColumns?item="+w.item+"&scope=template", nil).Body.String()
	has(t, template, `<button id="columns.template" type="button" aria-pressed="true"`)
	has(t, template, `data-reorder="/columns/`+w.item+`/template/reorder"`)
	var sale string
	if err := w.Database.Read.QueryRow("SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.type = 3 LIMIT 1", w.id).Scan(&sale); err != nil {
		t.Fatal(err)
	}
	revenue := w.browser.Send("GET", "/tab/itemColumns?item="+sale, nil).Body.String()
	has(t, revenue, `hx-target="[id='web.details']" disabled>`)
	has(t, revenue, "لا يُضاف عمود إلى بند إيرادات: يطلب ما يعطيه قالبه.")
	lacks(t, w.browser.Send("GET", "/tab/itemColumns?item="+uuid.NewString(), nil).Body.String(), `id="columns.itemDetails"`)
}

// UC-013 AC-41.1, AC-41.2, BR-20, BR-21: New column, Edit and Delete as the app's dialogs; a core column is renamed and never deleted, and a
// deleted column keeps its row.
func TestWeb_R174_UC013_NewEditAndDeleteAColumnAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	w.home()
	page := "/columns/" + w.item + "/item"
	asking := w.browser.Send("GET", "/details/columns/"+w.item+"/item/new", nil).Body.String()
	has(t, asking, `<option id="columns.dataTypeOption.text" value="text" selected>`)
	lacks(t, asking, `value="file"`)
	lacks(t, asking, `id="applyToAll.dialog"`)
	has(t, w.browser.Send("POST", page+"/new/add", url.Values{"name": {" "}, "dataType": {"text"}}).Body.String(), `<p id="column.refusal" class="refusal" role="alert">أدخل اسماً من 1 إلى 100 حرف.</p>`)
	has(t, w.browser.Send("POST", page+"/new/add", url.Values{"name": {"الدرجة"}, "dataType": {"list"}, "choices": {""}}).Body.String(), "أدخل خياراً واحداً على الأقل")
	added := w.browser.Send("POST", page+"/new/add", url.Values{"name": {"الملاحظة"}, "dataType": {"text"}, "required": {"on"}, "reports": {"on"}}).Body.String()
	has(t, added, `<h3 id="column.title">الملاحظة</h3>`)
	has(t, added, `<dd id="column.type">مخصص · نص · إلزامي عند الإدخال · في التقارير</dd>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	var note string
	if err := w.Database.Read.QueryRow("SELECT id FROM item_columns WHERE item_id = ? AND name = 'الملاحظة'", w.item).Scan(&note); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("GET", "/details/columns/"+w.item+"/item/"+note+"?asking=edit", nil).Body.String(), `<input id="columns.columnName" name="name" required maxlength="100" value="الملاحظة" autofocus>`)
	has(t, w.browser.Send("POST", page+"/"+note+"/edit", url.Values{"name": {"ملاحظة"}}).Body.String(), `<dd id="column.type">مخصص · نص · اختياري</dd>`)
	w.browser.Send("POST", page+"/new/add", url.Values{"name": {"الدرجة"}, "dataType": {"list"}, "choices": {"أولى\r\nثانية"}, "reports": {"on"}})
	var grade string
	if err := w.Database.Read.QueryRow("SELECT id FROM item_columns WHERE item_id = ? AND name = 'الدرجة'", w.item).Scan(&grade); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("GET", "/details/columns/"+w.item+"/item/"+grade+"?asking=edit", nil).Body.String(), `<p id="columns.existingChoices" class="hint">أولى · ثانية</p>`)
	has(t, w.browser.Send("POST", page+"/"+grade+"/edit", url.Values{"name": {"الدرجة"}, "reports": {"on"}, "choices": {"ثالثة"}}).Body.String(), `<dd id="column.choices">أولى · ثانية · ثالثة</dd>`)
	has(t, w.browser.Send("GET", "/details/columns/"+w.item+"/item/"+note+"?asking=delete", nil).Body.String(), `<p id="column.deleteQuestion" class="section-title">حذف العمود «ملاحظة»؟ تُحذف قيمه من 0 قيدًا، ويبقى في السجل ما كان عليه.</p>`)
	deleted := w.browser.Send("POST", page+"/"+note+"/delete", nil).Body.String()
	lacks(t, deleted, `id="columns.row.`+note+`"`)
	if left := w.Count(`SELECT count(*) FROM item_columns WHERE id = '` + note + `'`); left != 0 {
		t.Errorf("a deleted column is gone, its values with it (redix-api #111 R6): %d left", left)
	}
	core := w.idsIn("SELECT id FROM item_columns WHERE item_id = ? AND is_core = 1", w.item)
	lacks(t, w.browser.Send("GET", "/details/columns/"+w.item+"/item/"+core[0], nil).Body.String(), `id="columns.delete"`)
	has(t, w.browser.Send("POST", page+"/"+core[0]+"/delete", nil).Body.String(), "العمود الأساسي لا يُحذف، ولا يتغير منه إلا اسمه.")
	columns := w.idsIn("SELECT id FROM item_columns WHERE item_id = ? ORDER BY sort_order", w.item)
	slices.Reverse(columns)
	w.browser.Send("POST", page+"/reorder", url.Values{"ids": {strings.Join(columns, ",")}})
	if again := w.idsIn("SELECT id FROM item_columns WHERE item_id = ? ORDER BY sort_order", w.item); !slices.Equal(again, columns) {
		t.Errorf("the item's columns keep their new order: %v", again)
	}
	has(t, w.browser.Send("POST", page+"/reorder", url.Values{"ids": {columns[0]}}).Body.String(), `<p id="columns.refusal" class="refusal wide" role="alert">تغيّرت القائمة. حاول مرة أخرى.</p>`)
	for _, path := range []string{page + "/" + note + "/archive", page + "/" + uuid.NewString() + "/edit", "/columns/" + w.item + "/unit/new/add", "/columns/" + uuid.NewString() + "/item/new/add",
		"/columns/x/item/new/add", page + "/new/edit"} {
		if code := w.browser.Send("POST", path, url.Values{"name": {"x"}}).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
	for _, path := range []string{"/details/columns/" + w.item + "/item/" + uuid.NewString(), "/details/columns/" + w.item + "/unit/new", "/details/columns/" + uuid.NewString() + "/item/new"} {
		if code := w.browser.Send("GET", path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s: %d", path, code)
		}
	}
}

func TestWeb_R174_UC013_ATemplatesChangeAsksWhetherItReachesEveryItem(t *testing.T) {
	w := newWorking(t)
	w.home()
	page := "/columns/" + w.item + "/template"
	asking := w.browser.Send("GET", "/details/columns/"+w.item+"/template/new", nil).Body.String()
	has(t, asking, `<button id="applyToAll.templateOnly" class="quiet-button" type="submit" name="applyToAll" value="false">القالب فقط</button>`)
	has(t, asking, `<button id="applyToAll.apply" class="primary small" type="submit" name="applyToAll" value="true">تطبيق على كل البنود</button>`)
	w.browser.Send("POST", page+"/new/add", url.Values{"name": {"المورد الفرعي"}, "dataType": {"text"}, "applyToAll": {"false"}})
	w.browser.Send("POST", page+"/new/add", url.Values{"name": {"رقم الطلب"}, "dataType": {"number"}, "applyToAll": {"true"}})
	if only := w.Count(`SELECT count(*) FROM item_columns WHERE item_id = '` + w.item + `' AND name = 'المورد الفرعي'`); only != 0 {
		t.Errorf("the template only leaves the items: %d", only)
	}
	if every := w.Count(`SELECT count(*) FROM item_columns WHERE item_id = '` + w.item + `' AND name = 'رقم الطلب'`); every != 1 {
		t.Errorf("every item takes a column applied to all: %d", every)
	}
	var order string
	if err := w.Database.Read.QueryRow("SELECT id FROM default_columns WHERE project_id = ? AND name = 'رقم الطلب'", w.id).Scan(&order); err != nil {
		t.Fatal(err)
	}
	has(t, w.browser.Send("POST", page+"/"+order+"/edit", url.Values{"name": {"رقم أمر الشراء"}, "applyToAll": {"true"}}).Body.String(), `<h3 id="column.title">رقم أمر الشراء</h3>`)
	if renamed := w.Count(`SELECT count(*) FROM item_columns WHERE item_id = '` + w.item + `' AND name = 'رقم أمر الشراء'`); renamed != 1 {
		t.Errorf("an edit applied to all reaches the items: %d", renamed)
	}
	has(t, w.browser.Send("GET", "/details/columns/"+w.item+"/template/"+order+"?asking=delete", nil).Body.String(), `id="applyToAll.apply"`)
	w.browser.Send("POST", page+"/"+order+"/delete", url.Values{"applyToAll": {"true"}})
	if kept := w.Count(`SELECT count(*) FROM item_columns WHERE item_id = '` + w.item + `' AND name = 'رقم أمر الشراء'`); kept != 0 {
		t.Errorf("a delete applied to all deletes it on the items: %d", kept)
	}
	template := w.idsIn("SELECT id FROM default_columns WHERE project_id = ? AND item_type = 0 ORDER BY sort_order", w.id)
	slices.Reverse(template)
	asked := w.browser.Send("POST", page+"/reorder", url.Values{"ids": {strings.Join(template, ",")}})
	if asked.Header().Get("HX-Retarget") != "[id='web.details']" {
		t.Errorf("a template's order asks first, in the details panel: %q", asked.Header().Get("HX-Retarget"))
	}
	has(t, asked.Body.String(), `<input id="column.orderIds" type="hidden" name="ids" value="`+strings.Join(template, ",")+`">`)
	w.browser.Send("POST", page+"/reorder", url.Values{"ids": {strings.Join(template, ",")}, "applyToAll": {"false"}})
	if again := w.idsIn("SELECT id FROM default_columns WHERE project_id = ? AND item_type = 0 ORDER BY sort_order", w.id); !slices.Equal(again, template) {
		t.Errorf("the template keeps its new order: %v", again)
	}
}

func TestWeb_R174_UC013_ColumnsAreForWhoeverShapesTheStructure(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	browser := w.memberBrowser(builder)
	if code := browser.Send("POST", "/columns/"+w.item+"/item/new/add", url.Values{"name": {"x"}, "dataType": {"text"}}).Code; code != http.StatusForbidden {
		t.Errorf("a new column without ManageStructure: %d", code)
	}
	if code := browser.Send("POST", "/columns/"+w.item+"/item/reorder", nil).Code; code != http.StatusForbidden {
		t.Errorf("an order without ManageStructure: %d", code)
	}
	if code := browser.Send("GET", "/details/columns/"+w.item+"/item/new", nil).Code; code != http.StatusNotFound {
		t.Errorf("a column's form without ManageStructure: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/itemColumns?item=" + w.item}, {"GET", "/tab/itemColumns?item=" + w.item + "&scope=template"},
		{"GET", "/details/columns/" + w.item + "/item/new"}, {"POST", "/columns/" + w.item + "/item/new/add"}, {"POST", "/columns/" + w.item + "/template/reorder"},
		{"POST", "/columns/" + w.item + "/item/reorder"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"name": {"الملاحظة"}, "dataType": {"text"}, "ids": {w.item}, "applyToAll": {"false"}})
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
	finished := w.browser.Send("GET", "/tab/itemColumns?item="+w.item, nil).Body.String()
	lacks(t, finished, `draggable="true"`)
	lacks(t, finished, `id="columns.hint"`)
	has(t, w.browser.Send("POST", "/columns/"+w.item+"/item/new/add", url.Values{"name": {"x"}, "dataType": {"text"}}).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
	has(t, w.browser.Send("POST", "/columns/"+w.item+"/template/reorder", nil).Body.String(), "هذا المشروع منتهٍ، فلا يتغير فيه شيء.")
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
	has(t, tables, `<small id="tables.details.`+w.table+`" class="hint">مشتريات · 0</small>`)
	has(t, tables, `data-reorder="/tables/`+w.item+`/reorder"`)
	lacks(t, w.browser.Send("GET", "/details/tables/"+w.item+"/"+w.table, nil).Body.String(), `id="tables.rename"`)
	searched := w.browser.Send("GET", "/tab/itemTables?item="+w.item+"&text=nothing-here", nil).Body.String()
	has(t, searched, `<p id="tables.empty" class="empty">لا يوجد جدول مطابق.</p>`)
	lacks(t, w.browser.Send("GET", "/tab/itemTables?item="+w.item+"&text=التسليح", nil).Body.String(), `draggable="true"`)
	var sale string
	if err := w.Database.Read.QueryRow("SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.type = 3 LIMIT 1", w.id).Scan(&sale); err != nil {
		t.Fatal(err)
	}
	revenue := w.browser.Send("GET", "/tab/itemTables?item="+sale, nil).Body.String()
	has(t, revenue, `hx-target="[id='web.details']" disabled>`)
	has(t, revenue, "إيرادات · 0")
	lacks(t, w.browser.Send("GET", "/tab/itemTables?item="+uuid.NewString(), nil).Body.String(), `id="tables.hint"`)
}

func TestWeb_R174_UC012_NewSubgroupRenameAndDeleteAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	w.home()
	page := "/tables/" + w.item
	has(t, w.browser.Send("GET", "/details/tables/"+w.item+"/new", nil).Body.String(), `<form id="table.form" class="details-form" hx-post="/tables/`+w.item+`/new/add"`)
	has(t, w.browser.Send("POST", page+"/new/add", url.Values{"name": {" "}}).Body.String(), `<p id="table.refusal" class="refusal" role="alert">أدخل اسماً من 1 إلى 100 حرف.</p>`)
	added := w.browser.Send("POST", page+"/new/add", url.Values{"name": {"الدور الأول"}}).Body.String()
	has(t, added, `<h3 id="table.title">الدور الأول</h3>`)
	has(t, added, `<div id="web.content" hx-swap-oob="innerHTML">`)
	var floor string
	if err := w.Database.Read.QueryRow("SELECT id FROM subgroups WHERE item_id = ? AND name = 'الدور الأول'", w.item).Scan(&floor); err != nil {
		t.Fatal(err)
	}
	has(t, added, `id="tables.rename"`)
	has(t, w.browser.Send("GET", "/details/tables/"+w.item+"/"+floor+"?asking=rename", nil).Body.String(), `<input id="table.name" name="name" required maxlength="100" value="الدور الأول" autofocus>`)
	has(t, w.browser.Send("POST", page+"/"+floor+"/rename", url.Values{"name": {"الدور الثاني"}}).Body.String(), `<h3 id="table.title">الدور الثاني</h3>`)
	has(t, w.browser.Send("POST", page+"/"+w.table+"/rename", url.Values{"name": {"العام"}}).Body.String(), "المجموعة العامة للبند لا يُعدَّل اسمها ولا تُحذف.")
	order := w.idsIn("SELECT id FROM subgroups WHERE item_id = ? ORDER BY sort_order", w.item)
	slices.Reverse(order)
	w.browser.Send("POST", page+"/reorder", url.Values{"ids": {strings.Join(order, ",")}})
	if again := w.idsIn("SELECT id FROM subgroups WHERE item_id = ? ORDER BY sort_order", w.item); !slices.Equal(again, order) {
		t.Errorf("the tables keep their new order: %v", again)
	}
	has(t, w.browser.Send("POST", page+"/reorder", url.Values{"ids": {order[0]}}).Body.String(), `<p id="tables.refusal" class="refusal wide" role="alert">تغيّرت القائمة. حاول مرة أخرى.</p>`)
	has(t, w.browser.Send("GET", "/details/tables/"+w.item+"/"+floor+"?asking=delete", nil).Body.String(), `<p id="table.deleteQuestion" class="section-title">حذفه؟</p>`)
	deleted := w.browser.Send("POST", page+"/"+floor+"/delete", nil).Body.String()
	lacks(t, deleted, `id="tables.row.`+floor+`"`)
	has(t, deleted, `<div id="web.content" hx-swap-oob="innerHTML">`)
	for _, path := range []string{page + "/" + w.table + "/archive", page + "/" + uuid.NewString() + "/rename", "/tables/" + uuid.NewString() + "/new/add", "/tables/x/new/add",
		page + "/new/rename"} {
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
		t.Errorf("a new subgroup without ManageStructure: %d", code)
	}
	if code := browser.Send("POST", "/tables/"+w.item+"/reorder", nil).Code; code != http.StatusForbidden {
		t.Errorf("an order without ManageStructure: %d", code)
	}
	if code := browser.Send("GET", "/details/tables/"+w.item+"/new", nil).Code; code != http.StatusNotFound {
		t.Errorf("a subgroup's form without ManageStructure: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/tab/itemTables?item=" + w.item}, {"GET", "/details/tables/" + w.item + "/new"},
		{"POST", "/tables/" + w.item + "/new/add"}, {"POST", "/tables/" + w.item + "/reorder"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"name": {"الدور الأول"}, "ids": {w.table}})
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

// redix-api #111 Q2, R10, R14: More info saves the project as a template of the caller's own, as the app's Project info does: its name offered,
// the note saying what a template keeps, a name taken refused in the app's words, and the saved template named; whoever does not shape the
// structure has no such button, and its form answers 404.
func TestWeb_R111_MoreInfoSavesTheProjectAsATemplate(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/tab/projectInfo", nil).Body.String(), `<button id="projectInfo.saveAsTemplate" class="quiet-button" type="button" hx-get="/details/project-info/saveAsTemplate"`)
	form := w.browser.EachCallFails("GET", "/details/project-info/saveAsTemplate", nil).Body.String()
	has(t, form, `<input id="projectInfo.field" name="value" required maxlength="100" value="مشروع A" autofocus>`)
	has(t, form, `<small id="projectInfo.saveAsTemplateHint" class="hint">تُحفظ التصنيفات والبنود وجداولها وأعمدتها، دون القيود وطرق الدفع والموردين.</small>`)
	saved := w.browser.EachCallFails("POST", "/project-info/saveAsTemplate", url.Values{"value": {"قالب A"}}).Body.String()
	has(t, saved, `<p id="projectInfo.notice" class="notice" role="status">حُفظ كقالب «قالب A»</p>`)
	if got := w.Count("SELECT count(*) FROM templates JOIN projects ON projects.id = templates.project_id WHERE projects.name = 'قالب A' AND templates.owner_id = ?", w.manager); got != 1 {
		t.Errorf("the caller's templates named قالب A: %d", got)
	}
	has(t, w.browser.Send("POST", "/project-info/saveAsTemplate", url.Values{"value": {"قالب A"}}).Body.String(), "لديك قالب بهذا الاسم")
	builder := w.member("User B", "")
	browser := w.memberBrowser(builder)
	lacks(t, browser.Send("GET", "/tab/projectInfo", nil).Body.String(), `id="projectInfo.saveAsTemplate"`)
	if code := browser.Send("GET", "/details/project-info/saveAsTemplate", nil).Code; code != http.StatusNotFound {
		t.Errorf("Save as template's form without ManageStructure: %d", code)
	}
	if code := browser.Send("POST", "/project-info/saveAsTemplate", url.Values{"value": {"قالب B"}}).Code; code != http.StatusForbidden {
		t.Errorf("saving as a template without ManageStructure: %d", code)
	}
}

// redix-api #111 R2, R5, D2, R14: Templates, from My account, as the app's screen: the default for everyone, then the caller's own with their
// counts; a template is made from the default, renamed and deleted in the details panel, a name refused in the app's words; a name opens the
// template in the shell, its Categories in front and the structure's pages alone offered; another person reaches none of it.
func TestWeb_R111_TemplatesAreMadeRenamedDeletedAndOpenedAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<button id="sharedSettings.templates" class="choice" type="button" hx-get="/tab/templates"`)
	list := w.browser.EachCallFails("GET", "/tab/templates", nil).Body.String()
	has(t, list, `<strong id="templates.name.`+access.DefaultTemplate.String()+`">القالب الافتراضي، للجميع</strong>`)
	has(t, list, `id="templates.counts.`+access.DefaultTemplate.String()+`"`)
	has(t, list, `<p id="templates.empty" class="empty">`)
	has(t, w.browser.EachCallFails("GET", "/details/templates/new", nil).Body.String(), `<input id="templates.field" name="name" required maxlength="100" value="" autofocus>`)
	has(t, w.browser.Send("POST", "/templates/new/new", url.Values{"name": {" "}}).Body.String(), `<p id="templates.formRefusal" class="refusal" role="alert">أدخل اسماً من 1 إلى 100 حرف.</p>`)
	made := w.browser.EachCallFails("POST", "/templates/new/new", url.Values{"name": {"قالب أ"}}).Body.String()
	has(t, made, `<div id="web.content" hx-swap-oob="innerHTML">`)
	var template string
	if err := w.Database.Read.QueryRow("SELECT templates.project_id FROM templates JOIN projects ON projects.id = templates.project_id WHERE projects.name = 'قالب أ'").Scan(&template); err != nil {
		t.Fatal(err)
	}
	has(t, made, `<button id="templates.name.`+template+`" class="link-button" type="button" hx-post="/template/`+template+`"`)
	lacks(t, made, `id="templates.empty"`)
	has(t, w.browser.Send("POST", "/templates/new/new", url.Values{"name": {"قالب أ"}}).Body.String(), "لديك قالب بهذا الاسم")
	has(t, w.browser.EachCallFails("GET", "/details/templates/"+template+"?asking=rename", nil).Body.String(), `value="قالب أ" autofocus>`)
	has(t, w.browser.EachCallFails("POST", "/templates/"+template+"/rename", url.Values{"name": {"قالب ب"}}).Body.String(), ">قالب ب</button>")

	has(t, w.browser.Send("GET", "/tab/entries", nil).Body.String(), `id="entries.title"`)
	opened := w.browser.EachCallFails("POST", "/template/"+template, nil).Body.String()
	has(t, opened, `id="categories.title"`)
	lacks(t, opened, `id="web.item.entries"`)
	lacks(t, w.browser.Send("GET", "/tab/entries", nil).Body.String(), `id="entries.title"`)
	w.browser.Send("POST", "/project/"+w.id, nil)

	has(t, w.browser.EachCallFails("GET", "/details/templates/"+template+"?asking=delete", nil).Body.String(),
		`<p id="templates.question" class="section-title">حذف القالب «قالب ب»؟ تبقى بنية المشاريع التي أُنشئت منه كما هي.</p>`)
	lacks(t, w.browser.EachCallFails("POST", "/templates/"+template+"/delete", nil).Body.String(), `id="templates.row.`+template+`"`)
	if got := w.Count("SELECT count(*) FROM projects WHERE id = ?", template); got != 0 {
		t.Errorf("a deleted template's project is still there: %d", got)
	}

	other := w.memberBrowser(w.member("User B", ""))
	_, kept := w.Ask("POST", "/templates", `{"name":"قالب ج"}`, w.token)
	keptID := testapi.Field(kept, "id").(string)
	if code := other.Send("GET", "/details/templates/"+keptID+"?asking=rename", nil).Code; code != http.StatusNotFound {
		t.Errorf("another person's Rename form: %d", code)
	}
	if code := other.Send("POST", "/template/"+keptID, nil).Code; code != http.StatusNotFound {
		t.Errorf("another person opens the template: %d", code)
	}
	lacks(t, other.Send("GET", "/tab/templates", nil).Body.String(), keptID)
}

func TestWeb_R175_UC036_NotificationsListWhatThePersonWasToldAsTheAppsScreen(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder, false))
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
	body := `{"id":"` + id + `","itemId":"` + w.item + `","tableId":"` + w.table + `","date":"2026-11-10","amount":100,"accountId":"` + w.account +
		`","paymentMethodId":"` + w.method + `","description":"","columnValues":{},"submit":true}`
	if code, answer := w.Ask("POST", w.path+"/entries", body, w.Token(builder, false)); code != http.StatusCreated {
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
	browser.Send("POST", "/sign-in", url.Values{"username": {builder.String()}, "password": {password}})
	opened := browser.Send("GET", "/notification/"+notice+"/open", nil).Body.String()
	has(t, opened, `<div id="web.tab.entries" class="tab" role="tab" aria-selected="true">`)
	has(t, opened, `<h3 id="entry.title">`)
	lacks(t, opened, `id="web.sideProject"`)
}

func TestWeb_R175_NotificationsAnswerAFailingDatabase(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	w.Ask("POST", w.path+"/permission-requests", `{"gives":["ManageUsers"],"reason":"أتابع المستخدمين"}`, w.Token(builder, false))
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
	has(t, settings, `hx-get="/tab/changePassword"`)
	has(t, settings, `hx-get="/details/my-email"`)
	has(t, settings, `<a id="legal.privacy" class="choice" href="/privacy" target="_blank" rel="noopener">`)
	has(t, settings, `id="sharedSettings.version"`)
	lacks(t, settings, `id="sharedSettings.registered"`)
	has(t, w.browser.Send("GET", "/tab/changePassword", nil).Body.String(), `id="changePassword.form"`)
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

func TestWeb_R175_UC010_MyEmailIsConfirmedWithTheEmailedCodeAsTheAppsDialogs(t *testing.T) {
	w := newWorking(t)
	w.home()
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<small id="sharedSettings.myEmail.subtitle" class="hint"></small>`)
	has(t, w.browser.Send("GET", "/details/my-email", nil).Body.String(), `<input id="myEmail.email" name="email" type="email" required maxlength="254" value="" autofocus>`)
	has(t, w.browser.Send("POST", "/my-email", url.Values{"email": {"not-an-email"}}).Body.String(), `<p id="myEmail.refusal" class="refusal" role="alert">`)
	sent := w.browser.Send("POST", "/my-email", url.Values{"email": {"a.new@example.com"}}).Body.String()
	has(t, sent, `<p id="myEmail.sentTo" class="hint">أدخل الرمز المرسل إلى a.new@example.com.</p>`)
	has(t, w.browser.Send("POST", "/my-email/confirm", url.Values{"email": {"a.new@example.com"}, "code": {"000000"}}).Body.String(), "الرمز غير صحيح أو انتهت صلاحيته.")
	confirmed := w.browser.Send("POST", "/my-email/confirm", url.Values{"email": {"a.new@example.com"}, "code": {w.Emails.LastCodeTo("a.new@example.com")}}).Body.String()
	has(t, confirmed, `<small id="sharedSettings.myEmail.subtitle" class="hint" hx-swap-oob="true">a.new@example.com</small>`)
	has(t, w.browser.Send("GET", "/", nil).Body.String(), `<small id="sharedSettings.myEmail.subtitle" class="hint">a.new@example.com</small>`)
	other := w.member("User B", "")
	w.Exec(`UPDATE users SET email = 'b@example.com' WHERE id = ?`, other)
	w.browser.Send("POST", "/my-email", url.Values{"email": {"c@example.com"}})
	code := w.Emails.LastCodeTo("c@example.com")
	w.Exec(`UPDATE users SET email = 'c@example.com' WHERE id = ?`, other)
	has(t, w.browser.Send("POST", "/my-email/confirm", url.Values{"email": {"c@example.com"}, "code": {code}}).Body.String(), "هذا البريد لحساب آخر.")
	for _, ask := range []struct{ method, path string }{{"POST", "/my-email"}, {"POST", "/my-email/confirm"}} {
		for n := int64(1); ; n++ {
			answered, failed := w.browser.SendFailing(n, ask.method, ask.path, url.Values{"email": {"d@example.com"}, "code": {"000000"}})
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
	var admin string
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
	browser.Send("POST", "/sign-in", url.Values{"username": {admin}, "password": {password}})
	has(t, browser.Send("GET", "/", nil).Body.String(), `<button id="sharedSettings.registered" class="choice" type="button" hx-get="/tab/registered"`)
	list := browser.Send("GET", "/tab/registered", nil).Body.String()
	has(t, list, `<strong id="registered.name.`+first+`">مشروع C</strong>`)
	has(t, list, `<small id="registered.details.`+first+`" class="hint">01.11.2026 · B1 · B2</small>`)
	has(t, list, `<small id="registered.manager.`+first+`" class="hint">User A · `+w.manager.String()+`</small>`)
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

func TestWeb_R174_UC012_TablesNameAContractsAndAPartnersKindAsTheApps(t *testing.T) {
	w := newWorking(t)
	contractor := w.supplier(`{"name":"مقاول أ"}`)
	contract := w.contract(contractor, `"value":1000,"isOpenValue":false`)
	partner := w.partner("الشريك A", "")
	var capital string
	if err := w.Database.Read.QueryRow("SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.type = 6", w.id).Scan(&capital); err != nil {
		t.Fatal(err)
	}
	w.home()
	has(t, w.browser.Send("GET", "/tab/itemTables?item="+w.item, nil).Body.String(), `<small id="tables.details.`+contract+`" class="hint">دفعات عقد · 0</small>`)
	has(t, w.browser.Send("GET", "/tab/itemTables?item="+capital, nil).Body.String(), `<small id="tables.details.`+partner+`" class="hint">رأس المال · 0</small>`)
}

func TestWeb_R175_SettingsFormsNeedASessionAndAnswerAFailingDatabase(t *testing.T) {
	w := newWorking(t)
	outside := w.Browser()
	for _, ask := range []struct{ method, path string }{{"GET", "/details/my-email"}, {"POST", "/my-email"}, {"POST", "/my-email/confirm"},
		{"GET", "/details/user/existing"}} {
		has(t, outside.Send(ask.method, ask.path, url.Values{"count": {"6"}}).Body.String(), `id="signIn.username"`)
	}
	builder := w.member("User B", "")
	if code := w.memberBrowser(builder).Send("GET", "/details/user/existing", nil).Code; code != http.StatusNotFound {
		t.Errorf("Add an existing user without ManageUsers: %d", code)
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/details/my-email"}, {"GET", "/details/user/existing"}} {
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
		has(t, outside.Send(ask.method, ask.path, nil).Body.String(), `id="signIn.username"`)
	}
	w.home()
	w.browser.SendFile("/document/new/add", "plan.pdf", []byte("%PDF plan"), map[string]string{"name": "مخطط"})
	var documentID, attachmentID string
	if err := w.Database.Read.QueryRow("SELECT id, attachment_id FROM documents WHERE project_id = ?", w.id).Scan(&documentID, &attachmentID); err != nil {
		t.Fatal(err)
	}
	person, _ := w.Person("User C")
	elsewhere := w.Browser()
	elsewhere.Send("POST", "/sign-in", url.Values{"username": {person.String()}, "password": {password}})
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

// projectFile is a project file of the working project holding no rows and one actual balance of its account, written as balance.
func projectFile(balance string) []byte {
	return fmt.Appendf(nil, `{"format":"redix.project","version":1,"project":"مشروع A","report":{"number":0},
		"accounts":[{"name":"حساب المؤسسة","actualBalance":%s}],"lists":[],"categories":[]}`, balance)
}

// Findings row 342 (the owner, 24 Nov 2026): «ملفات المشروع» alone leaves Load file gray, saying loading needs every table and the permissions
// of what it does, and its load refused 403.
func TestWeb_R342_LoadFileIsGrayForWhoeverMayNotDoWhatLoadingDoes(t *testing.T) {
	w := newWorking(t)
	loader := w.member("User B", "")
	w.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ManageProjectFiles')`, uuid.NewString(), w.id, loader)
	browser := w.memberBrowser(loader)
	browser.Send("GET", "/", nil)
	tab := browser.Send("GET", "/tab/loadFile", nil).Body.String()
	has(t, tab, `<button id="loadFile.load" class="primary small" type="submit" disabled>`)
	has(t, tab, `<p id="loadFile.gray" class="hint">تحميل ملف المشروع يسجل قيوده ويصرفها من حسابات المشروع ويعتمدها ويسجل الأرصدة الفعلية ويصدر تقريره، فيحتاج رؤية كل الجداول`)
	if code := browser.SendFile("/load-file", "project.json", projectFile(`10.5`), nil).Code; code != http.StatusForbidden {
		t.Errorf("loading with ManageProjectFiles alone: %d", code)
	}
}

// UC-071, AC-57.3, AC-57.5, AC-58.8: Load file loads a project file into a project holding no entry and lists every refused row with its
// owner's words, nothing saved; it stands gray in a project holding entries, and without ManageProjectFiles no route of the project's files answers.
func TestWeb_R175_UC071_LoadFileLoadsAProjectFileAndListsEveryRefusedRowAsTheApp(t *testing.T) {
	w := newWorking(t)
	page := w.home()
	has(t, page, `hx-get="/tab/loadFile"`)
	has(t, page, `<a id="web.item.archive" href="/project-file/archive" download>`)
	has(t, page, `hx-get="/tab/retrieve"`)
	tab := w.browser.Send("GET", "/tab/loadFile", nil).Body.String()
	has(t, tab, `<p id="loadFile.what" class="hint">تُضاف الجداول الناقصة`)
	has(t, tab, `<button id="loadFile.load" class="primary small" type="submit">`)
	lacks(t, tab, `id="loadFile.gray"`)
	has(t, w.browser.Send("POST", "/load-file", nil).Body.String(), "اختر ملف المستند أولاً.")
	has(t, w.browser.SendFile("/load-file", "project.json", []byte(`{"format":"other"}`), nil).Body.String(), `id="loadFile.refusal"`)
	refused := w.browser.SendFile("/load-file", "project.json", projectFile(`"ten"`), nil).Body.String()
	has(t, refused, "لم يُحفظ شيء. صحّح هذه الأسطر في الملف ثم حمّله مرة أخرى:")
	has(t, refused, `<small id="loadFile.reason.0" class="hint">اكتب كل رصيد رقماً بخانتين عشريتين كحد أقصى.</small>`)
	if kept := w.Count("SELECT count(*) FROM reconciliations WHERE project_id = ?", w.id); kept != 0 {
		t.Errorf("reconciliations kept after a refusal: %d", kept)
	}
	has(t, w.browser.SendFile("/load-file", "project.json", projectFile(`10.5`), nil).Body.String(),
		`<p id="loadFile.done" class="notice" role="status">حُمّل الملف: 0 قيدًا في 0 جدولًا، والأرصدة الفعلية.</p>`)
	if kept := w.Count("SELECT count(*) FROM reconciliations WHERE project_id = ?", w.id); kept != 1 {
		t.Errorf("reconciliations kept after the load: %d", kept)
	}
	w.sent(100)
	w.home()
	holding := w.browser.Send("GET", "/tab/loadFile", nil).Body.String()
	has(t, holding, `<button id="loadFile.load" class="primary small" type="submit" disabled>`)
	has(t, holding, `<p id="loadFile.gray" class="hint">`)
	has(t, w.browser.SendFile("/load-file", "project.json", projectFile(`10.5`), nil).Body.String(), `id="loadFile.refusal"`)
	reader := w.memberBrowser(w.member("User B", ""))
	read := reader.Send("GET", "/", nil).Body.String()
	for _, item := range []string{"loadFile", "archive", "retrieve"} {
		lacks(t, read, `id="web.item.`+item+`"`)
	}
	if code := reader.Send("GET", "/project-file/archive", nil).Code; code != http.StatusNotFound {
		t.Errorf("Archive without ManageProjectFiles: %d", code)
	}
	for _, path := range []string{"/load-file", "/retrieve/preview"} {
		if code := reader.Send("POST", path, nil).Code; code != http.StatusForbidden {
			t.Errorf("POST %s without ManageProjectFiles: %d", path, code)
		}
	}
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
	has(t, w.browser.Send("GET", "/tab/loadFile", nil).Body.String(), `<button id="loadFile.load" class="primary small" type="submit" disabled>`)
	if code := w.browser.Send("GET", "/project-file/archive", nil).Code; code != http.StatusOK {
		t.Errorf("a finished project's archive: %d", code)
	}
}

func TestWeb_R175_ProjectFilesNeedASessionAndAnswerAFailingDatabase(t *testing.T) {
	w := newWorking(t)
	outside := w.Browser()
	for _, ask := range []struct{ method, path string }{{"POST", "/load-file"}, {"GET", "/project-file/archive"}, {"POST", "/retrieve/preview"}} {
		has(t, outside.Send(ask.method, ask.path, nil).Body.String(), `id="signIn.username"`)
	}
	person, _ := w.Person("User C")
	elsewhere := w.Browser()
	elsewhere.Send("POST", "/sign-in", url.Values{"username": {person.String()}, "password": {password}})
	for _, ask := range []struct{ method, path string }{{"POST", "/load-file"}, {"GET", "/project-file/archive"}, {"POST", "/retrieve/preview"}} {
		if code := elsewhere.Send(ask.method, ask.path, nil).Code; code != http.StatusNotFound {
			t.Errorf("%s %s with no project open: %d", ask.method, ask.path, code)
		}
	}
	w.home()
	for _, ask := range []struct{ method, path string }{{"GET", "/project-file/archive"}, {"POST", "/retrieve/preview"}, {"POST", "/load-file"}} {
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
	partner := w.partner("الشريك A", "")
	var capital string
	if err := w.Database.Read.QueryRow("SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.type = 6", w.id).Scan(&capital); err != nil {
		t.Fatal(err)
	}
	movement := uuid.Must(uuid.NewV7()).String()
	body := `{"id":"` + movement + `","itemId":"` + capital + `","tableId":"` + partner + `","date":"2026-11-10","amount":500,"accountId":"` + w.account +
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
	lacks(t, w.browser.Send("GET", "/details/partner/"+partner, nil).Body.String(), `movements.row.`+movement)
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
	if err := w.Database.Read.QueryRow(`SELECT items.id, subgroups.id FROM items JOIN categories ON categories.id = items.category_id
		JOIN subgroups ON subgroups.item_id = items.id WHERE categories.project_id = ? AND items.type = 3`, w.id).Scan(&item, &table); err != nil {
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
	has(t, form, `<label id="addEntry.file.label" for="addEntry.file">صورة الفاتورة</label> <input id="addEntry.file" form="addEntry.form" name="file" type="file" accept="image/jpeg,image/png,application/pdf">`)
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
	w.Ask("PUT", w.path+"/items/"+w.item+"/type", `{"type":"both"}`, w.token)
	contractor := w.supplier(`{"name":"مقاول أ"}`)
	w.home()
	form := w.browser.Send("GET", "/details/contract/new", nil).Body.String()
	has(t, form, `hx-post="/contract" hx-encoding="multipart/form-data"`)
	has(t, form, `<input id="contracts.documents" name="file" type="file" multiple>`)
	refused := w.browser.SendFile("/contract", "terms.docx", []byte("the terms"), map[string]string{"item": w.item, "value": "1000"}).Body.String()
	has(t, refused, `id="contract.refusal"`)
	var kept string
	if err := w.Database.Read.QueryRow("SELECT id FROM attachments WHERE project_id = ? AND file_name = 'terms.docx'", w.id).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	has(t, refused, `<input type="hidden" name="document" value="`+kept+`"> <small id="contracts.added.`+kept+`" class="hint">terms.docx</small>`)
	saved := w.browser.Send("POST", "/contract", url.Values{"contractor": {contractor}, "item": {w.item}, "value": {"1000"}, "document": {kept}}).Body.String()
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

func TestWeb_R175_D3_AddEntryNamesTheFileAsTheAppsSectionDoesForEachTable(t *testing.T) {
	w := newWorking(t)
	contract := w.contract(w.supplier(`{"name":"مقاول أ"}`), `"value":1000,"isOpenValue":false`)
	partner := w.partner("الشريك A", "")
	var capital string
	if err := w.Database.Read.QueryRow("SELECT items.id FROM items JOIN categories ON categories.id = items.category_id WHERE categories.project_id = ? AND items.type = 6", w.id).Scan(&capital); err != nil {
		t.Fatal(err)
	}
	w.home()
	for table, word := range map[string]string{w.item + ":" + contract: "سند الاستلام أو إيصال التحويل", capital + ":" + partner: "صورة أو PDF للإيصال"} {
		has(t, w.browser.Send("GET", "/tab/addEntry?table="+url.QueryEscape(table), nil).Body.String(), `<label id="addEntry.file.label" for="addEntry.file">`+word+`</label>`)
	}
}

// The side menu's items used now and then fold under More, closed until it is clicked, and open with the page when the tab in front is one of
// them (the owner, 23 Nov 2026, findings row 307).
func TestWeb_R307_TheItemsUsedNowAndThenFoldUnderMore(t *testing.T) {
	w := newWorking(t)
	page := w.home()
	has(t, page, `<li id="web.tree.more"><details id="web.more" class="more"><summary id="web.more.toggle" aria-label="المزيد"><span id="web.more.arrow" class="arrow" aria-hidden="true">»</span></summary><ul id="web.moreItems" class="tree">`)
	more := page[strings.Index(page, `id="web.more"`):]
	more = more[:strings.Index(more, `</details>`)]
	for _, folded := range []string{"requests", "categories", "paymentMethods", "loadFile", "archive", "retrieve", "projectInfo", "myPermissions", "documents"} {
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
	again := browser.Send("POST", "/sign-in", url.Values{"username": {id}, "password": {password}}).Body.String()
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
	for _, tab := range []string{"entries", "approvals", "approvalHistory", "accountHistory", "partnerHistory", "projectHistory", "myHistory", "contracts",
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

// A capital movement is titled on the lists by its partner, as the app titles its cards; anything else by its item (redix-api #166).
func TestWeb_R166_ACapitalMovementIsTitledByItsPartner(t *testing.T) {
	w := newWorking(t)
	partner := w.partner("شريك أ", "")
	w.capitalIn(partner, 500, "دفعة")
	w.home()
	has(t, w.browser.Send("GET", "/tab/entries", nil).Body.String(), `>شريك أ</td>`)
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

// #184 D2, D3 (the owner, 24 Nov 2026): on a person's Permissions, every table stands gray for someone who manages the users, and a partner's
// own table for that partner, the hint saying why: they see them whatever is ticked.
func TestWeb_R184_ThePermissionsOfAManagerOrAPartnerShowTheTablesTheyAlwaysSeeGray(t *testing.T) {
	w := newWorking(t)
	builder := w.member("User B", "")
	own := w.partner("الشريك B", builder.String())
	other := w.partner("الشريك C", "")
	w.home()
	page := w.browser.Send("GET", "/tab/userPermissions?user="+builder.String(), nil).Body.String()
	has(t, page, `<input id="tables.table.`+own+`.input" type="checkbox" checked disabled>`)
	has(t, page, `hx-post="/user/`+builder.String()+`/tables?table=`+other+`"`)
	has(t, page, "يرى الشريك جدوله دائماً.")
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
	if code, answer := w.Ask("POST", w.path+"/items/"+w.item+"/columns", `{"name":"المقاس","dataType":"text","isRequired":true,"showInReports":true,"choices":[]}`, w.token); code >= 300 {
		t.Fatalf("the required column: %d %v", code, answer)
	}
	w.home()
	form := w.browser.Send("GET", "/tab/addEntry?table="+w.item+":"+w.table, nil).Body.String()
	has(t, form, `maxlength="2000"`)
	has(t, form, `type="date" min="2026-11-01" max="`)
	has(t, form, `" required maxlength="1000" value="">`)
	has(t, form, `value="draft" formnovalidate>`)
}
