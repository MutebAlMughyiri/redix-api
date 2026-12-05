// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/testapi"
	"github.com/google/uuid"
)

var (
	project = uuid.MustParse("0193a1b2-0000-7000-8000-0000000000a1")
	other   = uuid.MustParse("0193a1b2-0000-7000-8000-0000000000a2")
	table   = uuid.MustParse("0193a1b2-0000-7000-8000-0000000000b1")
)

// api is the API through testapi, on a database holding an approved project with a table, and its manager, who manages its users.
type api struct {
	*testapi.API
	t       *testing.T
	manager uuid.UUID
}

func newAPI(t *testing.T) api {
	t.Helper()
	a := api{API: testapi.New(t), t: t}
	a.Exec(`INSERT INTO projects (id, name, start_date, status, rejection_reason, description) VALUES (?, 'مشروع A', '2026-11-01', 0, '', '')`, project)
	a.Exec(`INSERT INTO projects (id, name, start_date, status, rejection_reason, description) VALUES (?, 'أخرى', '2026-11-01', 0, '', '')`, other)
	item, set := uuid.NewString(), uuid.NewString()
	a.Exec(`INSERT INTO items (id, project_id, name, type, sort_order, is_active, shows_table_percentages) VALUES (?, ?, 'رأس المال', 1, 0, 1, 1)`, item, project)
	a.Exec(`INSERT INTO column_sets (id, project_id, name, sort_order) VALUES (?, ?, 'أعمدة', 0)`, set, project)
	a.Exec(`INSERT INTO item_tables (id, item_id, name, set_id, sort_order) VALUES (?, ?, '', ?, 0)`, table, item, set)
	a.manager = a.person("manager", "Manager", project, access.ReadProject, access.ManageUsers)
	return a
}

// person adds someone called displayName, who reads name's email, with permissions in projectID, straight in the database.
func (a api) person(name, displayName string, projectID uuid.UUID, permissions ...access.Permission) uuid.UUID {
	id := a.Reader(displayName, name+"@example.com")
	for _, permission := range permissions {
		a.Exec(`INSERT INTO project_permissions (id, project_id, user_id, permission) VALUES (?, ?, ?, ?)`, uuid.NewString(), projectID, id, string(permission))
	}
	return id
}

func (a api) as(userID uuid.UUID) string { return a.Token(userID) }

func (a api) ask(method, path, body, token string) (int, any) {
	return a.Ask(method, path, body, token)
}

func (a api) exec(statement string, args ...any) { a.Exec(statement, args...) }

func field(answer any, name string) any { return testapi.Field(answer, name) }

func (a api) users() string { return "/projects/" + project.String() + "/users" }

// FR-02, #184 D1, redix-api #190 D7: a new person is made with an email, a name and a mobile, holds ReadProject, the permissions ticked and a role
// name, and sees every table but those left unticked; the code to their email then signs them in.
func TestFR02_AManagerAddsSomeoneWithReadProjectTheTicksATableUntickedAndARoleName(t *testing.T) {
	a := newAPI(t)
	code, answer := a.AskEachCallFailing("POST", a.users(), `{"displayName":" B ","mobile":" 0500000000 ","email":" b@example.com ",
		"permissions":["recordEntries"],"unseenTableIds":["`+table.String()+`"],"roleName":" مشرف ميداني "}`, a.as(a.manager))
	if code != 201 || field(answer, "displayName") != "B" || field(answer, "mobile") != "0500000000" || field(answer, "email") != "b@example.com" {
		t.Fatalf("%d %v", code, answer)
	}
	if session := a.SignIn("b@example.com"); field(session, "userId") != field(answer, "id") {
		t.Errorf("their session: %v", session)
	}
	projects := field(answer, "projects").([]any)
	held := projects[0].(map[string]any)
	if got := held["permissions"].([]any); len(got) != 2 || got[0] != "readProject" || got[1] != "recordEntries" {
		t.Errorf("permissions in .NET's order: %v", got)
	}
	if unseen := texts(held["unseenTables"]); held["roleName"] != "مشرف ميداني" || len(unseen) != 1 || unseen[0] != table.String() || held["isInactive"] != false {
		t.Errorf("%v", held)
	}
}

