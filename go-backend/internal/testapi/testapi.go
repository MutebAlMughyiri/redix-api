// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package testapi is the one way a domain's tests ask the API (redix-api #140): the whole router as the binary serves it, on a fresh database,
// every request under the History net, so no test can send one without it. A guard test keeps every domain's tests going through here.
package testapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/auth"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/dbtest"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historytest"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/incidents"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/server"
	"github.com/google/uuid"
)

// signingKey signs the tests' tokens.
var signingKey = []byte("test-key-for-go-backend-only-32b")

// API is the API on a fresh database, standing at 10:00 UTC on 16 Nov 2026 until a test moves its clock; its database fails a call only when
// SendFailing arms it.
type API struct {
	t        *testing.T
	Database db.DB
	Clock    *clock.Fake
	Emails   *Emails
	// AttachmentsFolder keeps the files people send, as the server's does.
	AttachmentsFolder string
	handler           http.Handler
	pages             http.Handler
	tokens            credentials.Tokens
	failure           *dbtest.Failure
}

// New is the API on a fresh database of t's own, its per-address windows too wide for any test to reach.
func New(t *testing.T) *API {
	t.Helper()
	return Limited(t, 100000)
}

// Limited is the API on a fresh database of t's own whose per-address windows - email codes and registrations - take perHour requests an hour
// each, for a test that reaches them (findings row 290).
func Limited(t *testing.T, perHour int) *API {
	t.Helper()
	return built(t, perHour, auth.Google{})
}

// WithGoogle is the API on a fresh database of t's own, its instance set up to sign people in with Google, the fake Google standing in for it
// (redix-api #188).
func WithGoogle(t *testing.T, google *Google) *API {
	t.Helper()
	return built(t, 100000, auth.NewGoogle(googleClient, googleSecret, slog.New(slog.NewTextHandler(io.Discard, nil))).At(google.endpoints()))
}

