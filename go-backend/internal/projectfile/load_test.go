// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// fileWithBalance is a project file holding no rows and one actual balance, of the account called "حساب A", written as balance.
func fileWithBalance(balance string) []byte {
	return fmt.Appendf(nil, `{"format":"redix.project","version":3,"project":"مشروع A","report":{"number":0},
		"accounts":[{"name":"حساب A","type":"bank","actualBalance":%s}]}`, balance)
}

// approvedProject is a new approved project holding the account "حساب A", and its manager's token.
func approvedProject(a *testapi.API) (string, string) {
	manager, path := a.NewProject()
	a.Ask("POST", path+"/accounts", `{"name":"حساب A","type":"bank"}`, manager)
	return strings.TrimPrefix(path, "/projects/"), manager
}

// #125: an actual balance that is not an amount was read as 0; it is refused under the reconciliation's words, naming its account, and nothing
// is saved. The same file with an amount loads its one reconciliation.
func TestAnActualBalanceThatIsNotAnAmountIsRefusedNamingItsAccountAndNothingIsSaved(t *testing.T) {
	a := testapi.New(t)
	id, manager := approvedProject(a)
	path := "/projects/" + id + "/project-file"

	code, answer := a.AskWithFile(path, "project.json", fileWithBalance(`"ten"`), manager, nil)
	rows, _ := answer["rows"].([]any)
	if code != 400 || answer["code"] != "rowsRefused" || len(rows) != 1 {
		t.Fatalf("a balance that is not an amount: %d %v", code, answer)
	}
	if row := rows[0].(map[string]any); row["owner"] != "reconciliation" || row["code"] != "invalidAmount" || row["value"] != "حساب A" {
		t.Errorf("refused as %v, want the reconciliation's invalidAmount naming حساب A", row)
	}
	if kept := a.Count(`SELECT count(*) FROM reconciliations WHERE project_id = ?`, id); kept != 0 {
		t.Errorf("%d reconciliations kept after a refusal", kept)
	}

	if code, answer := a.AskWithFile(path, "project.json", fileWithBalance(`10.5`), manager, nil); code != 200 {
		t.Fatalf("a balance that is an amount: %d %v", code, answer)
	}
	if kept := a.Count(`SELECT count(*) FROM reconciliations WHERE project_id = ?`, id); kept != 1 {
		t.Errorf("%d reconciliations kept, want the file's one", kept)
	}
}

// Findings row 342 (the owner, 24 Nov 2026): loading a project file approves its rows, records the real balances and issues its report in the
// loader's name, so «ملفات المشروع» alone is refused 403, as is a loader narrowed to some tables, and nothing is saved; with every table and the
// permissions of what loading does, the file loads.
func TestR342_LoadingNeedsEveryTableAndThePermissionsOfWhatItDoes(t *testing.T) {
	a := testapi.New(t)
	id, manager := approvedProject(a)
	path := "/projects/" + id + "/project-file"
	loaderID, loader := a.Person("C")
	grant := func(permissions ...string) {
		for _, permission := range permissions {
			a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), id, loaderID, permission)
		}
	}
	grant("ReadProject", "ManageProjectFiles")
	if code, _ := a.AskWithFile(path, "project.json", fileWithBalance(`10.5`), loader, nil); code != 403 {
		t.Errorf("with ManageProjectFiles alone: %d, want 403", code)
	}
	grant("ApproveEntries", "MoveMoney", "GenerateReports")
	if code, _ := a.AskWithFile(path, "project.json", fileWithBalance(`10.5`), loader, nil); code != 403 {
		t.Errorf("without recording entries and paying from any account (findings row 428): %d, want 403", code)
	}
	grant("RecordEntries", "ChargeAnyAccount")
	a.ImportTables(manager, "/projects/"+id)
	_, item := a.NewItem(manager, "/projects/"+id, "", "السور", "expenses")
	table := testapi.Field(testapi.Field(item, "tables").([]any)[0], "id").(string)
	a.Exec(`INSERT INTO unticked_tables (id, project_id, user_id, table_id) VALUES (?, ?, ?, ?)`, uuid.NewString(), id, loaderID, table)
	if code, _ := a.AskWithFile(path, "project.json", fileWithBalance(`10.5`), loader, nil); code != 403 {
		t.Errorf("narrowed to some tables: %d, want 403", code)
	}
	if kept := a.Count(`SELECT count(*) FROM reconciliations WHERE project_id = ?`, id); kept != 0 {
		t.Errorf("%d reconciliations kept after a refusal", kept)
	}
	a.Exec(`DELETE FROM unticked_tables WHERE user_id = ?`, loaderID)
	if code, answer := a.AskWithFile(path, "project.json", fileWithBalance(`10.5`), loader, nil); code != 200 {
		t.Errorf("with every table and what loading does: %d %v", code, answer)
	}
}

// R342: a file that brings contracts is loaded with the same permissions, the settings' not among them, and its contracts' payments with it.
func TestR342_LoadingAFileOfContractsNeedsNoMoreThanLoadingDoes(t *testing.T) {
	a := testapi.New(t)
	id, _ := ready(a)
	_, loader := allowed(a, id, "L", "ReadProject", "ManageProjectFiles", "RecordEntries", "ChargeAnyAccount", "ApproveEntries", "MoveMoney", "GenerateReports")
	if code, answer := load(a, id, content(t), loader); code != 200 {
		t.Errorf("%d %v", code, answer)
	}
}
