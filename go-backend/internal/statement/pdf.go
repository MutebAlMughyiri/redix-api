// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package statement

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
)

// layout is the Typst template every report PDF is laid out by, joining the one that places a long report's parts in one PDF (redix-api #232 step 7),
// and fonts the Arabic font they embed (NFR-13).
var (
	//go:embed report.typ
	layout []byte
	//go:embed join.typ
	joining []byte
	//go:embed fonts
	fonts embed.FS
)

// Document is a report PDF as the template lays it out: its pages, each a title and its blocks, every word and figure already written, and the
// number its first page is printed with, 1 when unset: a part of a long report goes on from the part before it, and is told it is one, to
// attach how many pages it holds and the page each of its rows landed on (redix-api #232 step 7, R4).
type Document struct {
	Pages     []Page `json:"pages"`
	FirstPage int    `json:"firstPage,omitzero"`
	IsPart    bool   `json:"part,omitzero"`
}

// Page is one page: its title, in titleSize points and bold, then its blocks one under another.
type Page struct {
	Title     string  `json:"title"`
	TitleSize int     `json:"titleSize"`
	Blocks    []Block `json:"blocks"`
}

// Block is a heading, a line of a label and its figure, or a table, gap points under what is above it.
type Block struct {
	Kind   string       `json:"kind"`
	Gap    float64      `json:"gap"`
	Text   string       `json:"text"`
	Figure string       `json:"figure"`
	Strong bool         `json:"strong"`
	Widths []TableWidth `json:"widths,omitempty"`
	Header []string     `json:"header,omitempty"`
	Rows   []PdfRow     `json:"rows"`
}

// TableWidth is a column's width: so many points, or a share of what is left.
type TableWidth struct {
	Points float64 `json:"pt,omitempty"`
	Shares float64 `json:"fr,omitempty"`
}

// PdfRow is a row of a table, shaded green when it is new (BR-26).
type PdfRow struct {
	Cells []PdfCell `json:"cells"`
	IsNew bool      `json:"isNew"`
}

// PdfCell is a cell's text, bold when strong.
type PdfCell struct {
	Text   string `json:"text"`
	Strong bool   `json:"strong"`
}

// Heading is a bold heading, gap points under what is above it.
func Heading(text string, gap float64) Block { return Block{Kind: "heading", Text: text, Gap: gap} }

// Line is a label and its figure already written, bold when strong.
func Line(label, figure string, strong bool) Block {
	return Block{Kind: "line", Text: label, Figure: figure, Strong: strong}
}

// AmountLine is a label and an amount.
func AmountLine(label string, amount fixed.Number, strong bool) Block {
	return Line(label, Money(amount), strong)
}

// Typst makes PDFs with the typst binary at its path (#140 D2), from the fonts written once to their own folder, and keeps the periodic
// reports' PDFs in kept (findings row 665); making holds a place for each PDF being made, so no more than atOnce are made together.
type Typst struct {
	path, fonts, kept string
	making            chan struct{}
}

// atOnce is how many PDFs the server makes at the same time: one more waits in a queue and starts when one of them finishes, so typst's
// memory and processor stay bounded on the server, whatever many ask (the owner, 30 Dec 2026, redix-api #232 R2).
const atOnce = 3

// NewTypst is the typst binary at path, the fonts the template lays reports out in written once to a folder of their own rather than for every
// PDF, and the periodic reports' PDFs kept in kept (findings row 665).
func NewTypst(path, kept string) (Typst, error) {
	folder, err := os.MkdirTemp("", "redix-fonts-")
	if err == nil {
		err = os.CopyFS(folder, fonts)
	}
	return Typst{path: path, fonts: filepath.Join(folder, "fonts"), kept: kept, making: make(chan struct{}, atOnce)}, err
}

// Pdf is the document as a PDF.
func (t Typst) Pdf(document Document) ([]byte, error) { return t.compile(document) }

