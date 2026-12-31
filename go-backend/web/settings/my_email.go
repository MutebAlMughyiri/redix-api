// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package settings

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// myEmailDialog is My email's first step in the details panel, as the app's dialog asks it: the new email, and Send code.
func (s site) myEmailDialog(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shell.Draw(w, r, http.StatusOK, myEmailForm(p, "", ""))
}

// askToConfirmEmail emails a code to the email typed through auth.Codes.AskToConfirmEmail, the rule the app's route runs, and asks for it. Refused,
// the form says why in the app's words.
func (s site) askToConfirmEmail(w http.ResponseWriter, r *http.Request, p shell.Page) {
	typed := strings.TrimSpace(r.PostFormValue("email"))
	asked, err := s.Codes.AskToConfirmEmail(r, p.Caller, typed)
	refusal, err := shell.RefusalOf("signIn", err)
	switch {
	case err != nil:
		shell.Failed(w, r, err)
	case refusal != "":
		shell.Draw(w, r, http.StatusOK, myEmailForm(p, typed, refusal))
	default:
		shell.Draw(w, r, http.StatusOK, myEmailCodeForm(p, typed))
		_ = http.NewResponseController(w).Flush()
		s.Codes.MailToConfirm(r, asked, p.Language)
	}
}

// confirmEmail makes the email the code was sent to the person's through auth.Codes.ConfirmEmail, the rule the app's route runs, and closes the
// details panel, Settings' list showing the new email (findings row 321); refused, its line alone says why in the app's words, so the code's countdown runs on
// (redix-api findings row 508): another account took the email, or the code is not the one sent.
func (s site) confirmEmail(w http.ResponseWriter, r *http.Request, p shell.Page) {
	typed := r.PostFormValue("email")
	refusal, err := shell.RefusalOf("signIn", s.Codes.ConfirmEmail(r.Context(), p.Caller.Session, typed, spelling.WesternDigits(r.PostFormValue("code"))))
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	if refusal != "" {
		w.Header().Set("HX-Retarget", "[id='myEmail.refusal']")
		w.Header().Set("HX-Reswap", "outerHTML")
		shell.Draw(w, r, http.StatusOK, shell.FormMessage(p, "myEmail.refusal", refusal))
		return
	}
	s.saidOfMe(w, r, p)
}

// myDetailsDialog is My name and mobile in the details panel, as the app's dialog asks them (UC-010, redix-api #190 R2, D12).
func (s site) myDetailsDialog(w http.ResponseWriter, r *http.Request, p shell.Page) {
	shell.Draw(w, r, http.StatusOK, myDetailsForm(p, p.Me.DisplayName, p.Me.Mobile, ""))
}

// keepMyDetails keeps the person's own name and mobile through users.EditMine, the rule the app's route runs, and closes the details panel, My
// account showing them; refused, the form says why in the app's words.
func (s site) keepMyDetails(w http.ResponseWriter, r *http.Request, p shell.Page) {
	name, mobile := r.PostFormValue("name"), spelling.WesternDigits(r.PostFormValue("mobile"))
	err := s.Writer().Run(r.Context(), uuid.Nil, p.Caller, func(c changes.Change) error { return users.EditMine(c, name, mobile) })
	refusal, err := shell.RefusalOf("users", err)
	switch {
	case err != nil:
		shell.Failed(w, r, err)
	case refusal != "":
		shell.Draw(w, r, http.StatusOK, myDetailsForm(p, name, mobile, refusal))
	default:
		s.saidOfMe(w, r, p)
	}
}

// saidOfMe closes the details panel, My account and its Settings showing the person as they now are.
func (s site) saidOfMe(w http.ResponseWriter, r *http.Request, p shell.Page) {
	p, err := s.Identify(r, p, p.Caller)
	if err != nil {
		shell.Failed(w, r, err)
		return
	}
	shell.Draw(w, r, http.StatusOK, meKept(p))
}
