[Documentation](../README.md) › UC-070

# UC-070: Configurable values, and how long the app waits

**What it is for:** keeping values that change without a release in one table, starting with how long the app waits for an answer before it says there is no connection.
**Who uses it:** the app, at start, before anyone signs in, and the server as it starts, for the largest request it reads. The values are changed in the database.
**Issue:** redix-api #94 "UC-070: Request timeouts from a config table".

## How it works

`config_values` holds one row per setting: its `key`, its `value` as text, and `is_public`, whether the app may read it. Since redix-api #186 "Settings in the database" every setting an instance needs is a row here, its token key and the mail's relay among them, hidden; `GET /config` answers the public rows alone, to anyone, so a hidden one reaches no one. A new row is hidden unless marked. The six below are public.

| Key | Starts at | Means |
| --- | --- | --- |
| `requestTimeoutSeconds` | `10` | How long the app waits for any answer before it says there is no connection and offers to try again |
| `fileTimeoutSeconds` | `120` | How long it waits for a file sent or read: an invoice, a document, a report's PDF or workbook |
| `vatRatePercent` | `15` | The VAT rate, as a percentage, the VAT statement's workbook works the VAT out of each total at; REDIX stores no VAT (redix-api #96, D18) |
| `requestSizeMegabytes` | `30` | The largest request the API and the web read, in megabytes: a larger one is refused (400) before any route reads it, so no upload holds more of the server's memory; the largest file a person may send, 25 MB (`fileTooLarge`), fits with its form (redix-api #145 R17). The server reads it as it starts, so a change holds from the instance's next start |
| `pictureLimitBytes`, `fileLimitBytes` | `1000000`, `25000000` | The largest picture an entry keeps (under it, `imageTooLarge`) and the largest other file, a document's (at most it, `fileTooLarge`), in bytes, read as each file is kept; every word naming one - «يجب أن يكون الملف أقل من 25 ميجابايت.» - says the limit that holds, `translations.Words` filling `{pictureMegabytes}` and `{fileMegabytes}`, and the app shrinks a picture to it (the owner, 24 Nov 2026, redix-api #97 D2). `fileLimitBytes` stays under `requestSizeMegabytes`, or a larger file is refused before its route reads it |

