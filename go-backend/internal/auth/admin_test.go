// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package auth

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
)

var now = moment.Of(time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC))

func emptyDatabase(t *testing.T) db.DB {
	t.Helper()
	database, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "redix.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func count(t *testing.T, database db.DB, query string) int {
	t.Helper()
	var n int
	if err := database.Read.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// BR-29, redix-api #190 D2: an empty database gets its admin, whose email the settings name, called by it, and who may approve projects.
func TestBR29_R190_D2_AnEmptyDatabaseGetsItsAdminByTheirEmailWhoMayApproveProjects(t *testing.T) {
	database := emptyDatabase(t)
	if err := SeedAdmin(context.Background(), database, "admin@redix.example", now); err != nil {
		t.Fatal(err)
	}
	if got := count(t, database, `SELECT count(*) FROM users JOIN system_permissions ON system_permissions.user_id = users.id
		WHERE email = 'admin@redix.example' AND display_name = 'admin@redix.example' AND permission = 'ApproveProjects'`); got != 1 {
		t.Errorf("admins: %d", got)
	}
}

func TestBR29_ADatabaseWithUsersGetsNoSecondAdmin(t *testing.T) {
	database := emptyDatabase(t)
	for _, email := range []string{"admin@redix.example", "other@redix.example"} {
		if err := SeedAdmin(context.Background(), database, email, now); err != nil {
			t.Fatal(err)
		}
	}
	if got := count(t, database, "SELECT count(*) FROM users"); got != 1 {
		t.Errorf("users: %d", got)
	}
}

func TestBR29_NoAdminIsMadeWithoutAnEmail(t *testing.T) {
	database := emptyDatabase(t)
	if err := SeedAdmin(context.Background(), database, "", now); err != nil {
		t.Fatal(err)
	}
	if got := count(t, database, "SELECT count(*) FROM users"); got != 0 {
		t.Errorf("users: %d", got)
	}
}

// redix-api #190 D2: a first admin's email that is none stops the server, naming the variable, and makes no one.
func TestR190_D2_NoFirstAdminWithAnEmailThatIsNone(t *testing.T) {
	database := emptyDatabase(t)
	if err := SeedAdmin(context.Background(), database, "prod-admin", now); err == nil || !strings.Contains(err.Error(), "REDIX_Admin__Email") {
		t.Errorf("err %v", err)
	}
	if got := count(t, database, "SELECT count(*) FROM users"); got != 0 {
		t.Errorf("users: %d", got)
	}
}