// KeptPdf is the document as a PDF made once: an issued periodic report does not change, so its PDF is kept under the hash of what it shows
// and later downloads read it rather than lay it out again (the owner, 27 Dec 2026, findings row 665). A word or a time zone changed since
// shows something else, so that PDF is made anew rather than an old one answered.
func (t Typst) KeptPdf(document Document) ([]byte, error) {
	shown := sha256.New()
	if err := encode.JSONTo(shown, document); err != nil {
		return nil, err
	}
	path := filepath.Join(t.kept, fmt.Sprintf("%x.pdf", shown.Sum(nil)))
	if file, err := os.ReadFile(path); err == nil {
		return file, nil
	}
	file, err := t.compile(document)
	if err == nil {
		err = keep(path, file)
	}
	return file, err
}

// keep writes file at path through a file of its own renamed into place, so a download at the same moment reads the whole PDF or none.
func keep(path string, file []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	part, err := os.CreateTemp(filepath.Dir(path), "*.part")
	if err != nil {
		return err
	}
	_, err = part.Write(file)
	if err = errors.Join(err, part.Close()); err == nil {
		err = os.Rename(part.Name(), path)
	}
	if err != nil {
		_ = os.Remove(part.Name())
	}
	return err
}

// partRows is how many of a document's table rows one typst run lays out at most. Typst's memory grows with the rows it lays out, so a
// periodic report of 10,000 entries took over a gigabyte in one run: a longer document is laid out a part at a time and its parts joined (the
// owner, 29 Dec 2026, redix-api #232 step 7). Of 100, 200, 300 and 1,000 rows, measured on the server for a report of 10,000 entries, 200
// asked the least memory with one report still about 7 seconds: its largest typst run 55 MB against 101 at 1,000 (the owner, 30 Dec 2026, R1).
const partRows = 200

// compile lays the document out by the template, the fonts read from their folder: in one typst run when it fits a part, or else a part at a
// time, each numbered on from the one before, and their pages joined into one PDF (redix-api #232 step 7). It waits its turn while atOnce
// PDFs are being made (R2).
func (t Typst) compile(document Document) ([]byte, error) {
	t.making <- struct{}{}
	defer func() { <-t.making }()
	folder, err := os.MkdirTemp("", "redix-pdf-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(folder) }()
	if document.rows() <= partRows {
		return t.run(folder, layout, document, "report.pdf")
	}
	var joined joinedParts
	for rest, first := document, 1; len(rest.Pages) > 0; {
		var part joinedPart
		if part, rest, err = t.part(folder, rest, first, len(joined.Parts)+1); err != nil {
			return nil, err
		}
		joined.Parts = append(joined.Parts, part)
		first += part.Pages
	}
	return t.run(folder, joining, joined, "report.pdf")
}

// part lays out rest's first part, numbered from first, as the folder's part-<number>.pdf: that file and how many of its pages the report
// keeps, and what is left after them. A part cut inside a table ends with the last page its rows fill: the rows the page after holds go on in
// the next part, so every row is shown once and no page but an item's last is left short (the owner, 30 Dec 2026, redix-api #232 step 7).
func (t Typst) part(folder string, rest Document, first, number int) (joinedPart, Document, error) {
	part, after, cut := rest.split(partRows)
	part.FirstPage, part.IsPart = first, true
	file := fmt.Sprintf("part-%d.pdf", number)
	pdf, err := t.run(folder, layout, part, file)
	var laid laidOut
	if err == nil {
		laid, err = laidOutOf(pdf)
	}
	if err != nil || !cut {
		return joinedPart{File: file, Pages: laid.Pages}, after, err
	}
	if len(laid.Rows) != part.rows() {
		return joinedPart{}, Document{}, fmt.Errorf("typst: a cut part's PDF names the page of %d of its %d rows", len(laid.Rows), part.rows())
	}
	last := laid.Rows[len(laid.Rows)-1]
	kept := slices.Index(laid.Rows, last)
	if kept == 0 {
		return joinedPart{}, Document{}, errors.New("typst: a cut part's rows all fit its one page")
	}
	_, after, _ = rest.split(kept)
	return joinedPart{File: file, Pages: last - 1}, after, nil
}

// run lays data out by template into file in folder, on one thread (the owner, 30 Dec 2026, redix-api #232 R3), and reads it back.
func (t Typst) run(folder string, template []byte, data any, file string) ([]byte, error) {
	encoded, err := encode.JSON(data)
	if err == nil {
		err = os.WriteFile(filepath.Join(folder, "data.json"), encoded, 0o600)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(folder, "report.typ"), template, 0o600)
	}
	if err != nil {
		return nil, err
	}
	var failure bytes.Buffer
	compile := exec.Command(t.path, "compile", "--jobs", "1", "--font-path", t.fonts, "--ignore-system-fonts", "--root", folder,
		filepath.Join(folder, "report.typ"), filepath.Join(folder, file))
	compile.Stderr = &failure
	if err := compile.Run(); err != nil {
		return nil, fmt.Errorf("typst: %w: %s", err, failure.String())
	}
	return os.ReadFile(filepath.Join(folder, file))
}

