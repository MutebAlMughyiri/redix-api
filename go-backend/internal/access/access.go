// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package access owns what each person may do, everywhere and in each project, so the server guards what a role may do whatever the app shows
// (FR-03, NFR-08, BR-32 to BR-34, redix-api #120).
package access

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/credentials"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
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

// Group is a heading the ticks list a project's permissions under, its word permissions.group.<Name>, with its permissions in the order they
// are ticked: the feature they open (redix-api #208 R7).
type Group struct {
	Name        string
	Permissions []Permission
}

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

// Access is what one person holds: everywhere, in each project, and the tables they do not see (#106, #184). Nothing in it changes
// once read.
type Access struct {
	everywhere []Permission
	byProject  map[uuid.UUID][]Permission
	unseen     map[uuid.UUID][]uuid.UUID
}

// Sees says whether the person sees tableID in projectID: every table but those unticked for them (#106 D1, R8), none in a project whose users they
// manage (unseen_tables, D2).
func (a Access) Sees(projectID, tableID uuid.UUID) bool {
	return !slices.Contains(a.unseen[projectID], tableID)
}

// SeesEveryTable says whether nothing is unticked for the person in projectID, so the VAT statement and the actual-balances check are theirs
// (#106 R12).
func (a Access) SeesEveryTable(projectID uuid.UUID) bool { return len(a.unseen[projectID]) == 0 }

// UnseenIn is the tables unticked for the person in projectID, which صلاحياتي shows unticked (#106 D9).
func (a Access) UnseenIn(projectID uuid.UUID) []uuid.UUID {
	return append([]uuid.UUID{}, a.unseen[projectID]...)
}

// Unseen is the tables unticked for the person in projectID as the JSON list the sums leave out: [] when they see every table (#106 R6, D6).
func (a Access) Unseen(projectID uuid.UUID) string {
	listed, _ := encode.JSON(a.UnseenIn(projectID))
	return string(listed)
}

// Everything is the JSON list leaving nothing out, for a figure that is everyone's: the periodic report and its files (#106 R7).
const Everything = "[]"

// SeeingEverything sees every table and holds no permission: what the periodic report reads its item sheets with, as its figures read
// Everything, the report being everyone's (#106 R7, redix-api #225 row 584).
var SeeingEverything = Access{}

// Holds says whether the person holds permission in projectID, or everywhere: a permission counts only in the project it was ticked in, so one project
// never opens another (BR-33).
func (a Access) Holds(projectID uuid.UUID, permission Permission) bool {
	return slices.Contains(a.everywhere, permission) || slices.Contains(a.byProject[projectID], permission)
}

// LoadsProjectFiles says whether the person may load a project file into projectID: ImportProjectFile, and what the file does in their name -
// records its rows as expenses, revenue and the partners' equity paid from any of the project's accounts, approves them, records each account's
// real balance and
// issues its periodic report - over every table, so nobody does through a file what they could not do by hand (the owner, 24 Nov 2026,
// findings row 342), and whoever it lets in is never refused row by row after (the owner, 1 Dec 2026, findings row 428).
func (a Access) LoadsProjectFiles(projectID uuid.UUID) bool {
	return a.SeesEveryTable(projectID) && a.holdsAll(projectID, ImportProjectFile, RecordEntries, RecordRevenue, RecordPartnersEquity, ChargeAnyAccount,
		ApproveEntries, ReconcileAccounts, GenerateReports)
}

// holdsAll says whether the person holds every one of permissions in projectID.
func (a Access) holdsAll(projectID uuid.UUID, permissions ...Permission) bool {
	return !slices.ContainsFunc(permissions, func(permission Permission) bool { return !a.Holds(projectID, permission) })
}

// In is what the person holds in projectID: what they hold everywhere first, then the project's own, each once; empty, never
// nil, when nothing.
func (a Access) In(projectID uuid.UUID) []Permission {
	held := a.Everywhere()
	for _, permission := range a.byProject[projectID] {
		if !slices.Contains(held, permission) {
			held = append(held, permission)
		}
	}
	return held
}

// Everywhere is what the person holds across the system, which the session tells the app; empty, never nil, when nothing.
func (a Access) Everywhere() []Permission { return append([]Permission{}, a.everywhere...) }

// Book keeps the access of each person signed in, read on their first request, until what they may do changes: the database counts each
// person's access changes on every row their access is read from, whichever code writes it, so a write that changes what nobody may do reads
// nobody's access again, and one that does reads again only the access of the people it is about, on their next request (the owner, 30 Dec 2026,
// #120 D1, R6). A read takes from 11 to 30 ms for a person in 150 projects (redix-api #232, on dev, 30 Dec 2026).
type Book struct {
	read  *store.Queries
	clock clock.Clock
	mu    sync.Mutex
	kept  map[uuid.UUID]keptAccess
}

// keptAccess is a person's access as read while their access changes stood at changes, and when they last asked for it.
type keptAccess struct {
	access    Access
	changes   int64
	lastAsked time.Time
}

// NewBook keeps the access read from database, on clock's time.
func NewBook(database db.DB, clock clock.Clock) *Book {
	return &Book{read: database.Queries(), clock: clock, kept: map[uuid.UUID]keptAccess{}}
}

// Of is what userID holds: the kept access while their access changes stand where they stood when it was read, or one read now.
func (b *Book) Of(ctx context.Context, userID uuid.UUID) (Access, error) {
	changes, err := b.read.AccessChangesOf(ctx, userID)
	if err != nil {
		return Access{}, err
	}
	now := b.clock.Now()
	b.mu.Lock()
	b.letGo(now)
	kept, found := b.kept[userID]
	b.mu.Unlock()
	if !found || kept.changes != changes {
		if kept.access, err = b.readOf(ctx, userID); err != nil {
			return Access{}, err
		}
		kept.changes = changes
	}
	kept.lastAsked = now
	b.mu.Lock()
	b.kept[userID] = kept
	b.mu.Unlock()
	return kept.access, nil
}

// letGo drops each person who has asked nothing for a whole access token's lifetime: whatever ended their session, signing out, a revoked device
// or their tokens running out, the book keeps only the people asking, and reads one it let go again on their next request (#120 D8).
func (b *Book) letGo(now time.Time) {
	for userID, kept := range b.kept {
		if now.Sub(kept.lastAsked) >= credentials.Lifetime {
			delete(b.kept, userID)
		}
	}
}

func (b *Book) readOf(ctx context.Context, userID uuid.UUID) (Access, error) {
	everywhere, err := b.read.HeldEverywhere(ctx, userID)
	if err != nil {
		return Access{}, err
	}
	inProjects, err := b.read.HeldInProjects(ctx, userID)
	if err != nil {
		return Access{}, err
	}
	unseen, err := b.read.UnseenTables(ctx, userID)
	if err != nil {
		return Access{}, err
	}
	access := Access{byProject: map[uuid.UUID][]Permission{}, unseen: map[uuid.UUID][]uuid.UUID{}}
	for _, row := range unseen {
		access.unseen[row.ProjectID] = append(access.unseen[row.ProjectID], row.TableID)
	}
	for _, permission := range everywhere {
		access.everywhere = append(access.everywhere, Permission(permission))
	}
	for _, row := range inProjects {
		access.byProject[row.ProjectID] = append(access.byProject[row.ProjectID], Permission(row.Permission))
	}
	return access, nil
}
