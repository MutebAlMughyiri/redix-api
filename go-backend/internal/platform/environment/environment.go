// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package environment owns the API's settings, each under one name: Jwt__SigningKey, kept as a row of the instance's database (redix-api #186 R1),
// and given by a variable when one is set, REDIX_Jwt__SigningKey, or an environment's own REDIX_{Environment}_Jwt__SigningKey, which wins
// (redix-api #118).
package environment

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// SessionIdleDefault is how long a session lasts unused on an instance that names no other (NFR-09), on the web as on the phone (redix-api #190 Q1).
const SessionIdleDefault = 12 * time.Hour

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
	// SigningKey signs access tokens; at least 256 bits, kept base64 (Jwt__SigningKey).
	SigningKey []byte
	// AdminEmail is the first admin's, made when there is no user (Admin__Email, redix-api #190 D2).
	AdminEmail string
	// SessionIdle is how long a session lasts unused on a phone, and WebSessionIdle on the web (Sessions__IdleTimeout, Sessions__WebIdleTimeout,
	// NFR-09).
	SessionIdle, WebSessionIdle time.Duration
	// AttachmentsFolder keeps uploaded files (Attachments__Folder, NFR-10, R32); no backup copies it, #157 having closed on 15 Dec 2026 with none.
	AttachmentsFolder string
	// TypstPath is the typst binary that makes the report PDFs (Typst__Path, #140 D2); typst on the path by default.
	TypstPath string
	// ResendKey is the Resend key the instance's mails are sent with, as Resend's templates (redix-api #191 D7); "" keeps each one in the folder,
	// as on the owner's PC. EmailFrom is the address they come from. ResendURL stands for Resend's address, the tests' stand-in; "" is Resend's
	// own (Email__ResendKey, Email__From, Email__ResendUrl, redix-api #141).
	ResendKey, EmailFrom, ResendURL string
	// SignInTemplateArabic and the three beside it name the code mails' templates at the mail provider, as rows of the instance's database, so a
	// move to another provider changes only these (Email__Templates__SignIn__ar, ..., redix-api #191, the owner, 11 Dec 2026).
	SignInTemplateArabic, SignInTemplateEnglish, ConfirmTemplateArabic, ConfirmTemplateEnglish string
	// NoticeTemplateArabic and NoticeTemplateEnglish name the template a notification is mailed as (Email__Templates__Notice__ar, ...,
	// redix-api #124 D4).
	NoticeTemplateArabic, NoticeTemplateEnglish string
	// WelcomeTemplateArabic and WelcomeTemplateEnglish name the template the welcome to a project is mailed as, with the app's store badges
	// (Email__Templates__Welcome__ar, ..., redix-api #219).
	WelcomeTemplateArabic, WelcomeTemplateEnglish string
	// EmailFolder keeps each email instead of sending it where no mail server is named (Email__Folder).
	EmailFolder string
	// GoogleClientID and GoogleClientSecret are the instance's Google client, the second way in (redix-api #190 R20); "" where it offers no Google
	// sign-in (Google__ClientId, Google__ClientSecret, redix-api #188 R7). GoogleURL stands for Google's three addresses, the tests' stand-in; "" is
	// Google's own (Google__Url, redix-api #141 D10).
	GoogleClientID, GoogleClientSecret, GoogleURL string
	// TelegramToken and TelegramBot are the instance's Telegram bot, which carries a mobile's sign-in code; "" where it has none. TelegramURL is
	// where the Bot API answers, Telegram's own by default (Telegram__Token, Telegram__Bot, Telegram__Url, redix-api #215 D3, D10).
	TelegramToken, TelegramBot, TelegramURL string
	// PushFirebaseKey is the JSON key of the Google service account that sends the instance's pushes through Firebase Cloud Messaging, and
	// PushHuaweiApp and PushHuaweiSecret are its Huawei Push Kit app; "" where it holds none, so pushes through that service are off (redix-api #53
	// D8). PushURL stands for both services' every address, the tests' stand-in; "" is the services' own (Push__FirebaseKey, Push__HuaweiApp,
	// Push__HuaweiSecret, Push__Url, R18).
	PushFirebaseKey, PushHuaweiApp, PushHuaweiSecret, PushURL string
	// Stores is REDIX's page in each store the web's sign-in names (Stores__AppStore, Stores__GooglePlay, Stores__AppGallery, redix-api #162 D6).
	Stores Stores
	// MonitoringURL is the Grafana Shared settings › Monitoring opens in a tab of its own: the server's own, https://localhost:3000, unless set;
	// setup.sh sets production's name on port 3000 in every instance, the three sharing one Grafana (Monitoring__Url, redix-api #151 D11).
	MonitoringURL string
	// ProfilingAddress is where Go's profiler answers, a port on the server itself such as 127.0.0.1:6060, reached by an ssh tunnel and never through
	// the firewall; "" while it is off, as every instance starts (Profiling__Address, the owner 27 Dec 2026). It is a setting the database keeps,
	// switched on and off with settings import and read at the start (redix-api #232 R52).
	ProfilingAddress string
	// MetricsAddress is where the metrics page answers, a port on the server itself such as 127.0.0.1:9470, which VictoriaMetrics reads every 30
	// seconds and the firewall never opens; "" while it is off, as on the PC; setup.sh sets each instance's (Metrics__Address, redix-api #151,
	// the owner 28 Dec 2026).
	MetricsAddress string
	// CountQueries says whether the metrics page shows how often each named query ran and how long its runs took: only while Metrics__Queries is
	// true, off as every instance starts, a setting the database keeps, switched with settings import and read at the start (redix-api #232, step 6).
	CountQueries bool
	// Documented says whether the API serves its OpenAPI document and Swagger UI: in Dev and QA, never in Prod or an environment no settings
	// name, since the document lists every route to anyone who asks (redix-api #142 R4).
	Documented bool
	// MovableClock lets the tests run the server's clock ahead, through PUT /test/clock: only in Dev, only while REDIX_Clock__Movable is true,
	// and never kept, so no database copied from a test server carries it (redix-api #232 R6).
	MovableClock bool
	// Given is every value a REDIX_ variable gave, by key, which the server keeps in its database as it starts, so the database holds every
	// setting (#186 R6); never where the database is (neverKept).
	Given map[string]string
}