// split is the document's first part of at most most table rows, what is left after it, and whether the part ends inside a table. A page goes
// whole into the part when it fits; one that does not begins what is left, unless the part holds no row yet, when the page is cut inside a
// table, whose rest goes on after the part on a page with no title, under its header again; a cut keeps at least one row.
func (d Document) split(most int) (part, rest Document, cut bool) {
	room := most
	for index, page := range d.Pages {
		if page.rows() > room && room < most {
			return part, Document{Pages: d.Pages[index:]}, false
		}
		current := Page{Title: page.Title, TitleSize: page.TitleSize}
		for place, block := range page.Blocks {
			if len(block.Rows) > max(room, 1) {
				head, tail := block, block
				head.Rows, tail.Rows, tail.Gap = block.Rows[:max(room, 1)], block.Rows[max(room, 1):], 0
				part.Pages = append(part.Pages, Page{Title: page.Title, TitleSize: page.TitleSize, Blocks: append(current.Blocks, head)})
				goesOn := Page{TitleSize: page.TitleSize, Blocks: append([]Block{tail}, page.Blocks[place+1:]...)}
				return part, Document{Pages: append([]Page{goesOn}, d.Pages[index+1:]...)}, true
			}
			current.Blocks = append(current.Blocks, block)
			room = max(room-len(block.Rows), 0)
		}
		part.Pages = append(part.Pages, current)
	}
	return part, Document{}, false
}

// rows is how many table rows the document holds.
func (d Document) rows() int {
	count := 0
	for _, page := range d.Pages {
		count += page.rows()
	}
	return count
}

// rows is how many table rows the page holds.
func (p Page) rows() int {
	count := 0
	for _, block := range p.Blocks {
		count += len(block.Rows)
	}
	return count
}

// joinedParts is what the joining template places: each part's file and how many pages it holds.
type joinedParts struct {
	Parts []joinedPart `json:"parts"`
}

type joinedPart struct {
	File  string `json:"file"`
	Pages int    `json:"pages"`
}

// laidOut is what a part's template attaches to its PDF: how many pages the part holds, and the page each of its table rows landed on, in
// order (R4).
type laidOut struct {
	Pages int   `json:"pages"`
	Rows  []int `json:"rows"`
}

// attached is where typst writes the file a template attaches: its dictionary, then its stream, compressed by zlib.
var attached = regexp.MustCompile(`/Type/EmbeddedFile/Filter/FlateDecode[^\n]*\nstream\r?\n`)

// laidOutOf is what the template attached to a part's PDF.
func laidOutOf(pdf []byte) (laidOut, error) {
	found := attached.FindIndex(pdf)
	if found == nil {
		return laidOut{}, errors.New("typst: a part's PDF holds no part.json")
	}
	stream, err := zlib.NewReader(bytes.NewReader(pdf[found[1]:]))
	if err != nil {
		return laidOut{}, err
	}
	var laid laidOut
	return laid, json.NewDecoder(stream).Decode(&laid)
}

// pdfNumberWidth is how wide a table's first column is on a PDF, in points: room for «رقم القيد» and an entry's number of five digits (AC-54.6).
const pdfNumberWidth = 40

