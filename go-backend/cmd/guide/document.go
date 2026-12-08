// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The document as the guide reads it, and the page made from it (redix-api #179 R1, R3, G6, G9): the routes grouped by tag in reading order,
// each with its access, parameters, body fields and answers, a refusal's codes linked to the codes table; and every shape a field names.

// openAPI is what the guide reads of the document cmd/openapi generates.
type openAPI struct {
	Paths      map[string]map[string]operation `json:"paths"`
	Components struct {
		Schemas map[string]schema `json:"schemas"`
	} `json:"components"`
}

// operation is one route of the document. Security is present, as an empty list, only on a route open without a session.
type operation struct {
	Tags        []string            `json:"tags"`
	Description string              `json:"description"`
	Parameters  []parameter         `json:"parameters"`
	Responses   map[string]response `json:"responses"`
	Security    json.RawMessage     `json:"security"`
	RequestBody struct {
		Content map[string]media `json:"content"`
	} `json:"requestBody"`
}

type parameter struct {
	Name     string `json:"name"`
	In       string `json:"in"`
	Required bool   `json:"required"`
	Schema   schema `json:"schema"`
}

type media struct {
	Schema schema `json:"schema"`
}

type response struct {
	Description string           `json:"description"`
	Content     map[string]media `json:"content"`
}

// schema is a JSON Schema as cmd/openapi writes it. Items and AdditionalProperties are read when asked, as itemsOf and valuesOf.
type schema struct {
	Type                 string            `json:"type"`
	Format               string            `json:"format"`
	Ref                  string            `json:"$ref"`
	Properties           map[string]schema `json:"properties"`
	Required             []string          `json:"required"`
	Enum                 []any             `json:"enum"`
	Items                json.RawMessage   `json:"items"`
	AdditionalProperties json.RawMessage   `json:"additionalProperties"`
}

// bodySent is a route's request body: its content type and schema, both empty for a route that reads none.
type bodySent struct {
	ContentType string
	Schema      schema
}

// body is the request body the route reads.
func (o operation) body() bodySent {
	for contentType, content := range o.RequestBody.Content {
		return bodySent{ContentType: contentType, Schema: content.Schema}
	}
	return bodySent{}
}

// within is a schema written inside another, an array's items or a map's values; empty when none is written, or when it is only true.
func within(raw json.RawMessage) schema {
	var inner schema
	_ = json.Unmarshal(raw, &inner)
	return inner
}

// shapeName is the component a reference names.
func shapeName(ref string) string { return strings.TrimPrefix(ref, "#/components/schemas/") }

// typeOf says what a value is in words, with the anchor of the shape it names, if any.
func typeOf(s schema) (text, link string) {
	switch {
	case s.Ref != "":
		name := shapeName(s.Ref)
		return name, "#shape-" + name
	case s.Type == "array":
		text, link = typeOf(within(s.Items))
		return "array of " + text, link
	case len(s.Enum) > 0:
		values := make([]string, len(s.Enum))
		for i, value := range s.Enum {
			values[i] = fmt.Sprint(value)
		}
		return "one of " + strings.Join(values, ", "), ""
	case len(s.AdditionalProperties) > 0:
		text, link = typeOf(within(s.AdditionalProperties))
		return "map of " + text, link
	case s.Format != "":
		return s.Type + ", " + s.Format, ""
	case s.Type == "":
		return "any", ""
	}
	return s.Type, ""
}

// field is one field of a shape, a body or a route's parameters, as the page lists it.
type field struct {
	Name, In, Type, Link string
	Required             bool
}

// fieldsOf is the fields of s, a reference read one level down to its shape: the required first, then by name (G9).
func (d openAPI) fieldsOf(s schema) []field {
	if s.Ref != "" {
		s = d.Components.Schemas[shapeName(s.Ref)]
	}
	fields := make([]field, 0, len(s.Properties))
	for name, property := range s.Properties {
		text, link := typeOf(property)
		fields = append(fields, field{Name: name, Type: text, Link: link, Required: slices.Contains(s.Required, name)})
	}
	slices.SortFunc(fields, func(a, b field) int {
		switch {
		case a.Required == b.Required:
			return strings.Compare(a.Name, b.Name)
		case a.Required:
			return -1
		}
		return 1
	})
	return fields
}

// answer is one status a route answers: its content, or the codes it is refused with.
type answer struct {
	Status, Says, ContentType, Type, Link string
	Codes                                 []string
}

// refusedCodes is the codes an answer's description names, as cmd/openapi writes them: a refusal's "Refused: entryExists,
// invoiceAlreadyAttached.", and a 200's rows "OK. Refused per row: entryNotPending, unknownEntry."
func refusedCodes(description string) []string {
	_, named, refused := strings.Cut(description, "Refused: ")
	if !refused {
		_, named, refused = strings.Cut(description, "Refused per row: ")
	}
	if !refused {
		return nil
	}
	return strings.Split(strings.TrimSuffix(named, "."), ", ")
}

// route is one operation as the page shows it.
type route struct {
	Method, Path, Anchor, Text, Access string
	Parameters, Fields                 []field
	Body                               bodySent
	BodyType, BodyLink                 string
	Answers                            []answer
}

