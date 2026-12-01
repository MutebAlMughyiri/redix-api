// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package environment owns the API's settings, under the names .NET read: Jwt__SigningKey, kept as a row of the instance's database
// (redix-api #186 R1), and given by a variable when one is set, REDIX_Jwt__SigningKey, or an environment's own REDIX_{Environment}_Jwt__SigningKey,
// which wins (redix-api #118).
package environment

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SignIn is how signing in holds on an instance (NFR-09, AC-01.2), each value its config file's: how long a session lasts unused on a phone
// without biometrics (Sessions__IdleTimeout) and on the web (Sessions__WebIdleTimeout), each a Go duration; the wrong passwords in a row that
// lock an account (SignIn__WrongPasswordsBeforeLock) and how long it stays locked (SignIn__LockDuration); and the shortest password
// (Passwords__MinimumLength).
type SignIn struct {
	SessionIdle              time.Duration
	WebSessionIdle           time.Duration
	WrongPasswordsBeforeLock int
	LockDuration             time.Duration
	PasswordMinimumLength    int
}

// SignInDefaults is the sign-in of an instance whose config file names none of it: 12 hours unused on a phone, 10 minutes on the web (the
// owner, 25 Nov 2026), 5 wrong passwords, 15 minutes locked, 8 characters.
var SignInDefaults = SignIn{SessionIdle: 12 * time.Hour, WebSessionIdle: 10 * time.Minute, WrongPasswordsBeforeLock: 5, LockDuration: 15 * time.Minute,
	PasswordMinimumLength: 8}

// ForTheWeb is the sign-in the web's pages hold: s, its session timeout the web's own.
func (s SignIn) ForTheWeb() SignIn {
	s.SessionIdle = s.WebSessionIdle
	return s
}

// Settings holds every setting the API reads.
type Settings struct {
	// Environment names the settings' environment, such as Dev or QA (REDIX_Environment).
	Environment string
	// Urls is where the API listens in plain HTTP when no domain is set, as Dev and QA run (Urls).
	Urls string
	// WebUrls is where the web's pages listen, read as Urls is: its first address, HTTPS with the domain's certificate when there is a domain;
	// "" for no web (Web__Urls, redix-api #161 S14).
	WebUrls string
	// Domain is the name the API answers HTTPS on, with the certificate Let's Encrypt gives it; "" where it answers plain HTTP on Urls
	// (Domain, redix-api #145 D1).
	Domain string
	// CertificatesFolder keeps the domain's certificate across restarts (Certificates__Folder, #145). The instances of one server share it, so a
	// token Let's Encrypt asks one of them for is read by the instance holding port 80 (#145 D-R25).
	CertificatesFolder string
	// CertificatesProves is the names of the server's other instances that this one's HTTP port proves to Let's Encrypt besides its own: only
	// one process can hold port 80, so production's proves qa's and dev's (Certificates__Proves, ";" between names, #145 D-R25).
	CertificatesProves []string
	// DatabasePath is the SQLite file (Database__Path).
	DatabasePath string
	// IncidentsPath is the SQLite file of the requests that failed, beside the database unless set (Incidents__Path, redix-api #150).
	IncidentsPath string
	// SigningKey signs access tokens; at least 256 bits, kept base64 (Jwt__SigningKey).
	SigningKey []byte
	// AdminUsername and AdminPassword make the first admin when there is none (Admin__Username, Admin__Password).
	AdminUsername, AdminPassword string
	// RegistrationsPerHour and EmailCodesPerHour limit asking, per hour (Registration__PermitsPerHour, EmailCodes__PermitsPerHour).
	RegistrationsPerHour, EmailCodesPerHour int
	// SignIn is how signing in holds, SignInDefaults for what the config file does not name (NFR-09, AC-01.2).
	SignIn SignIn
	// AttachmentsFolder keeps uploaded files; the backup must include it (Attachments__Folder, NFR-10, R32).
	AttachmentsFolder string
	// TypstPath is the typst binary that makes the report PDFs (Typst__Path, #140 D2); typst on the path by default.
	TypstPath string
	// EmailSmtp is the mail server every email is handed to, as host:port, and EmailFrom the address it comes from (Email__Smtp, Email__From).
	EmailSmtp, EmailFrom string
	// EmailFolder keeps each email instead of sending it where no mail server is named (Email__Folder).
	EmailFolder string
	// GoogleClientID and GoogleClientSecret are the instance's Google client, which signs people in with their Google account; "" where it
	// offers no Google sign-in (Google__ClientId, Google__ClientSecret, redix-api #188 R7).
	GoogleClientID, GoogleClientSecret string
	// Documented says whether the API serves its OpenAPI document and Swagger UI: in Dev and QA, never in Prod or an environment no settings
	// name, since the document lists every route to anyone who asks (redix-api #142 R4).
	Documented bool
	// WebFolder holds the web front end's files, served for every path that is not a route; "" while there is no front end (Web__Folder, R18).
	WebFolder string
	// Given is every value a REDIX_ variable gave, by key, which the server keeps in its database as it starts, so the database holds every
	// setting (#186 R6); never where the database is, nor the first admin's password (neverKept).
	Given map[string]string
}

