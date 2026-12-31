// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package access

import (
	"encoding/json"
	"fmt"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"slices"
	"strings"
)

// Permission is what a route can ask of its caller (BRS section 2). Who holds each one is data, ticked per person per project.
type Permission string

// The permissions, as the database keeps their names.
const (
	ApproveProjects           Permission = "ApproveProjects"
	ReadProject               Permission = "ReadProject"
	AddSupplier               Permission = "AddSupplier"
	ChargeAnyAccount          Permission = "ChargeAnyAccount"
	RecordEntries             Permission = "RecordEntries"
	ManageAnyEntry            Permission = "ManageAnyEntry"
	DeleteEntries             Permission = "DeleteEntries"
	RemoveApprovedEntries     Permission = "RemoveApprovedEntries"
	ApproveEntries            Permission = "ApproveEntries"
	SeeReports                Permission = "SeeReports"
	GenerateReports           Permission = "GenerateReports"
	SeeProjectHistory         Permission = "SeeProjectHistory"
	SeeSummary                Permission = "SeeSummary"
	SeeOthersEntries          Permission = "SeeOthersEntries"
	RecordRevenue             Permission = "RecordRevenue"
	SendEntries               Permission = "SendEntries"
	DescribeEntries           Permission = "DescribeEntries"
	AttachInvoices            Permission = "AttachInvoices"
	RestoreEntries            Permission = "RestoreEntries"
	SeeApprovals              Permission = "SeeApprovals"
	RejectEntries             Permission = "RejectEntries"
	SeeApprovalHistory        Permission = "SeeApprovalHistory"
	SeeAccounts               Permission = "SeeAccounts"
	SeeAccountHistory         Permission = "SeeAccountHistory"
	AddAccounts               Permission = "AddAccounts"
	EditAccounts              Permission = "EditAccounts"
	DisableAccounts           Permission = "DisableAccounts"
	DeleteAccounts            Permission = "DeleteAccounts"
	TransferMoney             Permission = "TransferMoney"
	ReconcileAccounts         Permission = "ReconcileAccounts"
	SeeSuppliers              Permission = "SeeSuppliers"
	EditSuppliers             Permission = "EditSuppliers"
	DisableSuppliers          Permission = "DisableSuppliers"
	ApproveSuppliers          Permission = "ApproveSuppliers"
	SeeContracts              Permission = "SeeContracts"
	AddContracts              Permission = "AddContracts"
	EditContracts             Permission = "EditContracts"
	DisableContracts          Permission = "DisableContracts"
	DeleteContracts           Permission = "DeleteContracts"
	AttachContractDocuments   Permission = "AttachContractDocuments"
	SeeExpenses               Permission = "SeeExpenses"
	SeeRevenue                Permission = "SeeRevenue"
	SeeItemReports            Permission = "SeeItemReports"
	SeeContractReports        Permission = "SeeContractReports"
	DownloadReports           Permission = "DownloadReports"
	SeeVat                    Permission = "SeeVat"
	DownloadVatStatement      Permission = "DownloadVatStatement"
	SeeUsers                  Permission = "SeeUsers"
	AddUsers                  Permission = "AddUsers"
	EditUsers                 Permission = "EditUsers"
	GrantPermissions          Permission = "GrantPermissions"
	TickTables                Permission = "TickTables"
	NameRoles                 Permission = "NameRoles"
	DisableUsers              Permission = "DisableUsers"
	RemoveUsers               Permission = "RemoveUsers"
	SeePermissionRequests     Permission = "SeePermissionRequests"
	ApprovePermissionRequests Permission = "ApprovePermissionRequests"
	RejectPermissionRequests  Permission = "RejectPermissionRequests"
	SeeJoinRequests           Permission = "SeeJoinRequests"
	ApproveJoinRequests       Permission = "ApproveJoinRequests"
	RejectJoinRequests        Permission = "RejectJoinRequests"
	SeeStructure              Permission = "SeeStructure"
	AddCategories             Permission = "AddCategories"
	EditCategories            Permission = "EditCategories"
	DisableCategories         Permission = "DisableCategories"
	DeleteCategories          Permission = "DeleteCategories"
	AddItems                  Permission = "AddItems"
	EditItems                 Permission = "EditItems"
	DisableItems              Permission = "DisableItems"
	DeleteItems               Permission = "DeleteItems"
	AddTables                 Permission = "AddTables"
	EditTables                Permission = "EditTables"
	DeleteTables              Permission = "DeleteTables"
	AddColumns                Permission = "AddColumns"
	EditColumns               Permission = "EditColumns"
	DeleteColumns             Permission = "DeleteColumns"
	SeePaymentMethods         Permission = "SeePaymentMethods"
	AddPaymentMethods         Permission = "AddPaymentMethods"
	EditPaymentMethods        Permission = "EditPaymentMethods"
	DisablePaymentMethods     Permission = "DisablePaymentMethods"
	DeletePaymentMethods      Permission = "DeletePaymentMethods"
	EditProject               Permission = "EditProject"
	AddUnits                  Permission = "AddUnits"
	EditUnits                 Permission = "EditUnits"
	DeleteUnits               Permission = "DeleteUnits"
	CloseProject              Permission = "CloseProject"
	SeeDocuments              Permission = "SeeDocuments"
	AddDocuments              Permission = "AddDocuments"
	DeleteDocuments           Permission = "DeleteDocuments"
	ExportProjectFile         Permission = "ExportProjectFile"
	ImportProjectFile         Permission = "ImportProjectFile"
	ArchiveProject            Permission = "ArchiveProject"
	RetrieveProject           Permission = "RetrieveProject"
	ChangeVatRate             Permission = "ChangeVatRate"
	SeeMonitoring             Permission = "SeeMonitoring"
	// The partners' equity, «رأس المال» and «توزيعات الأرباح», recorded and seen with permissions of their own (redix-api #226 D9).
	RecordPartnersEquity Permission = "RecordPartnersEquity"
	SeePartnersEquity    Permission = "SeePartnersEquity"
)

