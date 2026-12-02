// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/google/uuid"
)

var (
	project = uuid.MustParse("0193a1b2-0000-7000-8000-0000000000a1")
	other   = uuid.MustParse("0193a1b2-0000-7000-8000-0000000000a2")
	partner = uuid.MustParse("0193a1b2-0000-7000-8000-0000000000b1")
)

// api is the API through testapi, on a database holding an approved project with a partner, and its manager, who manages its users.
type api struct {
	*testapi.API
	t       *testing.T
	manager uuid.UUID
}

func newAPI(t *testing.T) api {
	t.Helper()
	a := api{API: testapi.New(t), t: t}
	a.Exec(`INSERT INTO projects (id, name, start_date, status, rejection_reason, description, is_template) VALUES (?, 'مشروع A', '2026-11-01', 0, '', '', 0)`, project)
	a.Exec(`INSERT INTO projects (id, name, start_date, status, rejection_reason, description, is_template) VALUES (?, 'أخرى', '2026-11-01', 0, '', '', 0)`, other)
	a.Exec(`INSERT INTO partners (id, project_id, name, sort_order, is_deleted) VALUES (?, ?, 'شريك', 0, 0)`, partner, project)
	a.manager = a.person("manager", "Manager", project, access.ReadProject, access.ManageUsers)
	return a
}

// person adds someone, with permissions in projectID, straight in the database, as the .NET factory's seeds did.
func (a api) person(username, displayName string, projectID uuid.UUID, permissions ...access.Permission) uuid.UUID {
	id := uuid.Must(uuid.NewV7())
	a.Exec(`INSERT INTO users (id, username, display_name, mobile, password_hash, must_change_password, failed_sign_ins, locked_until, created_at, email)
		VALUES (?, ?, ?, '', ?, 0, 0, '1900-01-01T00:00:00.0000000Z', '2026-11-01T10:00:00.0000000Z', ?)`, id, username, displayName, credentials.Hash("Patrol-chosen-2"), username+"@example.com")
	for _, permission := range permissions {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), projectID, id, string(permission))
	}
	return id
}

func (a api) as(userID uuid.UUID) string { return a.Token(userID, false) }

func (a api) ask(method, path, body, token string) (int, any) {
	return a.Ask(method, path, body, token)
}

func (a api) exec(statement string, args ...any) { a.Exec(statement, args...) }

func field(answer any, name string) any { return testapi.Field(answer, name) }

func (a api) users() string { return "/projects/" + project.String() + "/users" }

// FR-02, #184 D1: a new person holds ReadProject, the permissions ticked and a role name, and sees every table but those left unticked, a
// partner's among them.
func TestFR02_AManagerAddsSomeoneWithReadProjectTheTicksAPartnerUntickedAndARoleName(t *testing.T) {
	a := newAPI(t)
	code, answer := a.ask("POST", a.users(), `{"displayName":" B ","username":" b ","mobile":"","email":"b@example.com","temporaryPassword":"Temporary-1",
		"permissions":["recordEntries"],"unseenTableIds":["`+partner.String()+`"],"roleName":" مشرف ميداني "}`, a.as(a.manager))
	if code != 201 || field(answer, "username") != "b" || field(answer, "displayName") != "B" || field(answer, "mustChangePassword") != true {
		t.Fatalf("%d %v", code, answer)
	}
	projects := field(answer, "projects").([]any)
	held := projects[0].(map[string]any)
	if got := held["permissions"].([]any); len(got) != 2 || got[0] != "readProject" || got[1] != "recordEntries" {
		t.Errorf("permissions in .NET's order: %v", got)
	}
	if unseen := texts(held["unseenTables"]); held["roleName"] != "مشرف ميداني" || len(unseen) != 1 || unseen[0] != partner.String() || held["isInactive"] != false {
		t.Errorf("%v", held)
	}
}

