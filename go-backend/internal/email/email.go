// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package email sends what REDIX emails - a code to sign in or to confirm an email, a notice the bell told (redix-api #124) and the welcome to
// a project (redix-api #219) - as one of Resend's templates in its reader's language (redix-api #127, #190, #191). The template owns its look;
// REDIX names it and hands it its variables, the logo and any other picture it draws. Sending waits on the network or a file, so it runs after the change that made the mail has committed (R14).
package email

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/base64"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/google/uuid"
)

// Kind is a mail: its template at the mail provider in Arabic and in English, as the instance's settings name them, so a move to another provider
// changes only those rows (redix-api #191 D1, the owner, 11 Dec 2026).
type Kind struct {
	Arabic, English string
}

// Template is k's template in language: English for en, Arabic for any other, as REDIX's mails have always fallen back (AC-02.10, #191 R8).
func (k Kind) Template(language string) string {
	if language == "en" {
		return k.English
	}
	return k.Arabic
}

// Mails are REDIX's mails: the two that carry a code, to sign in (UC-002) and to confirm a new email (UC-010); the notice, a notification
// the bell told, as its TITLE, TEXT and LINK (redix-api #124 D4); and the welcome, the notice of a person New user added, which also carries the
// server's web address and the app's store badges, WEB, IPHONE, ANDROID and HUAWEI (redix-api #219).
type Mails struct {
	SignIn, Confirm, Notice, Welcome Kind
}

// Sender delivers one mail: the template named, with its variables, such as a code's CODE (redix-api #124 D9), and the pictures it draws
// besides the logo.
type Sender interface {
	Deliver(ctx context.Context, to, template string, variables map[string]string, pictures ...Picture) error
}

// Picture is an image a mail carries inside, which its template draws as cid: and its content id: a picture on a server's address shows only
// where that server answers, and Gmail hides one written into the page (the owner, 11 Dec 2026, #191).
type Picture struct {
	Filename, ContentID string
	Content             []byte
}

// SenderOf is the sender the settings name: Resend when the instance holds a Resend key, otherwise the folder, as on the owner's PC (#191 D7).
// url, when set, stands for Resend's address, as the tests' stand-in answers it (redix-api #141); "" is Resend's own.
func SenderOf(resendKey, from, url, folder string) Sender {
	if resendKey != "" {
		return Resend{Key: resendKey, From: from, URL: cmp.Or(url, "https://api.resend.com")}
	}
	return Folder{Path: folder}
}

// Resend hands each mail to Resend's API, which fills the named template, signs it for the sender's name and delivers it (redix-api #191 D7).
type Resend struct {
	Key, From, URL string
}

// resendClient gives up after 10 seconds, so a slow Resend holds nothing for long; the person asks for another code (#191 G4).
var resendClient = &http.Client{Timeout: 10 * time.Second}

// resendMail is the body of Resend's POST /emails for a template.
type resendMail struct {
	From        string             `json:"from"`
	To          []string           `json:"to"`
	Template    resendTemplate     `json:"template"`
	Attachments []resendAttachment `json:"attachments"`
}

// resendAttachment is a file sent with a mail; its content id lets the template show it in place, as cid:.
type resendAttachment struct {
	Filename  string `json:"filename"`
	Content   string `json:"content"`
	ContentID string `json:"content_id"`
}

var (
	//go:embed logo.png
	logo []byte
	//go:embed app-store.png
	appStore []byte
	//go:embed google-play-ar.png
	googlePlayArabic []byte
	//go:embed google-play-en.png
	googlePlayEnglish []byte
)

// theLogo is REDIX's logo, the app icon at 96 pixels, inside every mail, which the templates draw as cid:redix-logo.
var theLogo = Picture{Filename: "redix.png", ContentID: "redix-logo", Content: logo}

// StoreBadges are the stores' own badges the welcome draws, in language as Template chooses it (redix-api #219, the owner, 14 Dec 2026): Apple's,
// which its badge service gives in English only, as cid:app-store, and Google's in the reader's language as cid:google-play. AppGallery's comes
// from the owner's AppGallery Connect account once it exists.
func StoreBadges(language string) []Picture {
	googlePlay := Picture{Filename: "google-play.png", ContentID: "google-play", Content: googlePlayArabic}
	if language == "en" {
		googlePlay.Content = googlePlayEnglish
	}
	return []Picture{{Filename: "app-store.png", ContentID: "app-store", Content: appStore}, googlePlay}
}

// resendTemplate names a published template, by its id or its alias, with the values of its variables.
type resendTemplate struct {
	ID        string            `json:"id"`
	Variables map[string]string `json:"variables"`
}

// Deliver asks Resend to send template from REDIX to the address to, filled with variables, the logo and pictures inside. The error names Resend's answer
// and the template, never the key.
func (r Resend) Deliver(ctx context.Context, to, template string, variables map[string]string, pictures ...Picture) error {
	var attachments []resendAttachment
	for _, picture := range append([]Picture{theLogo}, pictures...) {
		attachments = append(attachments, resendAttachment{Filename: picture.Filename, Content: base64.StdEncoding.EncodeToString(picture.Content),
			ContentID: picture.ContentID})
	}
	body, err := encode.JSON(resendMail{From: "REDIX <" + r.From + ">", To: []string{to},
		Template: resendTemplate{ID: template, Variables: variables}, Attachments: attachments})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.URL+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+r.Key)
	request.Header.Set("Content-Type", "application/json")
	answer, err := resendClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode/100 != 2 {
		return fmt.Errorf("email: Resend answered %s for template %s", answer.Status, template)
	}
	return nil
}

// Folder keeps each mail as a file instead of sending it, where no Resend key is set: to whom, which template, the pictures it draws besides the
// logo by their content ids, and each variable on its own line as NAME: value, in name order, which the test repositories read
// (FolderEmailSender, redix-api #191 R10, #124 D9, #219).
type Folder struct {
	Path string
}

// Deliver writes the mail to its own file in the folder.
func (f Folder) Deliver(_ context.Context, to, template string, variables map[string]string, pictures ...Picture) error {
	if err := os.MkdirAll(f.Path, 0o755); err != nil {
		return err
	}
	var drawn []string
	for _, picture := range pictures {
		drawn = append(drawn, picture.ContentID)
	}
	var text strings.Builder
	text.WriteString("To: " + to + "\nTemplate: " + template + "\nPictures: " + strings.Join(drawn, ", ") + "\n\n")
	for _, name := range slices.Sorted(maps.Keys(variables)) {
		text.WriteString(name + ": " + variables[name] + "\n")
	}
	name := strings.ReplaceAll(uuid.Must(uuid.NewV7()).String(), "-", "") + ".txt"
	return os.WriteFile(filepath.Join(f.Path, name), []byte(text.String()), 0o644)
}
