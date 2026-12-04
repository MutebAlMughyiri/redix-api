// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// Findings row 417: an entry the phone kept with no connection is entered when it was typed, never later than it arrived, and one sent as it
// was typed when it arrives; the history says when each arrived.
func TestRow417_AnEntryKeptOfflineIsEnteredWhenItWasTypedAndTheHistorySaysWhenItArrived(t *testing.T) {
	arrived := time.Date(2026, 11, 24, 17, 0, 0, 0, time.UTC)
	a := approved(t, arrived)
	typedOffline := arrived.Add(-8 * time.Hour)
	for _, sending := range []struct {
		name      string
		enteredAt string
		want      time.Time
	}{
		{"kept offline", typedOffline.Format(time.RFC3339Nano), typedOffline},
		{"kept on a phone whose clock ran ahead", arrived.Add(time.Hour).Format(time.RFC3339Nano), arrived},
		{"sent as it was typed", "", arrived},
	} {
		id := uuid.Must(uuid.NewV7())
		body := map[string]any{"id": id, "itemId": a.item, "tableId": a.table, "date": "2026-11-24", "movement": "plus", "amount": 100, "accountId": a.account,
			"paymentMethodId": a.method, "description": "", "columnValues": map[string]string{}}
		if sending.enteredAt != "" {
			body["enteredAt"] = sending.enteredAt
		}
		sent, _ := json.Marshal(body)
		if code, answer := a.Ask("POST", a.path+"/entries", string(sent), a.token); code != 201 {
			t.Fatalf("%s: %d %v", sending.name, code, answer)
		}
		_, read := a.Ask("GET", a.path+"/entries/"+id.String(), "", a.token)
		entered, _ := time.Parse(time.RFC3339Nano, testapi.Field(testapi.Field(read, "entry"), "createdAt").(string))
		if !entered.Equal(sending.want) {
			t.Errorf("%s: entered %v, want %v", sending.name, entered, sending.want)
		}
		var historyAt string
		if err := a.Database.Read.QueryRow("SELECT at FROM history WHERE record_id = ?", id.String()).Scan(&historyAt); err != nil {
			t.Fatal(err)
		}
		if at, _ := time.Parse(time.RFC3339Nano, historyAt); !at.Equal(arrived) {
			t.Errorf("%s: the history says %s, want when it arrived", sending.name, historyAt)
		}
	}
}
