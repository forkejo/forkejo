// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"strconv"
	"testing"

	auth_model "forgejo.org/models/auth"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIForkListTokenLimits(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	fullToken := getUserToken(t, "user5", auth_model.AccessTokenScopeWriteRepository, auth_model.AccessTokenScopeWriteOrganization)
	fork := func(org *string) *api.Repository {
		resp := MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/repo1/forks", &api.CreateForkOption{Organization: org}).AddTokenAuth(fullToken), http.StatusAccepted)
		var repo api.Repository
		DecodeJSON(t, resp, &repo)
		return &repo
	}
	privateOrg, limitedOrg := "privated_org", "limited_org36"
	privateFork := fork(&privateOrg)
	fork(&limitedOrg)
	fork(nil)

	list := func(t *testing.T, url, token string, expectedCount int) map[string]*api.Permission {
		t.Helper()
		req := NewRequest(t, "GET", "/api/v1/repos/"+url)
		if token != "" {
			req.AddTokenAuth(token)
		}
		resp := MakeRequest(t, req, http.StatusOK)
		assert.Equal(t, strconv.Itoa(expectedCount), resp.Header().Get("X-Total-Count"))
		var repos []*api.Repository
		DecodeJSON(t, resp, &repos)
		permissions := make(map[string]*api.Permission, len(repos))
		for _, repo := range repos {
			permissions[repo.FullName] = repo.Permissions
		}
		return permissions
	}
	const forks = "user2/repo1/forks"
	readRepository := []auth_model.AccessTokenScope{auth_model.AccessTokenScopeReadRepository}

	t.Run("Unlimited token", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		permissions := list(t, forks, fullToken, 3)
		require.Len(t, permissions, 3)
		assert.True(t, permissions["user5/repo1"].Admin)
	})

	t.Run("Public-only token", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		token := getUserToken(t, "user5", auth_model.AccessTokenScopePublicOnly, auth_model.AccessTokenScopeReadRepository)
		MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/"+privateFork.FullName).AddTokenAuth(token), http.StatusNotFound)

		permissions := list(t, forks, token, 1)
		require.Len(t, permissions, 1)
		assert.Contains(t, permissions, "user5/repo1")
		assert.Contains(t, list(t, forks+"?page=1&limit=1", token, 1), "user5/repo1")
		assert.Empty(t, list(t, forks+"?page=2&limit=1", token, 1))
	})

	t.Run("Token for a listed fork", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		permissions := list(t, forks, createFineGrainedRepoAccessToken(t, "user5", readRepository, []int64{privateFork.ID}), 2)
		require.Len(t, permissions, 2)
		assert.True(t, permissions[privateFork.FullName].Admin)
		assert.Equal(t, &api.Permission{Pull: true}, permissions["user5/repo1"])
	})

	t.Run("Token for another repository", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		permissions := list(t, forks, createFineGrainedRepoAccessToken(t, "user5", readRepository, []int64{4}), 1)
		require.Len(t, permissions, 1)
		assert.Equal(t, &api.Permission{Pull: true}, permissions["user5/repo1"])
	})

	t.Run("Anonymous", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		permissions := list(t, forks, "", 1)
		require.Len(t, permissions, 1)
		assert.Contains(t, permissions, "user5/repo1")
	})

	t.Run("Private repository", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		const forks = "org19/big_test_private_mirror_6/forks"
		assert.Len(t, list(t, forks, getUserToken(t, "user20", auth_model.AccessTokenScopeReadRepository), 1), 1)
		assert.Empty(t, list(t, forks, createFineGrainedRepoAccessToken(t, "user20", readRepository, []int64{28}), 0))
		assert.Len(t, list(t, forks, createFineGrainedRepoAccessToken(t, "user20", readRepository, []int64{28, 30}), 1), 1)
	})
}
