// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package environment

import (
	"path/filepath"
	"runtime"
)

// DatabasePathOf is where the instance's database lies, from the variables and the environment's settings alone: the server needs it before
// the database opens, so the database cannot name it (#186 R5). A start that names no environment has none (environmentOf).
func DatabasePathOf(lookup func(string) (string, bool)) (string, error) {
	environment, err := environmentOf(lookup)
	if err != nil {
		return "", err
	}
	return databasePathIn(lookup, environment), nil
}

// databasePathIn is where environment's database lies: Database__Path, else Redix{Environment}.db for Dev and QA, redix.db for any other, in
// the local data folder.
func databasePathIn(lookup func(string) (string, bool), environment string) string {
	databaseFile := "redix.db"
	if _, isNamed := named[environment]; isNamed {
		databaseFile = "Redix" + environment + ".db"
	}
	return getter(lookup, environment, nil, map[string]string{})("Database__Path", filepath.Join(dataFolder(lookup), databaseFile))
}

// dataFolder is where an instance keeps what no setting places elsewhere: Redix in the operating system's local data folder.
func dataFolder(lookup func(string) (string, bool)) string {
	return filepath.Join(localData(runtime.GOOS, lookup), "Redix")
}

// localData is the user's local application data folder on the operating system goos: %LOCALAPPDATA% on Windows, $XDG_DATA_HOME or ~/.local/share
// elsewhere.
func localData(goos string, lookup func(string) (string, bool)) string {
	if goos == "windows" {
		return valueOr(lookup, "LOCALAPPDATA", ".")
	}
	if folder, ok := lookup("XDG_DATA_HOME"); ok {
		return folder
	}
	return filepath.Join(valueOr(lookup, "HOME", "."), ".local", "share")
}

func valueOr(lookup func(string) (string, bool), key, fallback string) string {
	if value, ok := lookup(key); ok {
		return value
	}
	return fallback
}
