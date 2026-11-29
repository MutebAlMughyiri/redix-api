// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package problem

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func answer(handler http.HandlerFunc) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	Traced(handler).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/projects", nil))
	return recorder
}

func TestN16_ARefusalIsProblemDetailsWithItsCodeInDotNetsOrder(t *testing.T) {
	got := answer(func(w http.ResponseWriter, r *http.Request) { Refuse(w, r, 409, "projectClosed") })
	if got.Code != 409 || got.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("%d %s", got.Code, got.Header().Get("Content-Type"))
	}
	pattern := `^\{"type":"https://tools.ietf.org/html/rfc9110#section-15.5.10","title":"Conflict","status":409,"code":"projectClosed","traceId":"00-[0-9a-f]{32}-[0-9a-f]{16}-00"\}$`
	if !regexp.MustCompile(pattern).MatchString(got.Body.String()) {
		t.Errorf("body %s", got.Body)
	}
}

func TestN16_ARefusalOverSomethingCarriesItUnderItsName(t *testing.T) {
	got := answer(func(w http.ResponseWriter, r *http.Request) {
		RefuseOver(w, r, 400, "rowsRefused", "rows", []map[string]string{{"code": "unknownChoice"}})
	})
	var body map[string]any
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != "rowsRefused" || len(body["rows"].([]any)) != 1 || body["title"] != "Bad Request" {
		t.Errorf("body %s", got.Body)
	}
}

func TestN16_R7_ABareNotFoundIsProblemDetailsAsUseStatusCodePagesWroteItWithItsCode(t *testing.T) {
	got := answer(func(w http.ResponseWriter, r *http.Request) { Status(w, r, 404) })
	if !strings.HasPrefix(got.Body.String(), `{"type":"https://tools.ietf.org/html/rfc9110#section-15.5.5","title":"Not Found","status":404,"code":"notFound","traceId":"00-`) {
		t.Errorf("body %s", got.Body)
	}
}

func TestN16_TooManyRequestsHasATitleAndNoTypeAsDotNetAnswered(t *testing.T) {
	got := answer(func(w http.ResponseWriter, r *http.Request) { Status(w, r, 429) })
	if !strings.HasPrefix(got.Body.String(), `{"title":"Too Many Requests","status":429,"code":"tooManyRequests","traceId":`) {
		t.Errorf("body %s", got.Body)
	}
}

func TestN16_R7_AStatusASPNETHasNoDefaultsForHasNeitherTypeNorTitleAndIsFailed(t *testing.T) {
	got := answer(func(w http.ResponseWriter, r *http.Request) { Status(w, r, 418) })
	if !strings.HasPrefix(got.Body.String(), `{"status":418,"code":"failed","traceId":`) {
		t.Errorf("body %s", got.Body)
	}
}

// redix-api #107 step 6, #150 R7: a status answered with no reason of its own carries the code that names it, so the refusals every route shares
// are read by their codes as every other refusal is: signInRequired, forbidden and unsupportedMediaType among them.
func TestR150_R7_EveryBareStatusCarriesTheCodeThatNamesIt(t *testing.T) {
	for status, code := range map[int]string{400: "badRequest", 401: "signInRequired", 403: "forbidden", 404: "notFound", 415: "unsupportedMediaType",
		429: "tooManyRequests", 500: "unexpected", 503: "unavailable"} {
		got := answer(func(w http.ResponseWriter, r *http.Request) { Status(w, r, status) })
		var body map[string]any
		if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil || got.Code != status || body["code"] != code {
			t.Errorf("%d: answered %d %s (%v)", status, got.Code, got.Body, err)
		}
	}
}
