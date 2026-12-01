// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package replay

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// rule is a business rule's number as the BRS writes it and as a test's name or comment may: BR-13, BR13, AC-46.2, AC_46_2. This file is no
// test of any rule, so the gate leaves it out.
var rule = regexp.MustCompile(`(?:^|Test|[^A-Za-z])(BR|FR|NFR|AC)[-_]?(\d+)(?:[._](\d+))?`)

// rulesIn is every rule text names, each written as the BRS writes it, two digits before its point: BR-07, AC-46.2.
func rulesIn(text string) []string {
	var rules []string
	for _, found := range rule.FindAllStringSubmatch(text, -1) {
		number := found[1] + "-" + strings.Repeat("0", max(0, 2-len(found[2]))) + found[2]
		if found[3] != "" {
			number += "." + found[3]
		}
		rules = append(rules, number)
	}
	return rules
}

// cited is a name in backticks, the way a page's row cites the test that proves it.
var cited = regexp.MustCompile("`([A-Za-z0-9_.]+)`")

// redix-api #95 R1 to R5: every rule a use case page's table names is named by a test - the name or comment of a Go test, or the name of a .NET
// recording the replay runs - or its row cites a recording the replay runs, as `Class.Name` or `Name`, since a recording keeps .NET's name; so no
// rule arrives unproven. A row that says retired, and a page that opens **Retired, name what no longer holds.
func TestEveryRuleOnAUseCasePageIsNamedByATest(t *testing.T) {
	named := map[string]bool{}
	err := filepath.WalkDir(filepath.Join("..", ".."), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, "_test.go") || entry.Name() == "rules_test.go" {
			return err
		}
		source, err := os.ReadFile(path)
		for _, number := range rulesIn(string(source)) {
			named[number] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	tests, order, _ := recorded(t)
	replayed, _, _, _ := chosen(t, tests, order)
	runs := map[string]bool{}
	for _, name := range replayed {
		for _, number := range rulesIn(name) {
			named[number] = true
		}
		_, short, _ := strings.Cut(name, ".")
		runs[name], runs[short] = true, true
	}
	pages, _ := filepath.Glob(filepath.Join("..", "..", "..", "docs", "use-cases", "*.md"))
	if len(pages) == 0 {
		t.Fatal("no use case pages")
	}
	for _, page := range pages {
		text, _ := os.ReadFile(page)
		if opening, _, _ := strings.Cut(string(text), "\n## "); strings.Contains(opening, "**Retired") {
			continue
		}
		var unnamed []string
		for line := range strings.Lines(string(text)) {
			replays := slices.ContainsFunc(cited.FindAllStringSubmatch(line, -1), func(name []string) bool { return runs[name[1]] })
			if strings.HasPrefix(line, "|") && !strings.Contains(strings.ToLower(line), "retired") && !replays {
				for _, number := range rulesIn(line) {
					if !named[number] && !slices.Contains(unnamed, number) {
						unnamed = append(unnamed, number)
					}
				}
			}
		}
		if len(unnamed) > 0 {
			t.Errorf("%s names %s, which no test names", filepath.Base(page), strings.Join(unnamed, ", "))
		}
	}
}
