// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package projectfile brings a project's file into REDIX and writes one (UC-071, FR-57, BR-43, redix-api #193 R13): a project's tables - its
// categories, items, sub-tables, column sets, lists, payment methods, suppliers and bank accounts - leave one project in a file and enter another,
// which gains what it lacks and loses nothing; and a project that lived in Excel comes in at once, its rows too. Every part goes through the owner
// that takes it by hand, inside one change. An import holds no rule of its own: it reads the file, finds or adds each part, and asks the owners;
// one refusal anywhere saves nothing.
package projectfile

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
)

// What a REDIX project file says it is, and the one version of it this API reads and writes (D14).
const (
	formatName = "redix.project"
	version    = 2
)

// file is a project's file (redix-api #130, #132, #193): the lists and the column sets its items ask with, its lines with their items and tables,
// its bank accounts, payment methods and suppliers; and, for a project that lived elsewhere, its tables' rows, what each account really held and
// the report they were written from. Every part names another by its name. What is worked out is not in it.
type file struct {
	Format         string              `json:"format"`
	Version        int                 `json:"version"`
	Project        string              `json:"project"`
	Report         fileReport          `json:"report,omitzero"`
	Lists          []fileList          `json:"lists"`
	ColumnSets     []fileSet           `json:"columnSets"`
	Categories     []fileCategory      `json:"categories"`
	Accounts       []fileAccount       `json:"accounts"`
	PaymentMethods []filePaymentMethod `json:"paymentMethods"`
	Suppliers      []fileSupplier      `json:"suppliers"`
}

// fileReport is the report a project file was written from (D9): the number, 0 for none, and the date and time in Saudi Arabia.
type fileReport struct {
	Number int64  `json:"number"`
	Date   string `json:"date"`
	Time   string `json:"time"`
}

// at is when the report was issued: its date and time read in the zone of the project the file comes into (redix-app #107); false when they are
// not a date and a time.
func (r fileReport) at(zone string) (moment.Moment, bool) {
	local, err := time.ParseInLocation("2006-01-02 15:04", r.Date+" "+r.Time, zones.Location(zone))
	if err != nil || len(r.Date) != 10 || len(r.Time) != 5 {
		return moment.Moment{}, false
	}
	return moment.Of(local), true
}

// fileList is one of the project's lists with its choices.
type fileList struct {
	Name    string       `json:"name"`
	Choices []fileChoice `json:"choices"`
}

type fileChoice struct {
	Name       string         `json:"name"`
	Sign       structure.Sign `json:"sign,omitzero"`
	IsDisabled bool           `json:"isDisabled,omitzero"`
}

// fileSet is one of the project's column sets with its columns in order.
type fileSet struct {
	Name    string       `json:"name"`
	Columns []fileColumn `json:"columns"`
}

// fileColumn is a column of a set: what it holds, and the list it offers when it holds one.
type fileColumn struct {
	Name          string          `json:"name"`
	Holds         structure.Holds `json:"holds"`
	List          string          `json:"list,omitzero"`
	IsRequired    bool            `json:"isRequired"`
	ShowInReports bool            `json:"showInReports"`
}

// fileCategory is a line of the project: a main category with its items, or, with no name, an item standing alone (R19).
type fileCategory struct {
	Name       string     `json:"name"`
	IsRevenue  bool       `json:"isRevenue"`
	IsDisabled bool       `json:"isDisabled,omitzero"`
	Items      []fileItem `json:"items"`
}

// fileItem is an item: its type, the column sets its type needs, and its tables but its general one, unless that one has rows.
type fileItem struct {
	Name                  string             `json:"name"`
	Type                  structure.ItemType `json:"type"`
	IsDisabled            bool               `json:"isDisabled,omitzero"`
	ColumnSet             string             `json:"columnSet,omitzero"`
	ContractsColumnSet    string             `json:"contractsColumnSet,omitzero"`
	ShowsTablePercentages bool               `json:"showsTablePercentages,omitzero"`
	Tables                []fileTable        `json:"tables"`
}

