// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/lfs"
	api "forgejo.org/modules/structs"
	"forgejo.org/services/forms"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAdminPublicOnlyToken(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		const (
			publicOnly      = auth_model.AccessTokenScopePublicOnly
			writeRepository = auth_model.AccessTokenScopeWriteRepository
		)
		publicOnlyToken := getUserToken(t, "user1", publicOnly, writeRepository, auth_model.AccessTokenScopeWriteUser, auth_model.AccessTokenScopeWriteOrganization, auth_model.AccessTokenScopeWriteIssue)
		oauth2Token := createOAuth2Token(t, loginUser(t, "user1"), []auth_model.AccessTokenScope{publicOnly, writeRepository, auth_model.AccessTokenScopeWriteUser})
		token := getUserToken(t, "user1", writeRepository)

		files := 0
		createFile := func(t *testing.T, repo, token string, expectedStatus int) {
			t.Helper()
			files++
			MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("/api/v1/repos/%s/contents/file-%d.txt", repo, files), &api.CreateFileOptions{
				FileOptions:   api.FileOptions{BranchName: "master", Message: "add a file"},
				ContentBase64: base64.StdEncoding.EncodeToString([]byte("content")),
			}).AddTokenAuth(token), expectedStatus)
		}
		batch := func(t *testing.T, repo, operation, token string, expectedStatus int) {
			t.Helper()
			req := NewRequestWithJSON(t, "POST", fmt.Sprintf("/%s.git/info/lfs/objects/batch", repo), &lfs.BatchRequest{
				Operation: operation,
				Objects:   []lfs.Pointer{{Oid: "83de2e488b89a0aa1c97496b888120a28b0c1e15463a4adb8405578c540f36d4", Size: 6}},
			}).SetHeader("Accept", lfs.AcceptHeader).SetHeader("Content-Type", lfs.MediaType)
			req.SetBasicAuth("any", token)
			MakeRequest(t, req, expectedStatus)
		}
		clone := func(t *testing.T, repo, token string) string {
			t.Helper()
			remote := *u
			remote.User = url.UserPassword("token", token)
			remote.Path = "/" + repo + ".git"
			dir := t.TempDir()
			doGitClone(dir, &remote)(t)
			doGitAddSomeCommits(dir, "master")(t)
			return dir
		}

		t.Run("No role in the repository", func(t *testing.T) {
			for _, token := range []string{publicOnlyToken, oauth2Token} {
				createFile(t, "user2/repo1", token, http.StatusForbidden)
				MakeRequest(t, NewRequest(t, "DELETE", "/api/v1/repos/user5/repo4").AddTokenAuth(token), http.StatusForbidden)
				MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/repo1/branches", &api.CreateBranchRepoOption{BranchName: "new-branch"}).AddTokenAuth(token), http.StatusForbidden)
				MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/repo1/tags", &api.CreateTagOption{TagName: "new-tag"}).AddTokenAuth(token), http.StatusForbidden)
				batch(t, "user2/repo1", "upload", token, http.StatusUnauthorized)
				batch(t, "user2/repo1", "download", token, http.StatusOK)

				dir := clone(t, "user2/repo1", token)
				doGitPushTestRepositoryFail(t, dir, "origin", "HEAD:refs/heads/master")
				doGitPushTestRepositoryFail(t, dir, "origin", "HEAD:refs/heads/new-branch")
				doGitPushTestRepositoryFail(t, dir, "origin", "HEAD:refs/tags/new-tag")
				doGitPushTestRepositoryFail(t, dir, "origin", "HEAD:refs/for/master/topic")
			}
			unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 4})
			MakeRequest(t, NewRequestWithJSON(t, "PATCH", "/api/v1/repos/user2/repo1/issues/4", map[string]string{"title": "changed"}).AddTokenAuth(publicOnlyToken), http.StatusForbidden)

			resp := MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/user2/repo1").AddTokenAuth(publicOnlyToken), http.StatusOK)
			var repo api.Repository
			DecodeJSON(t, resp, &repo)
			assert.Equal(t, &api.Permission{Pull: true}, repo.Permissions)
			MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/user2/repo2").AddTokenAuth(publicOnlyToken), http.StatusNotFound)
		})

		t.Run("Pull request in an own fork", func(t *testing.T) {
			ownerToken := getUserToken(t, "user2", writeRepository)
			MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/repo1/forks", &api.CreateForkOption{}).AddTokenAuth(publicOnlyToken), http.StatusAccepted)
			MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/repo1/contents/feature.txt", &api.CreateFileOptions{
				FileOptions:   api.FileOptions{BranchName: "master", NewBranchName: "new-feature", Message: "add a feature"},
				ContentBase64: base64.StdEncoding.EncodeToString([]byte("content")),
			}).AddTokenAuth(ownerToken), http.StatusCreated)

			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user1/repo1/pulls", &api.CreatePullRequestOption{
				Head: "user2:new-feature", Base: "master", Title: "take the feature",
			}).AddTokenAuth(publicOnlyToken), http.StatusCreated)
			var pull api.PullRequest
			DecodeJSON(t, resp, &pull)
			pullPath := fmt.Sprintf("/api/v1/repos/user1/repo1/pulls/%d", pull.Index)

			allow := true
			MakeRequest(t, NewRequestWithJSON(t, "PATCH", pullPath, &api.EditPullRequestOption{AllowMaintainerEdit: &allow}).AddTokenAuth(publicOnlyToken), http.StatusForbidden)
			MakeRequest(t, NewRequest(t, "POST", pullPath+"/update").AddTokenAuth(publicOnlyToken), http.StatusForbidden)

			require.Eventually(t, func() bool {
				return unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pull.ID}).Status == issues_model.PullRequestStatusMergeable
			}, 10*time.Second, 50*time.Millisecond)
			MakeRequest(t, NewRequestWithJSON(t, "POST", pullPath+"/merge", &forms.MergePullRequestForm{
				Do: string(repo_model.MergeStyleMerge), DeleteBranchAfterMerge: true,
			}).AddTokenAuth(publicOnlyToken), http.StatusForbidden)
			assert.True(t, unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pull.ID}).HasMerged)
			MakeRequest(t, NewRequest(t, "GET", "/api/v1/repos/user2/repo1/branches/new-feature"), http.StatusOK)
		})

		t.Run("Other tokens", func(t *testing.T) {
			createFile(t, "user2/repo1", token, http.StatusCreated)
			createFile(t, "user2/repo2", token, http.StatusCreated)
			batch(t, "user2/repo2", "upload", token, http.StatusOK)
			dir := clone(t, "user2/repo1", token)
			doGitPushTestRepository(dir, "origin", "HEAD:refs/heads/admin-branch")(t)
			doGitPushTestRepository(dir, "origin", "HEAD:refs/for/master/admin-topic")(t)

			specificRepoToken := createFineGrainedRepoAccessToken(t, "user1", []auth_model.AccessTokenScope{writeRepository}, []int64{2})
			createFile(t, "user2/repo2", specificRepoToken, http.StatusCreated)
			createFile(t, "user2/repo1", specificRepoToken, http.StatusForbidden)
			batch(t, "user2/repo2", "upload", specificRepoToken, http.StatusOK)
		})

		t.Run("Write access to the repository", func(t *testing.T) {
			permission := "write"
			MakeRequest(t, NewRequestWithJSON(t, "PUT", "/api/v1/repos/user2/repo1/collaborators/user1", &api.AddCollaboratorOption{Permission: &permission}).
				AddTokenAuth(getUserToken(t, "user2", writeRepository)), http.StatusNoContent)
			createFile(t, "user2/repo1", publicOnlyToken, http.StatusCreated)
			batch(t, "user2/repo1", "upload", publicOnlyToken, http.StatusOK)
			doGitPushTestRepository(clone(t, "user2/repo1", publicOnlyToken), "origin", "HEAD:refs/heads/collaborator-branch")(t)
			MakeRequest(t, NewRequest(t, "DELETE", "/api/v1/repos/user2/repo1").AddTokenAuth(publicOnlyToken), http.StatusForbidden)
		})
	})
}
