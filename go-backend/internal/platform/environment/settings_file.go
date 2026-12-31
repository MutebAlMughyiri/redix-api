// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package environment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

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
// nor what neverKept names kept: what settings import keeps (#186 D4, R9). A start that names no environment keeps nothing (environmentOf).
func Kept(text string, lookup func(string) (string, bool)) (map[string]string, error) {
	environment, err := environmentOf(lookup)
	if err != nil {
		return nil, err
	}
	ownPrefix := environment + "_"
	kept := map[string]string{}
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r", ""), "\n") {
		name, value, isSetting := strings.Cut(line, "=")
		key, isOurs := strings.CutPrefix(name, "REDIX_")
		key = strings.TrimPrefix(key, ownPrefix)
		if isSetting && isOurs && key != "Environment" && !slices.Contains(neverKept, key) {
			kept[key] = value
		}
	}
	return kept, nil
}
