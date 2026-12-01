[Documentation](README.md) › Validations

# Every validation, for the owner's review

**What it is for:** the owner's review of every check REDIX makes (redix-api #107 "Review every validation: decide which checks stay"; the owner,
24 Nov 2026: "document all validation to see it later manually and decide about it"). One row per refusal the API answers, screen by screen:
what it refuses, the words a person reads, where the API makes it today, and where the app and the web check it before anything is sent.

**How to read it:** every check stays until the owner says otherwise; a check he drops goes from the API, the app and the web together, with its
words and tests. His rule of 23 Nov: every input check in the app and the web for a fast answer, and in the API as the second layer. In the App
and Web columns, **picker** means the screen offers only valid choices, **partial** that it checks part of what the API refuses, **no** that
nothing is checked before sending, and **-** that the check is about state or permission, which only the server knows.

Generated 24 Nov 2026 from the code (api 9890c0a, app 86d6fc7); the API column read again on 1 Dec 2026 (api c7d30d4). The words are the Arabic the app and the web show.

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
| D7: the hint of a method that pays from no account says `accountNotOffered` | 27 Nov 2026 | One check, one word, as #150 stores every failure by its code; `expenses.noAccountForMethod` goes (migration 00031) |
| R6: the web reads Arabic digits | 27 Nov 2026 | `westernDigits` in `web/fields.go`, as the app reads them; the API keeps Western digits only |


## Every screen

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `projectFinished` (409) | any change to a finished project | each screen its own, as «هذا المشروع منتهٍ، فلا يتغير فيه شيء.» (`<area>.projectFinished`) | `access/gate.go:88`, `entries/recording.go:132`, `projects/rules.go:38` | - | - | AC-04.1 |
| `badRequest` (400) | no body, bad JSON, a missing required field, a value of the wrong type in a field with no word of its own, an unreadable query; since #107 D6 a figure that is no number answers its field's word (`invalidAmount`, `invalidValue`, `invalidUnitPrice`, `invalidQuantity`, through the field's `refuse` tag that `web.Read` reads) and a missing file `fileRequired` | - | `platform/problem/problem.go:59` | - | - | - |
| `unsupportedMediaType` (415) | a body not sent as JSON | - | `platform/problem/problem.go:63` | - | - | - |
| `signInRequired` (401) | no token, a bad or expired one, or a closed device | - | `platform/problem/problem.go:60` | - | - | - |
| `forbidden` (403) | a temporary password not changed; a permission missing; narrowed sight on a whole-project document; a delete without DeleteEntries or RemoveApprovedEntries | - | `platform/problem/problem.go:61` | - | - | AC-02.1, FR-03, #106 R7, #119 |
| `notFound` (404) | a path value that is not a guid or a number; a row the project does not hold | - | `platform/problem/problem.go:62` | - | - | BR-33 |
| `tooManyRequests` (429) | over the hourly limit per address, or 5 an hour per login | - | `platform/problem/problem.go:64` | - | - | N15 |
| `unexpected` (500) | any failure (never a refusal) | - | `platform/problem/problem.go:65` | - | - | - |
| `failed` (405) | a method the path does not take | - | `entries/routes.go:333`, `platform/problem/problem.go:74` | - | - | #150 R7 |

