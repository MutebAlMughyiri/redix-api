// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	_ "embed"
	"net/http"
	"regexp"
)

// copyTheCode copies the copy page's code and then says so; where the browser refuses a page that has not been tapped, nothing shows until the
// button is (redix-api #191 G9).
const copyTheCode = `navigator.clipboard.writeText(document.getElementById('copyCode.code').textContent)` +
	`.then(() => { document.getElementById('copyCode.copied').hidden = false }, () => {})`

// aCode is what a code may be: digits alone, no more than eight, so the page shows nothing else.
var aCode = regexp.MustCompile(`^[0-9]{1,8}$`)

// CopyCodePage is the page a mail's Copy code button opens, on the API's own address, which every instance has (redix-api #191 D4, D5): the code
// in its address, in the mail's language. It reads and keeps nothing of the code, so production's serves every instance's mails.
func CopyCodePage(parts Parts) http.HandlerFunc {
	return newSite(parts).copyCode
}

// copyCode answers the page for the code in the path, in English or else Arabic, as the mails fall back; anything but a code is not found.
func (s site) copyCode(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !aCode.MatchString(code) {
		http.NotFound(w, r)
		return
	}
	p, err := s.pageIn(r, languageCarried(r.URL.Query().Get("language")))
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, copyCodePage(p, code))
}

//go:embed mail-logo.png
var mailLogo []byte

// MailLogo is the logo Resend's templates draw, the app icon at 96 pixels, on the API's own address (redix-api #191 D6).
func MailLogo(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(mailLogo)
}
