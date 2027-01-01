[Documentation](README.md) › Architecture

# Architecture

One Go program and one SQLite file, on one small Linux server (redix-api #140). Its routes answer at their paths and again under `/api/v1`. Everything lives in `go-backend/`, whose [README](../go-backend/README.md) holds its settings, commands and deployment.

```
go-backend/
  cmd/server/             the API: reads its settings, brings the database up to date, serves the routes and, on a port of its own, the web's pages
  cmd/openapi/            writes internal/apidoc/openapi.json from the code, read by Go's own type checker
  cmd/guide/              writes the integration guide, one HTML page made from that document, the migrations' words and six checked examples (#179)
  cmd/wordkeys/           writes internal/translations/wordkey/keys.go, one constant per word key the migrations hold, read from every migration run on an empty database
  internal/db/            the SQLite file: one writer and four readers, the migrations (goose), and the one way to write, InTx
  internal/db/store/      the code sqlc generates from every domain's queries.sql, each query prepared once as the server starts
  internal/changes/       what every change inside a project shares: one transaction, the refusal it rolls back with, a History line for every row
  internal/access/        what each person may do, everywhere and in each project, and the gate every route passes
  internal/auth/          sign-in by a code sent to the email or by Telegram to the mobile, and with Google; sessions and devices, and the first admin
  internal/users/         people: their names, mobiles and emails, their role names, who is inactive in which project
  internal/projects/      projects and their units, registration and approval, each person's default project
  internal/zones/         the time zones a project may be in, and the one answer to which a project is in (redix-app #107)
  internal/structure/     what entries are recorded against: categories, items and their tables, the project's columns they tick, Add entry's tables
  internal/paymentmethods/ a project's payment methods
  internal/config/        the configurable values (UC-070): request and file timeouts, the VAT rate
  internal/accounts/      where a project's money sits: its accounts and who holds them, transfers, the reconciliation
  internal/suppliers/     the supplier register, its search, and the rule of a VAT number
  internal/contracts/     what a project's contracts promise, what the ledger holds inside each, and what remains
  internal/entries/       the ledger: recording, approving, rejecting and removing entries
  internal/entries/ledger/ what an entry is and where it stands, by number and name, and how each kind moves money (BR-10): the one owner every
                          package that reads entries asks (redix-api #87)
  internal/attachments/   a project's files: the record of each, the folder they live in, and the signed links that read them
  internal/documents/     a project's documents (UC-064): any file under a name, in optional groups
  internal/notifications/ who was told what happened to an entry or a project (UC-036)
  internal/push/          the phones' push tokens, and the one place that names Firebase Cloud Messaging and Huawei Push Kit (redix-api #53)
  internal/reports/       the summary, the contracts, an item's report, the numbered periodic report and the VAT statement, their workbooks and PDFs
  internal/statement/     the workbook every report file shares (excelize), and the report PDFs' pages, laid out by Typst, three PDFs at a time
  internal/sync/          what a phone keeps so it can work with no network (UC-030)
  internal/archive/       a whole project in one file and back (UC-073, redix-api #130): its archive taken, and a retrieve that puts it back
  internal/projectfile/   a project's file (UC-071): its tables exported, as JSON or a workbook, and a file imported through the owner of each part, one import at a time by the one Importer both doors share
  internal/history/       the History table
  internal/history/historyaction/ what History records was done, the type its action column is read and written as (findings row 777)
  internal/history/histories/ the histories read from it: the project's, the caller's own («سجلي»), the accounts' and the approvals' (UC-069)
  internal/translations/  the words, every language's read once as the server starts and kept in memory, each bundle with its ETag
  internal/translations/wordkey/ each word named by a constant, so a key that does not exist fails the build; below every other package, so a member carries its own word (`ledger.Kind.Word`, findings row 778)
  internal/legal/         the privacy policy and the terms, served at /privacy and /terms, and the copyright notice every source file opens with
  internal/apidoc/        the OpenAPI document and Swagger UI on it, at /openapi/v1.json and /swagger, in Dev and QA only
  internal/incidents/     one log line per request with its trace id, which Grafana reads; a panic answered 500
  internal/metrics/       the metrics page VictoriaMetrics reads on the server's loopback: memory, goroutines, the database's files, its waits and its queries' time
  internal/email/         the one sender of every email (redix-api #127, #190)
  internal/naming/        what a name may be
  internal/platform/      what every domain shares: the router (web), problem answers (problem),
                          tokens (credentials), money (fixed), moments (moment), the clock, the environment's settings,
                          Arabic spelling, a list's page (paging), JSON written one way (encode), stored JSON read back (stored)
  internal/server/        every domain's routes on one router, /health, and the web's pages beside them on the same rules
  web/                    the web front end, REDIX's second door (redix-api #80, #161): its pages inside one shell, the stylesheet and htmx;
                          every web file, calling the owners the app's routes call ([the web's design](web/DESIGN.md))
  deploy/                 the server setup script (setup.sh) and the API's systemd unit; the backups' files, not run: #157 closed 15 Dec 2026 with no backup
docs/                     these pages
```

## A request

1. `net/http` receives it. `problem.Traced` turns any failure into RFC 7807 problem details with a `code` the app translates.
2. The route's gate, `access.Gate`, checks the access token (`credentials`, JWT) and that its device is still open, then the permission the route needs. A web page makes the same check, `Gate.Check`, with the token from its cookie. What a person holds is kept in the access book from their first request, and read again only once what they may do has changed: the database counts each person's access changes, whichever code writes them, and the book compares the count on each request; whoever has asked nothing for an access token's lifetime is let go (the owner, 30 Dec 2026, redix-api #120 D1, R6, D8).
3. A read goes through `db.Queries()`, the read pool. A change goes through `db.InTx`, inside `changes.Change`: one IMMEDIATE transaction on the one writer, with a History line for every row it adds, changes or removes. Nothing inside it waits on the network or a file.
4. The rule a request depends on lives with the owner of the data (`entries.Record`, `accounts.Enter`, `contracts.Add`), so the route only coordinates.

## Recording an entry

Every entry, whatever its table, is recorded by `entries.Record` through one route, `POST /projects/{id}/entries`, and changed through `PUT /projects/{id}/entries/{entryId}` (redix-api #110). The phone names the entry's id, so a second post of the same entry answers the first. The recorder finds the entry's table among the tables the caller is offered, the same list the picker shows, checks what every entry shares by its item's side, then the checks and rows of the table's own kind: a purchase, a contract's payment or revenue.

## Rules every part follows

| Rule | Where it lives |
| --- | --- |
| Money is an INTEGER of ten-thousandths, rounding only in totals (BR-13); no VAT is stored, the VAT workbook works it out (redix-api #96, D4) | `internal/platform/fixed`, `internal/reports/vat_rows.go` |
| Every moment is kept as UTC text with seven decimals, so its JSON names the zone and the phone shows it in its own time | `internal/platform/moment` |
| One rule for gzip both ways: a body over 1 KB goes gzipped, one of 1 KB or less as it is, and a PDF, a workbook, a ZIP, a picture or a Word or PowerPoint file as it is whatever its size. The server wraps both doors in `gzhttp` (github.com/klauspost/compress), used as it is: it gzips every answer by the rule for a client that takes gzip, gzip only, and reads a body sent gzipped on every route, which the standard library's `http.MaxBytesHandler` holds to the request size once unzipped as well as sent; the app sends its bodies by the same rule, and the web page every form's body: the browser's own `CompressionStream` gzips one over 1 KB while htmx waits, kept in the encoding htmx would give it, then htmx sends it and handles its answer as any other; one holding a file compressed already, or one htmx adds values to or filters (`hx-vals`, `hx-params`), goes as htmx sends it (the owner, 29 and 30 Dec 2026, redix-api #232) | `cmd/server` `serve` (`gzhttp.NewWrapper`); `web` `CompressedAlready`, `gzipBodies` |
| Every table is STRICT and its columns are snake_case; REDIX's core tables and each project's tables share the one file, each a project's, in its archive, or shared, and the server refuses to start on a table placed in neither (AC-58.7) | `internal/db/migrations/00074_baseline.sql`, `internal/archive/tables.go` |
| Ids are time-ordered UUIDs (version 7) made in code, never by the database | Each owner's add |
| No NULL column: an optional value is an empty value of its own type or a row in a link table | The schema |
| Every column holding an enum has a foreign key to the enum's lookup table, `lk_{enum}` (redix-api #87) | The schema |
| History is append-only (AC-21.1) | Triggers `history_is_append_only_update` and `_delete` |
| A change to what a person may do is counted on them by the database itself, whichever code writes it, a cascade included: a row of `system_permissions`, `project_permissions`, `inactive_members` or `unticked_tables` added, changed or removed, and a project's status changed for each of its members (redix-api #120 R6) | `users.access_changes` and the triggers `*_change_access_*` (migration 00123), read by `access.Book.Of` |
| The API sends codes, never words; the app shows the word for the code | `changes.Refuse`, `problem`, and the words in `translations` |
| Enums travel as camelCase names, such as `active` | `web.Enum` |
| Each environment is a name: `Dev` (automated runs, 127.0.0.1:5010, `RedixDev.db`), `QA` (the owner's own testing, 127.0.0.1:5012, `RedixQA.db`) and `Prod` (the published server, answering HTTPS on its domain itself, its data under `/var/lib/redix/prod`; the server's qa and dev instances beside it, #145 R25) | `internal/platform/environment` |
| Settings and secrets are rows of `config_values` in each instance's own database (redix-api #186), never a file in the repo. A variable prefixed `REDIX_` wins and is kept: on the owner's PC Windows user variables; on the server `/etc/redix/{prod,qa,dev}.env` names only which instance it is and where its database lies. An environment's own, prefixed `REDIX_{name}_`, win over the shared ones: `REDIX_QA_Admin__Email` | `internal/platform/environment` |
| Every email leaves through one sender, its words the translations' in the language the request asked in, a notice's in the language its person last signed in with | `internal/email` |
| Whatever leaves after a change, a notice by email, a push to the phone and the welcome on Telegram, leaves from one loop woken after each commit (`db.AfterEveryWrite`), reading the bell's rows after its cursor: never inside the transaction, so a refused change sends nothing and the one writer never waits on the network (redix-api #124 D8, R11, #53 R10, #219 R6). Only `push` names Firebase or Huawei (#53 R5) | `notifications.Courier`, `push` |
| A business value someone may change while the API runs is a row of `config_values` (UC-070), never a setting in a file | `internal/config` |
| A list that can grow is answered a page at a time, `take` rows at most `pageMost` after the row `before` names, the caller's own number of rows when none is sent, which `access.Caller.Paging` carries from the same read that checks the device, through one owner every such route calls; the web draws the same page and asks the next as the person scrolls; a `before` the list no longer holds answers `409 listChanged` (redix-api #235) | `paging.PageOf`, `paging.Answer`, `web/shell/next_page.go` |
| A file serves one purpose, and its name says which: a package's `routes.go` maps its routes and answers them, and a package with routes of more than one kind keeps each kind's beside it, named for it (`entries`' `table_routes.go` and `approval_routes.go`, 1 Jan 2027); each rule both doors call lives in a file named for its purpose (redix-api #148) | Every package |

The full data model is the pinned **Database design** issue. The database as it stands is mapped in [Database](database.md).

## Tests

The API's tests are in [redix-api-automation](https://github.com/MutebAlMughyiri/redix-api-automation) (Java, TestNG, RestAssured), each a case in [redix-api-test-cases](https://github.com/MutebAlMughyiri/redix-api-test-cases); the web's pages are tested by [redix-web-automation](https://github.com/MutebAlMughyiri/redix-web-automation). Both run against a Dev server built from this repository's branch of the same name; redix-api holds no test code.

Coverage is the share of the server's own statements those suites run (redix-app #117, redix-api #141). On every push this repository's CI runs both, each from its `main`, against this push's server built with `go build -cover`; each server writes what it ran when `ci/stop-server.sh` stops it, and the `coverage` job merges the two with `make cover`, leaving out the generated store and templ's generated pages. It fails below `FLOOR` in `go-backend/Makefile`, which only rises, until it is 100. Production's binary is `make build`'s, never the coverage build. A line no test reaches is reached, removed, or shown to the owner, never excluded. The app's Patrol run measures its coverage only when started with `coverage` ticked, as a report with no floor; every other run collects nothing, and in every run each case runs at both widths and every one must pass (the owner, 31 Dec 2026).
