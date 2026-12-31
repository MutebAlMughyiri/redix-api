// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package users keeps the people of REDIX: their details and email, and who is in each project with which permissions. The rules about a user live here; signing in asks them too (redix-api #140).
package users

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
)

// The longest person's name, mobile and email the API keeps: its checks, and the numbers the web's fields hold the browser to and the app reads
// (redix-api #107 R8).
const (
	NameMaxLength   = 100
	MobileMaxLength = 20
	EmailMaxLength  = 254
)

var acceptableMobile = regexp.MustCompile(`^(\+?[0-9]+)?$`)

// localMobile is a Saudi mobile as it is dialed at home: 05 and eight digits (redix-api #215 D12).
var localMobile = regexp.MustCompile(`^05[0-9]{8}$`)

// MobileOf is mobile, already trimmed, in the one form REDIX keeps a person's mobile and finds it in: a Saudi one dialed at home, 05XXXXXXXX, as
// +9665XXXXXXXX, the form Telegram gives; any other as it is (redix-api #215 R15, D12).
func MobileOf(mobile string) string {
	if localMobile.MatchString(mobile) {
		return "+966" + mobile[1:]
	}
	return mobile
}

// NameOf is what a person is called everywhere: the name typed, or their email until one is (redix-api #190 D12).
func NameOf(typed, email string) string {
	if typed != "" {
		return typed
	}
	letters := []rune(email)
	return string(letters[:min(len(letters), NameMaxLength)])
}

// refusalOfDetails is the refusal of a name and a mobile for userID, both already trimmed: invalidName for a name too long, invalidMobile for
// anything but ASCII digits after one leading plus at most, in 20 characters (400), mobileTaken for another account's (409, redix-api #190 R17).
func refusalOfDetails(ctx context.Context, read *store.Queries, displayName, mobile string, userID uuid.UUID) error {
	if utf8.RuneCountInString(displayName) > NameMaxLength {
		return changes.Refuse(http.StatusBadRequest, "invalidName")
	}
	if !IsAcceptableMobile(mobile) {
		return changes.Refuse(http.StatusBadRequest, "invalidMobile")
	}
	taken, err := read.MobileTaken(ctx, store.MobileTakenParams{Mobile: mobile, UserID: userID})
	if err == nil && taken {
		return changes.Refuse(http.StatusConflict, "mobileTaken")
	}
	return err
}

// IsAcceptableMobile says whether mobile, already trimmed, may be kept for a user or a supplier: empty, or ASCII digits
// after one leading plus at most, in 20 characters.
func IsAcceptableMobile(mobile string) bool {
	return len(mobile) <= MobileMaxLength && acceptableMobile.MatchString(mobile)
}

// IsMobile says whether login, already trimmed, is a mobile number rather than an email (redix-api #190 R16).
func IsMobile(login string) bool { return login != "" && IsAcceptableMobile(login) }

// IsEmail says whether login, already trimmed, is an email (redix-api #190 R16).
func IsEmail(login string) bool {
	parsed, err := mail.ParseAddress(login)
	return len(login) <= EmailMaxLength && err == nil && parsed.Address == login
}

// RefusalOfEmail is the refusal of email for userID: emailInvalid (400) when it is not an email - an empty one included, so every user keeps one -
// and emailTaken (409) when another account holds it.
func RefusalOfEmail(ctx context.Context, read *store.Queries, email string, userID uuid.UUID) error {
	if !IsEmail(email) {
		return changes.Refuse(http.StatusBadRequest, "emailInvalid")
	}
	taken, err := read.EmailTaken(ctx, store.EmailTakenParams{Email: email, UserID: userID})
	if err == nil && taken {
		return changes.Refuse(http.StatusConflict, "emailTaken")
	}
	return err
}

// ChangeEmail makes email the user's, and their name with it while they go by their email (NameOf), and returns the user as it leaves them. A new
// email signs the user out of every device but keep, the one that made the change, since the email is the key to the account (findings row 440).
// The caller writes the History line.
func ChangeEmail(ctx context.Context, q *store.Queries, user store.User, email string, keep uuid.UUID) (store.User, error) {
	isNew := !strings.EqualFold(user.Email, email)
	if user.DisplayName == NameOf("", user.Email) {
		user.DisplayName = NameOf("", email)
	}
	user.Email = email
	err := errors.Join(q.SetEmail(ctx, store.SetEmailParams{ID: user.ID, Email: email}),
		q.SetDetails(ctx, store.SetDetailsParams{ID: user.ID, DisplayName: user.DisplayName, Mobile: user.Mobile}))
	if isNew {
		err = errors.Join(err, q.RevokeOtherDevices(ctx, store.RevokeOtherDevicesParams{UserID: user.ID, KeptID: keep}))
	}
	return user, err
}

// Change is what changed on a user, as History keeps it.
func Change(before, after store.User) history.Change {
	was, is := history.Changed(fields(before), fields(after))
	return history.Change{Table: "Users", RecordID: after.ID, Before: was, After: is}
}

// Created is a new user, as History keeps one.
func Created(user store.User) history.Change {
	return history.Change{Table: "Users", RecordID: user.ID, After: fields(user)}
}

func fields(user store.User) map[string]any {
	return map[string]any{"DisplayName": user.DisplayName, "Mobile": user.Mobile, "Email": user.Email, "CreatedAt": user.CreatedAt}
}

// New is a new user as typed, every text trimmed and the mobile in its one form (MobileOf), called by their email when no name was (NameOf),
// or its refusal: refusalOfDetails' and RefusalOfEmail's. Nothing is kept until Add.
func New(ctx context.Context, read *store.Queries, displayName, mobile, email string, now moment.Moment) (store.User, error) {
	name, phone, address := strings.TrimSpace(displayName), MobileOf(strings.TrimSpace(mobile)), strings.TrimSpace(email)
	if err := refusalOfDetails(ctx, read, name, phone, uuid.Nil); err != nil {
		return store.User{}, err
	}
	if err := RefusalOfEmail(ctx, read, address, uuid.Nil); err != nil {
		return store.User{}, err
	}
	return store.User{ID: uuid.Must(uuid.NewV7()), DisplayName: NameOf(name, address), Mobile: phone, Email: address, CreatedAt: now}, nil
}

// Add keeps a user New made, recorded as created by actor.
func Add(ctx context.Context, q *store.Queries, user store.User, actor uuid.UUID, now moment.Moment) error {
	err := q.AddUser(ctx, store.AddUserParams{ID: user.ID, DisplayName: user.DisplayName, Mobile: user.Mobile, CreatedAt: user.CreatedAt, Email: user.Email, TelegramChat: user.TelegramChat})
	if err != nil {
		return err
	}
	return history.Write(ctx, q, now, actor, historyaction.Create, Created(user))
}
