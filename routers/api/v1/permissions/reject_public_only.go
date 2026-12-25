// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package permissions

import "net/http"

func RejectPublicOnly(ctx Context) {
	if ctx.PublicOnly() {
		ctx.Error(http.StatusForbidden, "rejectPublicOnly", "this endpoint is not available for public-only tokens")
	}
}
