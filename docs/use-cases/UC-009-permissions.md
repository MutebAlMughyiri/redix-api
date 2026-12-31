[Documentation](../README.md) › UC-009

# UC-009: Permissions

**What it is for:** making the server the real guard of who may do what (FR-03, FR-36, NFR-08), keeping every project separate (BR-33), with what each person holds kept in the database (BR-32).

**Who uses it:** every request passes through it. Whoever holds `GrantPermissions` ticks each person's permissions in the app (UC-008).
**Issue:** redix-api #27, redesigned by redix-api #89 "No roles: each person's permissions ticked per project"; the app side is redix-app #75.

## How it works

There are no roles. A route names a permission, and a database row says who holds it: across the system in `system_permissions`, in one project in `project_permissions`, once that project is approved (UC-066). Both are read on a person's first request and kept, and read again on the request after any change to what they may do, so a change counts at the next request, with no new sign-in and no release (redix-api #120 D1, R6).

| Table | Holds |
| --- | --- |
| `system_permissions` | What a user holds everywhere: the admin's `ApproveProjects`, `ChangeVatRate` and `SeeMonitoring`, made with the admin at the first start (redix-api #198, #151) |
| `project_permissions` | What a user holds in one project, one row per permission ticked |

Holding `ReadProject` is being in the project. Whoever registers a project holds every permission of a project in it but `RemoveApprovedEntries` and `RestoreEntries` (`users.TickStarter`, redix-api #208 R5). `ApproveProjects`, `ChangeVatRate` and `SeeMonitoring`, the server-wide permissions (`access.ServerWide`), are never held in a project: the API refuses them and the database's check refuses them too.

## The permissions

One permission for each action a screen offers, in sixteen groups as the permissions form lists them (redix-api #208 "Every control shown, gray without its permission, and a permission for every feature", R3). A control is always drawn; its own permission decides whether it works, never whether it is there (R1). The seven marked *every member* are ticked by default when a person is added or a join request approved (R5).

| Permission | Where | Word | What it allows |
| --- | --- | --- | --- |
| `ApproveProjects` | The system | يعتمد المشاريع | Seeing the registered projects, and approving or rejecting them |
| `ChangeVatRate` | The system | تغيير نسبة ضريبة القيمة المضافة | Changing the VAT rate, one per server, on the web in Settings › VAT rate (redix-api #198) |
| `SeeMonitoring` | The system | يرى المراقبة | Opening the server's monitoring, Grafana, from the web's Shared settings › Monitoring, in a tab of its own (redix-api #151) |
| **The project** | | | |
| `ReadProject` | A project | يرى المشروع | Being in the project: its name, More info, the pickers Add entry reads, asking for permissions |
| **Home** | | | |
| `SeeSummary` | A project | يرى الملخص | The home summary's figures: surplus, completion, the balances' difference, totals by category; *every member* |
| **Entries** | | | |
| `SeeOthersEntries` | A project | يرى قيود الآخرين | Others' entries in the entries list and Latest entries, of the tables one sees; one's own always show; *every member* |
| `RecordEntries` | A project | تسجيل المصروفات | Record and change one's own expense: a purchase or a payment |
| `RecordRevenue` | A project | تسجيل الإيرادات | Record and change one's own revenue entry |
| `RecordPartnersEquity` | A project | تسجيل حقوق الشركاء | Record and change one's own entry of «رأس المال» or «توزيعات الأرباح» (redix-api #226 D9) |
| `SendEntries` | A project | إرسال القيود للاعتماد | Send a draft for approval |
| `DescribeEntries` | A project | وصف القيود | Write a recorded entry's description |
| `AttachInvoices` | A project | إرفاق الفواتير | An entry's invoice file |
| `ManageAnyEntry` | A project | إدارة قيود الآخرين | Change, send or delete another person's entry |
| `DeleteEntries` | A project | حذف القيود | Delete an entry not yet approved |
| `RemoveApprovedEntries` | A project | حذف القيود المعتمدة | Remove an approved entry |
| `RestoreEntries` | A project | استعادة القيود المحذوفة | Bring a removed entry back |
| **Approvals** | | | |
| `SeeApprovals` | A project | يرى الاعتمادات | The waiting list, and the waiting count on home |
| `ApproveEntries` | A project | اعتماد القيود | Approve one entry or the selected ones |
| `RejectEntries` | A project | رفض القيود | Reject a waiting entry with its reason |
| `SeeApprovalHistory` | A project | يرى سجل الاعتمادات | Who approved or rejected what, and when |
| **Accounts** | | | |
| `SeeAccounts` | A project | يرى الحسابات | Accounts, their balances, the last balances check; *every member* |
| `SeeAccountHistory` | A project | يرى سجل الحساب | Every movement of one account; *every member* |
| `AddAccounts` | A project | إضافة الحسابات | A bank account or a cash custody |
| `EditAccounts` | A project | تعديل الحسابات | Name, custodian |
| `DisableAccounts` | A project | تعطيل الحسابات وتفعيلها | Disable and enable accounts |
| `DeleteAccounts` | A project | حذف الحسابات | An account nothing used |
| `TransferMoney` | A project | التحويل بين الحسابات | Transfer between accounts |
| `ReconcileAccounts` | A project | مطابقة الأرصدة | Record the actual balances (also needs every table) |
| `ChargeAnyAccount` | A project | الصرف من أي حساب | Pay from any account, not only one's custody |
| **Suppliers** | | | |
| `SeeSuppliers` | A project | يرى الموردين | The suppliers' register and their VAT numbers; *every member* |
| `AddSupplier` | A project | إضافة مورد | Add a supplier, waiting for approval unless one may approve |
| `EditSuppliers` | A project | تعديل الموردين | Edit suppliers |
| `DisableSuppliers` | A project | تعطيل الموردين وتفعيلهم | Disable and enable suppliers |
| `ApproveSuppliers` | A project | اعتماد الموردين | A waiting supplier; one this person adds is approved at once |
| **Contracts** | | | |
| `SeeContracts` | A project | يرى العقود | Contracts, their values, what was paid and what remains; *every member* |
| `AddContracts` | A project | إضافة العقود | A contract, or a contract table in an item |
| `EditContracts` | A project | تعديل العقود | Edit contracts |
| `DisableContracts` | A project | تعطيل العقود وتفعيلها | Disable and enable contracts |
| `DeleteContracts` | A project | حذف العقود | Delete a contract table holding no entry; given by migration 00100 to whoever edited contracts (the owner, 27 Dec 2026, findings row 668) |
| `AttachContractDocuments` | A project | إرفاق مستندات العقود | Attach contracts' documents |
| **Reports** | | | |
| `SeeExpenses` | A project | يرى المصروفات | The Expenses screen, and each expense category's items in the summary (findings row 522) |
| `SeeRevenue` | A project | يرى الإيرادات | The Revenue screen, and each revenue category's items in the summary (findings row 522) |
| `SeePartnersEquity` | A project | يرى حقوق الشركاء | The screens of «رأس المال» and «توزيعات الأرباح», with `SeeItemReports` for the report inside; the summary's partners' lines follow `SeeSummary` (redix-api #226 D9) |
| `SeeItemReports` | A project | يرى تقارير البنود | See items' reports |
| `SeeContractReports` | A project | يرى تقارير العقود | See contracts' reports |
| `SeeReports` | A project | يرى التقارير الدورية | The Reports screen: the periodic reports, whichever tables are seen (findings row 498) |
| `GenerateReports` | A project | إصدار التقارير الدورية | Issue the next periodic report |
| `DownloadReports` | A project | تنزيل التقارير | The Excel and PDF of every report |
| `SeeVat` | A project | يرى الضريبة | The VAT screen, and its file beside `DownloadVatStatement` (findings row 522) |
| `DownloadVatStatement` | A project | تنزيل كشف الضريبة | (also needs every table) |
| **Project history** | | | |
| `SeeProjectHistory` | A project | يرى سجل المشروع | Sees the project history |
| **Users** | | | |
| `SeeUsers` | A project | يرى المستخدمين | The people, their permissions and tables; History's lines about people |
| `AddUsers` | A project | إضافة المستخدمين | Add users |
| `EditUsers` | A project | تعديل بيانات المستخدمين | Name, email, mobile |
| `GrantPermissions` | A project | منح الصلاحيات وسحبها | The project keeps one active holder |
| `TickTables` | A project | تحديد جداول المستخدمين | Which tables each person sees; the holder sees every table |
| `NameRoles` | A project | تحديد المسمى الوظيفي | Set role names |
| `DisableUsers` | A project | تعطيل المستخدمين وتفعيلهم | Disable and enable users |
| `RemoveUsers` | A project | إزالة المستخدمين | Take a person out of the project; given by migration 00100 to whoever granted permissions (the owner, 27 Dec 2026, findings row 669) |
| **Requests** | | | |
| `SeePermissionRequests` | A project | يرى طلبات الصلاحيات | See permission requests |
| `ApprovePermissionRequests` | A project | قبول طلبات الصلاحيات | Notified of a new one |
| `RejectPermissionRequests` | A project | رفض طلبات الصلاحيات | Reject permission requests |
| `SeeJoinRequests` | A project | يرى طلبات الانضمام | See join requests |
| `ApproveJoinRequests` | A project | قبول طلبات الانضمام | Notified of a new one |
| `RejectJoinRequests` | A project | رفض طلبات الانضمام | Reject join requests |
| **Structure** | | | |
| `SeeStructure` | A project | يرى الهيكل | The Items and Columns screens; the lists themselves stay open to every member, Add entry picking from them (findings row 522) |
| `AddCategories` | A project | إضافة التصنيفات | Add categories |
| `EditCategories` | A project | تعديل التصنيفات | Name, order |
| `DisableCategories` | A project | تعطيل التصنيفات وتفعيلها | Disable and enable categories |
| `DeleteCategories` | A project | حذف التصنيفات | Delete categories |
| `AddItems` | A project | إضافة البنود | Add items |
| `EditItems` | A project | تعديل البنود | Name, side, category, percentages, the tables' order |
| `DisableItems` | A project | تعطيل البنود وتفعيلها | Disable and enable items |
| `DeleteItems` | A project | حذف البنود | Delete an item holding no table, never a built-in one; given by migration 00094 to whoever deleted categories (the owner, 26 Dec 2026) |
| `AddTables` | A project | إضافة الجداول | Add tables |
| `EditTables` | A project | تعديل الجداول | The columns a table ticks |
| `DeleteTables` | A project | حذف الجداول | Delete tables |
| `AddColumns` | A project | إضافة الأعمدة | Add columns |
| `EditColumns` | A project | تعديل الأعمدة | Name, order, choices |
| `DeleteColumns` | A project | حذف الأعمدة | And see where a column is used |
| **Payment methods** | | | |
| `SeePaymentMethods` | A project | يرى طرق الدفع | The Payment methods screen; the list itself stays open to every member, Add entry picking from it (findings row 522) |
| `AddPaymentMethods` | A project | إضافة طرق الدفع | Add payment methods |
| `EditPaymentMethods` | A project | تعديل طرق الدفع | Name |
| `DisablePaymentMethods` | A project | تعطيل طرق الدفع وتفعيلها | Disable and enable payment methods |
| `DeletePaymentMethods` | A project | حذف طرق الدفع | Delete payment methods |
| **More info** | | | |
| `EditProject` | A project | تعديل بيانات المشروع | Name, description, location, time zone |
| `AddUnits` | A project | إضافة الوحدات | Add units |
| `EditUnits` | A project | تعديل الوحدات | Name |
| `DeleteUnits` | A project | حذف الوحدات | Delete units |
| `CloseProject` | A project | إغلاق المشروع | Close the project |
| **Documents** | | | |
| `SeeDocuments` | A project | يرى المستندات | The project's documents, to open and download; *every member* |
| `AddDocuments` | A project | إضافة المستندات | Add documents |
| `DeleteDocuments` | A project | حذف المستندات | Delete documents |
| **Project files** | | | |
| `ExportProjectFile` | A project | تصدير ملف المشروع | Export the project file |
| `ImportProjectFile` | A project | تحميل ملف المشروع | Load a project file |
| `ArchiveProject` | A project | أرشفة المشروع | Archive the project (also needs every table) |
| `RetrieveProject` | A project | استرجاع المشروع | Retrieve the project (also needs every table) |

**Retired** (redix-api #208 R4, the release 1 baseline (00074)): each was split into the permissions of its actions, and whoever held it holds them. The names keep their places, so a History line that gave or took one still reads, and no route takes them.

| Retired | Became |
| --- | --- |
| `ManageUsers` | The Users group and the Requests group |
| `ManageProject` | `EditProject`, `AddUnits`, `EditUnits`, `DeleteUnits`, `CloseProject`, `DeleteDocuments`; with `AttachFiles`, `AddDocuments` |
| `ManageStructure` | The Structure group |
| `ManageSettings` | `AddAccounts`, `EditAccounts`, `DisableAccounts`, `DeleteAccounts`, `EditSuppliers`, `DisableSuppliers`, `ApproveSuppliers`, `AddContracts`, `EditContracts`, `DisableContracts` and the Payment methods group; with `AttachFiles`, `AttachContractDocuments` |
| `AttachFiles` | Only beside another: `AttachInvoices` with `RecordEntries`, and the two above |
| `MoveMoney` | `RecordRevenue`, `TransferMoney`, `ReconcileAccounts` |
| `ManageProjectFiles` | The Project files group |
| `SeeAllCapital`, `SeeChosenCapital` | Retired 24 Nov 2026 (redix-api #184 D1): a table is ticked for each person |

A new permission is code: a route has to name it, and a migration adds it. The database refuses a permission the code does not know.

## Routes

| Route | Needs | Answers |
| --- | --- | --- |
| `GET /projects` | Any session | The projects they hold `ReadProject` in, and those they registered that wait, each with `permissions`; those they are inactive in with `isInactive` true and no permissions (redix-api #126) |
| `GET /projects/{projectId}/users` | `SeeUsers` | `200` this project's people, each with what they hold in it |
| `POST /projects/{projectId}/users` | `AddUsers` | `201` a new login holding `ReadProject`, the `permissions` ticked, and every table but the `unseenTableIds`; `400` `invalidPermission` or `unknownTable`, and `badRequest` for a retired capital permission |
| `POST /projects/{projectId}/users/{userId}/permissions/{permission}` | `GrantPermissions` | `200`; `400` `invalidPermission`, a retired capital permission too; `404` someone not in the project |
| `DELETE /projects/{projectId}/users/{userId}/permissions/{permission}` | `GrantPermissions`; `ReadProject`, which takes every one of theirs, `RemoveUsers` (`users.TakeAsks`, findings row 669) | `200`; `403`; `409` `lastManager` |
| `POST /projects/{projectId}/users/{userId}/partners/{partnerId}`, and `DELETE` | - | **Retired 24 Nov 2026 (#184):** it is ticked as any table, through `POST /projects/{projectId}/users/{userId}/tables` |
| `PUT /projects/{projectId}/users/{userId}/role-name` | `EditUsers` (the owner, 31 Dec 2026, redix-api #230) | `200` names `{ roleName }`, a label only that decides nothing; `400` `invalidRoleName` |
| `POST /projects/{projectId}/users/{userId}/disable` and `/enable` | `DisableUsers` | `200` makes the person inactive in this project or active again (redix-api #126, UC-007); `409` `lastManager` on disable; `404` someone not in the project |
| `PUT /users/{userId}` | See below | `200`; `403` `otherProject` |

A permission is named in the route as the app names it, `approveEntries`, whatever its case.

A login is shared across projects, so changing one needs `EditUsers` in every project that login is in, and a login holding a system permission can never be changed there. Otherwise, one project's manager could type another email, whose code signs in to another project, or as the admin.

A session answers `permissions`, what the user holds everywhere.

## Moving from roles

.NET's migration `PermissionsPerPerson`, before the data moved to SQLite, gave each person every permission their roles held in each project, and `DeleteEntries` to whoever held `RecordEntries`; the admin's role became his permission. Then it dropped `Roles`, `RolePermissions`, `UserRoles` and `ProjectMembers`. Going back cannot rebuild the roles from ticked permissions: only a backup taken before it does.

.NET's migration `ReportPermissions` (redix-api #131 D3) gave `SeeReports` to everyone holding `ReadProject`, and `GenerateReports` to everyone holding `MoveMoney` or `SeeAllCapital`, so nobody lost a report or a file they had; the two are ticked like any other since, and someone added later holds them only once ticked. Going back takes both away.

## Rules and where they are proven

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The admin holds every server-wide permission from the first start: approving projects, changing the VAT rate (#198 D2) and opening the monitoring (#151 D12) | `auth.SeedAdmin`, `access.ServerWide` | `SignInWithACodeSentToTheEmailTest.theFirstUserIsTheAdminFromConfigurationWhoApprovesProjects`, `PermissionsTest.theAdminHoldsEveryServerWidePermissionFromTheFirstStart` |
| A change in the database counts at the next request (BR-32) | `access.Book.Of`, the triggers of migration 00123 | `PermissionsTest.aNewRowGivesAPermissionAtTheNextRequest` |
| redix-api #120 D1: a write that changes what nobody may do reads nobody's access again (the owner, 30 Dec 2026) | `access.Book.Of`, `users.access_changes` | `KeepEachPersonsAccessTest.aWriteThatChangesWhatNobodyMayDoReadsNobodysAccessAgain` |
| redix-api #120 R6: each change to what a person may do - a permission ticked or taken, made inactive or active, a table unticked or ticked, their project approved - reads their access again on their next request, and nobody else's, whatever code writes it | the triggers `*_change_access_*` (migration 00123), `access.Book.Of` | `KeepEachPersonsAccessTest.eachChangeToWhatAPersonMayDoReadsTheirAccessAgainOnTheirNextRequestAndNobodyElses`, `KeepEachPersonsAccessTest.approvingAProjectReadsItsStartersAccessAgainAndNobodyElses` |
| redix-api #120 D8: the server keeps only the people asking: a person is read on their first request, and a change to them before it reads nothing | `access.Book.Of` | `KeepEachPersonsAccessTest.aPersonIsReadOnTheirFirstRequestAndAChangeToThemBeforeItReadsNothing` |
| redix-api #120 D8: a person who asked nothing for an access token's lifetime, 15 minutes, is let go, whatever ended their session, and read again on their next request; one who asked within it is not | `access.Book.letGo` | `KeepEachPersonsAccessTest.aPersonWhoAskedNothingForAnAccessTokensLifetimeIsReadAgainOnTheirNextRequest` |
| A project someone is inactive in gives him nothing, so every route of it refuses him (redix-api #126) | `access.Book.Of` | `ManageUsersTest.everyRouteOfAProjectHeIsInactiveInRefusesHimAsForAProjectHeIsNotIn`, `ManageUsersTest.inactiveInOneProjectHeWorksInAnotherWithTheSameSession` |
| A permission held everywhere reaches every project, and a project that is not there is not found (BR-29) | `access.Access.In` | `PermissionsTest.aPermissionHeldEverywhereReachesEveryProjectAndAnUnknownOneIsNotFound`, `PermissionsTest.theAdminHoldsEveryServerWidePermissionFromTheFirstStart` |
| The database refuses an unknown permission, and the admin's in a project (BR-32) | The `CHECK` on `project_permissions.permission`, the release 1 baseline (00074) | - |
| #184 D1-D3 (the owner, 24 Nov 2026, redix-api #184): whoever manages the users (since #208 D6, whoever holds tickTables) sees every table, whatever is ticked, standing gray on their Permissions with why; a person's capital sight before became ticks of the tables, nobody gaining or losing any. A partner's own table, always theirs, went with partners' logins (redix-api #193 R35) | `access.Access.Sees`, the view `unseen_tables`, the release 1 baseline (00074) | `ChooseTheTablesAPersonSeesTest.theTablesListHoldsEveryTableForAManagerAndTheSeenOnesForAnyoneElse`, `ChooseTheTablesAPersonSeesTest.aTableIsOfferedUntilUntickedAndATickBringsItBack` |
| Every route of a project names a permission, as the API document says | the gates `access.Gate.Needs` and `Changes` | `PermissionsTest.everyRouteOfAProjectNamesAPermission`, `PermissionsTest.everyChangingRouteNamesAPolicy` |
| Every route refuses whoever lacks its permission and opens once it is held, swept from the API document, a project's routes in the project and the rest everywhere | the gates | `PermissionsTest.everyRouteRefusesWhoeverLacksItsPermissionAndOpensOnceItIsTicked`, `PermissionsTest.everyRouteApprovingProjectsRefusesWhoeverLacksItAndOpensForTheAdmin` |
| A permission is read by its name, in any case, and nothing else: an unknown name or a number is none | `access.Permission.UnmarshalJSON` | `PermissionsTest.theDatabaseRefusesAPermissionTheCodeDoesNotKnowAndTheAdminsInAProject` |
| redix-api #208 D4, R4: a retired permission is no permission: only the History lines written before keep its name, in their own text (findings row 551); ticking it, or adding a person holding it, is refused `400` `invalidPermission` | `access.Named`, migration 00076 | `AddPeopleToAProjectAndTickTheirPermissionsTest.aRetiredPermissionIsTickedByNoOneAndAddsNoOne` |
| redix-api #208 R4: «يرى الملخص» is its own permission, apart from the reports; without it the home keeps its summary card, saying why in place of the figures | `access.SeeSummary`, `web/home.home` | `redixweb.WorkInTheShellTest.everySideMenuItemAPersonMayNotOpenIsGrayWithThePermissionItNeeds`; the app's Patrol `buttons_test.dart`: redix-api #208 R1, R4 |
| redix-api #208 R5: the seven every member holds are ticked for each member, and on the form adding a person | `access.EveryMember`, the release 1 baseline (00074) | the app's `new_user_test.dart`: redix-api #208 R5; the migration itself is not replayed |
| redix-api #208 D7: the project keeps one active holder of `GrantPermissions`, refused `409` `lastManager` | `users.take`, `users.isTheLastManager` | `AddPeopleToAProjectAndTickTheirPermissionsTest.theLastWhoGrantsPermissionsCannotLoseIt`, `AddPeopleToAProjectAndTickTheirPermissionsTest.withASecondManagerTheFirstCanLeave` |
| A manager ticking or unticking a person's permission tells them their permissions changed, once until read; taking `ReadProject` tells them they were removed from the project; a tick that changes nothing tells nobody (UC-036, the owner, 28 Dec 2026) | `users.Give`, `users.Take`, `users.takeTells` | `TellPeopleWhatHappenedTest.aManagerChangingAPersonsPermissionsTellsThemOnceUntilRead`, `TellPeopleWhatHappenedTest.aTickThatChangesNothingOrARequestApprovedTellsNoPermissionsChanged`, `TellPeopleWhatHappenedTest.someoneRemovedFromAProjectIsToldOnceOfItAndNothingAfter` |
| redix-api #208 R14: the app reads a permission name it does not know as nothing, instead of failing | the app's `Permission` | - : only a widget test can send an unknown name, and the app adds no new widget test |
| Every control the web offers by a permission - each side-menu item and tab of `tabNeeds`, and each button a page grays or leaves out - is usable with it and not without, as the app's own sweep (redix-app findings row 134) | `web/shell.Page.TabRefusal`, `web/shell.Page.itemRefusal`, `web/shell.Page.May`, `web/shell.Gray` | `redixweb.WorkInTheShellTest.everySideMenuItemAPersonMayNotOpenIsGrayWithThePermissionItNeeds`, `redixweb.WorkInTheShellTest.everyControlOfAPageAPersonMayNotUseIsGrayWithThePermissionItNeeds` , `redixweb.WorkInTheShellTest.everyActionOfARecordsPanelAPersonMayNotUseIsGrayWithThePermissionItNeeds` (the gray half) |
| Every permission gates a control of the web, but reading the project, charging any account and the two capital ticks | the same | `redixweb.WorkInTheShellTest.everySideMenuItemAPersonMayNotOpenIsGrayWithThePermissionItNeeds`, `redixweb.WorkInTheShellTest.everyControlOfAPageAPersonMayNotUseIsGrayWithThePermissionItNeeds` |
| Add entry opens only for whoever holds recordEntries, recordRevenue or recordPartnersEquity, as the app's button (#208 D16, #226 D9) | `web/shell.tabNeeds` | `redixweb.ProjectsAndTheHomeTest.theHomeListsNoEntriesAndAddEntryStandsGrayForWhoeverMayNotEnterThem` |
| A tab open without its permission, as one left open when the permission was taken, shows only why: the permission it needs, none of its page (#208 R9) | `web/shell.Site.Front`, `web/shell.RefusedTab` | `redixweb.WorkInTheShellTest.aTabLeftOpenWhenItsPermissionIsTakenShowsOnlyWhyOnTheNextVisit` |
| #120 D6: a permission refused writes one log line, `refused`, naming the person, the project, the path and the permission, the app's routes and the web's pages alike (findings row 762); a finished project or a table unseen writes none | `access.Gate.Refused`, `access.Gate.Holding`, `web/shell.Site.Forbidden` | - |
| Another project answers 403 (AC-36.1) | `access.Gate.Changes` | `ManageProjectsAndUnitsTest.onlyWhoeverHoldsItsPermissionRenamesDeletesOrCloses`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects` |
| What a user may do follows what is ticked in each project (AC-36.2) | `access.Access.In` | `ManageProjectsAndUnitsTest.onlyWhoeverHoldsItsPermissionRenamesDeletesOrCloses`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects` |
| Field and Reader cannot change a project (AC-03.1) | `access.Gate.Changes` | `ManageProjectsAndUnitsTest.onlyWhoeverHoldsItsPermissionRenamesDeletesOrCloses`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects` |
| No session answers 401 (AC-N08) | `access.Gate.Changes` | `ManageProjectsAndUnitsTest.onlyWhoeverHoldsItsPermissionRenamesDeletesOrCloses`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects` |
| Whoever registers a project holds every permission of a project in it but removing and restoring approved entries (BR-29, #208 D12, D25) | `projects.addWithManager` | `PermissionsTest.whoeverRegistersAProjectHoldsEveryPermissionOfAProjectInItButRemovingAndRestoringApprovedEntries`, `ManageProjectsAndUnitsTest.whoeverStartsAProjectManagesIt`, `RegisterAProjectAndApproveItTest.aWaitingProjectGivesNoPermission` |
| Deleting is its own permission | `entries.Routes.delete` | `EditOrDeleteAnUnapprovedEntryTest.aBillNotApprovedIsDeletedDraftWaitingOrRejectedAndItsHistoryStays`, `EditOrDeleteAnUnapprovedEntryTest.deletingIsAPermissionOfItsOwn` |
| redix-api #131 D3: the upgrade gives `SeeReports` to everyone in a project, and `GenerateReports` to whoever moved money or saw all capital | .NET's migration `ReportPermissions` | None: .NET's migration of .NET's own data, which Go's `00074_baseline.sql` starts from (redix-api #178 D6) |
| BR-33, NFR-12: a permission counts only in the project it was ticked in, so any number of projects run side by side on one design | `access.Book.Of` | `PermissionsTest.anotherProjectIsForbidden`, `PermissionsTest.permissionsFollowWhatIsTickedInEachProject` |
| redix-api #208 D10: one's own entries always show to their author; `SeeOthersEntries` adds everyone else's to the lists | `entries.rowsOf` | `SubmitAnEntryForApprovalTest.aListShowsOnesOwnEntriesAndOthersOnlyToWhoeverSeesOthersEntries` |
| Findings row 694: a change's answer carries its tab's list beside it only to whoever may open that tab, so one who may add accounts or suppliers but not see them is shown the panel alone | `web/shell.ContentBeside`, `web/shell.Page.TabRefusal` | `redixweb.SuppliersTest.aSupplierAddedBySomeoneWhoMayAddButNotSeeSuppliersCarriesNoListBesideTheAnswer` |

## Asking for a change (redix-api #112)

From صلاحياتي a person asks for permissions given and taken away in the project, with a reason; nothing changes until whoever holds `ApprovePermissionRequests` there approves it, through the same path ticking takes, so the last manager keeps managing (BR-29). One request waits per person per project: a new one replaces it. Whoever approves permission requests is told of a new one under the bell, the person of the answer; a rejection carries its reason. Every request, replacement, withdrawal and decision is a History line on `PermissionRequests`.

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/permission-requests/mine` | `ReadProject` | `200` the person's latest request, waiting or decided, as a list of one; empty when they never asked |
| `POST /projects/{projectId}/permission-requests` `{ gives, takes, reason }` | `ReadProject` | `201` the request, replacing the waiting one; `400` `nothingAsked`, `invalidPermission` (unknown, `ApproveProjects`, or `ReadProject`), `alreadyHeld`, `notHeld`, `reasonRequired`, `invalidReason` (past 500 letters) |
| `DELETE /projects/{projectId}/permission-requests/mine` | `ReadProject` | `200`, the waiting request withdrawn; `404` for none |
| `GET /projects/{projectId}/permission-requests?take=&before=` | `SeePermissionRequests` | `200` the waiting requests, oldest first, each with `displayName`. A page at a time, `take` of them as `paging.Paging.TakeOf` bounds it, the caller's number of rows when none is sent (R9) and 50 at most, after the row `before` names (redix-api #235 R1-R4); `409 listChanged` for a `before` the list no longer holds (D6) |
| `POST /projects/{projectId}/permission-requests/{requestId}/approve` | `ApprovePermissionRequests` | `200`: what still changes something is applied as ticking does; `409` `lastManager`; `404` for no waiting request in the project |
| `POST /projects/{projectId}/permission-requests/{requestId}/reject` `{ reason }` | `RejectPermissionRequests` | `200`; `400` `reasonRequired`, `invalidReason`; `404` |

| Rule | Proven by |
| --- | --- |
| #112 R1, R2, R5, R6: asking changes nothing, the managers are told, and the request waits on their list with the person's name | `AskForAPermissionChangeTest.askingChangesNothingUntilAManagerDecidesAndTheManagersAreTold |
| #208 D8: a request tells the holders of `ApprovePermissionRequests` and no one else | `AskForAPermissionChangeTest.aPermissionRequestTellsTheHoldersOfApprovingThemAndNoOneElse` |
| Nobody is told of their own request, nor of their own decision on it (UC-036, the owner, 28 Dec 2026) | `AskForAPermissionChangeTest.nobodyIsToldOfTheirOwnPermissionRequestNorOfTheirOwnDecisionOnIt` |
| #112 R4, R6, R11: an approved request is applied as ticking is, what changes nothing is left, and the person is told | `AskForAPermissionChangeTest.anApprovedRequestIsAppliedAsTickingIsAndThePersonIsTold |
| #112 R8: a rejection needs its reason, changes nothing, and the person reads it | `AskForAPermissionChangeTest.aRejectionNeedsItsReasonAndChangesNothing |
| Removing someone from the project, or making them inactive, withdraws their waiting request, so approving it cannot let them in again (the owner, 28 Dec 2026) | `AskForAPermissionChangeTest.someoneRemovedFromAProjectHasTheirWaitingRequestWithdrawn`, `AskForAPermissionChangeTest.someoneMadeInactiveHasTheirWaitingRequestWithdrawn` |
| #112 R7: a new request replaces the waiting one, and one is withdrawn | `AskForAPermissionChangeTest.aNewRequestReplacesTheWaitingOneAndOneCanBeWithdrawn |
| A request decided or withdrawn is read in the bell of every holder it waited for, the decider's too (UC-036, the owner, 28 Dec 2026) | `AskForAPermissionChangeTest.aPermissionRequestDecidedIsReadForEveryHolderItWaitedFor`, `AskForAPermissionChangeTest.aPermissionRequestWithdrawnIsReadForEveryHolderItWaitedFor` |
| #112 R10: a request asks only for what changes something, with a reason | `AskForAPermissionChangeTest.aRequestAsksOnlyForWhatChangesSomethingWithAReason |
| #112 R4, BR-29: the last manager keeps managing users whatever they ask | `AskForAPermissionChangeTest.theLastManagerKeepsManagingUsersWhateverTheyAsk |
| Findings row 289 (the owner, 1 Dec 2026): a finished project takes requests as it takes its users, asking, withdrawing, approving and rejecting among them, so who reads it may still change | `AskForAPermissionChangeTest.aFinishedProjectTakesRequestsAsItTakesItsUsers |

## Which tables one sees (redix-api #106)

A manager unticks, for one person in one project, the tables they may not see: an item's tables, contracts among them, those of «رأس المال» as any other (redix-api #193 R33). Everyone sees every table until unticked, a table added later included (D1, R5, R8). An entry's table is its row of `entry_tables`. One owner answers whether a person sees a table, `access.Access.Sees`, and every reader of entries asks it.

| What | For someone unticked from a table |
| --- | --- |
| «القيود», the entry's page, search, waiting for approval, the approval history, «سجل المشروع» | Its entries are not there; one opened, approved, edited or removed by id answers `404` (R9) |
| Add entry's tables, an item's tables | It is not offered; recording into it answers `400` `unknownTable` (R10) |
| The summary, an account's balance, what waits, an item's or a contract's report and their files | Only the entries of the tables one sees count, so the figures add up (R6, D6) |
| The periodic report, its files, the contracts' statement and the VAT statement | One document for everyone: `403` for anyone unticked from any table (R7, R12) |
| An entry sent for approval | Nobody is told of an entry whose table they do not see (R11) |
| An entry's invoice, a contract's document | Downloaded by id, it answers `404` (R9, findings row 496) |

| Route | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/tables` | `ReadProject` | `200` the tables as «الجداول» ticks them, by category and item in the order of the report, finished contracts included: those the caller sees, and to whoever holds `TickTables` every one, so they can tick one they were unticked from back (G2, redix-api #208 R3); a built-in item named in the caller's language (findings row 662) |
| `POST /projects/{projectId}/users/{userId}/tables` `{ seen, tableIds }` | `TickTables` | `200` ticks the tables for the person again when `seen`, or unticks them, all of an item's in one request (findings row 280); `404` for a table neither a group nor a contract of the project, or someone not in it, and nothing changes |

`POST /projects/{projectId}/users` takes `unseenTableIds`, the tables the new person starts unticked from, `400` `unknownTable` for one not the project's; the users list and `GET /projects` give each person's `unseenTables`. Every tick is a line of «سجل المشروع», «رؤية الجدول» taken or given (R13). An archive carries the ticks, and a retrieve puts them back with the tables they name (UC-073).

| Rule | Proven by |
| --- | --- |
| #106 R5, R6, R9: an unticked table's entries are neither listed nor found, and nothing changes before anything is unticked | `ChooseTheTablesAPersonSeesTest.anUntickedTablesEntriesAreNeitherListedNorFound` |
| #106 R6, D6: the summary, the balances and the item report count only the tables one sees | `ChooseTheTablesAPersonSeesTest.theSummaryTheBalancesAndTheItemReportCountOnlyTheTablesOneSees` |
| #106 R6, redix-api #232 R11: the account history leaves out an entry of a table the person was unticked from | `ChooseTheTablesAPersonSeesTest.theAccountHistoryLeavesOutAnEntryOfATableThePersonWasUntickedFrom` |
| #106 R6, redix-api #232 R11: the approval history leaves out an entry of a table the person was unticked from | `ChooseTheTablesAPersonSeesTest.theApprovalHistoryLeavesOutAnEntryOfATableThePersonWasUntickedFrom` |
| #106 R6, redix-api #232 R11: the entries count leaves out the entries of a table the person was unticked from | `ChooseTheTablesAPersonSeesTest.theEntriesCountLeavesOutTheEntriesOfATableThePersonWasUntickedFrom` |
| #106 R12: the VAT statement is for whoever sees every table | `ChooseTheTablesAPersonSeesTest.theVatStatementIsForWhoeverSeesEveryTable` |
| Findings row 498 (the owner, 10 Dec 2026): the periodic report is read, issued and downloaded by whoever holds SeeReports, GenerateReports and DownloadReports, each its own, whichever tables they see | `ChooseTheTablesAPersonSeesTest.thePeriodicReportIsReadIssuedAndDownloadedByWhoeverHoldsEachPermissionWhateverTablesTheySee` |
| #106 R6, R8, R10, D1: a table is offered until unticked, recording into it is then refused, and ticking it brings it back | `ChooseTheTablesAPersonSeesTest.aTableIsOfferedUntilUntickedAndATickBringsItBack` |
| #106 R11: only those who see an entry's table are told of it | `ChooseTheTablesAPersonSeesTest.onlyThoseWhoSeeAnEntrysTableAreToldOfIt` |
| #106 R9, findings row 496: an unticked table's files, an entry's invoice or a contract's document, are not found | `ChooseTheTablesAPersonSeesTest.anUntickedTablesFilesAreNotFound` |
| #106 R3, R13: a new person starts unticked from what the form left unticked, and every tick is a History line | `ChooseTheTablesAPersonSeesTest.aNewPersonStartsUntickedFromWhatTheFormLeftUnticked` |
| #106 R4, D9, G2: the tables list holds every table for a manager and the seen ones for anyone else | `ChooseTheTablesAPersonSeesTest.theTablesListHoldsEveryTableForAManagerAndTheSeenOnesForAnyoneElse` |
| #106: every route the sight reaches answers a failing database | `entries. |

## On the web: My permissions and Permission requests (redix-api #173)

The web's My permissions is the app's screen in the shell, its item in the side menu for everyone in the project: the hint; the latest request, from `users.MyRequestOf`, the function `GET …/permission-requests/mine` answers, saying where it stands, a rejection's reason in it, and while it waits what it asks, why and when, with Withdraw, through `users.Withdraw`; the permissions held, read only, drawn by the same owner as New user's and a person's Permissions, the search keeping those whose name or hint holds it, as the app's does; and the tables they see, saying when some are not theirs. Ask for permissions, a finished project's too (findings row 289), ticks every project permission as held, Read project fixed and one of the capital pair at most, and keeps Send gray until a tick changes; Send asks the reason in the details panel, what the ticks give and take named below it, and keeps the request through `users.Ask`; sent, My permissions comes to the front saying so and Ask closes, as the app's screen pops. Permission requests, for whoever holds seePermissionRequests, lists every request waiting from `users.WaitingRequestsOf`, who asked and what, why and when, with Approve, through `users.Approve`, and Reject, asking the reason in the details panel, through `users.Reject`; each decision is said by name. These are the rules the app's routes call, run through the shared changes.Writer, which a finished project takes as the API's routes do. Its pages are in `go-backend/web` (`requests.go`, `requests.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/myPermissions?text=` | My permissions, searched | `200` the tab's content |
| `POST /permission-request/withdraw` | Withdraw | `200` My permissions saying it was withdrawn, or why not |
| `GET /tab/permissionRequest` | Ask for permissions | `200` the form |
| `GET /details/permission-request?permission=` | Send's dialog: the reason, what the ticks ask | `200` the panel |
| `POST /permission-request` | Sends the request: each `permission` ticked and the `reason` | `200` My permissions in front saying it was sent (`HX-Retarget` the content area); or the dialog saying why not |
| `GET /tab/requests` | Permission requests | `200` the tab's content, or alone why it is refused without `SeePermissionRequests`, its menu item drawn gray with that reason (redix-api #208 R1) |
| `GET /details/permission-request/{id}/reject` | Reject's sheet | `200` the panel; `404` without `RejectPermissionRequests`, or for no request waiting with that id |
| `POST /permission-request/{id}/approve`, `…/reject` | Approves, or rejects with `reason` | `200` Permission requests saying so, or why not; a rejection refused keeps its sheet; `403` without the action's own permission, `ApprovePermissionRequests` or `RejectPermissionRequests`; `404` for an action there is none of, or no request waiting |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| My permissions shows what the caller holds, read only, searched by name and hint, and says when some tables are not theirs | `web/users.myPermissionsShown`, `web/users.permissionTickList`, `web/users.tableTicks` | `redixweb.PermissionRequestsTest.askForPermissionsSendsARequestMyPermissionsSaysItWaitsAndWithdrawTakesItBack`, `redixweb.PermissionRequestsTest.aRequestStartsFromWhatThePersonHoldsSoItAsksOnlyForWhatTheyLack` |
| Ask for permissions asks what changes, with a reason; sent, My permissions says so and shows it waiting; Withdraw takes it back; a finished project takes it too (R1, R8, R10, findings row 289) | `users.Ask`, `users.Withdraw`, `web/users.site.askingChange` | `redixweb.PermissionRequestsTest.askForPermissionsSendsARequestMyPermissionsSaysItWaitsAndWithdrawTakesItBack` |
| Permission requests lists each waiting request; Reject asks a reason; Approve gives what was asked; each decision said by name (R3, R4, R8) | `users.WaitingRequestsOf`, `users.Approve`, `users.Reject` | `redixweb.PermissionRequestsTest.aRequestRejectedWithItsReasonIsSaidRejectedOneApprovedChangesThePermissions` |
| Scrolling to the end adds the page after the last request shown, with no Show more button (redix-api #235 R5) | `web/users.site.requestsNext`, `web/shell.NextPageMark` | `redixweb.PermissionRequestsTest.scrollingToTheEndOfPermissionRequestsAddsTheRequestsAfterTheLastOneShownAndTheMarkGoesOnceNoneIsLeft` |
| Permission requests is for whoever holds seePermissionRequests; a finished project's are decided too (findings row 289); a failing database answers 500 | `web/users.site.decideRequest`, `web/shell.tabNeeds` | `redixweb.PermissionRequestsTest.decidingARequestWithoutItsPermissionOneThatIsNotWaitingAnUnknownDecisionAndWithdrawingOutsideAProjectAreRefusedByTheirAddresses` |

## Left to later use cases

The OWASP MASVS review in AC-N08 comes before release.
