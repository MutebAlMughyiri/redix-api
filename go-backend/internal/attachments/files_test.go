// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package attachments_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// The beginnings that make a file what it is, whatever its sender calls it.
var (
	jpeg = []byte{0xFF, 0xD8, 0xFF, 0xE0, 'J', 'F', 'I', 'F'}
	png  = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}
	pdf  = []byte("%PDF-1.4 ")
)

// sized is a file of size bytes that begins as start.
func sized(start []byte, size int) []byte {
	return append(slices.Clone(start), bytes.Repeat([]byte{'x'}, size-len(start))...)
}

// kept sends content as a file called name to the project at path, as token's holder: the status and the answer.
func kept(a *testapi.API, path, name string, content []byte, token string) (int, map[string]any) {
	return a.AskWithFile(path+"/attachments", name, content, token, nil)
}

// member adds a person holding permissions in the project at path; their token.
func member(a *testapi.API, path string, permissions ...string) string {
	id, token := a.Person("M")
	for _, permission := range permissions {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), strings.TrimPrefix(path, "/projects/"), id, permission)
	}
	return token
}

// onDisk is the name of every file under the attachments folder.
func onDisk(t *testing.T, a *testapi.API) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(a.AttachmentsFolder, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			names = append(names, entry.Name())
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

// FR-09: a picture or a PDF is kept with its name, its type read from its bytes, its size and its hash, outside the database, and served back
// unchanged; a file sent again is kept once.
func TestFR09_APictureOrAPdfIsKeptWithItsNameTypeSizeAndHashAndServedBackUnchanged(t *testing.T) {
	a := testapi.New(t)
	token, path := a.ApprovedProject()
	body, contentType := a.Form("فاتورة 2617", sized(png, 40), nil)
	answered := a.EachCallFails("POST", path+"/attachments", body, "Content-Type", contentType, "Authorization", "Bearer "+token)
	if answered.Code != 201 || !strings.Contains(answered.Body.String(), `"fileName":"فاتورة 2617","contentType":"image/png","sizeBytes":40`) {
		t.Fatalf("the picture: %d %s", answered.Code, answered.Body)
	}
	for _, file := range [][]byte{sized(jpeg, 41), sized(pdf, 42)} {
		code, answer := kept(a, path, "فاتورة 2617", file, token)
		if code != 201 {
			t.Fatalf("keep: %d %v", code, answer)
		}
		digest := sha256.Sum256(file)
		if got := a.Count("SELECT count(*) FROM attachments WHERE id = ? AND sha256 = ? AND size_bytes = ?", answer["id"], hex.EncodeToString(digest[:]), len(file)); got != 1 {
			t.Errorf("the row of %v", answer)
		}
		served := a.Send("GET", path+"/attachments/"+answer["id"].(string), ``, "Authorization", "Bearer "+token)
		if served.Code != 200 || !bytes.Equal(served.Body.Bytes(), file) {
			t.Errorf("served back: %d, %d bytes", served.Code, served.Body.Len())
		}
		if code, again := kept(a, path, "again.pdf", file, token); code != 200 || again["id"] != answer["id"] {
			t.Errorf("sent again: %d %v", code, again)
		}
	}
	if names := onDisk(t, a); len(names) != 3 || a.Count("SELECT count(*) FROM attachments") != 3 {
		t.Errorf("on disk %v", names)
	}
}

// A file is what its bytes say, whatever its sender calls it: one neither a picture nor a PDF is invalidFileType, a project document excepted
// (findings row 138); a picture of the picture limit or more is imageTooLarge, and a PDF that size is kept (NFR-06).
func TestNFR06_Row138_AFileIsWhatItsBytesSayAndAPictureStaysUnderItsLimit(t *testing.T) {
	a := testapi.New(t)
	token, path := a.ApprovedProject()
	zip := sized([]byte("PK\x03\x04"), 30)
	for _, refused := range []struct {
		name    string
		content []byte
		code    string
	}{{"invoice.zip", zip, "invalidFileType"}, {"invoice.pdf", sized([]byte("not a pdf"), 30), "invalidFileType"}, {"invoice.jpg", sized(jpeg, 1_000_000), "imageTooLarge"}} {
		if code, answer := kept(a, path, refused.name, refused.content, token); code != 400 || answer["code"] != refused.code {
			t.Errorf("%s: %d %v", refused.name, code, answer)
		}
	}
	for _, file := range []struct {
		name, contentType string
		content           []byte
	}{{"invoice.png", "application/pdf", sized(pdf, 30)}, {"invoice.jpg", "image/jpeg", sized(jpeg, 999_999)}, {"contract.pdf", "application/pdf", sized(pdf, 2_000_000)}} {
		if code, answer := kept(a, path, file.name, file.content, token); code != 201 || answer["contentType"] != file.contentType {
			t.Errorf("%s: %d %v", file.name, code, answer)
		}
	}
	if code, answer := a.AskWithFile(path+"/attachments/document", "quantities.zip", zip, token, nil); code != 201 {
		t.Errorf("a project document: %d %v", code, answer)
	}
}

// A name the sender chose never reaches the path of the file: it is kept as the name alone, and nothing is written outside the folder.
func TestANameTheSenderChoseNeverReachesThePathOfTheFile(t *testing.T) {
	a := testapi.New(t)
	token, path := a.ApprovedProject()
	if code, answer := kept(a, path, "../../outside.jpg", sized(jpeg, 30), token); code != 201 || answer["fileName"] != "outside.jpg" {
		t.Fatalf("%d %v", code, answer)
	}
	if names := onDisk(t, a); len(names) != 1 || strings.Contains(names[0], "outside") {
		t.Errorf("on disk: %v", names)
	}
	if _, err := os.Stat(filepath.Join(a.AttachmentsFolder, "..", "..", "outside.jpg")); err == nil {
		t.Error("a file was written outside the folder")
	}
}

// BR-33, AC-04.1: only someone in the project reads its files, with a session; a file of another project is not found even for someone in
// both; field and Finance keep files while a reader and whoever manages the users only read them; a finished project keeps no new file and still
// serves its own.
func TestBR33_AC04_1_WhoReadsAndKeepsAProjectsFiles(t *testing.T) {
	a := testapi.New(t)
	token, path := a.ApprovedProject()
	_, file := kept(a, path, "invoice.jpg", sized(jpeg, 30), token)
	read := path + "/attachments/" + file["id"].(string)
	if code, _ := a.Ask("GET", read, ``, ""); code != 401 {
		t.Errorf("without a session: %d", code)
	}
	_, outsider := a.Person("O")
	if code, _ := a.Ask("GET", read, ``, outsider); code != 403 {
		t.Errorf("someone outside reads: %d", code)
	}
	if code, _ := kept(a, path, "x.jpg", sized(jpeg, 31), outsider); code != 403 {
		t.Errorf("someone outside keeps: %d", code)
	}
	for _, keeper := range [][]string{{"ReadProject", "AddSupplier", "RecordEntries", "DeleteEntries", "AttachFiles", "SeeReports"}, {"ReadProject", "AttachFiles", "MoveMoney"}} {
		if code, answer := kept(a, path, "x.jpg", sized(jpeg, 32+len(keeper)), member(a, path, keeper...)); code != 201 {
			t.Errorf("%v keeps: %d %v", keeper, code, answer)
		}
	}
	for _, reader := range [][]string{{"ReadProject", "SeeReports"}, {"ManageUsers", "ReadProject", "SeeReports", "GenerateReports"}} {
		token := member(a, path, reader...)
		if code, _ := kept(a, path, "x.jpg", sized(jpeg, 40), token); code != 403 {
			t.Errorf("%v keeps: %d", reader, code)
		}
		if code, _ := a.Ask("GET", read, ``, token); code != 200 {
			t.Errorf("%v reads: %d", reader, code)
		}
	}
	_, other := a.ApprovedProject()
	bothID, both := a.Person("B")
	for _, project := range []string{path, other} {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ReadProject')`, uuid.NewString(), strings.TrimPrefix(project, "/projects/"), bothID)
	}
	if code, _ := a.Ask("GET", other+"/attachments/"+file["id"].(string), ``, both); code != 404 {
		t.Errorf("under another project, for someone in both: %d", code)
	}
	a.Ask("POST", path+"/close", ``, token)
	if code, answer := kept(a, path, "late.jpg", sized(jpeg, 50), token); code != 409 || answer["code"] != "projectFinished" {
		t.Errorf("a finished project keeps: %d %v", code, answer)
	}
	if code, _ := a.Ask("GET", read, ``, token); code != 200 {
		t.Errorf("a finished project serves: %d", code)
	}
}

// Keeping a file and linking it to a contract are History lines naming the file; a contract carries its documents from when it is added, an
// amendment adds one and keeps those already carried, and a file of another project is unknownAttachment.
func TestAContractCarriesItsDocumentsAndKeepingAndLinkingAreInTheHistory(t *testing.T) {
	a := testapi.New(t)
	token, path := a.ApprovedProject()
	_, first := kept(a, path, "contract.pdf", sized(pdf, 30), token)
	_, second := kept(a, path, "plan.jpg", sized(jpeg, 30), token)
	if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'Attachments' AND action = 'Attach' AND record_id IN (?, ?)", first["id"], second["id"]); got != 2 {
		t.Errorf("the files' History lines: %d", got)
	}
	project := strings.TrimPrefix(path, "/projects/")
	var supplier, item string
	if err := a.Database.Read.QueryRow("SELECT id FROM suppliers WHERE project_id = ? AND is_general_cash = 1", project).Scan(&supplier); err != nil {
		t.Fatal(err)
	}
	if err := a.Database.Read.QueryRow("SELECT id FROM items WHERE project_id = ? AND type = 0 LIMIT 1", project).Scan(&item); err != nil {
		t.Fatal(err)
	}
	set := `"setId":"` + a.SetID(token, path, testapi.PaymentsSet) + `",`
	contract := `{` + set + `"supplierId":"` + supplier + `","itemId":"` + item + `","value":34000,"isOpenValue":false,"attachmentIds":["%s"]}`
	otherToken, otherPath := a.ApprovedProject()
	_, foreign := kept(a, otherPath, "theirs.pdf", sized(pdf, 33), otherToken)
	if code, answer := a.Ask("POST", path+"/contracts", strings.Replace(contract, "%s", foreign["id"].(string), 1), token); code != 400 ||
		testapi.Field(answer, "code") != "unknownAttachment" {
		t.Errorf("another project's document: %d %v", code, answer)
	}
	if code, answer := a.Ask("POST", path+"/contracts", strings.Replace(contract, "%s", first["id"].(string), 1), token); code != 200 {
		t.Fatalf("the contract: %d %v", code, answer)
	}
	if got := a.Count("SELECT count(*) FROM history WHERE table_name = 'ContractAttachments' AND after LIKE ?", "%"+first["id"].(string)+"%"); got != 1 {
		t.Errorf("the link's History line: %d", got)
	}
	documents := func() []any {
		_, contracts := a.Ask("GET", path+"/contracts", ``, token)
		var ids []any
		for _, document := range testapi.Field(contracts.([]any)[0], "documents").([]any) {
			ids = append(ids, testapi.Field(document, "id"))
		}
		return ids
	}
	if got := documents(); !slices.Equal(got, []any{first["id"]}) {
		t.Errorf("from when it is added: %v", got)
	}
	_, contracts := a.Ask("GET", path+"/contracts", ``, token)
	id := testapi.Field(contracts.([]any)[0], "id").(string)
	a.Ask("PUT", path+"/contracts/"+id, `{`+set+`"value":34000,"isOpenValue":false,"attachmentIds":["`+first["id"].(string)+`","`+second["id"].(string)+`"]}`, token)
	a.Ask("PUT", path+"/contracts/"+id, `{`+set+`"value":35000,"isOpenValue":false,"attachmentIds":[]}`, token)
	if got := documents(); len(got) != 2 || !slices.Contains(got, second["id"]) {
		t.Errorf("after the amendments: %v", got)
	}
}