// All is every permission, in the order a list of them is shown: a new one goes last.
var All = []Permission{ApproveProjects, ReadProject, AddSupplier, ChargeAnyAccount, RecordEntries, ManageAnyEntry, DeleteEntries,
	RemoveApprovedEntries, ApproveEntries, SeeReports, GenerateReports, SeeProjectHistory, SeeSummary, SeeOthersEntries, RecordRevenue, SendEntries,
	DescribeEntries, AttachInvoices, RestoreEntries, SeeApprovals, RejectEntries, SeeApprovalHistory, SeeAccounts, SeeAccountHistory, AddAccounts,
	EditAccounts, DisableAccounts, DeleteAccounts, TransferMoney, ReconcileAccounts, SeeSuppliers, EditSuppliers, DisableSuppliers, ApproveSuppliers,
	SeeContracts, AddContracts, EditContracts, DisableContracts, AttachContractDocuments, SeeExpenses, SeeRevenue, SeeItemReports, SeeContractReports,
	DownloadReports, SeeVat, DownloadVatStatement, SeeUsers, AddUsers, EditUsers, GrantPermissions, TickTables, NameRoles, DisableUsers,
	SeePermissionRequests, ApprovePermissionRequests, RejectPermissionRequests, SeeJoinRequests, ApproveJoinRequests, RejectJoinRequests, SeeStructure,
	AddCategories, EditCategories, DisableCategories, DeleteCategories, AddItems, EditItems, DisableItems, AddTables, EditTables, DeleteTables,
	AddColumns, EditColumns, DeleteColumns, SeePaymentMethods, AddPaymentMethods, EditPaymentMethods, DisablePaymentMethods, DeletePaymentMethods,
	EditProject, AddUnits, EditUnits, DeleteUnits, CloseProject, SeeDocuments, AddDocuments, DeleteDocuments, ExportProjectFile, ImportProjectFile,
	ArchiveProject, RetrieveProject, ChangeVatRate, SeeMonitoring, RecordPartnersEquity, SeePartnersEquity, DeleteItems,
	DeleteContracts, RemoveUsers}

// EveryMember is what the form adding a person to a project ticks, and the one thing ticking asks nothing more than adding: the seven features
// every member reached before each had its own permission (redix-api #208 R5, Q3).
var EveryMember = []Permission{SeeSummary, SeeOthersEntries, SeeAccounts, SeeAccountHistory, SeeSuppliers, SeeContracts, SeeDocuments}

