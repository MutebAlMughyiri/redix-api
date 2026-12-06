// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries_test

import ()

// kept uploads a PDF of its own called name as the project's file; it is the file's id.
func (a project) kept(name string) string {
	a.t.Helper()
	code, answer := a.AskWithFile(a.path+"/attachments", name, []byte("%PDF-1.4 "+name), a.token, nil)
	if code >= 300 {
		a.t.Fatalf("keeping %s: %d %v", name, code, answer)
	}
	return answer["id"].(string)
}
