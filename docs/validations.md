[Documentation](README.md) › Validations

# Every validation

**What it is for:** every check REDIX makes, as the owner reviewed them (redix-api #107 "Review every validation: decide which checks stay",
closed on 1 Dec 2026 with the decisions below; the owner, 24 Nov 2026: "document all validation to see it later manually and decide about it"). One row per refusal the API answers, screen by screen:
what it refuses, the words a person reads, where the API makes it today, and where the app and the web check it before anything is sent.

**How to read it:** every check stays until the owner says otherwise; a check he drops goes from the API, the app and the web together, with its
words and tests. His rule of 23 Nov: every input check in the app and the web for a fast answer, and in the API as the second layer. In the App
and Web columns:

- **picker**: the screen offers only valid choices;
- **partial**: it checks part of what the API refuses;
- **no**: nothing is checked before sending;
- **-**: the check is about state or permission, which only the server knows.

Generated 24 Nov 2026 from the code (api 9890c0a, app 86d6fc7); the API column read again on 1 Dec 2026 (api c7d30d4), and those of #193 on 3 and 4 Dec; every line it cites read again on 5 Dec 2026 (api d59a785, app 85689c2, findings row 448); since 25 Dec 2026 the API column names the function that refuses, and the App and Web columns their file, never a line, which went stale as the code moved (findings row 633). The words are the Arabic the app and the web show.

## Decided

| Decision | Date | What it changed |
| --- | --- | --- |
| D1: `vatNumberTaken`, `documentAlreadyKept`, `accountMissing` dropped | 24 Nov 2026 | Two suppliers may share a VAT number; one file may be kept as two documents; a count of the actual balances may leave accounts out, and one with no account is refused `nothingCounted` |
| D2: every other check kept, and this page written | 24 Nov 2026 | - |
| D3: the web's `askedChanged` script kept | 24 Nov 2026 | The API's `nothingAsked` is the second layer |
| D5: no check on a project's start date | 24 Nov 2026 | Any start date is taken |
| R3: a transfer's date checked in the API | 24 Nov 2026 | `invalidDate`, the app alone checked it before |
| R4: one word for one check | 27 Nov 2026 | A rejection's reason answers `reasonRequired` when empty and `invalidReason` when too long, on an entry and a registered project as on a permission request; a form with no file answers `fileRequired` in place of a bare 400 |
| D6: a figure that is no number answers its field's word | 27 Nov 2026 | An entry's amount, a transfer's, a count's balance `invalidAmount`; a contract's value, unit price and quantity their own: each request field carries a `refuse` tag, which `web.Read` answers when the field cannot be read |
| D7: the hint of a method that pays from no account says `accountNotOffered` | 27 Nov 2026 | One check, one word, as #150 stores every failure by its code; `expenses.noAccountForMethod` goes (the release 1 baseline (00074)) |
| R6: the web reads Arabic digits | 27 Nov 2026 | `westernDigits` in `web/shell/fields.go`, as the app reads them; the API keeps Western digits only |
| D8: a list's filter written wrong is refused | 31 Dec 2026 | Entries' list and its count answer `badRequest` (400) for a `from` or a `to` not written as 2026-01-31, or a `number` that is no whole number, instead of every entry; an empty one still narrows nothing (the owner, findings row 748) |


## Every screen

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `projectFinished` (409) | any change to a finished project | one sentence on every screen, whatever refused: «هذا المشروع منتهٍ، فلا يمكن تغييره.» (`projects.projectFinished`, findings row 529) | `access.Gate.Changes`, `projects.Status.IsApproved`, `entries.changeRefusal` | - | - | AC-04.1 |
| `badRequest` (400) | no body, bad JSON, a missing required field, a value of the wrong type in a field with no word of its own, an unreadable query; since #107 D6 a figure that is no number answers its field's word (`invalidAmount`, `invalidValue`, `invalidUnitPrice`, `invalidQuantity`, through the field's `refuse` tag that `web.Read` reads) and a missing file `fileRequired` | - | `platform/problem/problem.go` | - | - | - |
| `unsupportedMediaType` (415) | a body not sent as JSON | - | `platform/problem/problem.go` | - | - | - |
| `signInRequired` (401) | no token, a bad or expired one, or a closed device | - | `platform/problem/problem.go` | - | - | - |
| `forbidden` (403) | a permission missing; narrowed sight on a whole-project document; a delete without DeleteEntries or RemoveApprovedEntries | - | `platform/problem/problem.go` | - | - | FR-03, #106 R7, #119 |
| `notFound` (404) | a path value that is not a guid or a number; a row the project does not hold | - | `platform/problem/problem.go` | - | - | BR-33 |
| `unexpected` (500) | any failure (never a refusal) | - | `platform/problem/problem.go` | - | - | - |
| `failed` (405) | a method the path does not take | - | `problem.codeOf` | - | - | #150 R7 |