Beside the rows, `GET /config` answers the fixed limits the API's checks hold to, which are no configuration value and change only with a release, each by its key, so the app checks a field against the API's own number before it sends anything (redix-api #107 R8):

| Key | Is | Means |
| --- | --- | --- |
| `entryDescriptionMaxLength` | `2000`, `entries.DescriptionMaxLength` | The longest description an entry keeps, counted in characters once trimmed (`invalidDescription`) |
| `nameMaxLength` | `100`, `naming.MaxLength` | The longest name anything of a project may have: an account, a unit, an item, a partner (`invalidName`) |
| `transferNotesMaxLength` | `1000`, `accounts.NotesMaxLength` | The longest notes a transfer keeps (`invalidNotes`) |
| `personNameMaxLength`, `usernameMaxLength`, `mobileMaxLength`, `emailMaxLength` | `100`, `50`, `20`, `254`, `users.NameMaxLength` and the like | The longest name, username, mobile and email a person keeps (`invalidName`, `invalidUsername`, `invalidMobile`, `emailInvalid`) |
| `roleNameMaxLength` | `50`, `users.RoleNameMaxLength` | The longest role name a person has in a project (`invalidRoleName`) |
| `permissionReasonMaxLength` | `500`, `users.ReasonMaxLength` | The longest reason a permission request or its refusal gives (`invalidReason`) |
| `codeDigits` | `6`, `auth.CodeDigits` | How many digits a code an email carries has, so a code that cannot be right spends none of the tries the API counts (`codeWrong`) |
| `projectDescriptionMaxLength`, `projectReasonMaxLength` | `2000`, `500`, `projects.DescriptionMaxLength`, `ReasonMaxLength` | The longest description a project keeps, and the longest reason its rejection gives (`invalidDescription`, `invalidReason`) |
| `approvalReasonMaxLength` | `500`, `entries.ApprovalReasonMaxLength` | The longest reason an entry's rejection gives (`invalidReason`) |
| `contractNotesMaxLength` | `1000`, `contracts.NotesMaxLength` | The longest notes a contract keeps (`invalidNotes`) |
| `vatNumberMaxLength` | `20`, `suppliers.VatNumberMaxLength` | The most digits a supplier's VAT number has (`invalidVatNumber`, BR-16) |
| `documentNameMaxLength`, `documentGroupMaxLength` | `200`, `100`, `documents.NameMaxLength`, `GroupMaxLength` | The longest name and group a document keeps (`invalidName`, `invalidGroup`) |
| `columnValueMaxLength` | `1000`, `structure.ValueMaxLength` | The longest value an entry gives a text column (`invalidColumnValue`) |
| `historyPageSize` | `50`, `entries.PageSize` | How many lines a page of a history holds, so the app knows a full page, after which another may follow, from the last (redix-api #97 row 6) |
| `passwordMinimumLength` | the instance's `REDIX_Passwords__MinimumLength`, 8 to start with | The shortest password (`weakPassword`), from the config file rather than a constant, fixed until the instance starts again (#97 D1) |

The owner, 7 November 2026: "add time out 10 second for all request. add config table in db to set the time out. later we will use this config table to add any configurable value"; files wait longer, since a 25 MB document or a report built on the server cannot answer in 10 seconds on a phone's network.

```sql
-- Wait 15 seconds from each app's next start.
UPDATE ConfigValues SET Value = '15' WHERE [Key] = 'requestTimeoutSeconds';
```

## Rules and where they are proven

Each test named without `Test` is .NET's, replayed against Go as `TestReplayDotNetsAnswers/<Class>.<name>`; one named `Test…` is Go's own.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The app reads the values before anyone signs in | `config.Map` | `TestUC070_TheAppReadsHowLongToWaitBeforeAnyoneSignsIn` (.NET's answer held no `requestSizeMegabytes`, so its replay is ported by hand) |
| A value changed in the database is read at the next request | `config.Map` | `TestUC070_AValueChangedInTheDatabaseIsReadAtTheNextRequest` |
| The app reads each fixed limit a check holds to, the API's own constant (#107 R8) | `config.Map`, `server.fixedLimits` | `TestR8_TheAppReadsTheFixedLimitsTheChecksHoldTo` |
| The largest request the server reads is `requestSizeMegabytes`, 30 to start with, read as it starts (the owner, 23 Nov 2026: "make this value 30 MB is configurable in db config table") | `config.RequestSize` | `TestR17_TheLargestRequestIsTheConfigValueInMegabytes` |
| The largest picture and file are `pictureLimitBytes` and `fileLimitBytes`, a changed value holding at the next file, and every word naming one says it (#97 D2) | `config.FileLimitsOf`, `attachments.Keep`, `translations.Words` | `TestR97_TheFileLimitsAreTheConfigsAndTheWordsSayThem` |
| A body past it is refused before any route reads it, on the API and the web alike | `http.MaxBytesHandler` in `serve` | `TestR17_ABodyOverTheConfiguredSizeIsRefused` |
| A value that is no whole number of megabytes above 0, or none, stops the server at its start, naming the key | `config.RequestSize` | `TestR17_ALargestRequestThatIsNoNumberOfMegabytesIsRefused`, `TestTheServerRefusesToStartOnWhatItCannotWorkWith` |
| `GET /config` answers the rows marked `is_public` alone; a setting kept by the server is hidden unless marked, and a public one stays public when kept again (#186 R3, R4) | `config.Map`, the `PublicValues` query, `SaveValue` | `TestR186_R3_TheAppReadsOnlyPublicSettings` |
| Every other setting an instance needs is a hidden row of its own database, read as the server starts after a `REDIX_` variable, which wins and is kept (#186 R1, R6) | `environment.Read`, `config.Stored`, `config.Save` | `TestR186_R1_TheServerReadsItsSettingsFromItsDatabase`, `TestR186_R6_AnEnvironmentValueWinsAndIsSaved` |
| Where the database lies comes from the environment alone, and the first admin's password is never kept; an empty database with no password set stops the server, naming it (#186 R5, R7) | `environment.DatabasePathOf`, `neverKept`, `auth.SeedAdmin` | `TestR186_R5_WhereTheDatabaseIsComesFromTheEnvironment`, `TestR186_R7_TheFirstAdminsPasswordIsNeverSaved`, `TestR186_R7_NoFirstAdminWithoutAPassword` |
| `redix-server settings export` writes an instance's settings as a settings file holds them, and `settings import` keeps the file on its standard input, so a copied database gets its instance's settings back (#186 R8, R9) | `environment.Lines`, `environment.Kept`, `command` in `cmd/server` | `TestR186_R8_ExportThenImportGivesTheSameSettings` |