// FR-02, AC-55.1 (#55 D1, R9): each field of a new person has its limit, their username and email are nobody else's whatever the case, a wrong
// password is named after the fields before it, and a refusal creates nothing. The form names the username first.
func TestFR02_AC55_1_D1_R9_ANewPersonIsRefusedForEachReasonAndNothingIsCreated(t *testing.T) {
	a := newAPI(t)
	base := func(change string) string {
		fields := map[string]any{"displayName": "B", "username": "b", "mobile": "", "email": "b@example.com", "temporaryPassword": "Temporary-1"}
		if err := json.Unmarshal([]byte(change), &fields); err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(fields)
		return string(body)
	}
	token := a.as(a.manager)
	for change, want := range map[string]string{
		`{"username":"","temporaryPassword":"","displayName":"","email":""}`: "invalidUsername",
		`{"username":"   "}`:                                           "invalidUsername",
		`{"temporaryPassword":"Short-1"}`:                              "weakPassword",
		`{"temporaryPassword":"only-letters"}`:                         "weakPassword",
		`{"temporaryPassword":"1234567890"}`:                           "weakPassword",
		`{"username":"user-name-9","temporaryPassword":"USER-NAME-9"}`: "weakPassword",
		`{"displayName":"   "}`:                                        "invalidName",
		`{"mobile":"٠٥٠"}`:                                             "invalidMobile",
		`{"mobile":"012345678901234567890"}`:                           "invalidMobile",
		`{"mobile":"05+00000000"}`:                                     "invalidMobile",
		`{"mobile":"050 000 0000"}`:                                    "invalidMobile",
		`{"mobile":"++966500000000"}`:                                  "invalidMobile",
		`{"mobile":"+"}`:                                               "invalidMobile",
		`{"mobile":"mobile"}`:                                          "invalidMobile",
		`{"email":""}`:                                                 "emailInvalid",
		`{"email":"   "}`:                                              "emailInvalid",
		`{"email":"ali"}`:                                              "emailInvalid",
		`{"email":"ali@"}`:                                             "emailInvalid",
		`{"email":"@example.com"}`:                                     "emailInvalid",
		`{"email":"ali@@example.com"}`:                                 "emailInvalid",
		`{"email":"Ali <ali@example.com>"}`:                            "emailInvalid",
		`{"email":"MANAGER@EXAMPLE.COM"}`:                              "emailTaken",
		`{"username":"MANAGER"}`:                                       "usernameTaken",
		`{"permissions":["approveProjects"]}`:                          "invalidPermission",
		`{"permissions":["seeAllCapital"]}`:                            "badRequest",
		`{"roleName":"` + strings.Repeat("م", 51) + `"}`:               "invalidRoleName",
		`{"unseenTableIds":["` + uuid.NewString() + `"]}`:              "unknownTable",
	} {
		if code, answer := a.ask("POST", a.users(), base(change), token); code < 400 || field(answer, "code") != want {
			t.Errorf("%s: %d %v, want %s", change, code, answer, want)
		}
	}
	if got := a.Count("SELECT count(*) FROM users"); got != 1 {
		t.Errorf("users after the refusals: %d, want the manager alone", got)
	}
}

func TestBR33_SomeoneWhoDoesNotManageTheProjectsUsersIsRefused(t *testing.T) {
	a := newAPI(t)
	reader := a.person("reader", "Reader", project, access.ReadProject)
	if code, _ := a.ask("GET", a.users(), ``, a.as(reader)); code != 403 {
		t.Errorf("list: %d", code)
	}
	if code, _ := a.ask("GET", "/projects/"+project.String()+"/members", ``, a.as(reader)); code != 200 {
		t.Errorf("members: %d", code)
	}
}

// D7, redix-api #126: a project's members are those active in it, in Arabic dictionary order; its people are listed with those active first.
func TestD7_R126_MembersComeInArabicDictionaryOrderTheInactiveLeftOutAndListedLastAmongThePeople(t *testing.T) {
	a := newAPI(t)
	a.person("ahmed", "أحمد", project, access.ReadProject)
	a.person("ibrahim", "ابراهيم", project, access.ReadProject)
	gone := a.person("amna", "آمنة", project, access.ReadProject)
	a.exec(`INSERT INTO inactive_members (id, project_id, user_id) VALUES (?, ?, ?)`, uuid.NewString(), project, gone)
	_, answer := a.AskEachCallFailing("GET", "/projects/"+project.String()+"/members", ``, a.as(a.manager))
	var names []string
	for _, member := range answer.([]any) {
		names = append(names, member.(map[string]any)["displayName"].(string))
	}
	if strings.Join(names, " ") != "Manager ابراهيم أحمد" {
		t.Errorf("%v", names)
	}
	if got := a.listed(); strings.Join(got, " ") != "Manager/1 ابراهيم/1 أحمد/1 آمنة/1" {
		t.Errorf("the people, those active first by name: %v", got)
	}
}

