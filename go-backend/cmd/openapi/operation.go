// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import (
	"cmp"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

func (r *route) operation(g *generator) map[string]any {
	summary, description := firstSentence(r.description), strings.Join(strings.Fields(r.description), " ")
	if r.access != "" {
		description += "\n\nAccess: " + r.access + r.alsoChecked() + "."
	}
	operation := map[string]any{"tags": []string{r.tag}, "summary": summary, "description": description, "responses": r.responses(g)}
	if r.access == "" {
		operation["security"] = []any{}
	}
	var parameters []any
	for _, value := range routeValue.FindAllStringSubmatch(r.path, -1) {
		parameters = append(parameters, map[string]any{"name": value[1], "in": "path", "required": true, "schema": pathSchemas[value[2]]})
	}
	for _, name := range r.query {
		parameters = append(parameters, map[string]any{"name": name, "in": "query", "schema": map[string]any{"type": "string"}})
	}
	for _, name := range r.lists {
		parameters = append(parameters, map[string]any{"name": name, "in": "query", "schema": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}})
	}
	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}
	switch {
	case r.request != nil:
		operation["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": g.schema(r.request)}}}
	case len(r.form) > 0:
		fields := map[string]any{}
		for _, name := range r.form {
			fields[name] = map[string]any{"type": "string"}
		}
		if _, file := fields["file"]; file {
			fields["file"] = map[string]any{"type": "string", "format": "binary"}
		}
		operation["requestBody"] = map[string]any{"required": true, "content": map[string]any{"multipart/form-data": map[string]any{"schema": map[string]any{"type": "object", "properties": fields}}}}
	}
	return operation
}

// alsoChecked is the permissions the route's rule checks beyond its gate's, as its access line names them: a route gated by ReadProject that
// records a purchase checks RecordEntries too (redix-api #76 row 482).
func (r *route) alsoChecked() string {
	checks := slices.DeleteFunc(slices.Clone(r.checks), func(name string) bool { return name == r.gate })
	if len(checks) == 0 {
		return ""
	}
	sort.Strings(checks)
	return "; its rule also checks " + strings.Join(checks, ", ")
}

// path is the route's path as OpenAPI writes it, its values without their constraints: "/projects/{projectId}".
func (r *route) openPath() string { return routeValue.ReplaceAllString(r.path, "{$1}") }

var routeValue = regexp.MustCompile(`\{(\w+)(?::(guid|int))?}`)

// pathSchemas is a path value's schema by the type its route gives it, each one routeValue reads: any text, a GUID or a whole number.
var pathSchemas = map[string]map[string]any{"": {"type": "string"}, "guid": {"type": "string", "format": "uuid"}, "int": {"type": "integer"}}

func (r *route) responses(g *generator) map[string]any {
	responses := map[string]any{}
	for status, answer := range r.answers {
		response := map[string]any{"description": statusText(status)}
		if status == 200 && len(r.reasons) > 0 {
			sort.Strings(r.reasons)
			response["description"] = "OK. Refused per row: " + strings.Join(r.reasons, ", ") + "."
		}
		if answer != nil {
			response["content"] = map[string]any{"application/json": map[string]any{"schema": g.schema(answer)}}
		}
		responses[strconv.Itoa(status)] = response
	}
	if _, answered := r.answers[200]; len(r.contentTypes) > 0 && !answered {
		content := map[string]any{}
		for _, contentType := range r.contentTypes {
			schema := map[string]any{"type": "string", "format": "binary"}
			switch {
			case strings.HasPrefix(contentType, "text/"):
				schema = map[string]any{"type": "string"}
			case contentType == "application/json":
				schema = map[string]any{}
			}
			content[contentType] = map[string]any{"schema": schema}
		}
		responses["200"] = map[string]any{"description": statusText(200), "content": content}
	}
	if len(responses) == 0 {
		responses["200"] = map[string]any{"description": statusText(200)}
	}
	for status, codes := range r.refusals {
		sort.Strings(codes)
		description := "Refused, with problem details."
		if len(codes) > 0 {
			description = "Refused: " + strings.Join(codes, ", ") + "."
		}
		responses[strconv.Itoa(status)] = map[string]any{"description": description, "content": problemContent}
	}
	responses["default"] = map[string]any{"description": "Problem details, with the failure's code and trace id (redix-api #150).", "content": problemContent}
	return responses
}

var problemContent = map[string]any{"application/problem+json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/problem"}}}

// statusTexts says what an answer's status means where its number alone does not.
var statusTexts = map[int]string{200: "OK.", 201: "Created.", 202: "Accepted; the work goes on after the answer.", 204: "Done; nothing to answer."}

func statusText(status int) string { return cmp.Or(statusTexts[status], strconv.Itoa(status)+".") }

// firstSentence is a doc comment's first sentence, which says what the route does.
func firstSentence(doc string) string {
	doc = strings.Join(strings.Fields(doc), " ")
	if end := strings.Index(doc, ". "); end >= 0 {
		return doc[:end+1]
	}
	return doc
}
