// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package environment

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func lookupIn(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

const key = "dGVzdC1rZXktZm9yLWdvLWJhY2tlbmQtb25seS0zMmI="

func TestR11_AnEnvironmentsOwnSettingWinsOverTheShared(t *testing.T) {
	got, err := Read(lookupIn(map[string]string{
		"REDIX_Environment": "QA", "REDIX_Jwt__SigningKey": key,
		"REDIX_Admin__Username": "shared-admin", "REDIX_QA_Admin__Username": "real-admin", "REDIX_Urls": "http://127.0.0.1:5012",
	}))
	if err != nil || got.AdminUsername != "real-admin" || got.Urls != "http://127.0.0.1:5012" || got.Environment != "QA" {
		t.Errorf("%+v %v", got, err)
	}
}

func TestR11_WhatIsNotSetTakesDotNetsDefault(t *testing.T) {
	got, err := Read(lookupIn(map[string]string{"REDIX_Jwt__SigningKey": key, "LOCALAPPDATA": `C:\Users\someone\AppData\Local`, "HOME": "/home/someone"}))
	if err != nil {
		t.Fatal(err)
	}
	if got.Environment != "Production" || got.Urls != "http://0.0.0.0:5012" || got.RegistrationsPerHour != 5 || got.EmailCodesPerHour != 5 ||
		got.SignIn != (SignIn{SessionIdle: 12 * time.Hour, WebSessionIdle: 10 * time.Minute, WrongPasswordsBeforeLock: 5, LockDuration: 15 * time.Minute, PasswordMinimumLength: 8}) {
		t.Errorf("%+v", got)
	}
	if !strings.Contains(got.AttachmentsFolder, "Redix") || !strings.HasSuffix(got.AttachmentsFolder, "Attachments") {
		t.Errorf("attachments folder %s", got.AttachmentsFolder)
	}
}

func TestR11_TheAPIDoesNotStartWithoutItsSigningKey(t *testing.T) {
	for _, value := range []string{"", "not base64!"} {
		if _, err := Read(lookupIn(map[string]string{"REDIX_Jwt__SigningKey": value})); err == nil || !strings.Contains(err.Error(), "REDIX_Jwt__SigningKey") {
			t.Errorf("%q: %v", value, err)
		}
	}
	if _, err := Read(lookupIn(map[string]string{})); err == nil {
		t.Error("started with no key")
	}
}

func TestR11_DevAndQaTakeWhatTheirSettingsFilesNamedEachWithItsOwnDatabaseAndASetVariableStillWins(t *testing.T) {
	dev, err := Read(lookupIn(map[string]string{"REDIX_Environment": "Dev", "REDIX_Jwt__SigningKey": key, "LOCALAPPDATA": "data", "HOME": "data"}))
	if err != nil {
		t.Fatal(err)
	}
	if dev.Urls != "http://127.0.0.1:5010" || dev.AdminUsername != "dev-admin" || dev.RegistrationsPerHour != 100000 || dev.EmailCodesPerHour != 100000 ||
		filepath.Base(dev.DatabasePath) != "RedixDev.db" {
		t.Errorf("Dev read %+v", dev)
	}
	qa, err := Read(lookupIn(map[string]string{"REDIX_Environment": "QA", "REDIX_Jwt__SigningKey": key, "REDIX_Urls": "http://0.0.0.0:6000", "LOCALAPPDATA": "data", "HOME": "data"}))
	if err != nil {
		t.Fatal(err)
	}
	if qa.Urls != "http://0.0.0.0:6000" || qa.AdminUsername != "real-admin" || qa.RegistrationsPerHour != 5 || filepath.Base(qa.DatabasePath) != "RedixQA.db" {
		t.Errorf("QA read %+v", qa)
	}
}

// Prod answers HTTPS on the domain its settings name and keeps its data and certificate where deploy/setup.sh lays them out (#145 D1).
func TestR11_ProdAnswersOnItsDomainAndKeepsItsDataWhereTheDeployLaysItOut(t *testing.T) {
	prod, err := Read(lookupIn(map[string]string{
		"REDIX_Environment": "Prod", "REDIX_Jwt__SigningKey": key, "REDIX_Prod_Admin__Username": "owner", "REDIX_Domain": "redix.example",
		"REDIX_Urls": "https://:8443;http://:80",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if prod.Urls != "https://:8443;http://:80" || prod.Domain != "redix.example" || prod.CertificatesFolder != "/var/lib/redix/certificates" || prod.DatabasePath != "/var/lib/redix/prod/redix.db" ||
		prod.AttachmentsFolder != "/var/lib/redix/prod/attachments" || prod.EmailFolder != "/var/lib/redix/prod/emails" || prod.AdminUsername != "owner" ||
		prod.RegistrationsPerHour != 5 {
		t.Errorf("Prod read %+v", prod)
	}
}

// Production's HTTP port proves the names Certificates__Proves lists, ";" between them, besides its own; an instance that proves none lists none
// (#145 D-R25).
func TestR25_ProductionProvesTheNamesOfTheServersOtherInstances(t *testing.T) {
	for proves, want := range map[string][]string{"qa.redix.example;dev.redix.example": {"qa.redix.example", "dev.redix.example"}, "": nil} {
		settings, err := Read(lookupIn(map[string]string{"REDIX_Environment": "Prod", "REDIX_Jwt__SigningKey": key, "REDIX_Certificates__Proves": proves}))
		if err != nil {
			t.Fatalf("%q: %v", proves, err)
		}
		if !slices.Equal(settings.CertificatesProves, want) {
			t.Errorf("%q proves %q, want %q", proves, settings.CertificatesProves, want)
		}
	}
}

func TestR4_OnlyDevAndQaServeTheAPIDocument(t *testing.T) {
	for environment, documented := range map[string]bool{"Dev": true, "QA": true, "Prod": false, "Production": false, "Staging": false} {
		settings, err := Read(lookupIn(map[string]string{"REDIX_Environment": environment, "REDIX_Jwt__SigningKey": key}))
		if err != nil {
			t.Fatalf("%s: %v", environment, err)
		}
		if settings.Documented != documented {
			t.Errorf("%s documented %v, want %v", environment, settings.Documented, documented)
		}
	}
}

// Dev and QA name no domain, so they answer plain HTTP on Urls, as on the owner's PC today (#145 D1).
func TestR11_DevAndQaNameNoDomain(t *testing.T) {
	for _, name := range []string{"Dev", "QA"} {
		settings, err := Read(lookupIn(map[string]string{"REDIX_Environment": name, "REDIX_Jwt__SigningKey": key}))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if settings.Domain != "" {
			t.Errorf("%s read the domain %q", name, settings.Domain)
		}
	}
}

func TestNFR09_TheSessionTimeoutIsTheConfigFilesAndRefusesWhatIsNoDuration(t *testing.T) {
	got, err := Read(lookupIn(map[string]string{"REDIX_Jwt__SigningKey": key, "REDIX_Sessions__IdleTimeout": "30m"}))
	if err != nil || got.SignIn.SessionIdle != 30*time.Minute {
		t.Errorf("30m: %v %v", got.SignIn.SessionIdle, err)
	}
	for _, wrong := range []string{"12", "0h", "-1h", "soon"} {
		if _, err := Read(lookupIn(map[string]string{"REDIX_Jwt__SigningKey": key, "REDIX_Sessions__IdleTimeout": wrong})); err == nil {
			t.Errorf("%q was taken", wrong)
		}
	}
}

// #97 D1 (the owner, 24 Nov 2026): the wrong passwords that lock an account, how long it stays locked and the shortest password are each
// instance's config file's, as the session timeout is, and a value that is no number above zero stops the API from starting.
func TestR97_TheSignInPolicyIsTheConfigFilesAndRefusesWhatIsNoValue(t *testing.T) {
	got, err := Read(lookupIn(map[string]string{"REDIX_Jwt__SigningKey": key, "REDIX_SignIn__WrongPasswordsBeforeLock": "3", "REDIX_SignIn__LockDuration": "1h",
		"REDIX_Passwords__MinimumLength": "12"}))
	if err != nil || got.SignIn.WrongPasswordsBeforeLock != 3 || got.SignIn.LockDuration != time.Hour || got.SignIn.PasswordMinimumLength != 12 {
		t.Errorf("%+v %v", got.SignIn, err)
	}
	for variable, wrong := range map[string]string{"REDIX_SignIn__WrongPasswordsBeforeLock": "0", "REDIX_SignIn__LockDuration": "15",
		"REDIX_Passwords__MinimumLength": "eight"} {
		if _, err := Read(lookupIn(map[string]string{"REDIX_Jwt__SigningKey": key, variable: wrong})); err == nil {
			t.Errorf("%s=%s was taken", variable, wrong)
		}
	}
}

// NFR-09 (the owner, 25 Nov 2026): the web's session timeout is its own setting, 10 minutes to start with, and the web's sign-in takes it.
func TestR16_TheWebsSessionTimeoutIsItsOwnSettingAndTheWebTakesIt(t *testing.T) {
	got, err := Read(lookupIn(map[string]string{"REDIX_Jwt__SigningKey": key, "REDIX_Sessions__WebIdleTimeout": "20m"}))
	if err != nil || got.SignIn.WebSessionIdle != 20*time.Minute || got.SignIn.ForTheWeb().SessionIdle != 20*time.Minute || got.SignIn.SessionIdle != 12*time.Hour {
		t.Errorf("%+v %v", got.SignIn, err)
	}
	if _, err := Read(lookupIn(map[string]string{"REDIX_Jwt__SigningKey": key, "REDIX_Sessions__WebIdleTimeout": "ten"})); err == nil {
		t.Error("a web timeout that is no duration was taken")
	}
}
