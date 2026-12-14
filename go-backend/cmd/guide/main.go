// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// This command writes the integration guide, one HTML page for a developer integrating with REDIX from outside (redix-api #179): what every
// call shares, written by hand in shared.gohtml (R2, R7); six worked examples, checked against the document (R4, R9); and every route, made from
// internal/apidoc/openapi.json (R1, R3), each refusal code beside the words the app shows for it, read from a database the server's own
// migrations make (R5). The page names the commit it was made from (R8). Run it from go-backend: go run ./cmd/guide -out guide.html.
package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"log"
	"math"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

//go:embed guide.gohtml shared.gohtml
var templates embed.FS

func main() {
	out := flag.String("out", "guide.html", "the file the guide is written to")
	flag.Parse()
	page, err := guide(context.Background())
	if err == nil {
		err = os.WriteFile(*out, page, 0o644)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// guide is the page, made from the document, the words and the commit; refused when the document holds no route or no refusal code it can
// read, or an example names a route or a field it lacks (R9).
func guide(ctx context.Context) ([]byte, error) {
	text, err := os.ReadFile("internal/apidoc/openapi.json")
	if err != nil {
		return nil, fmt.Errorf("%w: run it inside go-backend, beside internal/apidoc", err)
	}
	var document openAPI
	if err := json.Unmarshal(text, &document); err != nil {
		return nil, err
	}
	if len(document.Paths) == 0 {
		return nil, errors.New("the document holds no route: run go generate ./internal/apidoc first")
	}
	if err := checked(document, examples); err != nil {
		return nil, err
	}
	words, err := wordsOf(ctx)
	if err != nil {
		return nil, err
	}
	made, err := exec.Command("git", "log", "-1", "--format=%h %cs").Output()
	if err != nil {
		return nil, fmt.Errorf("reading the commit the guide is made from: %w", err)
	}
	commit, date, _ := strings.Cut(strings.TrimSpace(string(made)), " ")
	shown := pageOf(document, words, commit, date)
	if len(shown.Codes) == 0 {
		return nil, errors.New(`no refusal code read: cmd/openapi no longer writes a refusal as "Refused: code, code.", which refusedCodes reads`)
	}
	layout, err := template.ParseFS(templates, "guide.gohtml", "shared.gohtml")
	if err != nil {
		return nil, err
	}
	var page bytes.Buffer
	err = layout.ExecuteTemplate(&page, "guide.gohtml", shown)
	return page.Bytes(), err
}

// checked refuses an example that names a route, or a body field, the document does not hold, so a renamed route stops the build and not the
// guide (R9).
func checked(document openAPI, examples []example) error {
	var missing []error
	for _, each := range examples {
		for _, call := range each.Calls {
			operation, found := document.Paths[call.Path][strings.ToLower(call.Method)]
			if !found {
				missing = append(missing, fmt.Errorf("example %q: %s %s is no route", each.Title, call.Method, call.Path))
				continue
			}
			fields := document.fieldsOf(operation.body().Schema)
			for _, sent := range call.Body {
				if !slices.ContainsFunc(fields, func(known field) bool { return known.Name == sent.Name }) {
					missing = append(missing, fmt.Errorf("example %q: %s %s has no field %s", each.Title, call.Method, call.Path, sent.Name))
				}
			}
		}
	}
	return errors.Join(missing...)
}

// wording is what the app shows for a refusal code, in English and Arabic.
type wording struct {
	English, Arabic string
}

// wordsOf is every word key's last part, which names a refusal code where the app shows one, with each wording it has. The words are read from a
// database in memory that the server's own migrations make, so the guide says what its commit says and no instance's edits (R5).
func wordsOf(ctx context.Context) (map[string][]wording, error) {
	scratch, err := db.OpenScratch(ctx, math.MaxInt64)
	if err != nil {
		return nil, err
	}
	read := store.New(scratch.DB)
	defer func() { _ = errors.Join(read.Close(), scratch.Close()) }()
	english, englishErr := translations.Words(ctx, read, "en")
	arabic, arabicErr := translations.Words(ctx, read, "ar")
	byCode := map[string][]wording{}
	for key, text := range english {
		code, said := key[strings.LastIndex(key, ".")+1:], wording{English: text, Arabic: arabic[key]}
		if !slices.Contains(byCode[code], said) {
			byCode[code] = append(byCode[code], said)
		}
	}
	return byCode, errors.Join(englishErr, arabicErr)
}
