// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package fixed

import "testing"

func TestANumberColumnHoldingAnythingButAnIntegerIsAFailureToRead(t *testing.T) {
	var number Number
	if err := number.Scan("12.5"); err == nil {
		t.Fatal("a text read as a number")
	}
}