## Add entry (entries, approvals, attachments)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidEntryId` (400) | an empty entry id | «تعذّر حفظ المصروف.» (`expenses.invalidEntryId`) | `entries.recordOnce` | - | - | AC-16.3, UC-029 |
| `entryExists` (409) | an id another person already used | «هذا المصروف محفوظ مسبقاً.» (`expenses.entryExists`) | `entries.recordOnce` | - | - | AC-16.3, UC-029 |
| `unknownTable` (400) | a table not offered to the caller | «اختر جدولاً متاحاً لك.» (`expenses.unknownTable`)<br>«جدول ليس من جداول المشروع» (`users.unknownTable`) | `entries.changeRefusal`, `entries.tableAmong` | picker entries/table_sheet.dart | picker add_entry.templ | #110, BR-30, #109 |
| `unknownPaymentMethod` (400) | a method that is not one of the project's active ones | «اختر طريقة الدفع.» (`expenses.unknownPaymentMethod`) | `entries.refusalOfMethod` | picker expenses/payment_method_field.dart | picker add_entry.templ | - |
| `accountNotOffered` (400) | an account inactive or not the caller's (revenue may use any active account) | «اختر حساباً يحق لك الدفع منه.» (`expenses.accountNotOffered`) | `entries.refusalOfAccount` | picker expenses/payment_choice.dart; the hint beside a gray Send when a method pays from no account the person may use says this word (#107 D7) | picker add_entry.go, only while the person may use some account, as the app's `_noAccountForMethod` (redix-api #225 row 591); the same hint (#107 D7) | - |
| `accountNotForMethod` (400) | an account the method does not pay from | «طريقة الدفع هذه لا تدفع من هذا الحساب» (`expenses.accountNotForMethod`) | `entries.refusalOfAccount` | add_entry_screen.dart | add_entry.go | - |
| `unknownAttachment` (400) | a file that is not the project's | «هذا المستند ليس في هذا المشروع.» (`contracts.unknownAttachment`)<br>«هذا الملف ليس في هذا المشروع.» (`expenses.unknownAttachment`)<br>«لم يُعثر على الملف. شاركه مجدداً.» (`share.unknownAttachment`) | `entries.attachFile`, `entries.refusalOfFacts` | - | - | UC-039 |
| `invalidDescription` (400) | a description over 2,000 characters | «الوصف طويل جداً.» (`expenses.invalidDescription`)<br>«اكتب 2000 حرف على الأكثر.» (`projects.invalidDescription`) | `entries.refusalOfTyped`, `entries.Describe` | entries/add_entry_screen.dart (`entryDescriptionMaxLength` from `GET /config`), projects/new_project_screen.dart | add_entry.templ (`maxlength`), register.templ | AC-50.2, BR-11 |
| `invalidAmount` (400) | an amount not above zero, or of more than 2 decimals | «أدخل مبلغاً أكبر من صفر بخانتين عشريتين كحد أقصى.» (`expenses.invalidAmount`)<br>«اكتب كل رصيد رقماً بخانتين عشريتين كحد أقصى.» (`reconciliations.invalidAmount`)<br>«اكتب مبلغا أكبر من صفر.» (`transfers.invalidAmount`) | `entries.refusalOfTyped` | entries/add_entry_screen.dart, `_whatIsWrong`: no number or more than two decimals (`isMoney`), not above zero | add_entry.templ (`web/shell.MoneyField`: at most two decimals, no minus); zero, the API's alone | - |
| `invalidDate` (400) | a date before the project's start or after today in its time zone | «يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.» (`expenses.invalidDate`)<br>«يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.» (`transfers.invalidDate`) | `entries.refusal` | expenses/entry_date.dart | add_entry.templ (`min`, `max`) | BR-12, redix-app #107 |
| `unknownSupplier` (400) | a supplier inactive, or waiting and someone else's | «اختر مورداً من القائمة.» (`expenses.unknownSupplier`) | `entries.refusalOfSupplier` | picker | picker | BR-19, #129 |
| `unknownColumn` (400) | a value for a column the table does not ask | «لم يعد هذا البند يطلب هذا الحقل. افتح المصروف من جديد.» (`expenses.unknownColumn`) | `entries.refusalOfFacts`, `entries.refusalOfColumns` | - | - | FR-41, #129 R5 |
| `invalidColumnValue` (400) | a value its column's type refuses | «هذه القيمة لا تناسب هذا الحقل.» (`expenses.invalidColumnValue`) | `entries.refusalOfColumns` | entries/add_entry_screen.dart, `ColumnHolds.accepts` (a number below zero or with more than two decimals, a text past `columnValueMaxLength`), its field marked | add_entry.templ (`web/shell.MoneyField(false)` on a number or an amount, `maxlength` from `structure.ValueMaxLength` on a text) | FR-41, #129 R5 |
| `requiredColumnMissing` (400) | an empty required column | «عبّئ الحقل الإلزامي.» (`expenses.requiredColumnMissing`) | `entries.refusalOfColumns` | entries/add_entry_screen.dart (sent, not a draft) | add_entry.templ (`required` on every required column: a value, the file, the movement type, the description, the payment method, the supplier; a draft is saved without it, `formnovalidate`; redix-api #225 row 593) | FR-41 |
| `invoiceAlreadyAttached` (409) | a file already on another entry | «هذا الملف مرفق بمصروف آخر.» (`expenses.invoiceAlreadyAttached`)<br>«هذا الملف مرفق بمصروف آخر.» (`share.invoiceAlreadyAttached`) | `entries.attachFile`, `entries.refusal` | - | - | BR-22 |
| `entryApproved` (409) | changing an approved entry | «اعتمد المالي هذا القيد قبل وصول تعديلك، فلم يُطبَّق تعديلك.» (`entries.entryApproved`)<br>«اعتمد المالي هذا القيد قبل وصول تعديلك، فلم يُطبَّق تعديلك.» (`expenses.entryApproved`)<br>«اعتماد: {0}» (`history.entryApproved`) | `entries.refusalOfChange` | - | - | BR-11 |
| `notYourEntry` (403) | an entry the caller may not handle | «لا يرسل هذا القيد إلا من أدخله أو المالي.» (`entries.notYourEntry`)<br>«أدخل غيرك هذا القيد.» (`expenses.notYourEntry`)<br>«هذا المصروف لغيرك.» (`share.notYourEntry`) | `entries.attachFile`, `entries.refusalOfChange`, `entries.Submit`, `entries.describeRefusal` | - | - | BR-42 |
| `entryWaitingForDecision` (409) | an entry waiting for approval, unless the caller holds ManageAnyEntry | «ينتظر هذا القيد قرار المالي، فلا يتغيّر الآن.» (`entries.entryWaitingForDecision`)<br>«ينتظر هذا القيد قرار المالي، فلا يتغيّر الآن.» (`expenses.entryWaitingForDecision`) | `entries.refusalOfChange` | - | - | - |
| `entryChangedSince` (409) | a change made before the entry's last change, which the entry does not already hold and where the entry stands does not refuse (`entryApproved`, `entryWaitingForDecision`) | «غيّر شخص آخر هذا القيد بعد أن فتحته، فلم يُطبَّق تعديلك. افتحه من جديد لترى ما تغيّر.» (`expenses.entryChangedSince`) | `entries.Change`, `entries.heldAlready` | - | - | UC-033, the owner 28 Dec 2026 |
| `appTooOld` (409) | a change that carries no last change, sent by an app older than it | «هذا الإصدار من التطبيق لم يعد يعدّل القيود. حدّث التطبيق، أو أعد تحميل الصفحة على الويب، ثم عدّل القيد من جديد.» (`expenses.appTooOld`) | `entries.Change` | - | - | UC-033, the owner 28 Dec 2026 |
| `entryNotSubmittable` (409) | an entry already sent | «هذا القيد مُرسل مسبقاً.» (`entries.entryNotSubmittable`) | `entries.Submit` | - | - | UC-028 |
| `entryIncomplete` (400 (+`missing`)) | required columns left empty | «أكمل ما ينقص هذا القيد قبل الإرسال.» (`entries.entryIncomplete`) | `entries.Submit` | no | no | FR-41, UC-028 |
| `reasonRequired` (400) | no reason (one over 500 characters is `invalidReason` since #107 R4, 27 Nov) | «اذكر سبب الرفض.» (`approvals.reasonRequired`)<br>«اذكر السبب.» (`entries.reasonRequired`)<br>«اذكر السبب.» (`expenses.reasonRequired`) | `entries.Reject` | approvals/approvals.dart, `Approvals.reject` (`approvalReasonMaxLength` from `GET /config`) | entries.templ (`maxlength` from `naming.ReasonMaxLength`; no `required`, a quick reason standing for the typed one) | AC-19.1 |
| `invalidReason` (400) | an entry rejected with a reason over 500 characters (#107 R4, 27 Nov), where `reasonRequired` answered before | «السبب أطول من 500 حرف» (`approvals.invalidReason`) | `entries.Reject` | approvals/approvals.dart, `refusalOfReason` (`approvalReasonMaxLength`) | entries.templ (`maxlength` from `naming.ReasonMaxLength`) | AC-19.1 |
| `entryNotPending` (409; 200 in `failed`) | an entry nobody waits on | «قرر أحدهم هذا القيد من قبل.» (`approvals.entryNotPending`) | `entries.ApproveEach`, `entries.Reject` | - | - | AC-19.1, FR-19, AC-19.2 |
| `unknownEntry` (200 in `failed`) | an id not the project's, or not seen | «هذا القيد لم يعد هنا.» (`approvals.unknownEntry`) | `entries.ApproveEach`, `entries.startOf` | - | - | FR-19, AC-19.2 |
| `invalidFileType` (400) | a file neither a picture nor a PDF | «يمكن حفظ صورة أو ملف PDF فقط.» (`attachments.invalidFileType`) | `attachments.Keep` | partial | partial (`accept`) | NFR-06 |
| `imageTooLarge` (400) | a picture of 1 MB or more | «يجب أن تكون الصورة أقل من 1 ميجابايت.» (`attachments.imageTooLarge`) | `attachments.Keep` | attachments/picture_compression.dart | no | NFR-06 |
| `badRequest` (400) | a list's filter written wrong: a `from` or a `to` not written as 2026-01-31, a `number` that is no whole number (D8) | - | `entries.searchOf` | picker: entries/searched_entries.dart sends the chosen days and a whole number | picker: entries.templ, `type="date"` and `type="number"` | the owner, 31 Dec 2026, findings row 748 |

## Accounts (accounts, transfers, checks, history)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidDate` (400) | a transfer dated before the project's start or after its today (BR-12, #107 R3, 24 Nov) | «يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.» (`expenses.invalidDate`)<br>«يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.» (`transfers.invalidDate`) | `accounts.Transfer` | expenses/entry_date.dart | accounts.templ (`min`, `max`) | - |
| `nothingCounted` (400) | a count with no account typed (#107 D1, 24 Nov) | «اكتب رصيد حساب واحد على الأقل.» (`reconciliations.nothingCounted`) | `accounts.Enter` | - | - | - |
| `invalidName` (400) | an empty name or one over 100 characters | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `accounts.refusalOf` | accounts/account_dialog.dart (`nameMaxLength` from `GET /config`) | accounts.templ (`required`, `maxlength` from `naming.MaxLength`) | UC-015 |
| `custodianRequired` (400) | a cash custody with no custodian | «العهدة النقدية تحتاج إلى صاحب عهدة.» (`accounts.custodianRequired`) | `accounts.refusalOf` | accounts/account_dialog.dart | no (HTML cannot ask the custodian of one type only; the API answers) | UC-015 |
| `unknownCustodian` (400) | a custodian not in the project | «هذا الشخص ليس في هذا المشروع.» (`accounts.unknownCustodian`) | `accounts.refusalOf` | picker / transfer_dialog.dart | picker / accounts.templ | UC-015 |
| `accountInUse` (409) | an account an entry, a check or a transfer names | «مستخدم في قيود أو مطابقات أو تحويلات، فيمكن تعطيله فقط.» (`accounts.accountInUse`) | `accounts.Delete` | - | - | BR-15 |
| `unknownAccount` (400) | an account not the project's | «هذا الحساب ليس في هذا المشروع.» (`history.unknownAccount`)<br>«هذا الحساب ليس من حسابات المشروع» (`paymentMethods.unknownAccount`)<br>«لم يعد أحد الحسابات في المشروع.» (`reconciliations.unknownAccount`) | `accounts.Enter`, `accounts.Transfer` | picker / transfer_dialog.dart | picker / accounts.templ | FR-23, FR-24, redix-app #89 |
| `sameAccount` (400) | from and to one account | «اختر حسابا آخر للتحويل إليه.» (`transfers.sameAccount`) | `accounts.Transfer` | picker / transfer_dialog.dart | picker / accounts.templ | FR-23 |
| `accountDisabled` (400) | either account disabled | «تعطيل {0}» (`history.accountDisabled`)<br>«الحساب المعطل لا يقبل التحويل.» (`transfers.accountDisabled`) | `accounts.Transfer` | picker / transfer_dialog.dart | picker / accounts.templ | FR-23 |
| `invalidAmount` (400) | zero or less, or more than 2 decimals | «أدخل مبلغاً أكبر من صفر بخانتين عشريتين كحد أقصى.» (`expenses.invalidAmount`)<br>«اكتب كل رصيد رقماً بخانتين عشريتين كحد أقصى.» (`reconciliations.invalidAmount`)<br>«اكتب مبلغا أكبر من صفر.» (`transfers.invalidAmount`) | `accounts.Enter`, `accounts.Transfer` | accounts/transfer_dialog.dart (not above zero, more than two decimals), reconcile_screen.dart (more than two decimals) | accounts.templ (`web/shell.MoneyField`, signed on a count's balance); a transfer of zero, the API's alone | FR-23, FR-24 |
| `invalidNotes` (400) | notes over 1,000 characters | «الملاحظات 1000 حرف على الأكثر.» (`contracts.invalidNotes`)<br>«الملاحظات 1000 حرف على الأكثر.» (`transfers.invalidNotes`) | `accounts.Transfer` | accounts/transfer_dialog.dart (`transferNotesMaxLength` from `GET /config`) | accounts.templ (`maxlength` from `accounts.NotesMaxLength`) | FR-23 |
| `insufficientBalance` (400) | more than the source account holds | «المبلغ أكبر من رصيد الحساب الآن.» (`transfers.insufficientBalance`) | `accounts.Transfer` | no (the balance shown) | no (a hint) | FR-23 |

## Users (people, membership, permission requests)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `otherProject` (403) | a person outside the caller's managed projects, or an admin | «يعمل هذا الشخص في مشروع آخر أيضاً، لذا لا يمكن تغيير ذلك من هنا.» (`users.otherProject`) | `users.EditDetails` | - | - | - |
| `invalidName` (400) | a person's name over 100 characters | «اكتب اسماً من 100 حرف على الأكثر.» (`users.invalidName`) | `users.refusalOfDetails` | users/person_rules.dart, through `Users` and Settings | users.templ, my_email.templ (`maxlength` from `users.NameMaxLength`) | UC-007, #190 D12 |
| `invalidMobile` (400) | anything but digits after one optional "+", at most 20 | «اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`suppliers.invalidMobile`)<br>«اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`users.invalidMobile`) | `users.refusalOfDetails` | users/person_rules.dart, through `Users` | users.templ, :164 (`maxlength` from `users.MobileMaxLength`, `pattern`) | - |
| `mobileTaken` (409) | a mobile another account holds | «رقم الجوال لشخص آخر.» (`users.mobileTaken`) | `users.refusalOfDetails` | no | no | #190 R17 |
| `emailInvalid` (400) | not an email (an empty one too) | «البريد غير صحيح.» (`users.emailInvalid`); an empty one on New user «أدخل بريد الشخص.» (`users.emailRequired`) | `users.RefusalOfEmail` | users/person_rules.dart, through `Users` | users.templ (`type=email`, `required`, `maxlength` from `users.EmailMaxLength`) | #127 |
| `alreadyInProject` (409) | adding someone already in the project, or their asking to join it, active there or not (UC-075 R11) | «هذا الشخص في المشروع.» (`users.alreadyInProject`)<br>«أنت في هذا المشروع.» (`joinProject.alreadyInProject`) | `users.outside` | no | no | #190 D11 |
| `adminNotAdded` (409) | adding the admin to a project | «لا يُضاف مسؤول النظام إلى مشروع.» (`users.adminNotAdded`) | `users.AskToJoin`, `users.holderOf` | no | no | #190 G1, BR-29 |
| `emailTaken` (409) | an email another account holds | «هذا البريد لحساب آخر.» (`users.emailTaken`) | `users.RefusalOfEmail` | no | no | #127 |
| `invalidRoleName` (400) | a role name over 50 characters | «المسمى الوظيفي 50 حرفاً على الأكثر.» (`users.invalidRoleName`) | `users.roleNameOf` | users/person_rules.dart, through `Users` | users.templ, :160 (`maxlength` from `users.RoleNameMaxLength`) | the owner, 9 Nov 2026 |
| `invalidPermission` (400) | a server-wide permission (ApproveProjects, ChangeVatRate), a retired capital permission, an unknown name, or ReadProject in a request | «هذه الصلاحية لا تُطلب» (`permissionRequests.invalidPermission`)<br>«لا تُمنح هذه الصلاحية داخل مشروع.» (`users.invalidPermission`) | `users.Give`, `users.Take`, `users.Ticks.checked`, `users.permissionsNamed` | new_user_screen.dart; permission_request_screen.dart | requests.go | FR-02, #112 R10 |
| `unknownTable` (400) | an unseen table not the project's | «اختر جدولاً متاحاً لك.» (`expenses.unknownTable`)<br>«جدول ليس من جداول المشروع» (`users.unknownTable`) | `users.Ticks.checked` | picker entries/table_sheet.dart | picker add_entry.templ | #106 |
| `lastManager` (409) | removing the last active holder of GrantPermissions (redix-api #208 D7) | «لا يُزال آخر من يدير المستخدمين في المشروع» (`permissionRequests.lastManager`)<br>«يحتاج المشروع إلى شخص واحد على الأقل يدير مستخدميه.» (`users.lastManager`) | `users.take`, `users.Disable` | - | - | BR-29, #126, #112 R4 |
| `nothingAsked` (400) | a request that gives and takes nothing | «لم تطلب تغيير شيء» (`permissionRequests.nothingAsked`) | `users.Ask` | new_user_screen.dart; permission_request_screen.dart | requests.go | #112 R10 |
| `alreadyHeld` (400) | asking for a permission already held | «تطلب صلاحية تملكها» (`permissionRequests.alreadyHeld`) | `users.Ask` | new_user_screen.dart; permission_request_screen.dart | requests.go | #112 R10 |
| `notHeld` (400) | asking to give up a permission not held | «تطلب إزالة صلاحية لا تملكها» (`permissionRequests.notHeld`) | `users.Ask` | new_user_screen.dart; permission_request_screen.dart | requests.go | #112 R10 |
| `reasonRequired` (400) | no reason | «اذكر سبب الرفض.» (`approvals.reasonRequired`)<br>«اذكر السبب.» (`entries.reasonRequired`)<br>«اذكر السبب.» (`expenses.reasonRequired`) | `users.RejectJoin`, `users.Ask`, `users.Reject` | users/permission_requests.dart, `_refusalOfReason` | requests.templ, :125 (`required`) | #112 R8 |
| `invalidReason` (400) | a reason over 500 characters | «السبب أطول من 500 حرف» (`permissionRequests.invalidReason`)<br>«اكتب السبب، في 500 حرف على الأكثر.» (`registered.invalidReason`) | `users.RejectJoin`, `users.Ask`, `users.Reject` | users/permission_requests.dart, `_refusalOfReason` | requests.templ, :125 (`maxlength` from `naming.ReasonMaxLength`) | #112 R8 |
| `unknownKind` (400) | an email choice for a kind of notification that is not one | «نوع الإشعار غير صحيح.» (`emails.unknownKind`) | `users.SetEmailChoices` | settings/emails_dialog.dart (a switch only for each kind the API lists) | emails.templ (a tick only for each kind) | #124, UC-077 R2 |
| `invalidPushService` (400) | a phone's push token from a service that is neither firebase nor huawei | none: the app sends only the service it was handed a token by, and a refusal is written in its log | `push.KeepToken` | push/pushes.dart | - (the web is not pushed) | #53, UC-036 |
| `invalidPushToken` (400) | a push token that is empty or over 4,096 characters | none, as above | `push.KeepToken` | push/pushes.dart | - | #53, UC-036 |

## Join a project

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidProjectId` (400) | a project id that is no UUID | «اكتب رقم المشروع كما نُسخ، مثل 01a2530c-41f9-7074-833e-85c8440c3e9e.» (`joinProject.invalidProjectId`) | `users.AskToJoin` | projects/join_requests.dart (`isProjectId`) | joins.templ (the field's pattern) | UC-075 R16 |
| `noSuchProject` (404) | a UUID naming no project, one waiting for the admin or a rejected one, alike, so a UUID tells nothing of what is behind it | «لا يوجد مشروع بهذا الرقم.» (`joinProject.noSuchProject`) | `users.AskToJoin` | - | - | UC-075 R10 |
| `adminNotAdded` (403) | the admin, who holds no project | «لا ينضم مسؤول النظام إلى مشروع.» (`joinProject.adminNotAdded`) | `users.AskToJoin` | - | - | BR-29 |

## Sign-in, its codes and the email

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidLogin` (400) | neither an email nor a mobile typed to sign in with | «أدخل بريدًا إلكترونيًا أو رقم جوال.» (`signIn.invalidLogin`) | `auth.Codes.Ask` | auth/sign_in.dart, `SignIn.askForCode` | shell.templ, `signInForm` (`required`, `maxlength` from `users.EmailMaxLength`) | #190 R16 |
| `googleFailed` (401) | Google's page left unfinished, or the app's hand-off code wrong, spent, late or another app's | «تعذّر الدخول بحساب Google. حاول مرة أخرى.» (`signIn.googleFailed`) | `auth.Sessions.FinishHandOff` | - | - | #188 R8, #190 R20 |
| `sessionExpired` (401) | an unknown, revoked or expired refresh token | «انتهت الجلسة. سجّل الدخول مرة أخرى.» (`signIn.sessionExpired`) | `auth.Sessions.Renew` | - | - | #126 R6, NFR-09 |
| `codeWrong` (400) | a wrong, used, expired or worn-out code | «الرمز غير صحيح أو انتهت صلاحيته.» (`signIn.codeWrong`) | `auth.Codes.check`, `auth.spend`, `auth.holderOf` | auth/email_code.dart, `refusalOfCode` (not `codeDigits` digits once in Western digits), before `SignIn.signIn` and `MySettings.confirmEmail` | shell.templ, `codeForm`, and my_email.templ (`required`, `web/shell.CodeField`: `maxlength` and `pattern` from `auth.CodeDigits`); a code typed in Arabic digits is read as Western ones, `westernDigits` (#107 R6) | #190 R6, AC-56.1 |
| `emailInvalid` (400) | a new email that cannot be an address, on My email | as in Users (`users.emailInvalid`) | `users.RefusalOfEmail` | settings/my_settings.dart, `MySettings.askEmailCode`, through `refusalOfEmail` | my_email.templ (`type=email`, `required`, `maxlength` from `users.EmailMaxLength`) | #127, UC-010 |

## Projects and registration

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | the naming rule (a project or a unit) | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `projects.RenameProject`, `projects.newProject`, `projects.AddUnit`, `projects.RenameUnit` | naming.dart, `isNamed`, through `Projects` and projects/project_rules.dart | register.templ, project_info.templ (`required`, `maxlength` from `naming.MaxLength`, units too) | UC-004, UC-066, UC-006 |
| `invalidDescription` (400) | over 2,000 characters | «الوصف طويل جداً.» (`expenses.invalidDescription`)<br>«اكتب 2000 حرف على الأكثر.» (`projects.invalidDescription`) | `projects.DescribeProject`, `projects.newProject` | the fields' `maxLength` from `projectDescriptionMaxLength`; projects/project_rules.dart and `Projects.describe` | register.templ, project_info.templ (`maxlength` from `projects.DescriptionMaxLength`) | UC-004, UC-006 |
| `unitNameTaken` (400 at create, 409 on P/units) | two units with one name | «توجد وحدة بهذا الاسم في هذا المشروع.» (`projects.unitNameTaken`) | `projects.newProject`, `projects.AddUnit`, `projects.RenameUnit` | projects/project_rules.dart, at create and registration (two typed units of one name); a unit another holds, the API's alone | no (HTML cannot compare two items of a list; the API answers in the same request) | UC-006 |
| `notPending` (409) | a project already decided | «سبق البت في هذا المشروع.» (`registered.notPending`) | `projects.waitingIn` | - | - | BR-34, FR-05, UC-017, AC-52.2 |
| `invalidReason` (400) | a reason over 500 characters (an empty one is `reasonRequired` since #107 R4, 27 Nov) | «السبب أطول من 500 حرف» (`permissionRequests.invalidReason`)<br>«اكتب السبب، في 500 حرف على الأكثر.» (`registered.invalidReason`) | `projects.RejectProject` | projects/registered_projects.dart, `RegisteredProjects.reject` (`projectReasonMaxLength`) | registered.templ (`required`, `maxlength` from `naming.ReasonMaxLength`) | AC-52.2 |
| `reasonRequired` (400) | a registered project rejected with no reason (#107 R4, 27 Nov), where `invalidReason` answered before | «اذكر سبب الرفض.» (`registered.reasonRequired`) | `projects.RejectProject` | projects/registered_projects.dart, `refusalOfReason` | registered.templ (`required`) | AC-52.2 |
| `invalidLocation` (400) | a project's location that is not an https link with no space, or is over 2,000 characters (redix-api #194) | «رابط الموقع يبدأ بـ https:// ولا يتجاوز 2000 حرف.» (`projects.invalidLocation`) | `projects.LocateProject` | projects/projects.dart `locate`, before sending | the field's `type="url"`, `pattern` (`projects.LinkPattern`) and `maxlength` | redix-api #194 R9 |
| `unknownTimeZone` (400) | a time zone not on the list | «هذه المنطقة الزمنية غير متاحة» (`projects.unknownTimeZone`) | `projects.SetTimeZone` | picker | picker | redix-app #107 D1, D3 |
| `projectFinished` (409) | a finished project (these routes use `Needs`, not the gate's check) | «هذا المشروع منتهٍ، فلا يمكن تغييره.» (`projects.projectFinished`, findings row 529) | `projects.changeProject`, `projects.SetTimeZone` | - | - | AC-04.1 |
| `pendingEntries` (409) | an entry still waiting for approval | «في هذا المشروع قيود بانتظار الاعتماد. اعتمدها أو ارفضها أولاً.» (`projects.pendingEntries`) | `projects.CloseProject` | - | - | AC-04.1 |

## Projects: their files (archive, retrieve, import)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `notAnArchive` (400) | a file whose format, version, tables, columns or values are not an archive | «هذا الملف ليس أرشيف مشروع؛ لم يُسترجع شيء» (`projects.retrieve.notAnArchive`) | `archive.opened`, `archive.filled` | partial (.json) | partial (`accept`) | AC-58.5 |
| `archiveOfAnotherProject` (409 (+`project`)) | another project's archive | «هذا أرشيف مشروع {0}، لا هذا المشروع؛ لم يُسترجع شيء» (`projects.retrieve.archiveOfAnotherProject`) | `archive.Retrieve` | - | - | AC-58.5 |
| `newerArchive` (400) | an archive from a newer release | «أُخذ هذا الأرشيف على إصدار من REDIX أحدث من الخادم؛ لم يُسترجع شيء» (`projects.retrieve.newerArchive`) | `archive.Retrieve` | - | - | AC-58.5 |
| `archiveDoesNotFit` (409) | rows the migrations or this database cannot take | «في الأرشيف ما يسمّي شيئًا لا يجده الخادم؛ لم يُسترجع شيء» (`projects.retrieve.archiveDoesNotFit`) | `archive.Retrieve`, `archive.broughtUp`, `archive.override` | - | - | AC-58.5, D7 |
| `notAProjectFile` (400) | not a REDIX project file, a workbook not laid out as one or unzipping past its limits, or a report with no time | «هذا ليس ملف مشروع من REDIX.» (`projects.loadFile.notAProjectFile`) | `projectfile.read`, `projectfile.readJSON`, `projectfile.readWorkbook` | partial (.json, .xlsx) | partial (`accept`) | AC-57.9, #199 R3, R8 |
| `newerVersion` (400) | a newer file version | «الملف من إصدار أحدث من REDIX.» (`projects.loadFile.newerVersion`) | `projectfile.readJSON` | - | - | AC-57.9 |
| `projectFileTooOld` (400) | a file of an earlier version, which names column sets and lists | «الملف من إصدار أقدم من REDIX فلا يُقرأ. صدّر الجداول مرة أخرى.» (`projects.loadFile.projectFileTooOld`) | `projectfile.readJSON` | - | - | #196 AC-11 |
| `projectHasEntries` (409) | a file that carries entries, into a project already holding one | «في المشروع قيود، فلا يُحمّل فيه ملف.» (`projects.loadFile.projectHasEntries`) | `projectfile.refuseRecording` | - | - | AC-57.3, #193 D10 |
| `needsWhatLoadingDoes` (403) | a file that carries entries, from someone who may not record them | «تحميل ملف المشروع يسجل قيوده ويصرفها من حسابات المشروع ويعتمدها ويسجل الأرصدة الفعلية ويصدر تقريره، فيحتاج رؤية كل الجداول وصلاحيات تسجيل المصروفات والصرف من أي حساب واعتماد القيود وتحريك الأموال وإصدار التقارير» (`projects.loadFile.needsWhatLoadingDoes`) | `projectfile.refuseRecording` | - | - | findings row 342, #193 D10 |
| `rowsRefused` (400 (+`rows`)) | any part refused, every owner's code listed in rows | «لم يُحفظ شيء. صحّح هذه الأسطر في الملف ثم حمّله مرة أخرى:» (`projects.loadFile.rowsRefused`) | `projectfile.load`, `projectfile.orRefused` | - | - | AC-57.5, D3, D14 |
| `reportAlreadyIssued` (in rows) | a report number already issued | «التقرير {0} صدر في هذا المشروع من قبل.» (`projects.loadFile.reportAlreadyIssued`) | `projectfile.importing.refuseTheReport` | - | - | D9 |
| `accountNotInProject` (in rows) | an account name the project lacks | «الحساب «{0}» غير موجود في المشروع.» (`projects.loadFile.accountNotInProject`) | `projectfile.importing.balances`, `projectfile.importing.requestOf` | - | - | D6 |
| `invalidAmount` (in rows) | an unreadable actual balance | «أدخل مبلغاً أكبر من صفر بخانتين عشريتين كحد أقصى.» (`expenses.invalidAmount`)<br>«اكتب كل رصيد رقماً بخانتين عشريتين كحد أقصى.» (`reconciliations.invalidAmount`)<br>«اكتب مبلغا أكبر من صفر.» (`transfers.invalidAmount`) | `projectfile.importing.balances` | partial add_entry_screen.dart | partial add_entry.go | D8 |
| `unknownChoice` (in rows) | a list value that is not a choice | ««{0}» ليس من اختيارات «{1}».» (`projects.loadFile.unknownChoice`) | `projectfile.importing.requestOf` | - | - | - |
| `attachmentNotInFile` (in rows) | a row naming a file | «الملف لا يحمل المرفقات؛ اترك «المرفق» فارغًا.» (`projects.loadFile.attachmentNotInFile`) | `projectfile.importing.requestOf` | - | - | G3 |
| `columnHoldsOther` (in rows) | a column that holds something else in the project | «العمود «{0}» يحمل شيئًا آخر في هذا المشروع.» (`projects.loadFile.columnHoldsOther`) | `projectfile.importing.addColumns` | - | - | #193 G7 |
| `unknownColumn` (in rows) | a table ticking a column neither the file nor the project holds | ««{1}» ليس من أعمدة المشروع.» (`categories.unknownColumn`) | `projectfile.importing.ticksOf`, `projectfile.importing.requestOf` | - | - | #196 R3 |
| `sheetMissing` (in rows) | a sheet «البنود» names that the workbook lacks | «الورقة «{0}» غير موجودة في الملف.» (`projects.loadFile.sheetMissing`) | `projectfile.workbookReader.tableRows` | - | - | #199 D8 |
| `columnTwice` (in rows) | a table's sheet heading a column twice | «العمود «{1}» مكرر في الورقة.» (`projects.loadFile.columnTwice`) | `projectfile.workbookReader.tableRows` | - | - | #199 D8 |

## Structure (each change needs its own permission of the Structure group)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | the naming rule | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `naming.Named`, which every save of a category, an item, a table and a column calls (`structure.CreateCategory`, `structure.AddColumn`, `structure.tableName` and the others) | structure/categories.dart, item_tables.dart, columns.dart, `isNamed` | structure.templ, tables.templ, columns.templ (`required`, `maxlength` from `naming.MaxLength`) | UC-012 |
| `invalidOrder` (400) | a list that is not exactly the rows | «تغيّرت القائمة. حاول مرة أخرى.» (`categories.invalidOrder`)<br>«تغيّرت القائمة. حاول مرة أخرى.» (`columns.invalidOrder`) | `structure.ReorderLines` | - | - | AC-39.1, AC-46.8, BR-20, #193 R19, #196 D3, D4 |
| `unknownColumn` (400) | a table ticking a column the project does not hold | ««{1}» ليس من أعمدة المشروع.» (`categories.unknownColumn`) | `structure.TableColumns`, `entries.refusalOfFacts`, `entries.refusalOfColumns` | picker | picker | #196 R3 |
| `tableNameTaken` (409) | a table named as another of its item, or a second one without a name | «يوجد جدول بهذا الاسم.» (`categories.tableNameTaken`) | `structure.tableName` | no | no | #193 R22 |
| `tableItemNotOffered` (400) | a table moved to an item that is disabled or of the other side | «اختر بندًا غير معطّل من الجانب نفسه.» (`categories.tableItemNotOffered`) | `contracts.destination` | no | picker | #200 R6, D3 |
| `tableHasEntries` (409) | a table deleted while an entry is in it, one removed since among them | «في هذا الجدول قيود، أو قيود حُذفت بعد اعتمادها، فلا يُحذف.» (`categories.tableHasEntries`) | `structure.RemoveTable` | - | - | #193 G16; turning it into a contract or back is no longer refused (the owner, 7 Dec 2026) |
| `itemHasEntries` (409) | an item's side changed while an entry is in it, one removed since among them | «هذا البند عليه قيود، أو قيود حُذفت بعد اعتمادها، فلا يتغيّر جانبه.» (`categories.itemHasEntries`) | `structure.refuseSideChange` | - | - | FR-38 |
| `itemHasContract` (409) | an item's side changed while a contract is in it | «في هذا البند عقد، فلا يتغيّر جانبه.» (`categories.itemHasContract`) | `structure.refuseSideChange` | - | - | FR-38 |
| `itemOfOtherSide` (409) | an item into a main category of the other side | «تصنيف المصروفات لبنود المصروفات، وتصنيف الإيرادات لبنود الإيرادات.» (`categories.itemOfOtherSide`) | `structure.placed` | picker | picker | #193 R19 |
| `categoryHasItems` (409) | a main category deleted while it holds items | «انقل بنوده منه أولًا.» (`categories.categoryHasItems`) | `structure.DeleteCategory` | - | - | #193 R19 |
| `itemHasTables` (409) | an item deleted while it holds a table | «احذف جداوله أولًا.» (`categories.itemHasTables`) | `structure.DeleteItem` | - | Delete gray | the owner, 26 Dec 2026 |
| `invalidHolds` (400) | a column holding nothing offered, or a choice added to a column that is not a list's | «اختر مما هو معروض.» (`columns.invalidHolds`) | `structure.listColumnIn` | picker | picker | #193 R8, #196 D4 |
| `fixedColumn` (409) | one of the four fixed columns removed, or the date, the description or the amount taken out of the reports | «الأعمدة الثابتة لا تُحذف، وتبقى في التقارير إلا الحساب.» (`columns.fixedColumn`) | `structure.EditColumn`, `structure.RemoveColumn` | - | locked | #196 R7, findings row 519 |
| `oneMinus` (400) | a table ticking two minus columns: the movement type and a toggle, or two toggles | «يأخذ الجدول عمودًا واحدًا يجعل المبلغ سالبًا: نوع الحركة أو عمود نعم أو لا.» (`categories.oneMinus`) | `structure.TableColumns` | - | the refusal in the popup | findings row 517 R6, D3 |
| `minusCounted` (409) | a minus column unticked from a table with none in its place, or removed, while entries count it below zero | «القيود التي يجعلها هذا العمود سالبةً: {0}. بدّله في جداولها بعمود آخر يجعل المبلغ سالبًا أولاً.» (`columns.minusCounted`; from a table's popup, `categories.minusCounted`) | `entries.refuseCounted` | - | the refusal in the popup | findings row 517 R10, G5 |
| `columnNameTaken` (409) | a column named as another of the project | «يوجد عمود بهذا الاسم.» (`columns.columnNameTaken`) | `structure.AddColumn`, `structure.EditColumn` | no | no | #196 R2, D5 |
| `holdsTaken` (409) | a second column of the project holding the same fact of the entry | «في المشروع عمود يحمله.» (`columns.holdsTaken`) | `structure.AddColumn` | picker | picker | #196 G4 |
| `choiceNameTaken` (409) | a choice named as another of its list column | «يوجد خيار بهذا الاسم.» (`columns.choiceNameTaken`) | `structure.CreateChoice`, `structure.EditChoice` | no | no | #196 D4 |

## Settings: payment methods

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | the naming rule | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `paymentmethods.CreatePaymentMethod`, `paymentmethods.RenamePaymentMethod` | settings/payment_methods.dart, `isNamed` | methods.templ (`required`, `maxlength` from `naming.MaxLength`) | - |
| `paysFromNothing` (400) | an empty account list while the project has accounts | «اختر حسابًا واحدًا على الأقل تدفع منه هذه الطريقة» (`paymentMethods.paysFromNothing`) | `paymentmethods.setPaysFrom` | settings/payment_methods.dart, `_refusalOf`, no account ticked while the project holds some | no (HTML cannot ask a tick of a list) | redix-app #109 R10 |
| `unknownAccount` (400) | an account the project does not hold | «هذا الحساب ليس في هذا المشروع.» (`history.unknownAccount`)<br>«هذا الحساب ليس من حسابات المشروع» (`paymentMethods.unknownAccount`)<br>«لم يعد أحد الحسابات في المشروع.» (`reconciliations.unknownAccount`) | `paymentmethods.setPaysFrom` | picker / transfer_dialog.dart | picker / accounts.templ | redix-app #109 |
| `paymentMethodUsed` (409) | a method an expense used | «دُفع بهذه الطريقة مصروف، فلا تُحذف. عطّلها بدلاً من ذلك.» (`paymentMethods.paymentMethodUsed`) | `paymentmethods.DeletePaymentMethod` | - | - | AC-40.1 |

## Settings: the VAT rate

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidVatRate` (400) | a rate below 0 or over 100, with more than 2 decimals, or no number | «النسبة رقم من 0 إلى 100، بمنزلتين عشريتين على الأكثر.» (`vatRate.invalidVatRate`) | `config.ChangeVatRate` | - (the app never changes the rate: setup is the web's, redix-app #126) | vat_rate.templ (`web/shell.MoneyField`; from 0 to 100 only the API checks) | #198 R4, R6 |

## Contracts

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | a contract's name, its table's, empty with no item name to take, or past 100 characters | «أدخل اسماً من 1 إلى 100 حرف.» (`contracts.invalidName`) | `structure.tableName` | contracts/contract_dialog.dart | contracts.templ (`maxlength`) | redix-api #197 R4 |
| `tableNameTaken` (409) | a contract's name another table of its item has, the item's own while its first table holds it | «يوجد جدول بهذا الاسم.» (`contracts.tableNameTaken`)<br>«يوجد جدول بهذا الاسم.» (`categories.tableNameTaken`) | `structure.tableName` | - | - | #193 G14, redix-api #197 R4 |
| `itemNotOffered` (400) | a contract in an item that is disabled or not of expenses | «اختر بند مصروفات غير معطّل.» (`contracts.itemNotOffered`) | `contracts.refusalOfItem` | picker | picker | UC-020, #193 G25 |
| `invalidValue` (400) | a value below zero, or of more than 2 decimals; an empty one, or 0, is a contract with no value set (redix-api #197 R2, R6) | «أدخل قيمة العقد بالأرقام، بخانتين عشريتين على الأكثر، أو اتركها فارغة.» (`contracts.invalidValue`) | `contracts.Terms.refusal` | contracts/contract_dialog.dart (`isMoney`, empty accepted) | contracts.templ (`web/shell.MoneyField(false)`) | redix-api #197 R6 |
| `invalidUnitPrice` (400) | a unit price below zero, or more than 2 decimals | «أدخل سعر الوحدة بالأرقام، بخانتين عشريتين على الأكثر.» (`contracts.invalidUnitPrice`) | `contracts.Terms.refusal` | contracts/contract_dialog.dart (`isMoney`, not below zero) | contracts.templ (`web/shell.MoneyField(false)`) | - |
| `invalidQuantity` (400) | a quantity below zero, or more than 2 decimals | «أدخل الكمية بالأرقام، بخانتين عشريتين على الأكثر.» (`contracts.invalidQuantity`) | `contracts.Terms.refusal` | contracts/contract_dialog.dart (`isMoney`, not below zero) | contracts.templ (`web/shell.MoneyField(false)`) | - |
| `invalidNotes` (400) | notes over 1,000 characters | «الملاحظات 1000 حرف على الأكثر.» (`contracts.invalidNotes`)<br>«الملاحظات 1000 حرف على الأكثر.» (`transfers.invalidNotes`) | `contracts.Terms.refusal` | contracts/contracts.dart, `_refusalOf` (`contractNotesMaxLength`) | contracts.templ (`maxlength` from `contracts.NotesMaxLength`; it had none, the 1000 here before was the transfer's) | UC-020 |
| `unknownAttachment` (400) | a document not the project's | «هذا المستند ليس في هذا المشروع.» (`contracts.unknownAttachment`)<br>«هذا الملف ليس في هذا المشروع.» (`expenses.unknownAttachment`)<br>«لم يُعثر على الملف. شاركه مجدداً.» (`share.unknownAttachment`) | `contracts.refusalOfDocuments` | - | - | - |

## Suppliers

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | the naming rule | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `suppliers.refusalOf` | suppliers/suppliers.dart, `_refusalOf`, `isNamed` | suppliers.templ (`required`, `maxlength` from `naming.MaxLength`) | - |
| `invalidVatNumber` (400) | anything but up to 20 digits | «الرقم الضريبي رقم من 20 خانة على الأكثر.» (`suppliers.invalidVatNumber`) | `suppliers.refusalOf` | suppliers/suppliers.dart, `_refusalOf` (`vatNumberMaxLength`) | suppliers.templ (`maxlength` from `suppliers.VatNumberMaxLength`, `pattern` of digits) | BR-16 |
| `invalidMobile` (400) | the mobile rule | «اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`suppliers.invalidMobile`)<br>«اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`users.invalidMobile`) | `suppliers.refusalOf` | suppliers/suppliers.dart, `isAcceptableMobile` | suppliers.templ (`web/shell.MobileField`) | - |
| `generalCashSupplier` (409) | disabling the general cash supplier | «يبقى المورد النقدي العام في القائمة لأن المصروفات التي بلا مورد تحتاجه. ويمكنك تغيير اسمه.» (`suppliers.generalCashSupplier`) | `suppliers.Activate` | - | - | BR-15 |

## Documents

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | an empty name or one over 200 characters | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `documents.Add` | documents/documents.dart, `Documents.add` (`documentNameMaxLength`) | documents.templ (`required`, which it had not, and `maxlength` from `documents.NameMaxLength`) | UC-064 |
| `invalidGroup` (400) | a group over 100 characters | «اكتب التصنيف في 100 حرف على الأكثر.» (`documents.invalidGroup`) | `documents.Add` | documents/documents.dart, `Documents.add` (`documentGroupMaxLength`) | documents.templ (`maxlength` from `documents.GroupMaxLength`) | UC-064 |
| `fileTooLarge` (400) | a file over 25 MB | «يجب أن يكون الملف أقل من 25 ميجابايت.» (`attachments.fileTooLarge`)<br>«يجب أن يكون المستند أصغر من 25 ميغابايت.» (`documents.fileTooLarge`) | `attachments.Keep` | documents/documents.dart, `Documents.add`, `AppConfig.isTooLargeAFile` (`fileLimitBytes`) | no (HTML cannot ask a file's size; the file's field is `required`) | NFR-06 |
| `fileRequired` (400) | a form that sends no file (#107 R4, 27 Nov), where a bare 400 answered before | «اختر ملف المستند أولاً.» (`documents.fileRequired`) | `web.Sent` | - (a file is picked before anything is sent) | documents.templ, project_files.templ (`required` on the file); the web's handlers answer the same word | UC-064 |

## Reports

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidPeriod` (400) | a period that ends before it starts, or after two years less a day (the owner, 31 Dec 2026, redix-api #225 row 689) | «تنتهي الفترة قبل أن تبدأ، أو تزيد على سنتين.» (`reports.invalidPeriod`) | `reports.VatOf`, `reports.LastVatDay` | vat_statement_screen.dart: the To picker ends at that day | vat.templ, `vat.to`'s `min` and `max` | D18, D19, #225 row 689 |

## Dropped

| Code | Dropped | What may happen now |
| --- | --- | --- |
| `vatNumberTaken` | 24 Nov 2026, #107 D1 | two suppliers may share a VAT number |
| `documentAlreadyKept` | 24 Nov 2026, #107 D1 | one file may be kept as two documents |
| `accountMissing` | 24 Nov 2026, #107 D1 | a count may leave accounts out |
| `unknownPartner` on Users | 24 Nov 2026, #184 D1 | tables are ticked, so none is chosen; a table not the project's is `unknownTable` |
| `contractHasPayments` | 7 Dec 2026, #200 D1 | a contract moves to another item with its payments |
| `capitalItemExists`, `itemHasPartners`, `itemTakesNoPurchases`, `generalSubgroup`, `subgroupInUse`, and Partners' `itemNotOffered`, `unknownUser`, `userTaken`, `partnerNotDeletable` and `unknownPartner` | 3 Dec 2026, #193 R21 to R35 | a sheet holds tables and nothing else decides what is recorded in it; partners are tables |

143 checks listed.
