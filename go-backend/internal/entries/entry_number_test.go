// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"context"
	"slices"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// numbers is the number of each row the list at path answers token, in its order.
func (a project) numbers(path, token string) []any {
	a.t.Helper()
	code, rows := a.Ask("GET", a.path+path, ``, token)
	if code != 200 {
		a.t.Fatalf("%s: %d %v", path, code, rows)
	}
	var numbers []any
	for _, row := range rows.([]any) {
		numbers = append(numbers, testapi.Field(row, "number"))
	}
	return numbers
}

// D3, G1: entries arriving one after another each take a number of their own, by one atomic update of the project's counter, as .NET's
// recording sent them; the unique index refuses a second entry of the project with the same number, so two at the same moment cannot share one.
func TestD3_G1_EntriesArrivingAtTheSameMomentEachTakeANumberOfTheirOwn(t *testing.T) {
	a := approved(t, started)
	for range 8 {
		a.Ask("POST", a.path+"/entries", a.purchase(uuid.NewString(), 100, false, ""), a.token)
	}
	listed := a.numbers("/entries", a.token)
	slices.SortFunc(listed, func(x, y any) int { return int(x.(float64) - y.(float64)) })
	if !slices.Equal(listed, []any{1.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0}) {
		t.Errorf("numbers: %v", listed)
	}
	if err := a.Database.Exec(context.Background(), "UPDATE entries SET number = 1 WHERE number = 2"); err == nil {
		t.Error("the database kept a second entry numbered 1")
	}
}