// PdfPage is sheet on a PDF page, laid out as the workbook lays it (findings row 130): its name, then each table with its title,
// rows and الاجمالي, قيمة العقد and المتبقي for a contract of a value, a partner's lines when the sheet prints them (redix-api #226), and
// its share when the sheet prints one; with more than one table, اجمالي الكل and نسبة الكل. A PDF has no formulas, so every figure the workbook
// leaves to one is worked out here.
func PdfPage(sheet Sheet) Page {
	page := Page{Title: sheet.Name, TitleSize: 13}
	var totals []fixed.Number
	whole := fixed.Number(0)
	for _, table := range sheet.Tables {
		total := fixed.Number(0)
		for _, row := range table.Rows {
			total += numberOf(row.Amount)
		}
		totals = append(totals, total)
		whole += total
	}
	hasWhole := len(sheet.Tables) > 1
	percents := hasWhole && sheet.PercentLabel != ""
	for index, table := range sheet.Tables {
		page.Blocks = append(page.Blocks, Heading(table.Title, 4), pdfTable(table), AmountLine("الاجمالي", totals[index], true))
		if table.ContractValue != 0 {
			inside := fixed.Number(0)
			for _, row := range table.Rows {
				if row.IsInsideContract {
					inside += numberOf(row.Amount)
				}
			}
			value := numberOf(table.ContractValue)
			page.Blocks = append(page.Blocks, AmountLine(contractValueLabel, value, true), AmountLine(sheet.RemainingLabel, value-inside, true))
		}
		if sheet.PrintsPartners {
			partner := table.Partner
			page.Blocks = append(page.Blocks, AmountLine(capitalLabel, partner.Capital, true), Line(partnerShareLabel, SharePercent(partner.Share), true),
				Line(profitRateLabel, SharePercent(partner.Rate), true), AmountLine(profitLabel, partner.Profit, true), AmountLine(dueLabel, partner.Due, true),
				AmountLine(sheet.RemainingLabel, partner.Due-totals[index], true))
		}
		if percents {
			page.Blocks = append(page.Blocks, Line(sheet.PercentLabel, SharePercent(table.Share), true))
		}
	}
	if hasWhole {
		page.Blocks = append(page.Blocks, AmountLine("اجمالي الكل", whole, true))
	}
	if percents {
		page.Blocks = append(page.Blocks, Line("نسبة الكل", Percent(whole, whole), true))
	}
	return page
}

// pdfTable is a table's header and rows, each under its number (AC-54.6), the first column the widest and the amount the last.
func pdfTable(table Table) Block {
	block := Block{Kind: "table", Gap: 2, Widths: []TableWidth{{Points: pdfNumberWidth}, {Shares: 4}}, Header: []string{table.NumberHeader}}
	for _, column := range table.Columns {
		block.Widths = append(block.Widths, TableWidth{Shares: 2})
		block.Header = append(block.Header, column.Header)
	}
	block.Header = append(block.Header, table.Amount.Header)
	for _, row := range table.Rows {
		line := PdfRow{Cells: []PdfCell{{Text: textOf(Centered, row.Number)}}, IsNew: row.IsNew}
		for index, column := range table.Columns {
			line.Cells = append(line.Cells, PdfCell{Text: textOf(column.Kind, row.Cells[index])})
		}
		line.Cells = append(line.Cells, PdfCell{Text: Money(numberOf(row.Amount))})
		block.Rows = append(block.Rows, line)
	}
	return block
}

// textOf is a cell's value as the workbook shows it: a day as the statement writes one, a price as money, anything else as it is.
func textOf(kind CellKind, value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case time.Time:
		return typed.Format("02.01.2006")
	case float64:
		switch kind {
		case Price:
			return Money(numberOf(typed))
		case Measure:
			return Number(numberOf(typed))
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	}
	return fmt.Sprint(value)
}

// Percent is part of whole as the workbook's 0.00% writes it, fixed.Percent's exact share to two decimals, rounded half away from zero; 0.00% of
// nothing. The one writer of a share the web and the files print (redix-api #225 row 606).
func Percent(part, whole fixed.Number) string {
	return strconv.FormatFloat(fixed.Percent(part, whole).Float(), 'f', 2, 64) + "%"
}

// SharePercent is a share as the web and the files print a partner's share and the profit rate, with ten decimals, 33.3333333333% (redix-api #226
// D14): the one writer of a fixed.Share.
func SharePercent(of fixed.Share) string { return of.String() + "%" }

// numberOf is a workbook amount as the fixed number it was.
func numberOf(amount float64) fixed.Number { return fixed.Number(math.Round(amount * 10000)) }
