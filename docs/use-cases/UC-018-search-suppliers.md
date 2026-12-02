[Documentation](../README.md) › UC-018

# UC-018: Search suppliers

**What it is for:** finding the right supplier in under a second while entering an expense, by part of its name or VAT number.
**Who uses it:** everyone with access to the project: the app offers it to whoever enters an expense or a contract.
**Issue:** redix-api #36; the app side is redix-app #37.

## How it fits together

One route answers what was typed. Part of a name or of a VAT number lists every supplier that holds it, so an exact number finds every supplier holding it - two may share one since 24 Nov 2026 (redix-api #107 D1) - together with any supplier whose name or number holds the same digits (the owner, 19 Nov 2026, findings row 273), and an empty list is how the app learns that nobody holds it, to offer a quick add.

The list is by name for now. "Most used first" (AC-43.1) needs to know which supplier each expense used, and nothing records that until UC-022 "Record a purchase expense". The order lives in one place, `suppliers.Routes.search`.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/suppliers/search?text=...` | `ReadProject` | `200` with at most 20 suppliers on offer to the caller (UC-019), by name, whose name or VAT number holds `text`, each as in the register. `text` may be left out; fewer than 3 letters narrow nothing down |

## Tables

No new table. An index on `suppliers (project_id, name)` serves the order. `suppliers.normalized_name`, kept beside the name and filled when it is saved, is what a search compares, because no collation treats Arabic spelling variants alike.

## Rules and where they live

The tests are Go's, in `internal/suppliers/suppliers_test.go`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Findings row 356: the suppliers a person may name have one owner, the search's and recording's (BR-19): active, and approved, or added by them, or any while they keep the settings | `suppliers.MayName`, `suppliers.Search`, `entries.purchaseForm.refusal` | `TestFR44_AC44_1_BR19_BR31_WhatTheFieldAddsWaitsAndIsOfferedToItsAdderAndFinanceOnly`, `TestBR19_FR44_R129_TheSupplierIsOptionalAndOfTheRegisterAndAWaitingOneIsItsAddersAlone` |
| Three letters of the name find the supplier (AC-43.1) | `suppliers.Routes.search` | `TestFR43_AC43_1_ASearchFindsByThreeLettersOfTheNameOrDigitsOfTheVatNumberHoweverSpelled` |
| A search treats أ إ آ with ا, ة with ه, ى with ي, ؤ with و, ئ with ي alike and ignores tashkeel, both ways; an answer shows the name as it was typed | `spelling.Normalize`, `suppliers.Routes.search` | `TestFR43_AC43_1_ASearchFindsByThreeLettersOfTheNameOrDigitsOfTheVatNumberHoweverSpelled`, `TestFR43_OneFormOfEachLetterAndNoTashkeel` |
| A rename moves what a search finds; tashkeel counts for nothing toward the three letters | `suppliers.save`, `suppliers.Routes.search` | `TestFR43_AC43_1_ASearchFindsByThreeLettersOfTheNameOrDigitsOfTheVatNumberHoweverSpelled` |
| Part of the VAT number finds the supplier (AC-43.1) | `suppliers.Routes.search` | `TestFR43_AC43_1_ASearchFindsByThreeLettersOfTheNameOrDigitsOfTheVatNumberHoweverSpelled` |
| Fewer than three letters narrow nothing down | `suppliers.Routes.search` | `TestFR43_AC43_1_ASearchFindsByThreeLettersOfTheNameOrDigitsOfTheVatNumberHoweverSpelled` |
| With no text, the suppliers on offer, by name | `suppliers.Routes.search` | `TestFR43_AC43_1_ASearchFindsByThreeLettersOfTheNameOrDigitsOfTheVatNumberHoweverSpelled` |
| An exact VAT number finds every supplier holding it, listed with any supplier whose name or number holds the same digits: part of a name or a number lists every match (FR-43; the owner, 19 Nov 2026, findings row 273; a number shared since redix-api #107 D1) | `suppliers.Routes.search` | `TestFR43_AC43_1_ASearchFindsByThreeLettersOfTheNameOrDigitsOfTheVatNumberHoweverSpelled` |
| A number nobody holds finds nothing, so the app can offer a quick add (FR-43) | `suppliers.Routes.search` | `TestFR43_AC43_1_ASearchFindsByThreeLettersOfTheNameOrDigitsOfTheVatNumberHoweverSpelled` |
| A disabled supplier is not offered (BR-15) | `suppliers.Routes.search` | `TestBR15_ADisabledSupplierStaysInTheRegisterOfferedNoMoreUntilEnabled` |
| An answer holds at most 20 suppliers, within a second (AC-43.1) | `suppliers.Search`, the index `ix_suppliers_project_id_name` | `TestAC43_1_ASearchOffersAtMostTwentySuppliers` |
| Everyone with access searches (BR-31) | `access.ReadProject` | `TestBR31_BR33_AC04_1_WhoReadsAddsAndChangesSuppliersOfTheirProjectAloneWhileItIsNotFinished` |
| A search never reaches another project (BR-33) | `suppliers.Routes.search` | `TestBR31_BR33_AC04_1_WhoReadsAddsAndChangesSuppliersOfTheirProjectAloneWhileItIsNotFinished` |

## Left to later use cases

| What | Use case |
| --- | --- |
| The caller's most used suppliers first (AC-43.1) | UC-022 "Record a purchase expense", once entries name suppliers |
