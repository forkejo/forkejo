// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/setting"
	api "forgejo.org/modules/structs"
	"forgejo.org/modules/test"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/require"
)

func TestAPIPushMirrorLocalPath(t *testing.T) {
	defer tests.PrepareTestEnv(t)()
	defer test.MockVariableValue(&setting.ImportLocalPaths, true)()

	admin := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 1})
	adminToken := getUserToken(t, "user1", auth_model.AccessTokenScopeWriteRepository)
	userToken := getUserToken(t, "user2", auth_model.AccessTokenScopeWriteRepository)

	adminRepo := forgery.CreateRepository(t, admin, nil)
	permission := "admin"
	MakeRequest(t, NewRequestWithJSON(t, "PUT", fmt.Sprintf("/api/v1/repos/%s/collaborators/user2", adminRepo.FullName()), &api.AddCollaboratorOption{
		Permission: &permission,
	}).AddTokenAuth(adminToken), http.StatusNoContent)

	target := t.TempDir()
	require.NoError(t, git.InitRepository(t.Context(), target, true, git.Sha1ObjectFormat.Name()))

	add := func(t *testing.T, repo *repo_model.Repository, token, address string, expectedStatus int) {
		t.Helper()
		mirrors := unittest.GetCount(t, &repo_model.PushMirror{RepoID: repo.ID})
		MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("/api/v1/repos/%s/push_mirrors", repo.FullName()), &api.CreatePushMirrorOption{
			RemoteAddress: address,
			Interval:      "8h",
		}).AddTokenAuth(token), expectedStatus)
		if expectedStatus == http.StatusOK {
			mirrors++
		}
		unittest.AssertCount(t, &repo_model.PushMirror{RepoID: repo.ID}, mirrors)
	}

	t.Run("Caller without permission", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		add(t, adminRepo, userToken, target, http.StatusUnauthorized)
		add(t, adminRepo, userToken, "file://"+target, http.StatusUnauthorized)
	})

	t.Run("Caller with permission", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		add(t, adminRepo, adminToken, target, http.StatusOK)
		add(t, unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1}), adminToken, target, http.StatusOK)
		add(t, unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 3}), userToken, target, http.StatusUnauthorized)

		_, err := db.GetEngine(t.Context()).ID(2).Cols("allow_import_local").Update(&user_model.User{AllowImportLocal: true})
		require.NoError(t, err)
		add(t, adminRepo, userToken, target, http.StatusOK)
		add(t, unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 3}), userToken, target, http.StatusOK)
	})

	t.Run("Local paths disabled", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()
		defer test.MockVariableValue(&setting.ImportLocalPaths, false)()
		add(t, adminRepo, adminToken, target, http.StatusUnauthorized)
	})
}
