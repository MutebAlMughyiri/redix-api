// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

// Owner is whose rule refused a part of a project file, which says whose words the app shows for its code (D14).
type Owner string

const (
	// OwnerFile is the file itself, read as a project: an account the project lacks, a file named in a row, a choice no list holds, a column
	// that holds something else, a report the project issued already.
	OwnerFile Owner = "file"
	// OwnerEntry is Add entry, which every row goes through (AC-57.4).
	OwnerEntry Owner = "entry"
	// OwnerStructure is the structure: a category, an item or a table.
	OwnerStructure Owner = "structure"
	// OwnerColumn is a column or a choice of it.
	OwnerColumn Owner = "column"
	// OwnerAccount is an account.
	OwnerAccount Owner = "account"
	// OwnerContract is a contract.
	OwnerContract Owner = "contract"
	// OwnerSupplier is a supplier of the register.
	OwnerSupplier Owner = "supplier"
	// OwnerPaymentMethod is a payment method.
	OwnerPaymentMethod Owner = "paymentMethod"
	// OwnerReconciliation is the reconciliation of the actual balances.
	OwnerReconciliation Owner = "reconciliation"
)