// routeOf is the operation method path of the document as the page shows it: its own words, its access, and what the document says it reads
// and answers; the default answer is the shared part's, said once there (G8).
func (d openAPI) routeOf(method, path string, o operation) route {
	text, access, _ := strings.Cut(o.Description, "\n\nAccess: ")
	if len(o.Security) > 0 {
		access = "open, with no session."
	}
	r := route{Method: strings.ToUpper(method), Path: "/api/v1" + path, Text: text, Access: access, Body: o.body()}
	r.Anchor = strings.ToLower(r.Method) + strings.NewReplacer("/", "-", "{", "", "}", "", ".", "-").Replace(path)
	for _, p := range o.Parameters {
		text, link := typeOf(p.Schema)
		r.Parameters = append(r.Parameters, field{Name: p.Name, In: p.In, Type: text, Link: link, Required: p.Required})
	}
	if r.Body.ContentType != "" {
		r.BodyType, r.BodyLink = typeOf(r.Body.Schema)
		r.Fields = d.fieldsOf(r.Body.Schema)
	}
	for status, said := range o.Responses {
		if status == "default" {
			continue
		}
		a := answer{Status: status, Says: said.Description, Codes: refusedCodes(said.Description)}
		for contentType, content := range said.Content {
			a.ContentType = contentType
			a.Type, a.Link = typeOf(content.Schema)
		}
		r.Answers = append(r.Answers, a)
	}
	slices.SortFunc(r.Answers, func(a, b answer) int { return strings.Compare(a.Status, b.Status) })
	return r
}

// group is one tag's routes, and what the page says of them all: only apidoc's are not served everywhere (G6).
type group struct {
	Tag, Note string
	Routes    []route
}

// notes is what the page says of a tag's routes as a whole.
var notes = map[string]string{"apidoc": "Served on Dev and qa only; production serves neither."}

// readingOrder is the tags a developer meets first, in the order a system uses them; the rest follow by name (G6).
var readingOrder = []string{"auth", "projects", "structure", "entries", "accounts", "contracts", "suppliers", "attachments", "reports"}

// rankOf is a tag's place in reading order, the tags not in it after every one that is.
func rankOf(tag string) int {
	if at := slices.Index(readingOrder, tag); at >= 0 {
		return at
	}
	return len(readingOrder)
}

// codeWords is one refusal code with the statuses it comes with and every wording the app has for it (R5, G4).
type codeWords struct {
	Code     string
	Statuses []string
	Wordings []wording
}

// shape is one component of the document with its fields.
type shape struct {
	Name   string
	Fields []field
	Type   string
}

// page is everything the guide shows.
type page struct {
	Commit, Date          string
	Operations, InProject int
	Groups                []group
	Examples              []example
	Codes                 []codeWords
	Shapes                []shape
}

// pageOf is the guide of document, its codes worded by words, made from commit on date.
func pageOf(document openAPI, words map[string][]wording, commit, date string) page {
	p := page{Commit: commit, Date: date, Examples: examples}
	byTag := map[string][]route{}
	statusesOf := map[string][]string{}
	for path, operations := range document.Paths {
		for method, o := range operations {
			r := document.routeOf(method, path, o)
			byTag[o.Tags[0]] = append(byTag[o.Tags[0]], r)
			p.Operations++
			if strings.HasPrefix(path, "/projects/{projectId}/") {
				p.InProject++
			}
			for _, a := range r.Answers {
				for _, code := range a.Codes {
					if !slices.Contains(statusesOf[code], a.Status) {
						statusesOf[code] = append(statusesOf[code], a.Status)
					}
				}
			}
		}
	}
	for tag, routes := range byTag {
		slices.SortFunc(routes, func(a, b route) int {
			return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Method, b.Method))
		})
		p.Groups = append(p.Groups, group{Tag: tag, Note: notes[tag], Routes: routes})
	}
	slices.SortFunc(p.Groups, func(a, b group) int {
		return cmp.Or(cmp.Compare(rankOf(a.Tag), rankOf(b.Tag)), strings.Compare(a.Tag, b.Tag))
	})
	for code, statuses := range statusesOf {
		said := slices.Clone(words[code])
		slices.SortFunc(said, func(a, b wording) int { return strings.Compare(a.English, b.English) })
		slices.SortFunc(statuses, func(a, b string) int { return cmp.Compare(number(a), number(b)) })
		p.Codes = append(p.Codes, codeWords{Code: code, Statuses: statuses, Wordings: said})
	}
	slices.SortFunc(p.Codes, func(a, b codeWords) int { return strings.Compare(a.Code, b.Code) })
	for name, s := range document.Components.Schemas {
		text, _ := typeOf(s)
		p.Shapes = append(p.Shapes, shape{Name: name, Fields: document.fieldsOf(s), Type: text})
	}
	slices.SortFunc(p.Shapes, func(a, b shape) int { return strings.Compare(a.Name, b.Name) })
	return p
}

// number is a status as a number, for ordering.
func number(status string) int {
	n, _ := strconv.Atoi(status)
	return n
}
