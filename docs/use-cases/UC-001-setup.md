[Documentation](../README.md) › UC-001

# UC-001: Set up the environment and base code

**What it is for:** the base every later use case builds on: a running API on SQLite, a health check, Swagger outside production, and the words the app shows.
**Who uses it:** everyone, before sign-in. Nothing here needs a permission.
**Issue:** redix-api #20

## Endpoints

| Endpoint | Purpose | Sign-in |
| --- | --- | --- |
| `GET /health` | Answers `Healthy` when the API runs and reaches the database | No |
| `GET /translations/{language}` | Every word of `ar` or `en` in one bundle, with an ETag, gzipped for a client that takes it; `304` while unchanged, `404` for another language | No: the sign-in screen needs its words |
| `GET /swagger`, `GET /openapi/v1.json` | Swagger UI on the OpenAPI document of every route, generated from the Go code: its path, what it reads, what it answers with each status, the codes it refuses with, the permission it needs (#142) | No; served in Dev and QA only, never Prod |
| `GET /privacy`, `GET /terms` | The privacy policy and the terms of use, one copy each, in Arabic and English (redix-api #143) | No: the stores link to them, and the app's and the web's Settings open them |

## Tables

| Table | Holds |
| --- | --- |
| `translation_keys` | One row per word, named by its key, such as `app.title` |
| `translations` | The word's value in each language, unique per key and language |

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Money is an INTEGER of ten-thousandths, rounding only in totals (BR-13) | `fixed.Number` | - |
| Every table has a required rowversion. **Retired with SQL Server (redix-api #140 N5):** SQLite writes one transaction at a time, so no row needs a version | - | - |
| `/health` checks the database | `server.Routes`: `/health` pings the database | `SetUpTheEnvironmentAndBaseCodeTest.healthAnswersAgainstMigratedDatabase` (cmd/server) |
| A bundle holds every word of its language, each language its own (AC-59.7 among them) | `translations.bundle` | `SetUpTheEnvironmentAndBaseCodeTest.bundleHoldsEveryWordOfTheLanguage` |
| An unchanged bundle answers `304` | `translations.bundle` | `SetUpTheEnvironmentAndBaseCodeTest.unchangedBundleAnswersNotModified` |
| Another language answers `404` | `translations.bundle` | `SetUpTheEnvironmentAndBaseCodeTest.unknownLanguageIsNotFound` |
| Swagger UI and the OpenAPI document are served in Dev and QA only, never Prod or an environment no settings name (#142 R4) | `environment.Read` (`Documented`), `server.Routes` | `SetUpTheEnvironmentAndBaseCodeTest.swaggerIsServedOutsideProductionOnly` |
| A start that names no environment, or names it empty, stops at once, naming `REDIX_Environment`, and opens no database: the server, `migrate`, `settings export` and `settings import` alike; `version` needs none (the owner, 28 Dec 2026, reversing findings row 627 of #225) | `environment.DatabasePathOf` and `environment.Kept` (`environmentOf`), `cmd/server` (`run`) | `SetUpTheEnvironmentAndBaseCodeTest.aStartThatNamesNoEnvironmentStopsNamingItAndOpensNoDatabase` |
| No signing key, or one not written in base64, stops the server at its start, naming `REDIX_Jwt__SigningKey` (#186) | `environment.Read` | `SetUpTheEnvironmentAndBaseCodeTest.noSigningKeyOrOneNotInBase64StopsTheServerAtItsStart` |
| A link the web opens, a store's or Monitoring's, that is neither empty nor `https://` stops the server at its start, naming its variable, so no link opens a script (#162 R8, AC5; #151 D11) | `environment.Read` (`linksOf`) | `SetUpTheEnvironmentAndBaseCodeTest.aLinkTheWebOpensThatIsNotHttpsStopsTheServerAtItsStartNamingItsVariable` |
| Go's profiler, net/http/pprof, is in every instance and off: it answers in plain HTTP under `/debug/pprof/` only while the setting `Profiling__Address` names a port on the server's loopback, kept in the instance's database like every setting, so `settings import` switches it on and off from the next start, and never on the API's door or the web's (the owner, 27 Dec 2026; redix-api #232 R52) | `environment.Read` (`loopbackAddressOf`), `main.profiling` | `SetUpTheEnvironmentAndBaseCodeTest.theProfilerAnswersOnThePortItsSettingNamesOnTheServerItself`, `SetUpTheEnvironmentAndBaseCodeTest.aStoredProfilerAddressTurnsTheProfilerOnAndAnEmptyOneLeavesItOff`, `SetUpTheEnvironmentAndBaseCodeTest.neitherTheApisDoorNorTheWebsServesTheProfiler` |
| A profiler address off the server's loopback, or with no port, given or stored, stops the server at its start, naming `REDIX_Profiling__Address` (the owner, 27 Dec 2026) | `environment.Read` (`loopbackAddressOf`) | `SetUpTheEnvironmentAndBaseCodeTest.aProfilerAddressOffTheServerItselfStopsTheServerAtItsStartNamingItsVariable` |
| The server's clock moves only for the tests: `PUT /test/clock` exists only on a Dev server whose own variable `REDIX_Clock__Movable` is `true`, never kept in the database, and answers 404 on every other (redix-api #232 R6) | `environment.Read`, `clock.Of`, `clock.Map` | `SetUpTheEnvironmentAndBaseCodeTest.aServerNotStartedToLetTheTestsMoveItsClockHasNoRouteThatMovesIt` |
| The metrics page answers in plain HTTP under `/metrics`, in Prometheus' text format, on the port `REDIX_Metrics__Address` names on the server's loopback, and never on the API's door or the web's: the instance's memory against its `MemoryMax`, its goroutines, Go's heap and collections, its database's file and write-ahead log, and the waits for a database connection; a figure it cannot read, as the memory on the PC, is left out with its reason in a comment line (redix-api #151, the owner, 28 Dec 2026) | `metrics.Page`, `main.serve` | `SetUpTheEnvironmentAndBaseCodeTest.theMetricsPageAnswersOnThePortItsSettingNamesOnTheServerItself`, `SetUpTheEnvironmentAndBaseCodeTest.neitherTheApisDoorNorTheWebsServesTheMetricsPage` |
| The metrics page holds how often each named query ran and how long its runs took, by its sqlc name and never its text or a value, only while the setting `Metrics__Queries`, kept in the instance's database, is `true`, from the next start; every instance starts with it off (the owner, 30 Dec 2026, redix-api #232, step 6) | `environment.Read`, `db.CountQueries`, `db.QueryRuns` (`queryTimes`), `metrics.Page` | `SetUpTheEnvironmentAndBaseCodeTest.theMetricsPageHoldsHowOftenEachNamedQueryRanAndHowLong`, `SetUpTheEnvironmentAndBaseCodeTest.theMetricsPageHoldsNoQueryUntilItsStoredSettingTurnsThemOn` |
| A metrics page address off the server's loopback, or with no port, given by a variable or kept in the database, stops the server at its start, naming `REDIX_Metrics__Address` (the owner, 28 Dec 2026) | `environment.Read` (`loopbackAddressOf`) | `SetUpTheEnvironmentAndBaseCodeTest.aMetricsPageAddressOffTheServerItselfStopsTheServerAtItsStartNamingItsVariable` |
| The document describes every route from its code: the doc comment over its `Handle` call or on its handler, the permission of its gate, what `web.Read` reads, what `web.JSON` answers with each status, the codes `problem.Refuse` and `changes.Refuse` refuse with (#142 R1, Q1, Q4) | `cmd/openapi` (`go generate ./internal/apidoc`) | - |
| A route with no description, or a document the code has moved past, fails the build (#142 R3) | `cmd/openapi` | - |
| Fields are named as the API answers them, camelCase, and an enum is the list of its names (#142 R5) | `cmd/openapi` | - |
| A route's summary is one plain sentence, written over its `Handle` call: no Go name and no rule id (#179 R10, D8) | the line over each `router.Handle` | - |
| The integration guide is made from the document, the migrations' words and six worked examples, and names its commit; an example naming a route or a field the document lacks stops it in CI (#179 R1-R9) | `cmd/guide` | the CI step after `make build` |
| The privacy policy and the terms are served to anyone, in every environment, in Arabic and English (#143 R3, R4, Q6) | `legal.Map` | `SetUpTheEnvironmentAndBaseCodeTest.thePrivacyPolicyAndTheTermsAreServedToAnyoneInArabicAndEnglishNamingRedixsContact` |
| Both pages name REDIX's contact, info@ on the domain, under its heading in Arabic and in English (#147 R11) | `internal/legal/privacy.html`, `terms.html` | `SetUpTheEnvironmentAndBaseCodeTest.thePrivacyPolicyAndTheTermsAreServedToAnyoneInArabicAndEnglishNamingRedixsContact` |
| Every Go and SQL file opens with Tech Details' copyright notice, word for word; a file a tool writes and marks so is the tool's (#143 R1, R6) | `.idea/copyright/` for new files | - |
| Every error answer carries a code, a bare status's too: `notFound`, `unexpected`, ... (#150 R1, R7) | `problem.Status` | `SetUpTheEnvironmentAndBaseCodeTest.aRouteAnswersAtItsPathAndUnderApiV1AndAnUnknownPathOrMethodIsRefusedAsAProblem`, `ReadTheHistoryTest.everyRequestIsItsOwnLineAndAnswersItsTraceId` |
| Every answer carries its trace id as `X-Trace-Id`, a problem's in its body too; the app's own `traceparent` keeps its trace id (#150 R2, R10) | `problem.Traced` | `SetUpTheEnvironmentAndBaseCodeTest.anAnswerKeepsTheTraceIdOfTheAppsTraceparent` |
| Every request writes one log line: method, route with its ids named `{id}`, status, code, time taken, user, project, trace id (#150 R5) | `incidents.Recorded` | - |
| A panic is answered 500 with its code and trace id, its stack in its log line (#150 R6) | `incidents.Recorded` | - |
| A failure of the server's own is answered 500 `unexpected`, the error it failed on in its log line beside the trace id, on the API and the web alike (findings row 726 of redix-api #225) | `problem.Unexpected`, `problem.Failed`, `incidents.Recorded` | - |
