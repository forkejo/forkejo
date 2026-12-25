// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"strconv"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/organization"
	"forgejo.org/models/unittest"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
)

func TestAPITeamPublicOnlyToken(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	const (
		publicOnly        = auth_model.AccessTokenScopePublicOnly
		readOrganization  = auth_model.AccessTokenScopeReadOrganization
		writeOrganization = auth_model.AccessTokenScopeWriteOrganization
		readUser          = auth_model.AccessTokenScopeReadUser
	)

	t.Run("Read", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		token := getUserToken(t, "user5", publicOnly, readOrganization)
		oauth2Token := createOAuth2Token(t, loginUser(t, "user5"), []auth_model.AccessTokenScope{publicOnly, readOrganization})
		// team 17 belongs to a private organization, team 20 to a limited one
		for _, path := range []string{"17", "17/members", "17/members/user5", "17/repos", "17/activities/feeds", "20"} {
			for _, token := range []string{token, oauth2Token} {
				resp := MakeRequest(t, NewRequest(t, "GET", "/api/v1/teams/"+path).AddTokenAuth(token), http.StatusForbidden)
				assert.Contains(t, resp.Body.String(), "token scope is limited to public orgs", path)
			}
		}
		for _, path := range []string{"3", "3/members", "3/repos"} {
			MakeRequest(t, NewRequest(t, "GET", "/api/v1/teams/"+path).AddTokenAuth(token), http.StatusOK)
		}
		MakeRequest(t, NewRequest(t, "GET", "/api/v1/teams/17").AddTokenAuth(getUserToken(t, "user5", readOrganization)), http.StatusOK)
	})

	t.Run("Write", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		token := getUserToken(t, "user1", publicOnly, writeOrganization)
		member := &organization.TeamUser{TeamID: 18, UID: 5}
		for _, req := range []*RequestWrapper{
			NewRequest(t, "PUT", "/api/v1/teams/18/members/user5"),
			NewRequestWithJSON(t, "PATCH", "/api/v1/teams/18", &api.EditTeamOption{Name: "renamed"}),
			NewRequest(t, "DELETE", "/api/v1/teams/18"),
		} {
			resp := MakeRequest(t, req.AddTokenAuth(token), http.StatusForbidden)
			assert.Contains(t, resp.Body.String(), "token scope is limited to public orgs")
		}
		unittest.AssertNotExistsBean(t, member)

		token = getUserToken(t, "user1", writeOrganization)
		MakeRequest(t, NewRequest(t, "PUT", "/api/v1/teams/18/members/user5").AddTokenAuth(token), http.StatusNoContent)
		unittest.AssertExistsAndLoadBean(t, member)
		MakeRequest(t, NewRequest(t, "DELETE", "/api/v1/teams/18/members/user5").AddTokenAuth(token), http.StatusNoContent)
	})

	t.Run("Not an owner", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		edit := &api.EditTeamOption{Name: "renamed"}
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", "/api/v1/teams/17", edit).AddTokenAuth(getUserToken(t, "user5", writeOrganization)), http.StatusForbidden)
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", "/api/v1/teams/17", edit).AddTokenAuth(getUserToken(t, "user4", writeOrganization)), http.StatusNotFound)
	})

	list := func(t *testing.T, path, token string) []int64 {
		t.Helper()
		resp := MakeRequest(t, NewRequest(t, "GET", "/api/v1"+path).AddTokenAuth(token), http.StatusOK)
		var items []struct {
			ID int64 `json:"id"`
		}
		DecodeJSON(t, resp, &items)
		assert.Equal(t, strconv.Itoa(len(items)), resp.Header().Get("X-Total-Count"))
		ids := make([]int64, len(items))
		for i := range items {
			ids[i] = items[i].ID
		}
		return ids
	}

	t.Run("Lists", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		token := getUserToken(t, "user5", readUser, readOrganization)
		publicOnlyToken := getUserToken(t, "user5", publicOnly, readUser, readOrganization)
		assert.ElementsMatch(t, []int64{3, 4, 17, 20}, list(t, "/user/teams", token))
		assert.ElementsMatch(t, []int64{3, 4}, list(t, "/user/teams", publicOnlyToken))
		for _, path := range []string{"/user/orgs", "/users/user5/orgs"} {
			assert.ElementsMatch(t, []int64{6, 7, 23, 36}, list(t, path, token))
			assert.ElementsMatch(t, []int64{6, 7}, list(t, path, publicOnlyToken))
		}
	})
}