// Stores is REDIX's page in the App Store, Google Play and AppGallery, "" for a store that does not list REDIX (redix-api #162 R5, R8).
type Stores struct {
	AppStore, GooglePlay, AppGallery string
}

// neverKept are the settings no database keeps: where it is, and the tests' clock, on only while its variable is set.
var neverKept = []string{"Database__Path", "Clock__Movable"}

// named is what each environment's settings name that is not a secret: where Dev and QA listen, each keeping its own database file,
// Redix{Environment}.db (DatabasePathOf); Prod is the published server, answering HTTPS on its domain itself
// (#145 D1) and keeping its database and files under /var/lib/redix/prod and its certificate in /var/lib/redix/certificates, which the server's
// qa and dev instances share (#145 D-R25), as deploy/setup.sh lays them out; its ports are its server's own, REDIX_Urls in its database (#186),
// where the firewall reads them too. Its secrets are the server's own, in its database too (deploy/prod.env.example).
// A variable set in the environment wins over all of it.
var named = map[string]map[string]string{
	"Dev": {"Urls": "http://127.0.0.1:5010", "Web__Urls": "http://127.0.0.1:5020"},
	"QA":  {"Urls": "http://127.0.0.1:5012", "Web__Urls": "http://127.0.0.1:5022"},
	"Prod": {"Database__Path": "/var/lib/redix/prod/redix.db", "Attachments__Folder": "/var/lib/redix/prod/attachments",
		"Email__Folder": "/var/lib/redix/prod/emails", "Certificates__Folder": "/var/lib/redix/certificates"},
}

