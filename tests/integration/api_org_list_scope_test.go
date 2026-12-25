// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
)

func TestAPIOrgListTokenScope(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	list := func(t *testing.T, token string) []*api.Organization {
		t.Helper()
		resp := MakeRequest(t, NewRequest(t, "GET", "/api/v1/orgs").AddTokenAuth(token), http.StatusOK)
		var orgs []*api.Organization
		DecodeJSON(t, resp, &orgs)
		return orgs
	}

	for name, token := range map[string]string{
		"Site administrator":  getUserToken(t, "user1", auth_model.AccessTokenScopeReadRepository),
		"User":                getUserToken(t, "user2", auth_model.AccessTokenScopeReadRepository, auth_model.AccessTokenScopeWriteUser),
		"Specific repository": createFineGrainedRepoAccessToken(t, "user2", []auth_model.AccessTokenScope{auth_model.AccessTokenScopeReadRepository}, []int64{1}),
	} {
		t.Run(name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()
			resp := MakeRequest(t, NewRequest(t, "GET", "/api/v1/orgs").AddTokenAuth(token), http.StatusForbidden)
			assert.Contains(t, resp.Body.String(), "token does not have at least one of required scope(s): [read:organization]")
		})
	}

	t.Run("Organization scope", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		assert.Len(t, list(t, getUserToken(t, "user1", auth_model.AccessTokenScopeReadOrganization)), 12)

		orgs := list(t, getUserToken(t, "user1", auth_model.AccessTokenScopePublicOnly, auth_model.AccessTokenScopeReadOrganization))
		assert.Len(t, orgs, 8)
		for _, org := range orgs {
			assert.Equal(t, "public", org.Visibility)
		}
	})

	t.Run("No scope", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		var orgs []*api.Organization
		DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", "/api/v1/orgs"), http.StatusOK), &orgs)
		assert.Len(t, orgs, 8)
		DecodeJSON(t, MakeRequest(t, NewRequest(t, "GET", "/api/v1/orgs").AddBasicAuth("user1"), http.StatusOK), &orgs)
		assert.Len(t, orgs, 12)
	})
}