// #184 D1-D3 (the owner, 24 Nov 2026): a partner is ticked and unticked as any table, and the capital permissions are gone; whoever manages the
// users sees every table, and a partner always sees their own, whatever is ticked.
func TestR184_APartnerIsATableTickedForEachPersonButManagersAndThePartnerThemselvesAlwaysSeeIt(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, access.ReadProject)
	path := a.users() + "/" + person.String()
	token := a.as(a.manager)
	unseen := func() []string {
		t.Helper()
		_, answer := a.ask("GET", a.users(), ``, token)
		for _, listed := range answer.([]any) {
			if field(listed, "id") == person.String() {
				return texts(field(listed, "projects").([]any)[0].(map[string]any)["unseenTables"])
			}
		}
		t.Fatal("the person is not listed")
		return nil
	}
	if code, answer := a.ask("POST", path+"/tables", `{"seen":false,"tableIds":["`+partner.String()+`"]}`, token); code != 200 {
		t.Fatalf("unticking the partner: %d %v", code, answer)
	}
	if got := unseen(); len(got) != 1 || got[0] != partner.String() {
		t.Errorf("the partner unticked: %v", got)
	}
	for _, retired := range []string{path + "/permissions/SeeAllCapital", path + "/partners/" + partner.String()} {
		if code, _ := a.ask("POST", retired, ``, token); code < 400 {
			t.Errorf("%s: %d, want it refused", retired, code)
		}
	}
	a.exec(`INSERT INTO partner_users (partner_id, project_id, user_id) VALUES (?, ?, ?)`, partner, project, person)
	if got := unseen(); len(got) != 0 {
		t.Errorf("a partner unticked for themselves: %v", got)
	}
	a.exec(`DELETE FROM partner_users WHERE user_id = ?`, person)
	a.exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, 'ManageUsers')`, uuid.NewString(), project, person)
	if got := unseen(); len(got) != 0 {
		t.Errorf("a table unticked for someone managing the users: %v", got)
	}
}

func texts(list any) []string {
	var all []string
	for _, item := range list.([]any) {
		all = append(all, item.(string))
	}
	return all
}

// BR-29, #126 R8: a project's last active manager of its users keeps managing them, and cannot be made inactive there, by anyone; with a second,
// the first can, and then the second cannot, the first not counting while inactive; active again, the first may leave.
func TestBR29_TheLastActiveManagerKeepsManagingUsers(t *testing.T) {
	a := newAPI(t)
	path := a.users() + "/" + a.manager.String()
	token := a.as(a.manager)
	for _, request := range [][2]string{{"DELETE", path + "/permissions/manageUsers"}, {"DELETE", path + "/permissions/readProject"}, {"POST", path + "/disable"}} {
		if code, answer := a.ask(request[0], request[1], ``, token); code != 409 || field(answer, "code") != "lastManager" {
			t.Errorf("%v: %d %v", request, code, answer)
		}
	}
	second := a.person("second", "Second", project, access.ReadProject, access.ManageUsers)
	if code, _ := a.ask("POST", path+"/disable", ``, token); code != 200 {
		t.Errorf("with a second manager: %d", code)
	}
	theirs := a.users() + "/" + second.String()
	for _, request := range [][2]string{{"POST", theirs + "/disable"}, {"DELETE", theirs + "/permissions/manageUsers"}, {"DELETE", theirs + "/permissions/readProject"}} {
		a.answers(request[0], request[1], ``, a.as(second), 409, "lastManager")
	}
	a.answers("POST", path+"/enable", ``, a.as(second), 200, "")
	a.answers("DELETE", path+"/permissions/readProject", ``, token, 200, "")
}

// #126: taking Read project takes someone out with their role name and their being inactive, so
// added again they arrive active, called nothing.
func TestUC126_TakingReadProjectTakesSomeoneOutWithTheirRoleNameAndBeingInactive(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, access.ReadProject, access.RecordEntries)
	path := a.users() + "/" + person.String()
	token := a.as(a.manager)
	a.ask("PUT", path+"/role-name", `{"roleName":"مشرف"}`, token)
	a.ask("POST", path+"/disable", ``, token)
	code, answer := a.ask("DELETE", path+"/permissions/readProject", ``, token)
	if code != 200 || len(field(answer, "projects").([]any)) != 0 {
		t.Errorf("%d %v", code, answer)
	}
	if got := a.listed(); strings.Join(got, " ") != "Manager/1" || len(a.projectsOf(person)) != 0 {
		t.Errorf("the project's people: %v, and theirs: %v", got, a.projectsOf(person))
	}
	a.answers("POST", path+"/enable", ``, token, 404, "")
	a.answers("POST", path+"/permissions/recordEntries", ``, token, 404, "")
	if code, answer := a.ask("POST", a.users()+"/existing", `{"username":"b"}`, token); code != 200 || a.membership(answer)["isInactive"] != false ||
		a.membership(answer)["roleName"] != "" {
		t.Errorf("added again: %d %v", code, answer)
	}
}

func TestUC007_AResetPasswordMustBeChangedAndSignsOutEveryDevice(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, access.ReadProject)
	theirs := a.as(person)
	code, answer := a.ask("POST", "/users/"+person.String()+"/reset-password", `{"temporaryPassword":"Temporary-2"}`, a.as(a.manager))
	if code != 200 || field(answer, "mustChangePassword") != true {
		t.Fatalf("%d %v", code, answer)
	}
	if code, _ := a.ask("GET", "/projects/"+project.String()+"/members", ``, theirs); code != 401 {
		t.Errorf("their device after the reset: %d", code)
	}
}

// redix-api #182: the users list says when each person was last seen - their latest sign-in or renewal, on any device -, the API's never before
// their first; the answer to a change says it too.
func TestIssue182_EachPersonSaysWhenTheyWereLastSeenOrNeverBeforeTheirFirstSignIn(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, access.ReadProject)
	seen := func() map[string]any {
		_, answer := a.ask("GET", "/projects/"+project.String()+"/users", ``, a.as(a.manager))
		lastSeen := map[string]any{}
		for _, one := range answer.([]any) {
			lastSeen[field(one, "id").(string)] = field(one, "lastSeenAt")
		}
		return lastSeen
	}
	if before := seen(); before[person.String()] != "1900-01-01T00:00:00Z" {
		t.Errorf("before anyone signs in: %v", before)
	}
	signIn := func() string {
		if code, answer := a.ask("POST", "/auth/sign-in", `{"username":"b","password":"Patrol-chosen-2"}`, ``); code != 200 {
			t.Fatalf("signing in: %d %v", code, answer)
		}
		at, _ := json.Marshal(moment.Moment{Time: a.Clock.Now()})
		return strings.Trim(string(at), `"`)
	}
	first := signIn()
	if after := seen(); after[person.String()] != first {
		t.Errorf("after the first sign-in at %s: %v", first, after)
	}
	a.Clock.Advance(3 * time.Hour)
	latest := signIn()
	if after := seen(); after[person.String()] != latest {
		t.Errorf("after the second sign-in at %s: %v", latest, after)
	}
	if _, changed := a.ask("PUT", "/projects/"+project.String()+"/users/"+person.String()+"/role-name", `{"roleName":"مراقب"}`, a.as(a.manager)); field(changed, "lastSeenAt") != latest {
		t.Errorf("the answer to a change: %v", changed)
	}
}

// #97 D1 (the owner, 24 Nov 2026): a password is at least as long as the config file's shortest, whatever it names.
func TestR97_APasswordKeepsTheShortestLengthTheConfigFileNames(t *testing.T) {
	for _, typed := range []struct {
		password string
		shortest int
		keeps    bool
	}{
		{"abcd1234", 8, true}, {"abcd1234", 12, false}, {"abcd12345678", 12, true}, {"abc123", 6, true}, {"abc12", 6, false},
	} {
		if got := users.KeepsPolicy(typed.password, "someone", typed.shortest); got != typed.keeps {
			t.Errorf("%s at %d: %v", typed.password, typed.shortest, got)
		}
	}
}
