// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

// project is an approved project, its manager signed in at the moment the test stands at, who may record an expense on an item of its own, through a bank account and a payment method.
type project struct {
	*testapi.API
	t                            *testing.T
	token, admin, path           string
	item, table, account, method string
}

func approved(t *testing.T, at time.Time) project {
	a := project{API: testapi.New(t), t: t}
	a.Clock.Set(at)
	manager, admin := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, id := range []uuid.UUID{manager, admin} {
		a.Exec(`INSERT INTO users (id, username, display_name, mobile, password_hash, must_change_password, failed_sign_ins, locked_until, created_at, email)
			VALUES (?, ?, 'x', '', ?, 0, 0, '1900-01-01T00:00:00.0000000Z', '2026-11-01T10:00:00.0000000Z', '')`, id, id.String(), credentials.Hash("Patrol-chosen-2"))
	}
	a.Exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), admin)
	a.token, a.admin = a.Token(manager, false), a.Token(admin, false)
	return a.another()
}

// another is a new project of the same manager in the same database, approved, with its bank account «حساب المؤسسة», an item of purchases and
// a payment method paying from the account.
func (a project) another() project {
	a.t.Helper()
	_, answer := a.Ask("POST", "/projects", `{"name":"مشروع A","startDate":"2026-11-01","units":[]}`, a.token)
	id := testapi.Field(answer, "id").(string)
	a.path = "/projects/" + id
	a.Ask("POST", a.path+"/approve", ``, a.admin)
	a.Ask("POST", a.path+"/accounts", `{"name":"حساب المؤسسة","type":"bank"}`, a.token)
	_, category := a.Ask("POST", a.path+"/categories", `{"name":"الحديد"}`, a.token)
	_, item := a.Ask("POST", a.path+"/categories/"+testapi.Field(category, "id").(string)+"/items", `{"name":"التسليح","type":"purchases"}`, a.token)
	a.item = testapi.Field(item, "id").(string)
	read := a.Database.Read
	if err := read.QueryRow("SELECT id FROM subgroups WHERE item_id = ?", a.item).Scan(&a.table); err != nil {
		a.t.Fatal(err)
	}
	if err := read.QueryRow("SELECT id FROM accounts WHERE project_id = ?", id).Scan(&a.account); err != nil {
		a.t.Fatal(err)
	}
	if code, answer := a.Ask("POST", a.path+"/payment-methods", `{"name":"شبكة","accountIds":["`+a.account+`"]}`, a.token); code >= 300 {
		a.t.Fatalf("payment method: %d %v", code, answer)
	}
	if err := read.QueryRow("SELECT id FROM payment_methods WHERE project_id = ?", id).Scan(&a.method); err != nil {
		a.t.Fatal(err)
	}
	return a
}

// dated records an expense on the day date, and is the status and code the API answered.
func (a project) dated(date string) (int, any) {
	sent, _ := json.Marshal(map[string]any{"id": uuid.Must(uuid.NewV7()), "itemId": a.item, "tableId": a.table, "date": date, "amount": 100,
		"accountId": a.account, "paymentMethodId": a.method, "description": "", "columnValues": map[string]string{}})
	code, answer := a.Ask("POST", a.path+"/entries", string(sent), a.token)
	return code, testapi.Field(answer, "code")
}

// BR-12 in the project's zone (redix-app #107): at 17:00 UTC on 16 Nov 2026 it is already the 17th in Shanghai, so a project there takes an entry
// dated the 17th, which a project in Riyadh, at 20:00 on the 16th, refuses as a date after its today.
func TestBR12_AnEntrysTodayIsItsProjectsTodayInItsZone(t *testing.T) {
	at := time.Date(2026, 11, 16, 17, 0, 0, 0, time.UTC)
	riyadh := approved(t, at)
	if code, refused := riyadh.dated("2026-11-17"); code != 400 || refused != "invalidDate" {
		t.Errorf("tomorrow in Riyadh: %d %v", code, refused)
	}
	if code, _ := riyadh.dated("2026-11-16"); code != 201 {
		t.Errorf("today in Riyadh: %d", code)
	}
	shanghai := approved(t, at)
	shanghai.Ask("PUT", shanghai.path+"/time-zone", `{"timeZone":"Asia/Shanghai"}`, shanghai.token)
	if code, refused := shanghai.dated("2026-11-17"); code != 201 {
		t.Errorf("today in Shanghai: %d %v", code, refused)
	}
	if code, refused := shanghai.dated("2026-11-18"); code != 400 || refused != "invalidDate" {
		t.Errorf("tomorrow in Shanghai: %d %v", code, refused)
	}
}