// built is the API on a fresh database of t's own, its per-address windows taking perHour requests an hour, signing in with the fake Google.
func built(t *testing.T, perHour int, google auth.Google) *API {
	t.Helper()
	database, failure := dbtest.Open(t, filepath.Join(t.TempDir(), "redix.db"))
	fake := clock.NewFake(time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC))
	emails, folder := &Emails{}, filepath.Join(t.TempDir(), "attachments")
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	doors := server.Routes(server.Parts{Database: database, Clock: fake, SigningKey: signingKey, Sender: emails, EmailCodesPerHour: perHour,
		AttachmentsFolder: folder, TypstPath: typstPath(),
		RegistrationsPerHour: perHour, SignIn: environment.SignInDefaults, Documented: true, Log: quiet, Google: google})
	failures, err := incidents.Open(filepath.Join(t.TempDir(), "incidents.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = failures.Close() })
	recorded := func(door http.Handler) http.Handler {
		return problem.Traced(incidents.Recorded(door, failures, quiet, fake))
	}
	return &API{t: t, Database: database, Clock: fake, Emails: emails, AttachmentsFolder: folder, handler: recorded(doors.API), pages: recorded(doors.Pages),
		tokens: credentials.NewTokens(signingKey, fake), failure: failure}
}

// Browser is a person's browser on the web's pages (redix-api #161): it sends back the cookies each answer sets, as a browser does, every request
// under the History net.
type Browser struct {
	api     *API
	door    http.Handler
	cookies map[string]string
}

// Browser is a new browser on a's web pages, holding no cookie yet.
func (a *API) Browser() *Browser {
	return &Browser{api: a, door: a.pages, cookies: map[string]string{}}
}

// PhoneBrowser is a new browser on a's own address, as the app opens the phone's browser there to sign in with Google (redix-api #188 D1).
func (a *API) PhoneBrowser() *Browser {
	return &Browser{api: a, door: a.handler, cookies: map[string]string{}}
}

// Send asks the web's pages method on path with form, as a form posts it, and headers as name and value pairs, carrying the browser's cookies; it
// keeps the cookies the answer sets and drops those it clears.
func (b *Browser) Send(method, path string, form url.Values, headers ...string) *httptest.ResponseRecorder {
	b.api.t.Helper()
	answered, _ := b.SendFailing(0, method, path, form, headers...)
	return answered
}

// SendFailing is Send with the database failing its nth call of the request, unless a write commits first, and whether that call came, as the
// API's SendFailing fails it (redix-api #141 D1). 0 fails none.
func (b *Browser) SendFailing(n int64, method, path string, form url.Values, headers ...string) (*httptest.ResponseRecorder, bool) {
	b.api.t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return b.serve(n, request, headers...)
}

// SendFile posts path with content as the form's file called name and fields beside it, as a page's form sends a file, carrying the browser's
// cookies.
func (b *Browser) SendFile(path, name string, content []byte, fields map[string]string) *httptest.ResponseRecorder {
	b.api.t.Helper()
	body, contentType := b.api.Form(name, content, fields)
	request := httptest.NewRequest("POST", path, strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	answered, _ := b.serve(0, request)
	return answered
}

// serve answers request on the web's pages with the browser's cookies and headers as name and value pairs, the database failing its nth call;
// it keeps the cookies the answer sets and drops those it clears.
func (b *Browser) serve(n int64, request *http.Request, headers ...string) (*httptest.ResponseRecorder, bool) {
	b.api.t.Helper()
	for name, value := range b.cookies {
		request.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	recorder := httptest.NewRecorder()
	failed := false
	historytest.Check(b.api.t, b.api.Database, func() {
		b.api.failure.BeforeCommit(n)
		b.door.ServeHTTP(recorder, request)
		failed = b.api.failure.Failed()
		b.api.failure.At(0)
	})
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.MaxAge < 0 {
			delete(b.cookies, cookie.Name)
			continue
		}
		b.cookies[cookie.Name] = cookie.Value
	}
	return recorder, failed
}

// EachCallFails is SendFailing with the database failing the request's first call, then its second, and so on, wanting 500 each time, until a
// request in which no call failed, whose answer it is: every branch answering a failed database runs, and none changed anything, since the
// failing call comes before any write commits (redix-api #141 D1, #178 D3).
func (b *Browser) EachCallFails(method, path string, form url.Values, headers ...string) *httptest.ResponseRecorder {
	b.api.t.Helper()
	for n := int64(1); ; n++ {
		answered, failed := b.SendFailing(n, method, path, form, headers...)
		if !failed {
			return answered
		}
		wantFailed(b.api.t, method, path, n, answered)
	}
}

// Cookie is the value of the browser's cookie called name; "" when it holds none.
func (b *Browser) Cookie(name string) string { return b.cookies[name] }

// Send asks method on path with body as JSON, and headers as name and value pairs, under the History net.
func (a *API) Send(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	answered, _ := a.SendFailing(0, method, path, body, headers...)
	return answered
}

// SendFailing is Send with the database failing its nth call of the request, unless a write commits first, and whether that call came: as the
// replay fails each call of a step, so every branch answering a failed database runs (redix-api #141 D1). 0 fails none.
func (a *API) SendFailing(n int64, method, path, body string, headers ...string) (*httptest.ResponseRecorder, bool) {
	a.t.Helper()
	recorder := httptest.NewRecorder()
	failed := false
	historytest.Check(a.t, a.Database, func() {
		a.failure.BeforeCommit(n)
		a.handler.ServeHTTP(recorder, requestOf(method, path, body, headers))
		failed = a.failure.Failed()
		a.failure.At(0)
	})
	return recorder, failed
}

// requestOf is a request of method on path with body as JSON, and headers as name and value pairs.
func requestOf(method, path, body string, headers []string) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	return request
}

// AtOnce asks for method on path with body as token's holder count times at the same moment, and is how many were answered code. One History net
// is around them all: it reads the rows and then the lines, and one around each would find another's row with no line.
func (a *API) AtOnce(count int, method, path, body, token string, code int) int {
	a.t.Helper()
	var answered atomic.Int64
	historytest.Check(a.t, a.Database, func() {
		var asked sync.WaitGroup
		for range count {
			asked.Go(func() {
				recorder := httptest.NewRecorder()
				a.handler.ServeHTTP(recorder, requestOf(method, path, body, bearer(token)))
				if recorder.Code == code {
					answered.Add(1)
				}
			})
		}
		asked.Wait()
	})
	return int(answered.Load())
}

// EachCallFails is SendFailing with the database failing the request's first call, then its second, and so on, wanting 500 each time, until a
// request in which no call failed, whose answer it is: every branch answering a failed database runs, and none changed anything, since the
// failing call comes before any write commits (redix-api #141 D1, #178 D3).
func (a *API) EachCallFails(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	for n := int64(1); ; n++ {
		answered, failed := a.SendFailing(n, method, path, body, headers...)
		if !failed {
			return answered
		}
		wantFailed(a.t, method, path, n, answered)
	}
}

// wantFailed reports answered unless it is the 500 a request answers when the database failed its nth call.
func wantFailed(t *testing.T, method, path string, n int64, answered *httptest.ResponseRecorder) {
	t.Helper()
	if answered.Code != http.StatusInternalServerError {
		t.Errorf("%s %s, the database failing at its call %d: %d %s", method, path, n, answered.Code, answered.Body.String())
	}
}

// Ask is Send as token - none when "" - with the status and the JSON answer.
func (a *API) Ask(method, path, body, token string) (int, any) {
	a.t.Helper()
	return answerOf(a.Send(method, path, body, bearer(token)...))
}

// AskEachCallFailing is Ask sent through EachCallFails: the database fails each of the request's calls in turn before the answer counted
// (redix-api #178 D3).
func (a *API) AskEachCallFailing(method, path, body, token string) (int, any) {
	a.t.Helper()
	return answerOf(a.EachCallFails(method, path, body, bearer(token)...))
}

// bearer is the header carrying token, none when it is "".
func bearer(token string) []string {
	if token == "" {
		return nil
	}
	return []string{"Authorization", "Bearer " + token}
}

// answerOf is answered's status and its JSON answer.
func answerOf(answered *httptest.ResponseRecorder) (int, any) {
	var answer any
	_ = json.Unmarshal(answered.Body.Bytes(), &answer)
	return answered.Code, answer
}

// Person is a user called name, in no project yet, and a token of theirs.
func (a *API) Person(name string) (uuid.UUID, string) {
	a.t.Helper()
	id := uuid.Must(uuid.NewV7())
	a.Exec(`INSERT INTO users (id, username, display_name, mobile, password_hash, must_change_password, failed_sign_ins, locked_until, created_at, email)
		VALUES (?, ?, ?, '', ?, 0, 0, '1900-01-01T00:00:00.0000000Z', '2026-11-01T10:00:00.0000000Z', '')`, id, id.String(), name, credentials.Hash("Patrol-chosen-2"))
	return id, a.Token(id, false)
}

// Form is a multipart form holding content as its file called name and fields beside it, as the app sends a file: its body and content type.
func (a *API) Form(name string, content []byte, fields map[string]string) (string, string) {
	a.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for field, value := range fields {
		if err := form.WriteField(field, value); err != nil {
			a.t.Fatal(err)
		}
	}
	part, err := form.CreateFormFile("file", name)
	if err == nil {
		_, err = part.Write(content)
	}
	if err := errors.Join(err, form.Close()); err != nil {
		a.t.Fatal(err)
	}
	return body.String(), form.FormDataContentType()
}

// AskWithFile asks path with content as the form's file called name and fields beside it, as the app sends a file, as token: the status and
// the JSON answer.
func (a *API) AskWithFile(path, name string, content []byte, token string, fields map[string]string) (int, map[string]any) {
	a.t.Helper()
	body, contentType := a.Form(name, content, fields)
	answered := a.Send("POST", path, body, "Content-Type", contentType, "Authorization", "Bearer "+token)
	var answer map[string]any
	if answered.Body.Len() > 0 {
		if err := json.Unmarshal(answered.Body.Bytes(), &answer); err != nil {
			a.t.Fatalf("%s answered %d, not JSON: %s", path, answered.Code, answered.Body)
		}
	}
	return answered.Code, answer
}

// ApprovedProject is a project a new manager started and a new admin approved, its structure and payment methods copied from the template:
// the manager's token and the project's path.
func (a *API) ApprovedProject() (token, path string) {
	a.t.Helper()
	manager, admin := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, id := range []uuid.UUID{manager, admin} {
		a.Exec(`INSERT INTO users (id, username, display_name, mobile, password_hash, must_change_password, failed_sign_ins, locked_until, created_at, email)
			VALUES (?, ?, 'x', '', ?, 0, 0, '1900-01-01T00:00:00.0000000Z', '2026-11-01T10:00:00.0000000Z', '')`, id, id.String(), credentials.Hash("Patrol-chosen-2"))
	}
	a.Exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), admin)
	token = a.Token(manager, false)
	code, answer := a.Ask("POST", "/projects", `{"name":"مشروع A","startDate":"2026-11-01","units":[]}`, token)
	if code != 201 {
		a.t.Fatalf("start: %d %v", code, answer)
	}
	path = "/projects/" + Field(answer, "id").(string)
	if code, _ := a.Ask("POST", path+"/approve", ``, a.Token(admin, false)); code != 200 {
		a.t.Fatalf("approve: %d", code)
	}
	return token, path
}