// redix-api #190 D11, G1: an account already in REDIX is added by its email, in any case of its letters, keeping its own name and mobile whatever is
// typed; someone already in the project and the admin are refused.
func TestR190_D11_SomeoneAlreadyInREDIXIsAddedByTheirEmail(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", other, access.ReadProject)
	code, answer := a.AskEachCallFailing("POST", a.users(), `{"email":"B@EXAMPLE.COM","displayName":"Someone else","mobile":"0500000009","permissions":["recordEntries"]}`,
		a.as(a.manager))
	if code != 201 || field(answer, "id") != person.String() || field(answer, "displayName") != "B" || field(answer, "mobile") != "" ||
		len(a.membership(answer)["permissions"].([]any)) != 2 {
		t.Errorf("%d %v", code, answer)
	}
	a.answers("POST", a.users(), `{"email":"b@example.com"}`, a.as(a.manager), 409, "alreadyInProject")
	admin := a.person("admin", "Admin", other, access.ReadProject)
	a.exec(`INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, 'ApproveProjects')`, uuid.NewString(), admin)
	a.answers("POST", a.users(), `{"email":"admin@example.com"}`, a.as(a.manager), 409, "adminNotAdded")
	if got := a.Count("SELECT count(*) FROM users"); got != 3 {
		t.Errorf("users: %d", got)
	}
}

// redix-api #190 D12: a person with no name typed is called by their email, until they type one in Settings, where their mobile is theirs to add (R2);
// a mobile another account holds is refused (R17), as is a name or a mobile that is none.
func TestR190_D12_R17_APersonWithNoNameGoesByTheirEmailUntilTheyTypeOne(t *testing.T) {
	a := newAPI(t)
	_, answer := a.ask("POST", a.users(), `{"email":"b@example.com"}`, a.as(a.manager))
	if field(answer, "displayName") != "b@example.com" {
		t.Errorf("made: %v", answer)
	}
	theirs := field(a.SignIn("b@example.com"), "accessToken").(string)
	if code, _ := a.AskEachCallFailing("PUT", "/me", `{"displayName":" B ","mobile":" +966500000000 "}`, theirs); code != 204 {
		t.Fatalf("their name: %d", code)
	}
	if session := a.SignIn("b@example.com"); field(session, "displayName") != "B" || field(session, "mobile") != "+966500000000" {
		t.Errorf("named: %v", session)
	}
	a.answers("PUT", "/me", `{"displayName":"Manager","mobile":"+966500000000"}`, a.as(a.manager), 409, "mobileTaken")
	a.answers("PUT", "/me", `{"displayName":"`+strings.Repeat("م", 101)+`","mobile":""}`, theirs, 400, "invalidName")
	a.answers("PUT", "/me", `{"displayName":"B","mobile":"mobile"}`, theirs, 400, "invalidMobile")
	a.answers("PUT", "/me", `{"displayName":1}`, theirs, 400, "")
	a.answers("PUT", "/me", `{"displayName":"  ","mobile":""}`, theirs, 204, "")
	if session := a.SignIn("b@example.com"); field(session, "displayName") != "b@example.com" || field(session, "mobile") != "" {
		t.Errorf("the name taken away: %v", session)
	}
}