// neverKept are the settings never kept in the database: where it is, which is needed to find it (#186 R5), and the first admin's password,
// which only makes the first admin, whose hash users keeps (R7).
var neverKept = []string{"Database__Path", "Admin__Password"}

// named is what each environment's settings name that is not a secret, as appsettings.{Environment}.json did: where it listens, its admin's
// username and, for Dev, which Patrol registers projects and asks codes from without end, the limits lifted. Dev and QA each keep their own
// database file, Redix{Environment}.db, as each had its own database; Prod is the published server, answering HTTPS on its domain itself
// (#145 D1) and keeping its database and files under /var/lib/redix/prod and its certificate in /var/lib/redix/certificates, which the server's
// qa and dev instances share (#145 D-R25), as deploy/setup.sh lays them out; its ports are its server's own, REDIX_Urls in /etc/redix/prod.env,
// where the firewall reads them too. Its secrets are the server's own, in /etc/redix/prod.env (deploy/prod.env.example).
// A variable set in the environment wins over all of it.
var named = map[string]map[string]string{
	"Dev": {"Urls": "http://127.0.0.1:5010", "Web__Urls": "http://127.0.0.1:5020", "Admin__Username": "dev-admin", "Registration__PermitsPerHour": "100000",
		"EmailCodes__PermitsPerHour": "100000"},
	"QA": {"Urls": "http://127.0.0.1:5012", "Web__Urls": "http://127.0.0.1:5022", "Admin__Username": "real-admin"},
	"Prod": {"Database__Path": "/var/lib/redix/prod/redix.db", "Attachments__Folder": "/var/lib/redix/prod/attachments",
		"Email__Folder": "/var/lib/redix/prod/emails", "Email__Smtp": "127.0.0.1:25", "Certificates__Folder": "/var/lib/redix/certificates"},
}

