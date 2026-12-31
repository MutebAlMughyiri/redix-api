// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"bytes"
	"cmp"
	"encoding/json"
	"maps"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/stored"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// values is everything History knows of one record: each value its lines kept, the newest winning, so a deleted record keeps its name (R4).
type values map[string]json.RawMessage

func (v values) text(name string) string {
	var text string
	stored.Read(v[name], &text)
	return text
}

// id is the id a value kept under name holds; uuid.Nil for none, and for a value that is no id - a kind, an amount - which knownAbout asks every
// value of a line about, so it is read from the stored text itself: an id is written as a plain JSON string, with nothing to unescape.
func (v values) id(name string) uuid.UUID {
	id, _ := uuid.Parse(strings.Trim(string(v[name]), `"`))
	return id
}

func (v values) number(name string) fixed.Number {
	number, _ := fixed.Parse(string(bytes.Trim(v[name], `"`)))
	return number
}

func (v values) whole(name string) int64 {
	var whole float64
	stored.Read(v[name], &whole)
	return int64(whole)
}

// record names one record as History does: its table and its id.
type record struct {
	table string
	id    uuid.UUID
}

// knowledge is what the lines of a project say of every record, the names of everyone, and the project's tables as they are now.
type knowledge struct {
	records map[record]values
	people  map[uuid.UUID]string
	tables  map[uuid.UUID]structure.Table
	items   map[uuid.UUID]structure.Item
}

func (k knowledge) of(table string, id uuid.UUID) values { return k.records[record{table, id}] }

func (k knowledge) nameOf(table string, id uuid.UUID) string { return k.of(table, id).text("Name") }

// itemNameOf names an item as History says it now: a built-in one by its word in the reader's language (findings row 660), any other by the name
// History kept, a deleted item's among them.
func (k knowledge) itemNameOf(id uuid.UUID) string {
	return cmp.Or(k.builtInName(id), k.nameOf("Items", id))
}

// builtInName is id's name while it is a built-in item, as entries.NamesOf named it in the reader's language; "" for any other item.
func (k knowledge) builtInName(id uuid.UUID) string {
	if item := k.items[id]; item.IsBuiltIn() {
		return item.Name
	}
	return ""
}

// recordsOf is what rows, oldest first, say of each record: every value a line kept before or after it, the newest winning.
func recordsOf(rows []store.History) map[record]values {
	records := map[record]values{}
	for _, row := range rows {
		key := record{row.TableName, row.RecordID}
		if records[key] == nil {
			records[key] = values{}
		}
		records[key].add(row)
	}
	return records
}

// add takes in the values row kept before and after its change, these winning.
func (v values) add(row store.History) {
	for _, kept := range []string{row.Before, row.After} {
		maps.Copy(v, valuesIn(kept))
	}
}

// ownValues are what History knows of row's record, with row's own values over them: a line says what its own change did, and knows the id of
// the record it names.
func (k knowledge) ownValues(row store.History) values {
	own := values{"Id": json.RawMessage(strconv.Quote(row.RecordID.String()))}
	maps.Copy(own, k.of(row.TableName, row.RecordID))
	own.add(row)
	return own
}

// valuesIn are the values a line kept, before or after its change.
func valuesIn(kept string) values {
	var some values
	stored.Read([]byte(kept), &some)
	return some
}

// tableNameOf names a table as it shows now, one removed since by the name it had.
func (k knowledge) tableNameOf(id uuid.UUID) string {
	return cmp.Or(k.tables[id].Title, k.nameOf("ItemTables", id))
}

// namedTables are the tables a line's description can name a record of by an id its values keep: an entry, a supplier, an attachment, an account,
// an item, a contract, a table or a column (the describe functions above).
var namedTables = []string{"Entries", "Suppliers", "Attachments", "Accounts", "Items", "Contracts", "ItemTables", "ProjectColumns"}

// knownAbout is what History knows of rows' records and of the records their values name, two steps on (a contract's document names its contract, a
// contract its supplier): every line of each, read through the index on table and record, where every line of the project was read (#87). A
// record's knowledge comes from its own lines alone, so reading a few records more changes no line.
func knownAbout(c changes.Change, rows []store.History, names entries.Facts) (knowledge, error) {
	known := knowledge{records: map[record]values{}, people: names.Authors, tables: names.Tables, items: names.Items}
	asked := map[record]bool{}
	var fresh []record
	ask := func(one record) {
		if !asked[one] {
			asked[one] = true
			fresh = append(fresh, one)
		}
	}
	askNamed := func(kept values) {
		for name := range kept {
			if id := kept.id(name); id != uuid.Nil {
				for _, table := range namedTables {
					ask(record{table, id})
				}
			}
		}
	}
	for _, row := range rows {
		ask(record{row.TableName, row.RecordID})
		askNamed(valuesIn(row.Before))
	}
	for step := 0; step < 3 && len(fresh) > 0; step++ {
		pairs := make([][2]string, 0, len(fresh))
		for _, one := range fresh {
			pairs = append(pairs, [2]string{one.table, one.id.String()})
		}
		lines, err := c.Q.HistoryOfRecords(c.Ctx, store.HistoryOfRecordsParams{Records: history.RecordList(pairs), ProjectID: c.ProjectID})
		if err != nil {
			return knowledge{}, err
		}
		learnt := recordsOf(lines)
		maps.Copy(known.records, learnt)
		fresh = nil
		for _, kept := range learnt {
			askNamed(kept)
		}
	}
	return known, nil
}
