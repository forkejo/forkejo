// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/organization"
	"forgejo.org/models/unittest"
	webhook_model "forgejo.org/models/webhook"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
)

func TestAPIOwnerHooksPublicOnlyToken(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	const publicOnly = auth_model.AccessTokenScopePublicOnly
	oauth2Token := createOAuth2Token(t, loginUser(t, "user2"), []auth_model.AccessTokenScope{publicOnly, auth_model.AccessTokenScopeWriteUser, auth_model.AccessTokenScopeWriteOrganization})

	for _, owner := range []struct {
		name, path string
		id         int64
		scope      auth_model.AccessTokenScope
	}{
		{"User", "/api/v1/user/hooks", 2, auth_model.AccessTokenScopeWriteUser},
		{"Organization", "/api/v1/orgs/org3/hooks", 3, auth_model.AccessTokenScopeWriteOrganization},
	} {
		t.Run(owner.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()
			create := func(token string, expectedStatus int) *api.Hook {
				t.Helper()
				resp := MakeRequest(t, NewRequestWithJSON(t, "POST", owner.path, &api.CreateHookOption{
					Type:   "forgejo",
					Config: api.CreateHookOptionConfig{"url": "http://example.com/original", "content_type": "json"},
					Events: []string{"push"},
				}).AddTokenAuth(token), expectedStatus)
				if expectedStatus != http.StatusCreated {
					return nil
				}
				var hook api.Hook
				DecodeJSON(t, resp, &hook)
				return &hook
			}
			edit := &api.EditHookOption{Config: map[string]string{"url": "http://example.com/changed"}}

			token := getUserToken(t, "user2", owner.scope)
			hook := create(token, http.StatusCreated)
			hooks := unittest.GetCount(t, &webhook_model.Webhook{OwnerID: owner.id})
			hookPath := fmt.Sprintf("%s/%d", owner.path, hook.ID)

			for _, publicOnlyToken := range []string{getUserToken(t, "user2", publicOnly, owner.scope), oauth2Token} {
				MakeRequest(t, NewRequest(t, "GET", owner.path).AddTokenAuth(publicOnlyToken), http.StatusForbidden)
				MakeRequest(t, NewRequest(t, "GET", hookPath).AddTokenAuth(publicOnlyToken), http.StatusForbidden)
				create(publicOnlyToken, http.StatusForbidden)
				MakeRequest(t, NewRequestWithJSON(t, "PATCH", hookPath, edit).AddTokenAuth(publicOnlyToken), http.StatusForbidden)
				MakeRequest(t, NewRequest(t, "DELETE", hookPath).AddTokenAuth(publicOnlyToken), http.StatusForbidden)
			}
			unittest.AssertCount(t, &webhook_model.Webhook{OwnerID: owner.id}, hooks)
			assert.Equal(t, "http://example.com/original", unittest.AssertExistsAndLoadBean(t, &webhook_model.Webhook{ID: hook.ID}).URL)

			MakeRequest(t, NewRequest(t, "GET", owner.path).AddTokenAuth(token), http.StatusOK)
			MakeRequest(t, NewRequest(t, "GET", hookPath).AddTokenAuth(token), http.StatusOK)
			MakeRequest(t, NewRequestWithJSON(t, "PATCH", hookPath, edit).AddTokenAuth(token), http.StatusOK)
			MakeRequest(t, NewRequest(t, "DELETE", hookPath).AddTokenAuth(token), http.StatusNoContent)
		})
	}
}

func TestAPIOrgOwnerPublicOnlyToken(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	token := getUserToken(t, "user2", auth_model.AccessTokenScopePublicOnly, auth_model.AccessTokenScopeWriteOrganization)
	member := &organization.TeamUser{TeamID: 1, UID: 5}

	MakeRequest(t, NewRequest(t, "PUT", "/api/v1/teams/1/members/user5").AddTokenAuth(token), http.StatusForbidden)
	unittest.AssertNotExistsBean(t, member)
	MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/orgs/org3/teams", &api.CreateTeamOption{
		Name:       "new-team",
		Permission: "read",
		Units:      []string{"repo.code"},
	}).AddTokenAuth(token), http.StatusForbidden)

	for _, path := range []string{"/orgs/org3", "/orgs/org3/members", "/orgs/org3/teams", "/teams/1", "/teams/1/members"} {
		MakeRequest(t, NewRequest(t, "GET", "/api/v1"+path).AddTokenAuth(token), http.StatusOK)
	}
	MakeRequest(t, NewRequest(t, "PUT", "/api/v1/orgs/org3/public_members/user2").AddTokenAuth(token), http.StatusNoContent)

	MakeRequest(t, NewRequest(t, "PUT", "/api/v1/teams/1/members/user5").
		AddTokenAuth(getUserToken(t, "user2", auth_model.AccessTokenScopeWriteOrganization)), http.StatusNoContent)
	unittest.AssertExistsAndLoadBean(t, member)
}
