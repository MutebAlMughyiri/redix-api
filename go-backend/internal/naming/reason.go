// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package naming

import (
	"strings"
	"unicode/utf8"
)

// ReasonMaxLength is the longest reason given: a rejection's, a project's, an entry's or a request's, or a permission request's own (redix-api
// #107 R4). The API's check, and the number the web's fields hold the browser to and the app reads (redix-api #107 R8).
const ReasonMaxLength = 500

// Reason is sent as a reason keeps it, trimmed, and the code refusing it: reasonRequired for none, invalidReason past ReasonMaxLength
// letters, empty while it may be kept (redix-api #107 R4).
func Reason(sent string) (string, string) {
	reason := strings.TrimSpace(sent)
	switch {
	case reason == "":
		return "", "reasonRequired"
	case utf8.RuneCountInString(reason) > ReasonMaxLength:
		return "", "invalidReason"
	}
	return reason, ""
}