// Read is the settings: of each, an environment's own variable, then the shared one, then the row stored keeps (the instance's database,
// #186 R1), then what the environment's settings name, then .NET's default. What a variable gave is in Given, for the server to keep.
func Read(lookup func(string) (string, bool), stored map[string]string) (Settings, error) {
	environment := environmentOf(lookup)
	given := map[string]string{}
	get := getter(lookup, environment, stored, given)
	data := dataFolder(lookup)
	key, err := base64.StdEncoding.DecodeString(get("Jwt__SigningKey", ""))
	if err != nil || len(key) == 0 {
		return Settings{}, errors.New("set the REDIX_Jwt__SigningKey environment variable to a key written in base64")
	}
	registrations, err := strconv.Atoi(get("Registration__PermitsPerHour", "5"))
	if err != nil {
		return Settings{}, fmt.Errorf("REDIX_Registration__PermitsPerHour: %w", err)
	}
	emailCodes, err := strconv.Atoi(get("EmailCodes__PermitsPerHour", "5"))
	if err != nil {
		return Settings{}, fmt.Errorf("REDIX_EmailCodes__PermitsPerHour: %w", err)
	}
	signIn, err := signInOf(get)
	if err != nil {
		return Settings{}, err
	}
	databasePath := DatabasePathOf(lookup)
	return Settings{
		Environment:          environment,
		Urls:                 get("Urls", "http://0.0.0.0:5012"),
		WebUrls:              get("Web__Urls", ""),
		Domain:               get("Domain", ""),
		CertificatesFolder:   get("Certificates__Folder", filepath.Join(data, "Certificates")),
		CertificatesProves:   strings.FieldsFunc(get("Certificates__Proves", ""), func(separator rune) bool { return separator == ';' }),
		DatabasePath:         databasePath,
		Documented:           environment == "Dev" || environment == "QA",
		IncidentsPath:        get("Incidents__Path", filepath.Join(filepath.Dir(databasePath), "incidents.db")),
		SigningKey:           key,
		AdminUsername:        get("Admin__Username", ""),
		AdminPassword:        get("Admin__Password", ""),
		RegistrationsPerHour: registrations,
		EmailCodesPerHour:    emailCodes,
		SignIn:               signIn,
		AttachmentsFolder:    get("Attachments__Folder", filepath.Join(data, "Attachments")),
		TypstPath:            get("Typst__Path", "typst"),
		EmailSmtp:            get("Email__Smtp", ""),
		EmailFrom:            get("Email__From", ""),
		EmailFolder:          get("Email__Folder", filepath.Join(data, "Emails")),
		GoogleClientID:       get("Google__ClientId", ""),
		GoogleClientSecret:   get("Google__ClientSecret", ""),
		WebFolder:            get("Web__Folder", ""),
		Given:                given,
	}, nil
}

// DatabasePathOf is where the instance's database lies, from the variables and the environment's settings alone: the server needs it before
// the database opens, so the database cannot name it (#186 R5).
func DatabasePathOf(lookup func(string) (string, bool)) string {
	environment := environmentOf(lookup)
	databaseFile := "redix.db"
	if _, isNamed := named[environment]; isNamed {
		databaseFile = "Redix" + environment + ".db"
	}
	return getter(lookup, environment, nil, map[string]string{})("Database__Path", filepath.Join(dataFolder(lookup), databaseFile))
}

// environmentOf is the settings' environment, such as Dev or QA (REDIX_Environment); Production when none is named.
func environmentOf(lookup func(string) (string, bool)) string {
	return valueOr(lookup, "REDIX_Environment", "Production")
}

// dataFolder is where an instance keeps what no setting places elsewhere: Redix in the operating system's local data folder.
func dataFolder(lookup func(string) (string, bool)) string {
	return filepath.Join(localData(runtime.GOOS, lookup), "Redix")
}

// getter answers a setting of environment by its key: its own variable, then the shared one, each written into given unless neverKept, then
// stored's row, then what the environment's settings name, then fallback.
func getter(lookup func(string) (string, bool), environment string, stored, given map[string]string) func(key, fallback string) string {
	return func(key, fallback string) string {
		value, ok := lookup("REDIX_" + environment + "_" + key)
		if !ok {
			value, ok = lookup("REDIX_" + key)
		}
		if ok {
			if !slices.Contains(neverKept, key) {
				given[key] = value
			}
			return value
		}
		if value, ok := stored[key]; ok {
			return value
		}
		if value, ok := named[environment][key]; ok {
			return value
		}
		return fallback
	}
}

