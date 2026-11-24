-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Nothing has written an entry's invoice record since the invoice QR went (findings row 303), and qa holds none: the table goes, with the two
-- always-empty fields the API answered from it (the owner, 24 Nov 2026, findings row 365). An invoice's file stays an entry's file.
DROP TABLE invoices;
