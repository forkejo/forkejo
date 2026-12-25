// Copyright 2026 The Forkejo Authors.
// SPDX-License-Identifier: GPL-3.0-or-later

package tests

import (
	auth_model "forgejo.org/models/auth"
	apiv1_permissions "forgejo.org/routers/api/v1/permissions"
)

var _ = registerFunctionTest(apiv1_permissions.RejectPublicOnly, functionTest{
	testCases: []*testCase{
		{
			// pass because the token isn't limited to public resources
			data: newTestData(map[string]string{}, newSharedData().
				SetDoer(),
			),
		},
		{
			// fail because the token is limited to public resources
			data: newTestData(map[string]string{}, newSharedData().
				SetDoer().
				SetDoerScope(string(auth_model.AccessTokenScopePublicOnly)),
			),
			error: "not available for public-only tokens",
		},
	},
	sequenceFilter: []string{
		"APIAuthorization",
		"RejectPublicOnly",
	},
})
