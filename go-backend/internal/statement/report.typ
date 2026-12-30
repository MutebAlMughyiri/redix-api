// A report PDF (UC-054, FR-45, #140 D2): A4 portrait, right to left, in IBM Plex Sans Arabic, numbered at its foot. The API works out every
// word and figure and writes them to data.json; this only lays them out, a page at a time, numbered from data.firstPage when the document is
// a part of a longer one (redix-api #232 step 7). A table row is never split across two pages, and a part (data.part) attaches how many pages
// it holds and the page each of its rows landed on, so the API numbers the next part on and ends a part cut inside a table with the last page
// its rows fill (the owner, 30 Dec 2026).
#let data = json("data.json")
#set page(paper: "a4", margin: 1.2cm, footer: context align(center, counter(page).display()))
#set text(font: "IBM Plex Sans Arabic", size: 9pt, lang: "ar")
#set block(spacing: 5pt)
#set table.cell(breakable: false)
#counter(page).update(data.at("firstPage", default: 1))
#let header-gray = rgb("#eeeeee")
#let line-gray = rgb("#e0e0e0")
#let new-green = rgb("#c8e6c9")
#let weight(strong) = if strong { "bold" } else { "regular" }
#let written(cell) = text(weight: weight(cell.strong), cell.text)
#let width(column) = if "pt" in column { column.pt * 1pt } else { column.fr * 1fr }

#for (index, page) in data.pages.enumerate() {
  if index > 0 { pagebreak() }
  if page.title != "" { text(size: page.titleSize * 1pt, weight: "bold", page.title) }
  for part in page.blocks {
    if part.gap > 0 { v(part.gap * 1pt) }
    if part.kind == "heading" {
      block(text(weight: "bold", part.text))
    } else if part.kind == "line" {
      grid(columns: (1fr, 120pt), text(weight: weight(part.strong), part.text), align(left, text(weight: weight(part.strong), part.figure)))
    } else if part.kind == "table" {
      let rows = part.rows
      table(
        columns: part.widths.map(width),
        inset: 3pt,
        stroke: (x, y) => if y == 0 { none } else { (bottom: 0.5pt + line-gray) },
        fill: (x, y) => if y == 0 { header-gray } else if rows.at(y - 1).isNew { new-green } else { white },
        table.header(..part.header.map(title => text(weight: "bold", title))),
        ..rows.map(row => ([#metadata(none) <row>#written(row.cells.first())],) + row.cells.slice(1).map(written)).flatten(),
      )
    }
  }
}
#if data.at("part", default: false) {
  context pdf.attach("part.json", bytes(json.encode((pages: here().page(), rows: query(<row>).map(row => row.location().page())))))
}