## Add entry (entries, approvals, attachments)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidEntryId` (400) | an empty entry id | «تعذّر حفظ المصروف.» (`expenses.invalidEntryId`) | `entries/recording.go:51` | - | - | AC-16.3, UC-029 |
| `entryExists` (409) | an id another person already used | «هذا المصروف محفوظ مسبقاً.» (`expenses.entryExists`) | `entries/recording.go:58` | - | - | AC-16.3, UC-029 |
| `unknownTable` (400) | a table not offered to the caller | «اختر جدولاً متاحاً لك.» (`expenses.unknownTable`)<br>«جدول ليس من جداول المشروع» (`users.unknownTable`) | `entries/recording.go:138`, `entries/recording.go:275`, `users/routes.go:336` | picker entries/table_sheet.dart:41 | picker addentry.templ:52 | #110, BR-30, #109 |
| `unknownPaymentMethod` (400) | an expense whose method is missing or disabled | «اختر طريقة الدفع.» (`expenses.unknownPaymentMethod`) | `entries/recording.go:345` | picker expenses/payment_choices.dart:89 | picker addentry.templ:126 | - |
| `accountNotOffered` (400) | an account inactive or not the caller's (revenue may use any active account) | «اختر حساباً يحق لك الدفع منه.» (`expenses.accountNotOffered`) | `entries/recording.go:359` | picker expenses/payment_choice.dart:19; the hint beside a gray Send when a method pays from no account the person may use says this word (#107 D7) | picker addentry.go:176; the same hint (#107 D7) | - |
| `accountNotForMethod` (400) | an account the method does not pay from | «طريقة الدفع هذه لا تدفع من هذا الحساب» (`expenses.accountNotForMethod`) | `entries/recording.go:367` | add_entry_screen.dart:471 | addentry.go:274 | - |
| `unknownAttachment` (400) | a file that is not the project's | «هذا المستند ليس في هذا المشروع.» (`contracts.unknownAttachment`)<br>«هذا الملف ليس في هذا المشروع.» (`expenses.unknownAttachment`)<br>«لم يُعثر على الملف. شاركه مجدداً.» (`share.unknownAttachment`) | `contracts/contracts.go:254`, `entries/files.go:54`, `entries/recording.go:375` | - | - | UC-039 |
| `invalidDescription` (400) | a description over 2,000 characters | «الوصف طويل جداً.» (`expenses.invalidDescription`)<br>«اكتب 2000 حرف على الأكثر.» (`projects.invalidDescription`)<br>«اكتب 2000 حرف على الأكثر.» (`register.invalidDescription`) | `entries/recording.go:385`, `entries/routes.go:206`, `projects/rules.go:40` | entries/add_entry_screen.dart:480 (`entryDescriptionMaxLength` from `GET /config`), new_project_screen.dart:195 | addentry.templ:64 (`maxlength`), register.templ:38 | AC-50.2, BR-11 |
| `deductionNeedsDescription` (400) | a negative expense with no description | «المبلغ السالب خصم: اذكر سببه في الوصف.» (`expenses.deductionNeedsDescription`) | `entries/recording.go:389` | add_entry_screen.dart:474 | no | - |
| `invalidAmount` (400) | a zero amount, more than 2 decimals, a negative revenue, or a minus choice with a negative total | «أدخل مبلغاً أكبر من صفر بخانتين عشريتين كحد أقصى، أو سعر الوحدة والعدد.» (`expenses.invalidAmount`)<br>«اكتب كل رصيد رقماً بخانتين عشريتين كحد أقصى.» (`reconciliations.invalidAmount`)<br>«اكتب مبلغا أكبر من صفر.» (`transfers.invalidAmount`) | `accounts/routes.go:348`, `accounts/routes.go:384`, `accounts/routes.go:481` and 5 more | entries/add_entry_screen.dart, `_whatIsWrong`: no number or more than two decimals (`isMoney`), a total of zero, revenue below zero, below zero on a minus choice | addentry.templ (`moneyField`: at most two decimals, a minus only on the expense side); zero and a minus choice's sign, the API's alone | - |
| `invalidDate` (400) | a date before the project's start or after today in its time zone | «يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.» (`expenses.invalidDate`)<br>«يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.» (`transfers.invalidDate`) | `accounts/routes.go:386`, `entries/recording.go:314` | expenses/entry_date.dart:16 | addentry.templ:68 (`min`, `max`) | BR-12, redix-app #107 |
| `unknownSupplier` (400) | a supplier inactive, or waiting and someone else's | «اختر مقاولاً من الموردين.» (`contracts.unknownSupplier`)<br>«اختر مورداً من القائمة.» (`expenses.unknownSupplier`) | `contracts/contracts.go:240`, `entries/tables.go:139` | picker | picker | BR-19, #129 |
| `unknownColumn` (400) | a value for a column the table does not ask | «لم يعد هذا البند يطلب هذا الحقل. افتح المصروف من جديد.» (`expenses.unknownColumn`) | `entries/recording.go:407` | - | - | FR-41, #129 R5 |
| `invalidColumnValue` (400) | a value its column's type refuses | «هذه القيمة لا تناسب هذا الحقل.» (`expenses.invalidColumnValue`) | `entries/recording.go:410` | entries/add_entry_screen.dart, `ItemColumn.accepts` (a number below zero or with more than two decimals, a text past `columnValueMaxLength`), its field marked | addentry.templ (`moneyField(false)` on a number or an amount, `maxlength` from `structure.ValueMaxLength` on a text) | FR-41, #129 R5 |
| `requiredColumnMissing` (400) | an empty required column | «عبّئ الحقل الإلزامي.» (`expenses.requiredColumnMissing`) | `entries/recording.go:417` | entries/add_entry_screen.dart:483 (sent, not a draft) | addentry.templ:148 (`required`; a draft is saved without it, `formnovalidate`) | FR-41 |
| `invoiceAlreadyAttached` (409) | a file already on another entry | «هذا الملف مرفق بمصروف آخر.» (`expenses.invoiceAlreadyAttached`)<br>«هذا الملف مرفق بمصروف آخر.» (`share.invoiceAlreadyAttached`) | `entries/files.go:61`, `entries/recording.go:335` | - | - | BR-22 |
| `entryApproved` (409) | changing an approved entry | «اعتمد المالي هذا القيد قبل وصول تعديلك، فلم يُطبَّق تعديلك.» (`entries.entryApproved`)<br>«اعتمد المالي هذا القيد قبل وصول تعديلك، فلم يُطبَّق تعديلك.» (`expenses.entryApproved`)<br>«اعتماد: {0}» (`history.entryApproved`) | `entries/recording.go:118`, `notifications/notifications.go:90` | - | - | BR-11 |
| `notYourEntry` (403) | an entry the caller may not handle | «لا يرسل هذا القيد إلا من أدخله أو المالي.» (`entries.notYourEntry`)<br>«أدخل غيرك هذا القيد.» (`expenses.notYourEntry`)<br>«هذا المصروف لغيرك.» (`share.notYourEntry`) | `entries/files.go:45`, `entries/recording.go:120`, `entries/routes.go:125` and 1 more | - | - | BR-42 |
| `entryWaitingForDecision` (409) | an entry waiting for approval, unless the caller holds ManageAnyEntry | «ينتظر هذا القيد قرار المالي، فلا يتغيّر الآن.» (`entries.entryWaitingForDecision`)<br>«ينتظر هذا القيد قرار المالي، فلا يتغيّر الآن.» (`expenses.entryWaitingForDecision`) | `entries/recording.go:122` | - | - | - |
| `entryNotSubmittable` (409) | an entry already sent | «هذا القيد مُرسل مسبقاً.» (`entries.entryNotSubmittable`) | `entries/routes.go:128` | - | - | UC-028 |
| `entryIncomplete` (400 (+`missing`)) | required columns left empty | «أكمل ما ينقص هذا القيد قبل الإرسال.» (`entries.entryIncomplete`) | `entries/routes.go:135` | no | no | FR-41, UC-028 |
| `entryNotAttachable` (409) | a deduction, a credit note or a removed entry | «لا يقبل هذا المصروف فاتورة.» (`share.entryNotAttachable`) | `entries/files.go:49` | - | - | D15, BR-42 |
| `reasonRequired` (400) | no reason (one over 500 characters is `invalidReason` since #107 R4, 27 Nov) | «اذكر سبب الرفض.» (`approvals.reasonRequired`)<br>«اذكر السبب.» (`entries.reasonRequired`)<br>«اذكر السبب.» (`expenses.reasonRequired`) | `entries/routes.go:472`, `projects/rules.go:44`, `users/requests.go:372` | approvals/approvals.dart, `Approvals.reject` (`approvalReasonMaxLength` from `GET /config`) | entries.templ:201 (`maxlength` from `entries.ApprovalReasonMaxLength`; no `required`, a quick reason standing for the typed one) | AC-19.1 |
| `invalidReason` (400) | an entry rejected with a reason over 500 characters (#107 R4, 27 Nov), where `reasonRequired` answered before | «السبب أطول من 500 حرف» (`approvals.invalidReason`) | `entries/routes.go:475`, `projects/rules.go:45`, `users/requests.go:374` | approvals/approvals.dart, `refusalOfReason` (`approvalReasonMaxLength`) | entries.templ (`maxlength` from `entries.ApprovalReasonMaxLength`) | AC-19.1 |
| `entryNotPending` (409; 200 in `failed`) | an entry nobody waits on | «قرر أحدهم هذا القيد من قبل.» (`approvals.entryNotPending`) | `entries/routes.go:375`, `entries/routes.go:478` | - | - | AC-19.1, FR-19, AC-19.2 |
| `unknownEntry` (200 in `failed`) | an id not the project's, or not seen | «هذا القيد لم يعد هنا.» (`approvals.unknownEntry`) | `entries/routes.go:371`, `entries/routes.go:539`, `entries/routes.go:543` | - | - | FR-19, AC-19.2 |
| `invalidFileType` (400) | a file neither a picture nor a PDF | «يمكن حفظ صورة أو ملف PDF فقط.» (`attachments.invalidFileType`)<br>«اختر صورة أو ملف PDF.» (`capital.invalidFileType`) | `attachments/attachments.go:228` | partial | partial (`accept`) | NFR-06 |
| `imageTooLarge` (400) | a picture of 1 MB or more | «يجب أن تكون الصورة أقل من 1 ميجابايت.» (`attachments.imageTooLarge`)<br>«الصورة كبيرة جداً؛ يجب أن تكون أصغر من 1 ميغابايت.» (`capital.imageTooLarge`) | `attachments/attachments.go:230` | picture_compression.dart:17 | no | NFR-06 |

## Accounts (accounts, transfers, checks, history)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidDate` (400) | a transfer dated before the project's start or after its today (BR-12, #107 R3, 24 Nov) | «يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.» (`expenses.invalidDate`)<br>«يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.» (`transfers.invalidDate`) | `accounts/routes.go:386`, `entries/recording.go:314` | expenses/entry_date.dart:16 | accounts.templ:272 (`min`, `max`) | - |
| `nothingCounted` (400) | a count with no account typed (#107 D1, 24 Nov) | «اكتب رصيد حساب واحد على الأقل.» (`reconciliations.nothingCounted`) | `accounts/routes.go:472` | - | - | - |
| `invalidName` (400) | an empty name or one over 100 characters | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `documents/documents.go:114`, `naming/naming.go:18`, `users/rules.go:47` | accounts/account_dialog.dart:51 (`nameMaxLength` from `GET /config`) | accounts.templ:212 (`required`, `maxlength` from `naming.MaxLength`) | UC-015 |
| `custodianRequired` (400) | a cash custody with no custodian | «العهدة النقدية تحتاج إلى صاحب عهدة.» (`accounts.custodianRequired`) | `accounts/routes.go:157` | accounts/account_dialog.dart:54 | no (HTML cannot ask the custodian of one type only; the API answers) | UC-015 |
| `unknownCustodian` (400) | a custodian not in the project | «هذا الشخص ليس في هذا المشروع.» (`accounts.unknownCustodian`) | `accounts/routes.go:164` | picker / transfer_dialog.dart:70 | picker / accounts.templ:256 | UC-015 |
| `accountInUse` (409) | an account an entry, a check or a transfer names | «مستخدم في قيود أو مطابقات أو تحويلات، فيمكن تعطيله فقط.» (`accounts.accountInUse`) | `accounts/routes.go:330` | - | - | BR-15 |
| `unknownAccount` (400) | an account not the project's | «هذا الحساب ليس في هذا المشروع.» (`history.unknownAccount`)<br>«هذا الحساب ليس من حسابات المشروع» (`paymentMethods.unknownAccount`)<br>«لم يعد أحد الحسابات في المشروع.» (`reconciliations.unknownAccount`) | `accounts/routes.go:369`, `accounts/routes.go:476`, `entries/histories.go:212` and 1 more | picker / transfer_dialog.dart:70 | picker / accounts.templ:256 | FR-23, FR-24, redix-app #89 |
| `sameAccount` (400) | from and to one account | «اختر حسابا آخر للتحويل إليه.» (`transfers.sameAccount`) | `accounts/routes.go:380` | picker / transfer_dialog.dart:70 | picker / accounts.templ:256 | FR-23 |
| `accountDisabled` (400) | either account disabled | «تعطيل {0}» (`history.accountDisabled`)<br>«الحساب المعطل لا يقبل التحويل.» (`transfers.accountDisabled`) | `accounts/routes.go:382`, `entries/histories.go:169` | picker / transfer_dialog.dart:70 | picker / accounts.templ:256 | FR-23 |
| `invalidAmount` (400) | zero or less, or more than 2 decimals | «أدخل مبلغاً أكبر من صفر بخانتين عشريتين كحد أقصى، أو سعر الوحدة والعدد.» (`expenses.invalidAmount`)<br>«اكتب كل رصيد رقماً بخانتين عشريتين كحد أقصى.» (`reconciliations.invalidAmount`)<br>«اكتب مبلغا أكبر من صفر.» (`transfers.invalidAmount`) | `accounts/routes.go:348`, `accounts/routes.go:384`, `accounts/routes.go:481` and 5 more | accounts/transfer_dialog.dart (not above zero, more than two decimals), reconcile_screen.dart (more than two decimals) | accounts.templ (`moneyField`, signed on a count's balance); a transfer of zero, the API's alone | FR-23, FR-24 |
| `invalidNotes` (400) | notes over 1,000 characters | «الملاحظات 1000 حرف على الأكثر.» (`contracts.invalidNotes`)<br>«الملاحظات 1000 حرف على الأكثر.» (`transfers.invalidNotes`) | `accounts/routes.go:388`, `contracts/contracts.go:221` | accounts/transfer_dialog.dart:85 (`transferNotesMaxLength` from `GET /config`) | accounts.templ:276 (`maxlength` from `accounts.NotesMaxLength`) | FR-23 |
| `insufficientBalance` (400) | more than the source account holds | «المبلغ أكبر من رصيد الحساب الآن.» (`transfers.insufficientBalance`) | `accounts/routes.go:390` | no (the balance shown) | no (a hint) | FR-23 |

## Partners

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | the naming rule | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `documents/documents.go:114`, `naming/naming.go:18`, `users/rules.go:47` | partners/partners.dart, `isNamed` | partners.templ (`required`, `maxlength` from `naming.MaxLength`) | - |
| `itemNotOffered` (400) | no active capital item | «اختر بنداً يقبل دفعات المقاولين.» (`contracts.itemNotOffered`)<br>«بند رأس المال في هذا المشروع معطّل أو غير موجود، فلا يُضاف شريك.» (`partners.itemNotOffered`) | `contracts/contracts.go:244`, `partners/partners.go:210` | - | - | #109 |
| `unknownUser` (400) | a login not in the project | «هذا الشخص ليس في هذا المشروع.» (`partners.unknownUser`)<br>«لا يوجد مستخدم بهذا الاسم.» (`users.unknownUser`) | `partners/partners.go:169`, `users/routes.go:404` | picker / no | picker / no | - |
| `userTaken` (400) | a login already another partner's | «حساب الدخول هذا لشريك آخر في هذا المشروع.» (`partners.userTaken`) | `partners/partners.go:173` | picker / no | picker / no | - |
| `partnerNotDeletable` (409) | a partner with a balance, or with pending, rejected or other people's draft movements | «لا يُحذف الشريك إلا ورأس ماله صفر ولا ينتظر له قيد.» (`partners.partnerNotDeletable`) | `partners/partners.go:341` | - | - | #100 |
| `unknownPartner` (400) | a partner the caller does not see | «هذا الشريك ليس في هذا المشروع.» (`history.unknownPartner`)<br>«هذا الشريك ليس في هذا المشروع.» (`users.unknownPartner`) | `entries/histories.go:340` | picker | picker | redix-app #101, BR-31 |

## Users (people, membership, permission requests)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `otherProject` (403) | a person outside the caller's managed projects, or an admin | «يعمل هذا الشخص في مشروع آخر أيضاً، لذا لا يمكن تغيير ذلك من هنا.» (`users.otherProject`) | `users/routes.go:206` | - | - | - |
| `invalidName` (400) | an empty name or one over 100 characters | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `documents/documents.go:114`, `naming/naming.go:18`, `users/rules.go:47` | users/person_rules.dart:18, through `Users` | users.templ:114, :196 (`required`, `maxlength` from `users.NameMaxLength`) | UC-007 |
| `invalidMobile` (400) | anything but digits after one optional "+", at most 20 | «اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`register.invalidMobile`)<br>«اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`suppliers.invalidMobile`)<br>«اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`users.invalidMobile`) | `suppliers/suppliers.go:211`, `users/rules.go:50` | users/person_rules.dart:18, through `Users` | users.templ:118, :209 (`maxlength` from `users.MobileMaxLength`, `pattern`) | - |
| `emailInvalid` (400) | not an email (an empty one too) | «البريد غير صحيح.» (`users.emailInvalid`) | `users/rules.go:78` | users/person_rules.dart:28, through `Users` | users.templ:122, :213 (`type=email`, `required`, `maxlength` from `users.EmailMaxLength`) | #127 |
| `emailTaken` (409) | an email another account holds | «هذا البريد لحساب آخر.» (`users.emailTaken`) | `users/rules.go:84` | no | no | #127 |
| `weakPassword` (400) | under 8 characters, no letter or digit, or the username | «استخدم 8 أحرف على الأقل فيها حرف ورقم، وليست اسم المستخدم.» (`auth.weakPassword`)<br>«استخدم 8 أحرف على الأقل فيها حرف ورقم، ليست اسم المستخدم، ومختلفة عن كلمة المرور الحالية.» (`changePassword.weakPassword`)<br>«استخدم 8 أحرف على الأقل فيها حرف ورقم، وليست اسم المستخدم.» (`register.weakPassword`) | `auth/rules.go:26`, `users/routes.go:177`, `users/rules.go:68` | users/person_rules.dart:35, through `Users` | users.templ:146, :217 (`required`, `minlength` the instance's shortest and `pattern` a letter and a digit, `page.newPassword`; that it is not the username, the API's alone) | UC-007 |
| `invalidUsername` (400) | an empty username or one over 50 characters | «اكتب اسم مستخدم من 1 إلى 50 حرفاً.» (`register.invalidUsername`)<br>«اكتب اسم مستخدم من 1 إلى 50 حرفاً.» (`users.invalidUsername`) | `users/rules.go:65` | users/person_rules.dart:40, through `Users` | users.templ:165, :201 (`required`, `maxlength` from `users.UsernameMaxLength`) | - |
| `usernameTaken` (409) | a username already taken | «اسم المستخدم هذا مستخدم. إن كان لك، سجّل الدخول وسجّل المشروع من مشاريعك.» (`register.usernameTaken`)<br>«اسم المستخدم هذا مستخدم. اختر غيره.» (`users.usernameTaken`) | `users/rules.go:143` | no | no | FR-02 |
| `invalidRoleName` (400) | a role name over 50 characters | «المسمى الوظيفي 50 حرفاً على الأكثر.» (`users.invalidRoleName`) | `users/routes.go:325`, `users/routes.go:519` | users/person_rules.dart:48, through `Users` | users.templ:126, :205 (`maxlength` from `users.RoleNameMaxLength`) | the owner, 9 Nov 2026 |
| `invalidPermission` (400) | ApproveProjects, both capital ticks, an unknown name, or ReadProject in a request | «هذه الصلاحية لا تُطلب» (`permissionRequests.invalidPermission`)<br>«لا تُمنح هذه الصلاحية داخل مشروع.» (`users.invalidPermission`) | `users/requests.go:357`, `users/routes.go:328`, `users/routes.go:426` and 1 more | new_user_screen.dart:100; permission_request_screen.dart:57 | users.go:224; requests.go:139 | FR-02, #112 R10 |
| `unknownTable` (400) | an unseen table not the project's | «اختر جدولاً متاحاً لك.» (`expenses.unknownTable`)<br>«جدول ليس من جداول المشروع» (`users.unknownTable`) | `entries/recording.go:138`, `entries/recording.go:275`, `users/routes.go:336` | picker entries/table_sheet.dart:41 | picker addentry.templ:52 | #106 |
| `unknownUser` (404) | no non-admin with that username | «هذا الشخص ليس في هذا المشروع.» (`partners.unknownUser`)<br>«لا يوجد مستخدم بهذا الاسم.» (`users.unknownUser`) | `partners/partners.go:169`, `users/routes.go:404` | picker / no | picker / no | UC-008 |
| `lastManager` (409) | removing the last active ManageUsers | «لا يُزال آخر من يدير المستخدمين في المشروع» (`permissionRequests.lastManager`)<br>«يحتاج المشروع إلى شخص واحد على الأقل يدير مستخدميه.» (`users.lastManager`) | `users/membership.go:75`, `users/routes.go:540` | - | - | BR-29, #126, #112 R4 |
| `nothingAsked` (400) | a request that gives and takes nothing | «لم تطلب تغيير شيء» (`permissionRequests.nothingAsked`) | `users/requests.go:171` | new_user_screen.dart:100; permission_request_screen.dart:57 | users.go:224; requests.go:139 | #112 R10 |
| `alreadyHeld` (400) | asking for a permission already held | «تطلب صلاحية تملكها» (`permissionRequests.alreadyHeld`) | `users/requests.go:166` | new_user_screen.dart:100; permission_request_screen.dart:57 | users.go:224; requests.go:139 | #112 R10 |
| `notHeld` (400) | asking to give up a permission not held | «تطلب إزالة صلاحية لا تملكها» (`permissionRequests.notHeld`) | `users/requests.go:167` | new_user_screen.dart:100; permission_request_screen.dart:57 | users.go:224; requests.go:139 | #112 R10 |
| `reasonRequired` (400) | no reason | «اذكر سبب الرفض.» (`approvals.reasonRequired`)<br>«اذكر السبب.» (`entries.reasonRequired`)<br>«اذكر السبب.» (`expenses.reasonRequired`) | `entries/routes.go:472`, `projects/rules.go:44`, `users/requests.go:372` | users/permission_requests.dart, `_refusalOfReason` | requests.templ:78, :131 (`required`) | #112 R8 |
| `invalidReason` (400) | a reason over 500 characters | «السبب أطول من 500 حرف» (`permissionRequests.invalidReason`)<br>«اكتب السبب، في 500 حرف على الأكثر.» (`registered.invalidReason`) | `entries/routes.go:475`, `projects/rules.go:45`, `users/requests.go:374` | users/permission_requests.dart, `_refusalOfReason` | requests.templ:78, :131 (`maxlength` from `users.ReasonMaxLength`) | #112 R8 |

## Sign-in, its codes and the email

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidCredentials` (401; 400) | a wrong username or password | «كلمة المرور الحالية غير صحيحة.» (`changePassword.invalidCredentials`)<br>«اسم المستخدم أو البريد أو كلمة المرور غير صحيح.» (`signIn.invalidCredentials`) | `auth/rules.go:24` | auth/session.dart, `Session.signIn` (an empty username or password) | shell.templ:286 (`required`) | FR-01, AC-01.1 |
| `accountLocked` (401; 400) | the 15-minute lock after 5 wrong passwords | «محاولات خاطئة كثيرة. حاول مرة أخرى لاحقاً.» (`changePassword.accountLocked`)<br>«محاولات خاطئة كثيرة. حاول مرة أخرى لاحقاً.» (`signIn.accountLocked`) | `auth/rules.go:25` | - | - | AC-01.2 |
| `sessionExpired` (401) | an unknown, revoked or expired refresh token | «انتهت الجلسة. سجّل الدخول مرة أخرى.» (`signIn.sessionExpired`) | `auth/rules.go:27` | - | - | #126 R6, NFR-09 |
| `weakPassword` (400) | the policy, or the current password again | «استخدم 8 أحرف على الأقل فيها حرف ورقم، وليست اسم المستخدم.» (`auth.weakPassword`)<br>«استخدم 8 أحرف على الأقل فيها حرف ورقم، ليست اسم المستخدم، ومختلفة عن كلمة المرور الحالية.» (`changePassword.weakPassword`)<br>«استخدم 8 أحرف على الأقل فيها حرف ورقم، وليست اسم المستخدم.» (`register.weakPassword`) | `auth/rules.go:26`, `users/routes.go:177`, `users/rules.go:68` | auth/session.dart, `Session.changePassword` (the policy, or the current one again); auth/password_reset.dart, `resetWithCode` | shell.templ:332, :369 (`required`, `page.newPassword`); that it is the username or the current one, the API's alone | UC-003, AC-02.1, AC-02.8 |
| `codeWrong` (400) | a wrong, used, expired or worn-out code | «الرمز غير صحيح أو انتهت صلاحيته.» (`auth.codeWrong`) | `auth/rules.go:28` | auth/email_code.dart, `refusalOfCode` (not `codeDigits` digits once in Western digits), before `resetWithCode` and `Session.confirmEmail` | shell.templ:328, myemail.templ:34 (`required`, `codeField`: `maxlength` and `pattern` from `auth.CodeDigits`); a code typed in Arabic digits is read as Western ones, `westernDigits` (#107 R6) | AC-02.8, AC-56.1 |
| `emailInvalid` (400) | a new email that cannot be an address, on My email | as in Users (`users.emailInvalid`) | `users/rules.go:78` | auth/session.dart, `Session.askEmailCode`, through `refusalOfEmail` | myemail.templ:15 (`type=email`, `required`, `maxlength` from `users.EmailMaxLength`) | #127, UC-010 |

## Projects and registration

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | the naming rule (a project, a unit or a declared partner) | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `documents/documents.go:114`, `naming/naming.go:18`, `users/rules.go:47` | naming.dart, `isNamed`, through `Projects` and projects/project_rules.dart | register.templ, projectinfo.templ (`required`, `maxlength` from `naming.MaxLength`, units and partners too) | UC-004, UC-066, UC-006 |
| `invalidDescription` (400) | over 2,000 characters | «الوصف طويل جداً.» (`expenses.invalidDescription`)<br>«اكتب 2000 حرف على الأكثر.» (`projects.invalidDescription`)<br>«اكتب 2000 حرف على الأكثر.» (`register.invalidDescription`) | `entries/recording.go:385`, `entries/routes.go:206`, `projects/rules.go:40` | the fields' `maxLength` from `projectDescriptionMaxLength`; projects/project_rules.dart and `Projects.describe` | register.templ, projectinfo.templ (`maxlength` from `projects.DescriptionMaxLength`) | UC-004, UC-006 |
| `unitNameTaken` (400 at create and register, 409 on P/units) | two units with one name | «توجد وحدة بهذا الاسم في هذا المشروع.» (`projects.unitNameTaken`)<br>«لا يصح أن تحمل وحدتان الاسم نفسه.» (`register.unitNameTaken`) | `projects/rules.go:41` | projects/project_rules.dart, at create and registration (two typed units of one name); a unit another holds, the API's alone | no (HTML cannot compare two items of a list; the API answers in the same request) | UC-006 |
| `unknownSource` (400) | a structure source the caller cannot read | «لا يمكنك النسخ من ذلك المشروع.» (`projects.unknownSource`) | `projects/routes.go:249` | picker | picker | UC-004 |
| `notPending` (409) | a project already decided | «سبق البت في هذا المشروع.» (`registered.notPending`) | `projects/rules.go:43` | - | - | BR-34, FR-05, UC-017, AC-52.2 |
| `invalidReason` (400) | a reason over 500 characters (an empty one is `reasonRequired` since #107 R4, 27 Nov) | «السبب أطول من 500 حرف» (`permissionRequests.invalidReason`)<br>«اكتب السبب، في 500 حرف على الأكثر.» (`registered.invalidReason`) | `entries/routes.go:475`, `projects/rules.go:45`, `users/requests.go:374` | projects/registered_projects.dart, `RegisteredProjects.reject` (`projectReasonMaxLength`) | registered.templ (`required`, `maxlength` from `projects.ReasonMaxLength`) | AC-52.2 |
| `reasonRequired` (400) | a registered project rejected with no reason (#107 R4, 27 Nov), where `invalidReason` answered before | «اذكر سبب الرفض.» (`registered.reasonRequired`) | `entries/routes.go:472`, `projects/rules.go:44`, `users/requests.go:372` | projects/registered_projects.dart, `refusalOfReason` | registered.templ (`required`) | AC-52.2 |
| `unknownTimeZone` (400) | a time zone not on the list | «هذه المنطقة الزمنية غير متاحة» (`projects.unknownTimeZone`) | `projects/routes.go:508` | picker | picker | redix-app #107 D1, D3 |
| `projectFinished` (409) | a finished project (these routes use `Needs`, not the gate's check) | «هذا المشروع منتهٍ، فلا يتغير فيه شيء.» (`accounts.projectFinished`)<br>«هذا المشروع منتهٍ، ولا يمكن تغيير شيء فيه.» (`attachments.projectFinished`)<br>«هذا المشروع منتهٍ، فلا يتغير فيه شيء.» (`categories.projectFinished`) | `access/gate.go:88`, `entries/recording.go:132`, `projects/rules.go:38` | - | - | AC-04.1 |
| `pendingEntries` (409) | an entry still waiting for approval | «توجد قيود بانتظار الاعتماد. اعتمدها أو ارفضها أولاً.» (`capital.pendingEntries`)<br>«في هذا المشروع قيود بانتظار الاعتماد. اعتمدها أو ارفضها أولاً.» (`projects.pendingEntries`) | `projects/rules.go:42` | - | - | AC-04.1 |

## Projects: their files (archive, retrieve, load)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `notAnArchive` (400) | a file whose format, version, tables, columns or values are not an archive | «هذا الملف ليس أرشيف مشروع؛ لم يُسترجع شيء» (`projects.retrieve.notAnArchive`) | `archive/archive.go:119`, `archive/retrieve.go:117` | partial (.json) | partial (`accept`) | AC-58.5 |
| `archiveOfAnotherProject` (409 (+`project`)) | another project's archive | «هذا أرشيف مشروع {0}، لا هذا المشروع؛ لم يُسترجع شيء» (`projects.retrieve.archiveOfAnotherProject`) | `archive/retrieve.go:66` | - | - | AC-58.5 |
| `newerArchive` (400) | an archive from a newer release | «أُخذ هذا الأرشيف على إصدار من REDIX أحدث من الخادم؛ لم يُسترجع شيء» (`projects.retrieve.newerArchive`) | `archive/retrieve.go:68` | - | - | AC-58.5 |
| `archiveDoesNotFit` (409) | rows the migrations or this database cannot take | «في الأرشيف ما يسمّي شيئًا لا يجده الخادم؛ لم يُسترجع شيء» (`projects.retrieve.archiveDoesNotFit`) | `archive/retrieve.go:105`, `archive/retrieve.go:160` | - | - | AC-58.5, D7 |
| `notAProjectFile` (400) | not a REDIX project file, or a report with no time | «هذا ليس ملف مشروع من REDIX.» (`projects.loadFile.notAProjectFile`) | `projectfile/file.go:152`, `projectfile/file.go:159`, `projectfile/file.go:162` | partial (.json) | partial (`accept`) | AC-57.9 |
| `newerVersion` (400) | a newer file version | «الملف من إصدار أحدث من REDIX.» (`projects.loadFile.newerVersion`) | `projectfile/file.go:155` | - | - | AC-57.9 |
| `projectHasEntries` (409) | a project already holding an entry | «في المشروع قيود، فلا يُحمّل فيه ملف.» (`projects.loadFile.projectHasEntries`) | `projectfile/load.go:151` | - | - | AC-57.3 |
| `rowsRefused` (400 (+`rows`)) | any part refused, every owner's code listed in rows | «لم يُحفظ شيء. صحّح هذه الأسطر في الملف ثم حمّله مرة أخرى:» (`projects.loadFile.rowsRefused`) | `projectfile/load.go:175`, `projectfile/load.go:219` | - | - | AC-57.5, D3, D14 |
| `reportAlreadyIssued` (in rows) | a report number already issued | «التقرير {0} صدر في هذا المشروع من قبل.» (`projects.loadFile.reportAlreadyIssued`) | `projectfile/load.go:159` | - | - | D9 |
| `accountNotInProject` (in rows) | an account name the project lacks | «الحساب «{0}» غير موجود في المشروع.» (`projects.loadFile.accountNotInProject`) | `projectfile/load.go:478`, `projectfile/load.go:617` | - | - | D6 |
| `invalidAmount` (in rows) | an unreadable actual balance | «أدخل مبلغاً أكبر من صفر بخانتين عشريتين كحد أقصى، أو سعر الوحدة والعدد.» (`expenses.invalidAmount`)<br>«اكتب كل رصيد رقماً بخانتين عشريتين كحد أقصى.» (`reconciliations.invalidAmount`)<br>«اكتب مبلغا أكبر من صفر.» (`transfers.invalidAmount`) | `accounts/routes.go:348`, `accounts/routes.go:384`, `accounts/routes.go:481` and 5 more | partial add_entry_screen.dart:468 | partial addentry.go:270 | D8 |
| `unknownChoice` (in rows) | a list value that is not a choice | ««{0}» ليس من اختيارات «{1}».» (`projects.loadFile.unknownChoice`) | `projectfile/load.go:599`, `projectfile/load.go:626`, `projectfile/load.go:641` | - | - | - |
| `attachmentNotInFile` (in rows) | a row naming a file | «الملف لا يحمل المرفقات؛ اترك «المرفق» فارغًا.» (`projects.loadFile.attachmentNotInFile`) | `projectfile/load.go:630` | - | - | G3 |

## Structure (needs ManageStructure)

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | the naming rule | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `documents/documents.go:114`, `naming/naming.go:18`, `users/rules.go:47` | structure/categories.dart, item_tables.dart, columns.dart, `isNamed` | structure.templ, itemtables.templ, columns.templ (`required`, `maxlength` from `naming.MaxLength`) | UC-012 |
| `invalidOrder` (400) | a list that is not exactly the rows | «تغيّرت القائمة. حاول مرة أخرى.» (`categories.invalidOrder`)<br>«تغيّرت القائمة. حاول مرة أخرى.» (`columns.invalidOrder`) | `structure/rules.go:168` | - | - | AC-39.1, AC-46.8, BR-20, AC-41.3 |
| `capitalItemExists` (409) | a second capital item | «لهذا المشروع بند رأس المال بالفعل.» (`categories.capitalItemExists`) | `structure/rules.go:174` | - | - | BR-31, #109 |
| `itemHasEntries` (409) | an item entries name (except widening to Both) | «هذا البند عليه قيود، فلا يتغير نوعه.» (`categories.itemHasEntries`) | `structure/rules.go:171` | - | - | FR-38 |
| `itemHasContract` (409) | an item with contracts | «عقد يذكر هذا البند، فلا يتغيّر نوعه.» (`categories.itemHasContract`) | `structure/rules.go:172` | - | - | FR-38 |
| `itemHasPartners` (409) | an item whose tables are partners | «الشركاء جداول هذا البند، فلا يتغيّر نوعه.» (`categories.itemHasPartners`) | `structure/rules.go:173` | - | - | FR-38, #109 |
| `itemTakesNoPurchases` (400) | a subgroup on an item that takes no purchases | «الجدول الفرعي للمشتريات، فلا يكون إلا لبند يأخذ مشتريات.» (`categories.itemTakesNoPurchases`) | `structure/rules.go:180` | - | - | UC-012, the owner, 7 Nov |
| `generalSubgroup` (409) | the General group | «المجموعة العامة للبند لا يُعدَّل اسمها ولا تُحذف.» (`categories.generalSubgroup`)<br>«عام» (`reports.generalSubgroup`) | `structure/rules.go:169` | - | - | UC-012 |
| `subgroupInUse` (409) | a subgroup an entry uses | «هذه المجموعة الفرعية عليها قيود، فلا تُحذف.» (`categories.subgroupInUse`) | `structure/rules.go:170` | - | - | FR-05 |
| `invalidDataType` (400) | a File column | «اختر أحد الأنواع المعروضة.» (`columns.invalidDataType`) | `structure/rules.go:175` | picker | picker | AC-41.1 |
| `invalidOptions` (400) | a list with no valid choice, or choices added where not allowed | «أدخل خياراً واحداً على الأقل، لا يزيد كل خيار على 100 حرف.» (`columns.invalidOptions`) | `structure/rules.go:176` | structure/columns.dart, `_areChoices`, a list's choices as the API's `choicesOf` and `acceptable` take them | no (HTML cannot ask a choice a line, nor a length a line) | AC-41.1, BR-21 |
| `coreColumn` (409) | changing more than a core column's name, or deleting one | «العمود الأساسي لا يُحذف، ولا يتغير منه إلا اسمه.» (`columns.coreColumn`) | `structure/rules.go:177` | - | - | BR-20 |
| `revenueTakesNoColumns` (400) | a column on revenue | «لا يُضاف عمود إلى بند إيرادات: يطلب ما يعطيه قالبه.» (`columns.revenueTakesNoColumns`) | `structure/rules.go:179` | - | - | AC-41.1 |
| `signedListExists` (400) | a second list whose choices carry a sign | «لهذا الجدول قائمة تعطي خياراتها المبلغ إشارة، والجدول يأخذ قائمة واحدة.» (`columns.signedListExists`) | `structure/rules.go:178` | - | - | #129 |

## Settings: payment methods

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | the naming rule | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `documents/documents.go:114`, `naming/naming.go:18`, `users/rules.go:47` | settings/payment_methods.dart, `isNamed` | methods.templ (`required`, `maxlength` from `naming.MaxLength`) | - |
| `paysFromNothing` (400) | an empty account list while the project has accounts | «اختر حسابًا واحدًا على الأقل تدفع منه هذه الطريقة» (`paymentMethods.paysFromNothing`) | `settings/routes.go:181` | settings/payment_methods.dart, `_refusalOf`, no account ticked while the project holds some | no (HTML cannot ask a tick of a list) | redix-app #109 R10 |
| `unknownAccount` (400) | an account the project does not hold | «هذا الحساب ليس في هذا المشروع.» (`history.unknownAccount`)<br>«هذا الحساب ليس من حسابات المشروع» (`paymentMethods.unknownAccount`)<br>«لم يعد أحد الحسابات في المشروع.» (`reconciliations.unknownAccount`) | `accounts/routes.go:369`, `accounts/routes.go:476`, `entries/histories.go:212` and 1 more | picker / transfer_dialog.dart:70 | picker / accounts.templ:256 | redix-app #109 |
| `paymentMethodUsed` (409) | a method an expense used | «دُفع بهذه الطريقة مصروف، فلا تُحذف. عطّلها بدلاً من ذلك.» (`paymentMethods.paymentMethodUsed`) | `settings/routes.go:319` | - | - | AC-40.1 |

## Contracts

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `unknownSupplier` (400) | a contractor that is not an active supplier | «اختر مقاولاً من الموردين.» (`contracts.unknownSupplier`)<br>«اختر مورداً من القائمة.» (`expenses.unknownSupplier`) | `contracts/contracts.go:240`, `entries/tables.go:139` | picker | picker | UC-020 |
| `itemNotOffered` (400) | an item that takes no contractor payments | «اختر بنداً يقبل دفعات المقاولين.» (`contracts.itemNotOffered`)<br>«بند رأس المال في هذا المشروع معطّل أو غير موجود، فلا يُضاف شريك.» (`partners.itemNotOffered`) | `contracts/contracts.go:244`, `partners/partners.go:210` | picker | picker | UC-020 |
| `invalidValue` (400) | a value of zero or less (unless open), or more than 2 decimals | «أدخل قيمة عقد أكبر من صفر، بخانتين عشريتين على الأكثر.» (`contracts.invalidValue`) | `contracts/contracts.go:202`, `contracts/contracts.go:215` | contracts/contract_dialog.dart (`isMoney`, above zero unless open) | contracts.templ (`moneyField(false)`); zero, the API's alone | - |
| `invalidUnitPrice` (400) | a unit price below zero, or more than 2 decimals | «أدخل سعر الوحدة بالأرقام، بخانتين عشريتين على الأكثر.» (`contracts.invalidUnitPrice`) | `contracts/contracts.go:204`, `contracts/contracts.go:217` | contracts/contract_dialog.dart (`isMoney`, not below zero) | contracts.templ (`moneyField(false)`) | - |
| `invalidQuantity` (400) | a quantity below zero, or more than 2 decimals | «أدخل الكمية بالأرقام، بخانتين عشريتين على الأكثر.» (`contracts.invalidQuantity`) | `contracts/contracts.go:205`, `contracts/contracts.go:219` | contracts/contract_dialog.dart (`isMoney`, not below zero) | contracts.templ (`moneyField(false)`) | - |
| `invalidNotes` (400) | notes over 1,000 characters | «الملاحظات 1000 حرف على الأكثر.» (`contracts.invalidNotes`)<br>«الملاحظات 1000 حرف على الأكثر.» (`transfers.invalidNotes`) | `accounts/routes.go:388`, `contracts/contracts.go:221` | contracts/contracts.dart, `_refusalOf` (`contractNotesMaxLength`) | contracts.templ (`maxlength` from `contracts.NotesMaxLength`; it had none, the 1000 here before was the transfer's) | UC-020 |
| `unknownAttachment` (400) | a document not the project's | «هذا المستند ليس في هذا المشروع.» (`contracts.unknownAttachment`)<br>«هذا الملف ليس في هذا المشروع.» (`expenses.unknownAttachment`)<br>«لم يُعثر على الملف. شاركه مجدداً.» (`share.unknownAttachment`) | `contracts/contracts.go:254`, `entries/files.go:54`, `entries/recording.go:375` | - | - | - |
| `contractHasPayments` (409) | changing the contractor or the item once payments exist | «لهذا العقد دفعات، فلا يتغير مقاوله ولا بنده.» (`contracts.contractHasPayments`) | `contracts/contracts.go:393` | - | - | - |

## Suppliers

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | the naming rule | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `documents/documents.go:114`, `naming/naming.go:18`, `users/rules.go:47` | suppliers/suppliers.dart, `_refusalOf`, `isNamed` | suppliers.templ (`required`, `maxlength` from `naming.MaxLength`) | - |
| `invalidVatNumber` (400) | anything but up to 20 digits | «الرقم الضريبي رقم من 20 خانة على الأكثر.» (`suppliers.invalidVatNumber`) | `suppliers/suppliers.go:209` | suppliers/suppliers.dart, `_refusalOf` (`vatNumberMaxLength`) | suppliers.templ (`maxlength` from `suppliers.VatNumberMaxLength`, `pattern` of digits) | BR-16 |
| `invalidMobile` (400) | the mobile rule | «اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`register.invalidMobile`)<br>«اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`suppliers.invalidMobile`)<br>«اكتب رقم الجوال بالأرقام، حتى 20 رقماً، وقد يبدأ بعلامة +.» (`users.invalidMobile`) | `suppliers/suppliers.go:211`, `users/rules.go:50` | suppliers/suppliers.dart, `isAcceptableMobile` | suppliers.templ (`mobileField`) | - |
| `unknownItem` (400) | a default item outside the project | «هذا البند ليس في هذا المشروع.» (`suppliers.unknownItem`) | `suppliers/suppliers.go:214` | - | - | - |
| `generalCashSupplier` (409) | disabling the general cash supplier | «يبقى المورد النقدي العام في القائمة لأن المصروفات التي بلا مورد تحتاجه. ويمكنك تغيير اسمه.» (`suppliers.generalCashSupplier`) | `suppliers/suppliers.go:348` | - | - | BR-15 |

## Documents

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidName` (400) | an empty name or one over 200 characters | «أدخل اسماً من 1 إلى 100 حرف.» (`accounts.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`categories.invalidName`)<br>«أدخل اسماً من 1 إلى 100 حرف.» (`columns.invalidName`) | `documents/documents.go:114`, `naming/naming.go:18`, `users/rules.go:47` | documents/documents.dart, `Documents.add` (`documentNameMaxLength`) | documents.templ (`required`, which it had not, and `maxlength` from `documents.NameMaxLength`) | UC-064 |
| `invalidGroup` (400) | a group over 100 characters | «اكتب التصنيف في 100 حرف على الأكثر.» (`documents.invalidGroup`) | `documents/documents.go:117` | documents/documents.dart, `Documents.add` (`documentGroupMaxLength`) | documents.templ (`maxlength` from `documents.GroupMaxLength`) | UC-064 |
| `fileTooLarge` (400) | a file over 25 MB | «يجب أن يكون الملف أقل من 25 ميجابايت.» (`attachments.fileTooLarge`)<br>«يجب أن يكون المستند أصغر من 25 ميغابايت.» (`documents.fileTooLarge`) | `attachments/attachments.go:226` | documents/documents.dart, `Documents.add`, `AppConfig.isTooLargeAFile` (`fileLimitBytes`) | no (HTML cannot ask a file's size; the file's field is `required`) | NFR-06 |
| `fileRequired` (400) | a form that sends no file (#107 R4, 27 Nov), where a bare 400 answered before | «اختر ملف المستند أولاً.» (`documents.fileRequired`) | `attachments/attachments.go:165` | - (a file is picked before anything is sent) | documents.templ, projectfiles.templ (`required` on the file); the web's handlers answer the same word | UC-064 |

## Reports

| Code | Refuses | The words a person reads | API today | App | Web | Rule |
| --- | --- | --- | --- | --- | --- | --- |
| `invalidPeriod` (400) | a period that ends before it starts | - | `reports/vat.go:85` | vat_statement_screen.dart:137 | - | D18, D19 |

## Dropped

| Code | Dropped | What may happen now |
| --- | --- | --- |
| `vatNumberTaken` | 24 Nov 2026, #107 D1 | two suppliers may share a VAT number |
| `documentAlreadyKept` | 24 Nov 2026, #107 D1 | one file may be kept as two documents |
| `accountMissing` | 24 Nov 2026, #107 D1 | a count may leave accounts out |
| `unknownPartner` on Users | 24 Nov 2026, #184 D1 | partners are ticked among the tables, so none is chosen; a table not the project's is `unknownTable` |

138 checks listed.