// fileTable is a table of an item: its name - the item's own for its general table, a contractor's for a contract's payments, a partner's for a
// partner's capital -, what its entries are, and its rows; a contract's payments carry what was agreed, a number, or nothing for an open value.
type fileTable struct {
	Name           string             `json:"name"`
	Kind           structure.ItemType `json:"kind,omitzero"`
	ContractAmount json.RawMessage    `json:"contractAmount,omitzero"`
	Rows           []fileRow          `json:"rows,omitzero"`
}

// fileRow is a row of a table: a value under each column's name - of a list, its choice's name.
type fileRow map[string]json.RawMessage

// fileAccount is an account by its name, and what it really held at the file's report (D11), as written. A cash custody belongs to a person of one
// project, so a file names one only for what it held (D12).
type fileAccount struct {
	Name          string               `json:"name"`
	Type          accounts.AccountType `json:"type,omitzero"`
	IsDisabled    bool                 `json:"isDisabled,omitzero"`
	ActualBalance json.RawMessage      `json:"actualBalance,omitzero"`
}

// filePaymentMethod is a payment method and the accounts it pays from by name (D13).
type filePaymentMethod struct {
	Name       string   `json:"name"`
	IsDisabled bool     `json:"isDisabled,omitzero"`
	PaysFrom   []string `json:"paysFrom"`
}

// fileSupplier is a supplier of the register, with the item it is usually paid for.
type fileSupplier struct {
	Name        string          `json:"name"`
	VatNumber   string          `json:"vatNumber,omitzero"`
	Mobile      string          `json:"mobile,omitzero"`
	IsDisabled  bool            `json:"isDisabled,omitzero"`
	DefaultItem fileDefaultItem `json:"defaultItem,omitzero"`
}

// fileDefaultItem is an item by its name and its main category's, "" for one standing alone.
type fileDefaultItem struct {
	Category string `json:"category"`
	Name     string `json:"name"`
}

// records says whether the file brings money in, not tables alone: a row, a contract, a partner, what an account held, or a report. Such a file
// comes into a project holding no entry, by whoever may do all that by hand (D10).
func (f file) records() bool {
	return f.Report.Number > 0 || slices.ContainsFunc(f.Accounts, func(account fileAccount) bool { return len(account.ActualBalance) > 0 }) ||
		slices.ContainsFunc(f.Categories, func(category fileCategory) bool {
			return slices.ContainsFunc(category.Items, func(item fileItem) bool {
				return slices.ContainsFunc(item.Tables, func(table fileTable) bool {
					return len(table.Rows) > 0 || table.Kind == structure.ContractorPayments || table.Kind == structure.Capital
				})
			})
		})
}

// textOf is a value as the file wrote it: a text trimmed, a number as written, anything else empty.
func textOf(value json.RawMessage) string {
	var text string
	if json.Unmarshal(value, &text) == nil {
		return strings.TrimSpace(text)
	}
	var number json.Number
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.UseNumber()
	if decoder.Decode(&number) == nil {
		return string(value)
	}
	return ""
}

// read reads text as a project file (AC-57.9): one that does not say it is a REDIX project file of this version, or is not laid out as one, a
// report with no date and time among it, answers notAProjectFile, and one of a newer version newerVersion, both before anything else is read. An
// older file is not read (D14).
func read(text []byte) (file, error) {
	var header struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if json.Unmarshal(text, &header) != nil || header.Format != formatName || header.Version < version {
		return file{}, changes.Refuse(http.StatusBadRequest, "notAProjectFile")
	}
	if header.Version > version {
		return file{}, changes.Refuse(http.StatusBadRequest, "newerVersion")
	}
	var read file
	if json.Unmarshal(text, &read) != nil {
		return file{}, changes.Refuse(http.StatusBadRequest, "notAProjectFile")
	}
	if _, timed := read.Report.at(zones.Riyadh); read.Report.Number > 0 && !timed {
		return file{}, changes.Refuse(http.StatusBadRequest, "notAProjectFile")
	}
	return read, nil
}
