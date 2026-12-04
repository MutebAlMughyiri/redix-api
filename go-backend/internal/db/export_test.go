// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package db

import "context"

// UpTo runs the migrations up to release, so a migration's test sees what it left and nothing after it.
func (s Scratch) UpTo(ctx context.Context, release int64) error {
	_, err := s.migrations.UpTo(ctx, release)
	return err
}