// Exec writes straight into the database, as a test sets up what it needs, as the .NET factory's seeds did.
func (a *API) Exec(statement string, args ...any) {
	a.t.Helper()
	if err := a.Database.Exec(context.Background(), statement, args...); err != nil {
		a.t.Fatal(err)
	}
}

// Token is a bearer token of userID on a device of their own, open for 12 hours.
func (a *API) Token(userID uuid.UUID, mustChangePassword bool) string {
	a.t.Helper()
	device := uuid.Must(uuid.NewV7())
	a.Exec(`INSERT INTO devices (id, user_id, refresh_token_hash, refresh_expires_at, is_revoked, uses_biometrics, last_seen_at)
		VALUES (?, ?, ?, '2026-11-17T10:00:00.0000000Z', 0, 0, '2026-11-16T10:00:00.0000000Z')`, device, userID, device.String())
	token, _ := a.tokens.Create(credentials.Session{UserID: userID, Username: "u", DeviceID: device, MustChangePassword: mustChangePassword})
	return token
}

// Count is the number a query of one count answers.
func (a *API) Count(query string, args ...any) int {
	a.t.Helper()
	var n int
	if err := a.Database.Read.QueryRow(query, args...).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// Field is name in an answer that is a JSON object; nil otherwise.
func Field(answer any, name string) any {
	object, _ := answer.(map[string]any)
	return object[name]
}

// Emails keeps every email the API sends, in order, instead of sending it.
type Emails struct {
	mu   sync.Mutex
	sent []sentEmail
}

type sentEmail struct{ to, body string }

// Deliver keeps the email.
func (e *Emails) Deliver(_ context.Context, to, _, body string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sent = append(e.sent, sentEmail{to: to, body: body})
	return nil
}

// Count is how many emails were sent.
func (e *Emails) Count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.sent)
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

// LastCodeTo is the six-digit code of the last email sent to address, or "" when none was.
func (e *Emails) LastCodeTo(address string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, sent := range slices.Backward(e.sent) {
		if sent.to == address {
			return sixDigits.FindString(sent.body)
		}
	}
	return ""
}

// typstPath is the typst binary the tests make PDFs with: REDIX_Typst__Path, as the server reads it, or typst on the path.
func typstPath() string {
	if path := os.Getenv("REDIX_Typst__Path"); path != "" {
		return path
	}
	return "typst"
}