// Groups are a project's permissions as every list of ticks shows them, each one InAProject once, under the feature it opens (redix-api #208).
var Groups = []Group{
	{"project", []Permission{ReadProject}},
	{"home", []Permission{SeeSummary}},
	{"entries", []Permission{SeeOthersEntries, RecordEntries, RecordRevenue, RecordPartnersEquity, SendEntries, DescribeEntries, AttachInvoices,
		ManageAnyEntry, DeleteEntries, RemoveApprovedEntries, RestoreEntries}},
	{"approvals", []Permission{SeeApprovals, ApproveEntries, RejectEntries, SeeApprovalHistory}},
	{"accounts", []Permission{SeeAccounts, SeeAccountHistory, AddAccounts, EditAccounts, DisableAccounts, DeleteAccounts, TransferMoney,
		ReconcileAccounts, ChargeAnyAccount}},
	{"suppliers", []Permission{SeeSuppliers, AddSupplier, EditSuppliers, DisableSuppliers, ApproveSuppliers}},
	{"contracts", []Permission{SeeContracts, AddContracts, EditContracts, DisableContracts, DeleteContracts, AttachContractDocuments}},
	{"reports", []Permission{SeeExpenses, SeeRevenue, SeePartnersEquity, SeeItemReports, SeeContractReports, SeeReports, GenerateReports,
		DownloadReports, SeeVat, DownloadVatStatement}},
	{"projectHistory", []Permission{SeeProjectHistory}},
	{"users", []Permission{SeeUsers, AddUsers, EditUsers, GrantPermissions, TickTables, NameRoles, DisableUsers, RemoveUsers}},
	{"requests", []Permission{SeePermissionRequests, ApprovePermissionRequests, RejectPermissionRequests, SeeJoinRequests, ApproveJoinRequests,
		RejectJoinRequests}},
	{"structure", []Permission{SeeStructure, AddCategories, EditCategories, DisableCategories, DeleteCategories, AddItems, EditItems, DisableItems,
		DeleteItems, AddTables, EditTables, DeleteTables, AddColumns, EditColumns, DeleteColumns}},
	{"paymentMethods", []Permission{SeePaymentMethods, AddPaymentMethods, EditPaymentMethods, DisablePaymentMethods, DeletePaymentMethods}},
	{"moreInfo", []Permission{EditProject, AddUnits, EditUnits, DeleteUnits, CloseProject}},
	{"documents", []Permission{SeeDocuments, AddDocuments, DeleteDocuments}},
	{"projectFiles", []Permission{ExportProjectFile, ImportProjectFile, ArchiveProject, RetrieveProject}},
}

// Number is the permission's place in All, the order a list of them is shown in.
func (p Permission) Number() int { return slices.Index(All, p) }

// ServerWide are the permissions someone holds everywhere or not at all, the first admin each: approving projects (BR-29, findings row 362), the
// VAT rate, one per server (redix-api #198 R7), and opening the server's monitoring (redix-api #151 D12).
var ServerWide = []Permission{ApproveProjects, ChangeVatRate, SeeMonitoring}

// NeedsGranting says whether ticking p for a person asks GrantPermissions: any but the seven every member holds (redix-api #208 R5).
func (p Permission) NeedsGranting() bool { return !slices.Contains(EveryMember, p) }

// InAProject says whether p is ticked in a project: every permission but the server-wide ones.
func (p Permission) InAProject() bool { return !slices.Contains(ServerWide, p) }

// Named is the permission name names, whatever its case; none for a name no permission has, a retired one's too (#184, findings row 551).
func Named(name string) (Permission, bool) {
	for _, permission := range All {
		if strings.EqualFold(string(permission), name) {
			return permission, true
		}
	}
	return "", false
}

// UnmarshalJSON reads a permission by its name, whatever its case, as the app sends it; any other name, a retired one's too, is refused, so the body
// naming it is not read (400 badRequest).
func (p *Permission) UnmarshalJSON(data []byte) error {
	var name string
	if err := json.Unmarshal(data, &name); err != nil {
		return err
	}
	named, ok := Named(name)
	if !ok {
		return fmt.Errorf("access: no permission %q", name)
	}
	*p = named
	return nil
}

// Name is the permission as the API's enums are written, camelCase: "approveProjects", the name its words and answers carry.
func (p Permission) Name() string { return web.Camel(string(p)) }

// Word is the key of the permission's word, as the app and the web name it: permissions.approveProjects.
func (p Permission) Word() string { return "permissions." + p.Name() }

// HintWord is the key of the line under the permission's word, saying what it opens: permissions.approveProjectsHint.
func (p Permission) HintWord() string { return p.Word() + "Hint" }

// MarshalJSON writes the permission by its Name.
func (p Permission) MarshalJSON() ([]byte, error) { return encode.JSON(p.Name()) }