// signInOf is the sign-in the settings get names, each value above zero: a duration such as 12h or 30m, or a whole number.
func signInOf(get func(key, fallback string) string) (SignIn, error) {
	defaults := SignInDefaults
	idle, idleErr := time.ParseDuration(get("Sessions__IdleTimeout", defaults.SessionIdle.String()))
	webIdle, webIdleErr := time.ParseDuration(get("Sessions__WebIdleTimeout", defaults.WebSessionIdle.String()))
	wrong, wrongErr := strconv.Atoi(get("SignIn__WrongPasswordsBeforeLock", strconv.Itoa(defaults.WrongPasswordsBeforeLock)))
	lock, lockErr := time.ParseDuration(get("SignIn__LockDuration", defaults.LockDuration.String()))
	shortest, shortestErr := strconv.Atoi(get("Passwords__MinimumLength", strconv.Itoa(defaults.PasswordMinimumLength)))
	switch {
	case idleErr != nil || idle <= 0:
		return SignIn{}, fmt.Errorf("REDIX_Sessions__IdleTimeout: a duration above zero, such as 12h or 30m: %q", get("Sessions__IdleTimeout", ""))
	case webIdleErr != nil || webIdle <= 0:
		return SignIn{}, fmt.Errorf("REDIX_Sessions__WebIdleTimeout: a duration above zero, such as 10m: %q", get("Sessions__WebIdleTimeout", ""))
	case wrongErr != nil || wrong <= 0:
		return SignIn{}, fmt.Errorf("REDIX_SignIn__WrongPasswordsBeforeLock: a whole number above zero: %q", get("SignIn__WrongPasswordsBeforeLock", ""))
	case lockErr != nil || lock <= 0:
		return SignIn{}, fmt.Errorf("REDIX_SignIn__LockDuration: a duration above zero, such as 15m: %q", get("SignIn__LockDuration", ""))
	case shortestErr != nil || shortest <= 0:
		return SignIn{}, fmt.Errorf("REDIX_Passwords__MinimumLength: a whole number above zero: %q", get("Passwords__MinimumLength", ""))
	}
	return SignIn{SessionIdle: idle, WebSessionIdle: webIdle, WrongPasswordsBeforeLock: wrong, LockDuration: lock, PasswordMinimumLength: shortest}, nil
}

// Lines is stored as a settings file holds it, a REDIX_key=value line each, by key: what settings export writes (#186 D4, R8).
func Lines(stored map[string]string) string {
	var lines strings.Builder
	for _, key := range slices.Sorted(maps.Keys(stored)) {
		_, _ = fmt.Fprintf(&lines, "REDIX_%s=%s\n", key, stored[key])
	}
	return lines.String()
}

// Kept is what a settings file's text names, by key, for the instance of lookup's environment, as systemd reads such a file: a line's text
// after its first =, an environment's own name read as the shared one, every line not a REDIX_ setting skipped, and neither the environment
// nor what neverKept names kept: what settings import keeps (#186 D4, R9).
func Kept(text string, lookup func(string) (string, bool)) map[string]string {
	ownPrefix := environmentOf(lookup) + "_"
	kept := map[string]string{}
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r", ""), "\n") {
		name, value, isSetting := strings.Cut(line, "=")
		key, isOurs := strings.CutPrefix(name, "REDIX_")
		key = strings.TrimPrefix(key, ownPrefix)
		if isSetting && isOurs && key != "Environment" && !slices.Contains(neverKept, key) {
			kept[key] = value
		}
	}
	return kept
}

func valueOr(lookup func(string) (string, bool), key, fallback string) string {
	if value, ok := lookup(key); ok {
		return value
	}
	return fallback
}

// localData is the folder .NET called LocalApplicationData on the operating system goos: %LOCALAPPDATA% on Windows, $XDG_DATA_HOME or
// ~/.local/share elsewhere.
func localData(goos string, lookup func(string) (string, bool)) string {
	if goos == "windows" {
		return valueOr(lookup, "LOCALAPPDATA", ".")
	}
	if folder, ok := lookup("XDG_DATA_HOME"); ok {
		return folder
	}
	return filepath.Join(valueOr(lookup, "HOME", "."), ".local", "share")
}