// FR-02, AC-55.1 (#55 D1, R9), redix-api #190 R17: each field of a new person has its limit, their mobile is nobody else's, and a refusal creates
// nothing.
func TestFR02_AC55_1_D1_R9_ANewPersonIsRefusedForEachReasonAndNothingIsCreated(t *testing.T) {
	a := newAPI(t)
	a.exec("UPDATE users SET mobile = '0500000001'")
	base := func(change string) string {
		fields := map[string]any{"displayName": "B", "mobile": "", "email": "b@example.com"}
		if err := json.Unmarshal([]byte(change), &fields); err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(fields)
		return string(body)
	}
	token := a.as(a.manager)
	for change, want := range map[string]string{
		`{"displayName":"` + strings.Repeat("م", 101) + `"}`: "invalidName",
		`{"mobile":"0500000001"}`:                            "mobileTaken",
		`{"mobile":"٠٥٠"}`:                                   "invalidMobile",
		`{"mobile":"012345678901234567890"}`:                 "invalidMobile",
		`{"mobile":"05+00000000"}`:                           "invalidMobile",
		`{"mobile":"050 000 0000"}`:                          "invalidMobile",
		`{"mobile":"++966500000000"}`:                        "invalidMobile",
		`{"mobile":"+"}`:                                     "invalidMobile",
		`{"mobile":"mobile"}`:                                "invalidMobile",
		`{"email":""}`:                                       "emailInvalid",
		`{"email":"   "}`:                                    "emailInvalid",
		`{"email":"ali"}`:                                    "emailInvalid",
		`{"email":"ali@"}`:                                   "emailInvalid",
		`{"email":"@example.com"}`:                           "emailInvalid",
		`{"email":"ali@@example.com"}`:                       "emailInvalid",
		`{"email":"Ali <ali@example.com>"}`:                  "emailInvalid",
		`{"email":"MANAGER@EXAMPLE.COM"}`:                    "alreadyInProject",
		`{"permissions":["approveProjects"]}`:                "invalidPermission",
		`{"permissions":["seeAllCapital"]}`:                  "badRequest",
		`{"roleName":"` + strings.Repeat("م", 51) + `"}`:     "invalidRoleName",
		`{"unseenTableIds":["` + uuid.NewString() + `"]}`:    "unknownTable",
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

// #184 D1-D3 (the owner, 24 Nov 2026), redix-api #193 R35: every table is ticked and unticked for each person, and the capital permissions and the
// partners' routes are gone; whoever manages the users sees every table, whatever is ticked.
func TestR184_R193_R35_ATableIsTickedForEachPersonButManagersAlwaysSeeIt(t *testing.T) {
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
	if code, answer := a.ask("POST", path+"/tables", `{"seen":false,"tableIds":["`+table.String()+`"]}`, token); code != 200 {
		t.Fatalf("unticking the table: %d %v", code, answer)
	}
	if got := unseen(); len(got) != 1 || got[0] != table.String() {
		t.Errorf("the table unticked: %v", got)
	}
	for _, retired := range []string{path + "/permissions/SeeAllCapital", path + "/partners/" + table.String()} {
		if code, _ := a.ask("POST", retired, ``, token); code < 400 {
			t.Errorf("%s: %d, want it refused", retired, code)
		}
	}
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
	if code, answer := a.ask("POST", a.users(), `{"email":"b@example.com"}`, token); code != 201 || a.membership(answer)["isInactive"] != false ||
		a.membership(answer)["roleName"] != "" {
		t.Errorf("added again: %d %v", code, answer)
	}
}

// UC-007, redix-api #190 R7: whoever lost their mailbox gets back in through whoever manages their users, who changes their email: the code then goes
// there, and the one before opens nothing of theirs.
func TestUC007_R190_R7_WhoeverManagesUsersChangesAnothersEmailWhichIsHowALostMailboxIsRecovered(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, access.ReadProject)
	code, answer := a.AskEachCallFailing("PUT", "/users/"+person.String(), `{"displayName":"B","mobile":"","email":"b2@example.com"}`, a.as(a.manager))
	if code != 200 || field(answer, "email") != "b2@example.com" {
		t.Fatalf("%d %v", code, answer)
	}
	if session := a.SignIn("b2@example.com"); field(session, "userId") != person.String() {
		t.Errorf("by the new email: %v", session)
	}
	if session := a.SignIn("b@example.com"); field(session, "userId") == person.String() {
		t.Errorf("by the email they lost: %v", session)
	}
}

// Findings row 440: whoever manages users changing someone's email signs that person out of every device, and the manager stays signed in; a
// change that keeps the email, written in other capitals or not, signs no one out.
func TestRow440_AnEmailAManagerChangesSignsItsPersonOutOfEveryDevice(t *testing.T) {
	a := newAPI(t)
	person := a.person("b", "B", project, access.ReadProject)
	phone, browser, manager := a.as(person), a.as(person), a.as(a.manager)
	if code, answer := a.ask("PUT", "/users/"+person.String(), `{"displayName":"B2","mobile":"","email":"B@Example.com"}`, manager); code != 200 {
		t.Fatalf("the same email: %d %v", code, answer)
	}
	if code, _ := a.ask("GET", "/projects", ``, phone); code != 200 {
		t.Errorf("after the same email: %d", code)
	}
	if code, answer := a.ask("PUT", "/users/"+person.String(), `{"displayName":"B2","mobile":"","email":"b2@example.com"}`, manager); code != 200 {
		t.Fatalf("a new email: %d %v", code, answer)
	}
	for name, token := range map[string]string{"the phone": phone, "the browser": browser} {
		if code, _ := a.ask("GET", "/projects", ``, token); code != 401 {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code, _ := a.ask("GET", "/projects", ``, manager); code != 200 {
		t.Errorf("the manager: %d", code)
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
		a.SignIn("b@example.com")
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
