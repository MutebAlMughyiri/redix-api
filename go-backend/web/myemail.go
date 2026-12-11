// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/users"
)

// myEmailDialog is My email's first step in the details panel, as the app's dialog asks it: the new email, and Send code.
func (s site) myEmailDialog(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	draw(w, r, http.StatusOK, myEmailForm(p, "", ""))
}

// askToConfirmEmail emails a code to the email typed through auth.Codes.AskToConfirmEmail, the rule the app's route runs, and asks for it. Refused,
// the form says why in the app's words.
func (s site) askToConfirmEmail(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	typed := strings.TrimSpace(r.PostFormValue("email"))
	asked, err := s.Codes.AskToConfirmEmail(r, p.caller, typed)
	refusal, err := codeRefusalOf(err)
	switch {
	case err != nil:
		failed(w)
	case refusal != "":
		draw(w, r, http.StatusOK, myEmailForm(p, typed, refusal))
	default:
		draw(w, r, http.StatusOK, myEmailCodeForm(p, typed))
		_ = http.NewResponseController(w).Flush()
		s.Codes.MailToConfirm(r, asked, p.language)
	}
}

// confirmEmail makes the email the code was sent to the person's through auth.Codes.ConfirmEmail, the rule the app's route runs, and closes the
// details panel, Settings' list showing the new email (findings row 321); refused, its line alone says why in the app's words, so the code's countdown runs on
// (redix-api findings row 508): another account took the email, or the code is not the one sent.
func (s site) confirmEmail(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	typed := r.PostFormValue("email")
	refusal, err := codeRefusalOf(s.Codes.ConfirmEmail(r.Context(), p.caller.Session, typed, westernDigits(r.PostFormValue("code"))))
	if err != nil {
		failed(w)
		return
	}
	if refusal != "" {
		w.Header().Set("HX-Retarget", "[id='myEmail.refusal']")
		w.Header().Set("HX-Reswap", "outerHTML")
		draw(w, r, http.StatusOK, formMessage(p, "myEmail.refusal", refusal))
		return
	}
	s.saidOfMe(w, r, p)
}

// myDetailsDialog is My name and mobile in the details panel, as the app's dialog asks them (UC-010, redix-api #190 R2, D12).
func (s site) myDetailsDialog(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	draw(w, r, http.StatusOK, myDetailsForm(p, p.me.DisplayName, p.me.Mobile, ""))
}

// keepMyDetails keeps the person's own name and mobile through users.EditMine, the rule the app's route runs, and closes the details panel, My
// account showing them; refused, the form says why in the app's words.
func (s site) keepMyDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.working(w, r)
	if !ok {
		return
	}
	name, mobile := r.PostFormValue("name"), westernDigits(r.PostFormValue("mobile"))
	err := s.writer().Run(r.Context(), uuid.Nil, p.caller, func(c changes.Change) error { return users.EditMine(c, name, mobile) })
	refusal, err := refusalOf("users", err)
	switch {
	case err != nil:
		failed(w)
	case refusal != "":
		draw(w, r, http.StatusOK, myDetailsForm(p, name, mobile, refusal))
	default:
		s.saidOfMe(w, r, p)
	}
}

// saidOfMe closes the details panel, My account and its Settings showing the person as they now are.
func (s site) saidOfMe(w http.ResponseWriter, r *http.Request, p page) {
	p, err := s.identify(r, p, p.caller)
	if err != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, meKept(p))
}
