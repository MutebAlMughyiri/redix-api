# REDIX backend on Go and SQLite

The REDIX API on one small Linux server: Go, SQLite, and the same contract the app already speaks - every path, answer, status code and error
of the .NET API, at its old paths and again under `/api/v1` (redix-api #140).

## What it is

| Part | What |
| --- | --- |
| `cmd/server` | The API: reads its settings, opens the database, brings its schema up to date, serves the routes and, on a port of its own, the web's pages |
| `internal/<domain>` | One folder per domain - `projects`, `structure`, `entries`, `accounts`... - each with its routes, its rules and its `queries.sql` |
| `internal/db` | The SQLite file, its two pools (one writer, four readers), the migrations, and the one way to write (`InTx`) |
| `internal/db/store` | The code sqlc generates from every domain's queries, each prepared once as the server starts |
| `internal/changes` | What every change inside a project shares: one transaction, the refusal it rolls back with, a History line for every row |
| `internal/statement` | The statement workbook every report file shares, written with excelize, and the report PDFs' pages, laid out by a Typst template with the Arabic font embedded |
| `internal/platform` | What the domains share: the router, problem answers, tokens, money and moments |
| `web` | The web front end, the second door (redix-api #161): its pages inside one shell, the stylesheet and htmx, calling the owners the app's routes call; see [the web's design](../docs/web/DESIGN.md) |
| `deploy/` | The server setup script and the API's systemd unit; the backups' files, not run: #157 "Backups" closed on 15 Dec 2026 with no backup |

## Settings

Each setting is a row of `config_values` in the instance's own database, by the name below without `REDIX_` (redix-api #186). A variable
of that name, `REDIX_` first, wins, and an environment's own, `REDIX_{Environment}_`, wins over it; what a variable gives is kept in the
database as the server starts, so the PC's scripts work as they did. One is never kept: `REDIX_Database__Path`, which the server needs to
find its database. `GET /config` answers only the rows marked `is_public`: the six the app reads (UC-070),
none of these. `redix-server settings export` writes an instance's settings as a settings file holds them, and `redix-server settings import`
keeps the settings file on its standard input.

| Variable | What | Default |
| --- | --- | --- |
| `REDIX_Environment` | Which environment's settings: `Dev` takes port 5010 and `RedixDev.db`; `QA` port 5012 and `RedixQA.db`; `Prod`, the published server, HTTPS on its domain on 8443 and 80 (443 is the web front end's) and its data under `/var/lib/redix`, its secrets in its own database, those `deploy/prod.env.example` names; a variable set wins | None: a start that names none, or names it empty, stops at once, naming it, before it opens a database (the owner, 28 Dec 2026) |
| `REDIX_Urls` | Where the API listens: with no domain, plain HTTP on the first; with one, HTTPS on the first and, for production, HTTP on the second, which only proves the names and sends everyone to HTTPS; qa and dev on the server name no second (#145 D-R25) | `http://0.0.0.0:5012`; Prod: `https://:8443;http://:80`, set in its database, where `setup.sh` reads the firewall's ports too |
| `REDIX_Domain` | The name the API answers HTTPS on, with the certificate Let's Encrypt gives it; empty for plain HTTP (#145) | |
| `REDIX_Certificates__Folder` | Where the domain's certificate is kept | `Redix/Certificates`; Prod: `/var/lib/redix/certificates` |
| `REDIX_Certificates__Proves` | The names of the server's other instances, `;` between them, that production's port 80 proves to Let's Encrypt for them (#145 D-R25) | Prod: qa's and dev's names, in its database |
| `REDIX_Database__Path` | The SQLite file | `Redix/redix.db` in local application data |
| `REDIX_Attachments__Folder` | The uploaded files, and in `periodic-reports` each issued report's PDF, made once (findings row 665) | `Redix/Attachments` |
| `REDIX_Web__Urls` | Where the web's pages listen, read as `REDIX_Urls` is: the first address, HTTPS with the domain's certificate when there is a domain; empty for no web (#161) | Dev `http://127.0.0.1:5020`, QA `http://127.0.0.1:5022`; Prod `https://:443`, in its database |
| `REDIX_Jwt__SigningKey` | The tokens' key, base64 | required |
| `REDIX_Admin__Email` | The first user's email, made on an empty database, who signs in with a code sent to it (#190 D2) | |
| `REDIX_Email__ResendKey`, `REDIX_Email__From` | The Resend key each mail is sent with, as one of Resend's templates, and the address it comes from (#191). With no key, each email is written to `REDIX_Email__Folder` | none |
| `REDIX_Email__Templates__SignIn__ar`, `__SignIn__en`, `__Confirm__ar`, `__Confirm__en` | The mail provider's template each code mail goes out as, so a move to another provider changes only these (#191) | `sign-in-ar`, `sign-in-en`, `confirm-ar`, `confirm-en`, rows the release 1 baseline (00074) adds |
| `REDIX_Email__Templates__Welcome__ar`, `__Welcome__en` | The mail provider's template the welcome to a project goes out as, handed TITLE, TEXT, LINK, WEB and each store's page, IPHONE, ANDROID and HUAWEI, with the stores' badges inside (#219) | `welcome-ar`, `welcome-en`, rows migration 00088 adds |
| `REDIX_Email__Templates__Notice__ar`, `__Notice__en` | The mail provider's template a notice the bell told goes out as, handed TITLE, TEXT and LINK (#124 D4) | `notice-ar`, `notice-en`, rows migration 00085 adds |
| `REDIX_Telegram__Token`, `REDIX_Telegram__Bot` | REDIX's Telegram bot, which carries a mobile's sign-in code (#215 R1, D3); with both set, `GET /config` answers `telegramSignIn` 1, the server reads the bot's messages by long polling (no port) and `setup.sh` refuses a second instance holding the token (G7). `REDIX_Telegram__Url` is where the Bot API answers | empty: no Telegram; `https://api.telegram.org` |
| `REDIX_Email__ResendUrl` | Stands for Resend's address, the tests' stand-in (#141) | empty: Resend's own; CI's run with `resend` `http://127.0.0.1:5034` |
| `REDIX_Push__FirebaseKey`, `REDIX_Push__HuaweiApp`, `REDIX_Push__HuaweiSecret` | What pushes the bell's notifications to the phones (#53): the JSON key of the Google service account allowed to send through Firebase Cloud Messaging and nothing else, and the Huawei Push Kit app's id and secret, each set by the owner on the instance; a service with none pushes nothing (D8) | empty: no pushes |
| `REDIX_Push__Url` | Stands for every address of both push services, the tests' stand-in (#53 R18) | empty: Google's and Huawei's own; the PC's dev and CI `http://127.0.0.1:5033` |
| `REDIX_Stores__AppStore`, `REDIX_Stores__GooglePlay`, `REDIX_Stores__AppGallery` | REDIX's page in each store: the web's sign-in names them (redix-api #162), a link from the next start, empty standing gray saying REDIX is not there yet; `GET /config` answers them, and the app's update screen opens the one its phone came from (redix-app #139). Set on prod once the store lists REDIX; dev and qa hold their App Tester pages, the iPhone app's under the App Store and the Android app's under the other two. Anything but empty or an https:// address stops the server at start, naming the key, and `appMinimumBuild` rises above 0 only once all three are set | empty |
| `REDIX_Grafana__User`, `REDIX_Grafana__Password` | Grafana's own username and password, which the monitoring is signed in with (redix-api #151 D4): production's alone, read by `setup.sh` into Grafana's first start; a password changed later is set in Grafana at the next run. On the PC, Windows user variables | none: `setup.sh` stops without them |
| `REDIX_Monitoring__Url` | The Grafana the web's Shared settings › Monitoring opens in a tab of its own, for whoever holds SeeMonitoring (redix-api #151 D11); `setup.sh` sets production's name on port 3000 in every instance. Anything but empty or an https:// address stops the server at start, naming the key | `https://localhost:3000` |
| `REDIX_Profiling__Address` | Where Go's profiler, net/http/pprof, answers: a port on the server itself, `127.0.0.1:6060`, anything else stopping the server at start, naming the key; kept in the database like every setting, so `settings import` switches the profiler on and off, from the instance's next start (the owner, 27 Dec 2026; redix-api #232 R52) | empty: off |
| `REDIX_Clock__Movable` | `true` lets the tests run the server's clock ahead through `PUT /test/clock`, so the rules that wait, a token's 15 minutes or a session's 12 hours, are proved without waiting: only in Dev, read from the variable alone and never kept in the database; `ci/dev-server.sh clock` sets it for the API automation's clock group, which runs alone (redix-api #232 R6) |
| `REDIX_Metrics__Address` | Where the metrics page answers, which VictoriaMetrics reads for Grafana's boxes Inside REDIX: a port on the server itself, anything else stopping the server at start, naming the key; `setup.sh` sets prod's `127.0.0.1:9470`, qa's `9471` and dev's `9472` as each is deployed (redix-api #151, the owner, 28 Dec 2026) | empty: off |
| `REDIX_Metrics__Queries` | `true` adds to the metrics page how often each named query ran and how long its runs took, for the dashboard's table of the slowest queries; kept in the database like every setting, so `settings import` switches it on and off, from the instance's next start (redix-api #232, step 6) | empty: off |
| `REDIX_Google__ClientId`, `REDIX_Google__ClientSecret` | The Google client that signs people in with their Google account, the app and the web alike (#188 R7); with both set, `GET /config` answers `googleSignIn` 1 and the sign-in screens show the button | empty: no Google sign-in |
| `REDIX_Google__Url` | Stands for Google's three addresses, the tests' stand-in (#141 D10) | empty: Google's own; CI's and the PC's dev `http://127.0.0.1:5035` |
| `REDIX_Sessions__IdleTimeout` | The session timeout: how long a session lasts unused before its person signs in again, on the web and on a phone without biometrics (NFR-09), as a Go duration (`12h`, `30m`); each instance's database keeps it | `12h` |
| `REDIX_Sessions__WebIdleTimeout` | The web's session timeout: a web session ends after this long unused, every request renewing it (NFR-09, #190 Q1) | `12h` |
| `REDIX_Typst__Path` | The typst binary that makes the report PDFs | `typst` on the path |

## Working on it

The Go release is the one go.mod's `go` line names (redix-api #155 R4): CI's setup-go reads that line, and on a PC the `go` command fetches that
release from Go's module proxy when the one installed is older (`GOTOOLCHAIN=auto`, its default), so moving to a new release is that line alone.

| Command | Does |
| --- | --- |
| `go generate ./internal/translations` | Writes `internal/translations/wordkey/keys.go`, one constant per word key (`cmd/wordkeys`), after any migration that adds, renames or removes a word; CI fails when it differs (findings row 763) |
| `go generate ./internal/apidoc` | Writes the OpenAPI document from the code (`cmd/openapi`), after any change to a route, what it reads, answers or refuses. Dev and QA serve it at `/openapi/v1.json`, with Swagger UI at `/swagger` (#142). It reads a route's calls six functions deep; a call handed to another call, and a function marked `//apidoc:gathers` (one that gathers refusals into rows its caller answers together), are not read as the route's own refusals (findings row 292). |
| `go run ./cmd/guide -out guide.html` | Writes the integration guide (#179): one HTML page for a developer integrating from outside, the shared part from `cmd/guide/shared.html`, every route from the OpenAPI document, a refusal code's words from the server's own migrations, and the commit it was made from on its top line. It refuses to write when a worked example in `cmd/guide/examples.go` names a route or a field the document lacks; CI runs it after `make build`. It describes production's build (D7): at each production release, run it on the commit production runs and republish the page to the link in #179, from the same file |
| `go tool templ generate` | Writes the web's pages from their `.templ` files (templ, a tool in go.mod), after any change to one; the generated `_templ.go` files are committed (#80 D14) |
| `make sqlc` | Generates the store, with two guards: query files stay ASCII, and no `sqlc.arg` is left unreplaced (G15) |
| `make build` | The Linux binary, `bin/redix-server` |
| `make cover COVERDIRS=a,b` | The share of the server's own statements the suites ran (redix-api #141): the counters a server built with `-cover` wrote in each directory, merged, the store and templ's pages left out; prints each package and the total, writes coverage.html, and fails below `FLOOR`, which only rises. CI runs it on every push after both suites |
| `make migrate` | Brings the database up to date and stops |

Every row a change adds, changes or removes has its History line.

## Deploying (redix-api #145)

`deploy/setup.sh` prepares a fresh Ubuntu 24.04 server, or brings one up to date, and is the record of every step: at a new company, run it
on the new server. It installs only what REDIX runs: the API, which holds its own HTTPS certificate, its SQLite and its fonts, and Typst;
sqlite3, to read a database by hand; the email leaves through Resend's API (#191); and the monitoring, separate from the API (#151,
below). Running it twice changes nothing the second time. Logs and temporary files keep a week, by Ubuntu's own jobs (#220): the journal
by journald, `/tmp` and `/var/tmp` by the daily `systemd-tmpfiles-clean`, apt's downloaded packages by `apt-daily`; rsyslog, which wrote
the journal a second time into `/var/log`, is removed. Ubuntu's security updates install every day, and one that needs a reboot, a kernel
or libc, takes effect at the next 00:00 UTC, 03:00 in Riyadh, when unattended-upgrades restarts the server, about a minute down (the owner,
15 Dec 2026). A connection keeps its sending speed after a pause, `net.ipv4.tcp_slow_start_after_idle = 0` in `/etc/sysctl.d/60-redix.conf`,
for the whole machine (the owner, 30 Dec 2026, #232), and every JSON answer is gzipped for a client that takes it. There is no backup
(the owner, 15 Dec 2026, closing #157): a lost server is a new one, each project imported from its
Excel report or JSON file; each instance's data stays on the server, copied by hand (below).

A changed program goes to an instance only with a version above the one that instance runs (the owner, 28 Dec 2026): `redix-server version`
prints the web's `Version` (`web/shell/site.go`), setup.sh keeps it beside the instance's program, `/usr/local/lib/redix/<instance>/redix-server.version`,
and stops, saying which number to raise, when the next changed program is not higher. The comparison is with that instance's own version,
so the same version can still go on from dev to qa; the same program sent again is never stopped.

The server runs three instances of the API, each a `redix@` service with its own name, port and folder, and its settings in its own
database (R25, #186). Its start file in `/etc/redix` holds two lines, which instance it is and where its database lies:

| Instance | Name | Ports | Start file | Data |
| --- | --- | --- | --- | --- |
| prod | the domain | API 8443, and 80, which proves the three names to Let's Encrypt; web 443, closed until opened | `/etc/redix/prod.env` | `/var/lib/redix/prod` |
| qa | qa.&lt;domain&gt; | API 8444; web 9444, open since 23 Nov 2026 | `/etc/redix/qa.env` | `/var/lib/redix/qa` |
| dev | dev.&lt;domain&gt; | API 8445; web 9445 | `/etc/redix/dev.env` | `/var/lib/redix/dev` |
| Grafana | the domain | 3000, the monitoring of all three (#151) | - | `/var/lib/grafana` |

Only one process can hold port 80, so qa and dev keep their certificates in `/var/lib/redix/certificates` with production's, where
production's port 80 reads the token Let's Encrypt asks for (D-R25).

Before the first run:

1. The three names' A records point at the server (the company's panel).
   Mail to REDIX is received by Cloudflare's Email Routing, free, and forwarded to the owner's inbox (redix-api #147): in Cloudflare, Email ›
   Email Routing › Settings › Subdomains adds the domain; Destination addresses holds the owner's inbox, confirmed by its link; Routing
   rules send info@ and no-reply@ to it. The domain keeps one SPF record, the value the script prints, naming Cloudflare alone: the server sends no mail (#191).
2. For a new server with no data, on the PC, outside the repo: filled copies of `deploy/prod.env.example` named `prod.env`, of
   `deploy/qa.env.example` named `qa.env` and again, for dev, `dev.env`; the script keeps them in each instance's database and deletes
   them. To move REDIX to another server, copy `/var/lib/redix` over instead, and no file is filled (#186 R2). To change one value later,
   a file holding that line alone.
3. The PC's key on the server, put there with the company's root password, once; then change that password in the panel:

       ssh-keygen -t ed25519 -f ~/.ssh/redix
       ssh root@<ip> "mkdir -p ~/.ssh /opt/redix-setup && cat >> ~/.ssh/authorized_keys" < ~/.ssh/redix.pub

Every run, the first or a new version, from go-backend in Git Bash (`make build` is the first line, where make is installed):

    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o bin/redix-server ./cmd/server
    scp -i ~/.ssh/redix -r deploy bin/redix-server <prod.env> <qa.env> <dev.env> root@<ip>:/opt/redix-setup/
    ssh -i ~/.ssh/redix root@<ip> bash /opt/redix-setup/deploy/setup.sh [<instance>...]

Each instance runs its own copy of the program, `/usr/local/lib/redix/<instance>/redix-server`: naming `dev` brings dev alone to this version,
while qa and prod keep theirs; naming none brings all three.

Before a version goes to prod, GoLand's inspections run headless over the whole repo with the committed profile (redix-api #125 R6, #158):
`"<GoLand>\bin\inspect.bat" <repo> <repo>\.idea\inspectionProfiles\Project_Default.xml <out> -v0`, GoLand closed. Each inspection's file in
`<out>` is counted and compared with its kept count in docs/decisions.md; one above it is fixed before the version, or shown to the owner with
its evidence. CI gates typos, gofmt, go vet, staticcheck and the store sqlc makes on every push; the IDE's own inspections are this sweep.

It ends by listing the services, the monitoring's among them, each instance's certificate and whether Resend's API is reached, and prints the DNS records the names and
the mail need. It sends no request to the API.

The mail leaves through Resend's API (redix-api #191, the owner, 11 Dec 2026), which fills the template a setting names and signs it: Resend's
free account holds each instance's name, verified with the records it adds under it (its own return path and DKIM, so the domain's SPF record
stays as the script prints it), and each instance's `Email__ResendKey` is the key it sends with.

### Monitoring (redix-api #151)

One Grafana on the server watches the three instances, separate from them: it reads the machine's counters, each door's answer, each
instance's metrics page and the journal, never REDIX's databases, and REDIX knows it only as the address behind Shared settings › Monitoring,
`REDIX_Monitoring__Url`. It answers on https://&lt;the domain&gt;:3000 with production's certificate, signed in with its own username and
password, and opens on the dashboard REDIX.

| Part | Does | Listens | Kept |
| --- | --- | --- | --- |
| node_exporter (Ubuntu's) | the processor, memory, disk, network, and whether each redix@ service runs | 127.0.0.1:9100 | - |
| blackbox_exporter (Ubuntu's) | asks each API's /health and each open web door, by name, and reads its certificate's end | 127.0.0.1:9115 | - |
| REDIX's metrics page (`internal/metrics`) | the instance's memory, as `systemctl status` shows it, and its `MemoryMax`, 0 for none, as the instances have had since 29 Dec 2026 (redix-api #232), its goroutines, Go's heap and collections, its database's size with its write-ahead log, the waits for a database connection, and, while `Metrics__Queries` is `true`, each named query's runs and their time | 127.0.0.1:9470 prod, 9471 qa, 9472 dev | - |
| VictoriaMetrics | asks the exporters and each metrics page every 30 seconds and keeps the figures | 127.0.0.1:8428 | 90 days |
| systemd-journal-upload | hands every journal line to VictoriaLogs | - | - |
| VictoriaLogs | keeps the lines: REDIX's one line per request, with its trace id | 127.0.0.1:9428 | 90 days, 1 GB |
| Grafana | the dashboard REDIX, and the alerts by email | 3000, HTTPS | its own database, in write-ahead mode so a rule's read never waits on a write |

Its dashboard, data sources and alert rules are the files in `deploy/monitoring/`: change them there and run the script, never in
Grafana. The dashboard shows one environment at a time, chosen at its top, prod first, over the last 24 hours, read again every minute, its
titles in Arabic: REDIX's boxes (500 errors, 400-499 refusals, requests, the answer time's 95%, whether the service answers, the app's
signed-in people, notifications not sent, the certificate's days), the server's (memory, processor, disk used, disk wait), Inside REDIX's
from the metrics page, four charts, four tables (the slowest pages, the most refused requests with their code, the latest 500 errors with
their trace ids, and the slowest database queries, each with its average time and how many times it ran), and three closed sections: the server's details, Go's, and the search by trace id. Its counts leave out the monitoring's
own checks: an API's `/health`, and a web door's, which blackbox_exporter asks with HEAD. An instance shows Inside REDIX once a version
with the metrics page reaches it: `setup.sh` sets the page's address of each instance it is named for, and VictoriaMetrics reads those
alone, from `/etc/redix-monitoring/pages.yml`. The alerts go to production's `Admin__Email`, from its `Email__From`, through Resend's SMTP with its `Email__ResendKey`. Grafana
reports nothing to Grafana Labs and checks for no update; of the data sources it bundles, only Prometheus's runs (VictoriaMetrics answers
as one), each of the others being a process of its own held for nothing.

The table of the slowest queries is empty until the instance's setting `Metrics__Queries` is `true` (redix-api #232, step 6), switched as the
profiler is, by `settings import` and a restart, and off again with an empty value:

    ssh -i ~/.ssh/redix root@<ip> "echo REDIX_Metrics__Queries=true | sudo -u redix env \$(cat /etc/redix/dev.env) /usr/local/lib/redix/dev/redix-server settings import && systemctl restart redix@dev"

A query stands by the name sqlc gives it, never its text or a value. Its time runs from its call until its last row is read, the waits for a
connection left out. What has no name is not counted: a migration, a transaction's begin and commit, an archive's own statements.

An alert says only what it measured. A rule that cannot read its figure, or whose figure stops arriving, keeps what it last knew, and two
rules of their own say that the monitoring cannot read its figures, or the log, for 5 minutes: on 15 Dec 2026 a stalled disk sent 54 emails
naming troubles that were not there (findings row 578). The processor's alert leaves out waiting for the disk, which has its own, "The disk
is stalled": stuck over 30% of the time for 10 minutes (redix-api #221).

Grafana's username and password are production's settings `Grafana__User` and `Grafana__Password`, which the script stops without: it hands
them to Grafana's first start, so admin/admin never answers, in `/etc/grafana/redix.env`, which root alone reads, with the mail's key; a
password changed in production's settings is set in Grafana at the next run.

Each part is capped in memory (`MemoryMax`); `systemctl status <part>` shows what it holds. Grafana's certificate is the file autocert
keeps for production's name, handed over by systemd; Grafana restarts every week to take the one autocert renews 30 days before the end.

### Profiling (the owner, 27 Dec 2026)

Every instance holds Go's profiler, off. It answers only while the setting `Profiling__Address`, which the instance's database keeps, names
a port, in plain HTTP on the server's loopback, which the firewall never opens: prod 127.0.0.1:6060, qa 127.0.0.1:6062, dev 127.0.0.1:6061
(redix-api #232 R52). Turn it on with `settings import`, run as the instance's own user with its environment, as `setup.sh` does, profile
through a tunnel, and turn it off again with an empty value; each takes effect at the restart:

    ssh -i ~/.ssh/redix root@<ip> "echo REDIX_Profiling__Address=127.0.0.1:6062 | sudo -u redix env \$(cat /etc/redix/qa.env) /usr/local/lib/redix/qa/redix-server settings import && systemctl restart redix@qa"
    ssh -i ~/.ssh/redix -N -L 6062:127.0.0.1:6062 root@<ip>
    go tool pprof -http=:8080 http://127.0.0.1:6062/debug/pprof/heap
    go tool pprof -http=:8080 "http://127.0.0.1:6062/debug/pprof/profile?seconds=30"
    ssh -i ~/.ssh/redix root@<ip> "echo REDIX_Profiling__Address= | sudo -u redix env \$(cat /etc/redix/qa.env) /usr/local/lib/redix/qa/redix-server settings import && systemctl restart redix@qa"

`heap` is what the API holds now, `allocs` everything it allocated since it started, `profile` the processor over the seconds asked,
`block` every wait of 10 µs or more since it started, `goroutine` every goroutine and `trace` a trace to read with `go tool trace`. The time
a request spends on the database is three parts, each in its own profile: waiting for a connection, the write pool's one or one of the read
pool's four, is `block` under `database/sql.(*DB).conn`; SQLite at work, pure Go, is `profile` under `modernc.org/sqlite`; the disk is
`trace`'s syscall blocking. A profile costs the server only while it is taken, and
a deploy leaves the setting as it was. On the PC, dev's own variable turns it on, `REDIX_Dev_Profiling__Address=127.0.0.1:6061`, and is kept
in dev's database as every variable is.

### Copying an instance by hand

Each instance keeps its database and its attachments in one folder, `/var/lib/redix/<instance>`. To copy one to the PC, stop it for the few
seconds the copy takes, so the database is not caught in the middle of a write, then start it again:

    ssh -i ~/.ssh/redix root@<ip> systemctl stop redix@prod
    scp -i ~/.ssh/redix -r root@<ip>:/var/lib/redix/prod ./redix-prod-2026-11-20
    ssh -i ~/.ssh/redix root@<ip> systemctl start redix@prod

To bring one back, stop it, copy the folder over `/var/lib/redix/<instance>`, give it to the redix user (`chown -R redix:redix`), start it.
A database copied into another instance, as qa was filled from the owner's data, carries the instance it came from's settings: keep the
receiving one's first, and give them back after the copy (#186 R8):

    ssh -i ~/.ssh/redix root@<ip> 'runuser -u redix -- env $(cat /etc/redix/qa.env) /usr/local/lib/redix/qa/redix-server settings export > /root/qa-keep.env'
    (stop qa, copy the database in, chown, as above)
    ssh -i ~/.ssh/redix root@<ip> 'runuser -u redix -- env $(cat /etc/redix/qa.env) /usr/local/lib/redix/qa/redix-server settings import < /root/qa-keep.env; rm /root/qa-keep.env'

then start it.
