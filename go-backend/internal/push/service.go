// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package push

// Service is how a phone is reached: Firebase Cloud Messaging on a phone with Google's services, Huawei Push Kit on one without (R2, D7).
type Service int64

// The services, numbered as lk_push_service numbers them.
const (
	Firebase Service = iota
	Huawei
)
