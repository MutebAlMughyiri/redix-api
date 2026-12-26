// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package projectfile brings a project's file into REDIX and writes one (UC-071, FR-57, BR-43, redix-api #193 R13): a project's tables - its
// columns, categories, items, tables, payment methods, suppliers and bank accounts - leave one project in a file and enter another,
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

// What a REDIX project file says it is, and the one version of it this API reads and writes (D14): 6 since the partners' equity is built into every
// project, its items on their own side and a partner's table naming its capital table (redix-api #226 G8).
const (
	formatName = "redix.project"
	version    = 6
)

// file is a project's file (redix-api #130, #132, #193, #196): the columns its tables tick, its lines with their items and tables,
// its bank accounts, payment methods and suppliers; and, for a project that lived elsewhere, its tables' rows, what each account really held and
// the report they were written from. Every part names another by its name. What is worked out is not in it.
type file struct {
	Format         string              `json:"format"`
	Version        int                 `json:"version"`
	Project        string              `json:"project"`
	Report         fileReport          `json:"report,omitzero"`
	Columns        []fileColumn        `json:"columns"`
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

// fileColumn is one of the project's columns, in their order: what it holds, whether reports print it, and a list column's choices (redix-api #196
// D4).
type fileColumn struct {
	Name          string          `json:"name"`
	Holds         structure.Holds `json:"holds"`
	ShowInReports bool            `json:"showInReports"`
	Choices       []fileChoice    `json:"choices,omitzero"`
}

type fileChoice struct {
	Name       string `json:"name"`
	IsDisabled bool   `json:"isDisabled,omitzero"`
}

// fileCategory is a line of the project: a main category with its items, or, with no name, an item standing alone (R19).
type fileCategory struct {
	Name       string     `json:"name"`
	IsRevenue  bool       `json:"isRevenue"`
	IsDisabled bool       `json:"isDisabled,omitzero"`
	Items      []fileItem `json:"items"`
}

// side is the side the category is on, revenue or expenses, the only two a category has (redix-api #226).
func (c fileCategory) side() structure.Side {
	if c.IsRevenue {
		return structure.Revenue
	}
	return structure.Expenses
}

// fileItem is an item: the side it is on, and its tables (redix-api #193 G20); the built-in items of the partners' equity are on their own side,
// standing alone, by the names every project gives them (redix-api #226 G8).
type fileItem struct {
	Name       string         `json:"name"`
	Side       structure.Side `json:"side"`
	IsDisabled bool           `json:"isDisabled,omitzero"`
	Tables     []fileTable    `json:"tables"`
}

// fileTable is a table of an item: its kind, its name, the columns it ticks by name and its rows; a contract carries what was agreed, a number, or
// nothing while none is set (redix-api #197), and a partner's table in «توزيعات الأرباح» the name of the table in «رأس المال» it is for (redix-api
// #226 G8).
type fileTable struct {
	Name           string              `json:"name"`
	Kind           structure.TableKind `json:"kind,omitzero"`
	Columns        []fileTick          `json:"columns"`
	ContractAmount json.RawMessage     `json:"contractAmount,omitzero"`
	CapitalTable   string              `json:"capitalTable,omitzero"`
	Rows           []fileRow           `json:"rows,omitzero"`
}

// fileTick is a column a table ticks, by its name, and whether the table's entries must give it (redix-api #196 R8).
type fileTick struct {
	Name       string `json:"name"`
	IsRequired bool   `json:"isRequired,omitzero"`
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

// fileSupplier is a supplier of the register.
type fileSupplier struct {
	Name       string `json:"name"`
	VatNumber  string `json:"vatNumber,omitzero"`
	Mobile     string `json:"mobile,omitzero"`
	IsDisabled bool   `json:"isDisabled,omitzero"`
}

// records says whether the file brings money in, not tables alone: a row, a contract, what an account held, or a report. Such a file
// comes into a project holding no entry, by whoever may do all that by hand (D10).
func (f file) records() bool {
	return f.Report.Number > 0 || slices.ContainsFunc(f.Accounts, func(account fileAccount) bool { return len(account.ActualBalance) > 0 }) ||
		slices.ContainsFunc(f.Categories, func(category fileCategory) bool {
			return slices.ContainsFunc(category.Items, func(item fileItem) bool {
				return slices.ContainsFunc(item.Tables, func(table fileTable) bool {
					return len(table.Rows) > 0 || table.Kind != structure.NamedTable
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

// read reads content as a project file, a workbook as readWorkbook reads it in the words says (redix-api #199 D1), with the rows it lists; a report
// with no date and time among it is notAProjectFile.
func read(content []byte, says arabic) (read file, refused []Refusal, err error) {
	if isWorkbook(content) {
		read, refused, err = readWorkbook(content, says)
	} else {
		read, err = readJSON(content)
	}
	if err != nil {
		return read, refused, err
	}
	if _, timed := read.Report.at(zones.Riyadh); read.Report.Number > 0 && !timed {
		return read, refused, changes.Refuse(http.StatusBadRequest, "notAProjectFile")
	}
	return read, refused, nil
}

// readJSON reads text as a JSON project file (AC-57.9): one that does not say it is a REDIX project file, or is not laid out as one, answers
// notAProjectFile, one of a newer version newerVersion, and one of an older version, whose tables named column sets, projectFileTooOld, all before
// anything else is read: an older file is not read (D14, redix-api #196 D9).
func readJSON(text []byte) (file, error) {
	var header struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if json.Unmarshal(text, &header) != nil || header.Format != formatName {
		return file{}, changes.Refuse(http.StatusBadRequest, "notAProjectFile")
	}
	if header.Version > version {
		return file{}, changes.Refuse(http.StatusBadRequest, "newerVersion")
	}
	if header.Version < version {
		return file{}, changes.Refuse(http.StatusBadRequest, "projectFileTooOld")
	}
	var read file
	if json.Unmarshal(text, &read) != nil {
		return file{}, changes.Refuse(http.StatusBadRequest, "notAProjectFile")
	}
	return read, nil
}