// redix-api #107 D6: a figure that is no number answers its field's word, never a bare 400: an entry's amount, a transfer's, a count's balance,
// a contract's value, unit price and quantity.
func TestD6_AFigureThatIsNoNumberAnswersItsFieldsWord(t *testing.T) {
	a := approved(t, time.Date(2026, 11, 16, 17, 0, 0, 0, time.UTC))
	a.Ask("POST", a.path+"/accounts", `{"name":"حساب ثان","type":"bank"}`, a.token)
	var spare string
	if err := a.Database.Read.QueryRow("SELECT id FROM accounts WHERE name = 'حساب ثان'").Scan(&spare); err != nil {
		t.Fatal(err)
	}
	_, supplier := a.Ask("POST", a.path+"/suppliers", `{"name":"مؤسسة الإتقان"}`, a.token)
	contract := `{"supplierId":"` + testapi.Field(supplier, "id").(string) + `","itemId":"` + a.item + `","isOpenValue":false,`
	for _, refused := range []struct{ path, body, want string }{
		{"/entries", `{"id":"` + uuid.NewString() + `","itemId":"` + a.item + `","tableId":"` + a.table + `","date":"2026-11-16","amount":"كثير","accountId":"` + a.account +
			`","paymentMethodId":"` + a.method + `","description":"","columnValues":{},"submit":false}`, "invalidAmount"},
		{"/transfers", `{"fromAccountId":"` + a.account + `","toAccountId":"` + spare + `","amount":"abc","date":"2026-11-16","notes":""}`, "invalidAmount"},
		{"/reconciliations", `{"balances":[{"accountId":"` + a.account + `","actualBalance":"x"}]}`, "invalidAmount"},
		{"/contracts", contract + `"value":"x"}`, "invalidValue"},
		{"/contracts", contract + `"value":1000,"unitPrice":"x"}`, "invalidUnitPrice"},
		{"/contracts", contract + `"value":1000,"quantity":"x"}`, "invalidQuantity"},
	} {
		if code, answer := a.Ask("POST", a.path+refused.path, refused.body, a.token); code != 400 || testapi.Field(answer, "code") != refused.want {
			t.Errorf("%s: %d %v, want %s", refused.path, code, answer, refused.want)
		}
	}
}

// BR-12, redix-api #107 R3: a transfer is dated within its project's period and never after its today, as an entry is - the app alone checked it,
// so a call that skipped the app stored any date.
func TestBR12_ATransferIsDatedWithinItsProjectAsAnEntryIs(t *testing.T) {
	a := approved(t, time.Date(2026, 11, 16, 17, 0, 0, 0, time.UTC))
	a.Ask("POST", a.path+"/accounts", `{"name":"حساب ثان","type":"bank"}`, a.token)
	var spare string
	if err := a.Database.Read.QueryRow("SELECT id FROM accounts WHERE name = 'حساب ثان'").Scan(&spare); err != nil {
		t.Fatal(err)
	}
	transferred := func(date string) (int, any) {
		code, answer := a.Ask("POST", a.path+"/transfers", `{"fromAccountId":"`+a.account+`","toAccountId":"`+spare+`","amount":100,"date":"`+date+`","notes":""}`,
			a.token)
		return code, testapi.Field(answer, "code")
	}
	for _, date := range []string{"2026-10-31", "2026-11-17", "0001-01-01"} {
		if code, refused := transferred(date); code != 400 || refused != "invalidDate" {
			t.Errorf("%s: %d %v", date, code, refused)
		}
	}
	if code, refused := transferred("2026-11-16"); refused == "invalidDate" {
		t.Errorf("today: %d %v", code, refused)
	}
}