// Read is the settings: of each, an environment's own variable, then the shared one, then the row stored keeps (the instance's database, #186 R1),
// then what the environment's settings name, then the setting's own default. What a variable gave is in Given, for the server to keep.
func Read(lookup func(string) (string, bool), stored map[string]string) (Settings, error) {
	environment, err := environmentOf(lookup)
	if err != nil {
		return Settings{}, err
	}
	given := map[string]string{}
	get := getter(lookup, environment, stored, given)
	settings := textsOf(get, dataFolder(lookup))
	if err := settings.parse(get); err != nil {
		return Settings{}, err
	}
	settings.Environment, settings.DatabasePath, settings.Given = environment, databasePathIn(lookup, environment), given
	settings.Documented = environment == "Dev" || environment == "QA"
	settings.MovableClock = environment == "Dev" && getter(lookup, environment, nil, given)("Clock__Movable", "") == "true"
	return settings, nil
}

// textsOf is every setting read as its text, each with its own default; data is the folder that holds what no setting places elsewhere.
func textsOf(get func(key, fallback string) string, data string) Settings {
	return Settings{
		Urls:                   get("Urls", "http://0.0.0.0:5012"),
		WebUrls:                get("Web__Urls", ""),
		Domain:                 get("Domain", ""),
		CertificatesFolder:     get("Certificates__Folder", filepath.Join(data, "Certificates")),
		CertificatesProves:     strings.FieldsFunc(get("Certificates__Proves", ""), func(separator rune) bool { return separator == ';' }),
		AdminEmail:             get("Admin__Email", ""),
		AttachmentsFolder:      get("Attachments__Folder", filepath.Join(data, "Attachments")),
		TypstPath:              get("Typst__Path", "typst"),
		ResendKey:              get("Email__ResendKey", ""),
		EmailFrom:              get("Email__From", ""),
		ResendURL:              get("Email__ResendUrl", ""),
		SignInTemplateArabic:   get("Email__Templates__SignIn__ar", ""),
		SignInTemplateEnglish:  get("Email__Templates__SignIn__en", ""),
		ConfirmTemplateArabic:  get("Email__Templates__Confirm__ar", ""),
		ConfirmTemplateEnglish: get("Email__Templates__Confirm__en", ""),
		NoticeTemplateArabic:   get("Email__Templates__Notice__ar", ""),
		NoticeTemplateEnglish:  get("Email__Templates__Notice__en", ""),
		WelcomeTemplateArabic:  get("Email__Templates__Welcome__ar", ""),
		WelcomeTemplateEnglish: get("Email__Templates__Welcome__en", ""),
		EmailFolder:            get("Email__Folder", filepath.Join(data, "Emails")),
		GoogleClientID:         get("Google__ClientId", ""),
		GoogleClientSecret:     get("Google__ClientSecret", ""),
		GoogleURL:              get("Google__Url", ""),
		TelegramToken:          get("Telegram__Token", ""),
		TelegramBot:            get("Telegram__Bot", ""),
		TelegramURL:            get("Telegram__Url", "https://api.telegram.org"),
		PushFirebaseKey:        get("Push__FirebaseKey", ""),
		PushHuaweiApp:          get("Push__HuaweiApp", ""),
		PushHuaweiSecret:       get("Push__HuaweiSecret", ""),
		PushURL:                get("Push__Url", ""),
		CountQueries:           get("Metrics__Queries", "") == "true",
	}
}

// environmentOf is the settings' environment, Dev, QA or Prod (REDIX_Environment). A start that names none, or names it empty, stops before
// any database opens, naming the variable: with Prod as the default, the program run by hand on the server opened production's database and
// migrated it (the owner, 28 Dec 2026, reversing findings row 627 of redix-api #225).
func environmentOf(lookup func(string) (string, bool)) (string, error) {
	if environment, _ := lookup("REDIX_Environment"); environment != "" {
		return environment, nil
	}
	return "", errors.New("set the REDIX_Environment environment variable to Dev, QA or Prod: a start that names no environment opens no database")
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

// WebAddress is the web's address as a person opens it, for a link in an email (redix-api #124 D10): HTTPS on the domain at the port Web__Urls
// names where there is a domain, as setup.sh prints it, else Web__Urls' first address; "" for no web.
func (s Settings) WebAddress() string {
	first, _, _ := strings.Cut(s.WebUrls, ";")
	if s.Domain == "" || first == "" {
		return first
	}
	return "https://" + s.Domain + ":" + first[strings.LastIndex(first, ":")+1:]
}
