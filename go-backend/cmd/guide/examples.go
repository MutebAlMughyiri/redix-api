// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package main

import "strings"

// The six worked examples (redix-api #179 R4, G10, G15): the order a system's calls go in, as Go data so checked can refuse one whose route or
// field the document no longer holds. Every id, figure and name in them is made up.

// example is one task, and the calls it takes in their order.
type example struct {
	Title, Says string
	Calls       []call
}

// call is one request of an example: its method, its path as the document writes it, its query, the body fields it sends with their JSON values
// in the order shown, whether they go as a multipart form, and what it answers.
type call struct {
	Method, Path, Query string
	Body                []sent
	Form                bool
	Answers             string
}

// sent is one body field and its JSON value.
type sent struct {
	Name, Value string
}

// Shown is the call's line as the page writes it, under /api/v1.
func (c call) Shown() string {
	shown := c.Method + " /api/v1" + c.Path
	if c.Query != "" {
		shown += "?" + c.Query
	}
	return shown
}

// BodyText is the body as the page shows it: a JSON object, or the form's fields.
func (c call) BodyText() string {
	lines := make([]string, len(c.Body))
	for i, field := range c.Body {
		if c.Form {
			lines[i] = field.Name + ": " + field.Value
		} else {
			lines[i] = `  "` + field.Name + `": ` + field.Value
		}
	}
	if c.Form {
		return "multipart/form-data\n" + strings.Join(lines, "\n")
	}
	return "{\n" + strings.Join(lines, ",\n") + "\n}"
}

// madeUpEntry is the entry the examples record, approve and attach to.
const madeUpEntry = `"6e2d9a14-3b7c-4f85-a0d1-9c4e7b2f5a38"`

var examples = []example{
	{
		Title: "Sign in",
		Says:  "Once, when the system starts for the first time: someone reads it the code from the account's email.",
		Calls: []call{
			{Method: "POST", Path: "/auth/email-code", Body: []sent{{"login", `"erp-system@example.com"`}},
				Answers: "202, whatever the login. The code goes to the account's email."},
			{Method: "POST", Path: "/auth/email-code/finish", Body: []sent{{"login", `"erp-system@example.com"`}, {"install", `"example-erp"`}, {"code", `"4821"`}},
				Answers: "200 with the session: accessToken, accessTokenExpiresAt, refreshToken, permissions and defaultProjectId. Keep the refresh token, and renew before the idle time runs out."},
		},
	},
	{
		Title: "Choose a project",
		Says:  "Every later call names it in its path.",
		Calls: []call{
			{Method: "GET", Path: "/projects", Answers: "200 with the projects the account may read. Keep the id of yours as projectId."},
		},
	},
	{
		Title: "Record and send an entry",
		Says:  "The choices come from the project, then the entry goes in with an id the system chooses, so a retried send lands once.",
		Calls: []call{
			{Method: "GET", Path: "/projects/{projectId}/categories/offered", Query: "itemType=expenses",
				Answers: "200 with each category's items and their tables. Keep an item's id and one of its tables' ids."},
			{Method: "GET", Path: "/projects/{projectId}/accounts/offered", Answers: "200 with the accounts this caller may pay an expense from: those it holds, or every active one with ChargeAnyAccount."},
			{Method: "GET", Path: "/projects/{projectId}/payment-methods/offered", Answers: "200 with the payment methods an entry may choose."},
			{Method: "POST", Path: "/projects/{projectId}/entries", Body: []sent{{"id", madeUpEntry}, {"itemId", `"9a7c1e5b-2d48-4f63-b1a9-7e3c5d2f8b14"`},
				{"tableId", `"c4e81b27-6f3a-4d95-8b2c-1a7f9e3d5c62"`}, {"date", `"2026-12-07"`}, {"amount", "1250.5"},
				{"accountId", `"5d3a9f72-1c8e-4b46-a7d3-8e2b6f4c1a95"`}, {"paymentMethodId", `"e7b25c94-8a1d-4f37-9e6c-3b5a1d8f2c40"`},
				{"description", `"Cement, 40 bags"`}, {"movement", `"plus"`}, {"submit", "true"}},
				Answers: "201 with the entry's id, number, status and amount: the amount as typed, turned by the action of each column the entry sets on, movement minus or a toggle ticked \"true\" in columnValues, so a return is a toggle whose column's action is negate. Movement goes only to a table that asks it. The same id sent again answers 200 with the same fields. A table asking a column the entry lacks is refused requiredColumnMissing; columnValues carries them."},
		},
	},
	{
		Title: "Approve",
		Says:  "Whoever approves reads what waits, then approves several at once.",
		Calls: []call{
			{Method: "GET", Path: "/projects/{projectId}/entries/pending", Answers: "200 with the entries waiting, oldest first."},
			{Method: "POST", Path: "/projects/{projectId}/entries/approve", Body: []sent{{"entryIds", "[" + madeUpEntry + "]"}},
				Answers: "200 with approved, the ids it approved, and failed, each entry it could not approve with its reason, unknownEntry or entryNotPending."},
		},
	},
	{
		Title: "Attach a file",
		Says:  "The file is uploaded first, then put on the entry.",
		Calls: []call{
			{Method: "POST", Path: "/projects/{projectId}/attachments", Body: []sent{{"file", "invoice-1045.pdf"}}, Form: true,
				Answers: "201 with the file's id, fileName, contentType and sizeBytes; the same file sent again answers 200 with the one kept."},
			{Method: "POST", Path: "/projects/{projectId}/entries/{entryId}/invoice", Body: []sent{{"attachmentId", `"2f9d6b31-7e4a-4c58-9b1f-6a3d8c5e2b74"`}},
				Answers: "200 with the entry's id, number and status."},
		},
	},
	{
		Title: "Read a report",
		Says:  "A periodic report is read as it was issued.",
		Calls: []call{
			{Method: "GET", Path: "/projects/{projectId}/periodic-reports", Answers: "200 with each report's number, when it was issued and its expenses."},
			{Method: "GET", Path: "/projects/{projectId}/periodic-reports/{number}/pdf", Answers: "200 with the report as a PDF."},
		},
	},
}
