// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	auth_model "forgejo.org/models/auth"
	git_model "forgejo.org/models/git"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	api "forgejo.org/modules/structs"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepoSyncForkBaseAccess(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		baseRepo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
		baseOwner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: baseRepo.OwnerID})
		baseOwnerToken := getTokenForLoggedInUser(t, loginUser(t, baseOwner.Name), auth_model.AccessTokenScopeWriteRepository)

		forkOwner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 20})
		forkOwnerSession := loginUser(t, forkOwner.Name)
		token := getTokenForLoggedInUser(t, forkOwnerSession, auth_model.AccessTokenScopeWriteRepository)

		forkName := "SyncForkBaseAccess"
		forkLink := fmt.Sprintf("/%s/%s", forkOwner.Name, forkName)
		req := NewRequestWithJSON(t, "POST", fmt.Sprintf("/api/v1/repos/%s/forks", baseRepo.FullName()), &api.CreateForkOption{Name: &forkName}).AddTokenAuth(token)
		MakeRequest(t, req, http.StatusAccepted)
		fork := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{OwnerID: forkOwner.ID, Name: forkName})

		forkCommit := func(t *testing.T) string {
			t.Helper()
			branch, err := git_model.GetBranch(t.Context(), fork.ID, "master")
			require.NoError(t, err)
			return branch.CommitID
		}
		forkCommitBefore := forkCommit(t)

		private := true
		req = NewRequestWithJSON(t, "PATCH", "/api/v1/repos/"+baseRepo.FullName(), &api.EditRepoOption{Private: &private}).AddTokenAuth(baseOwnerToken)
		MakeRequest(t, req, http.StatusOK)
		baseRepo = unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
		require.NoError(t, createOrReplaceFileInBranch(baseOwner, baseRepo, "sync_fork.txt", "master", "Hello"))

		t.Run("Lost access to the base", func(t *testing.T) {
			for _, path := range []string{"sync_fork", "sync_fork/master"} {
				MakeRequest(t, NewRequestf(t, "GET", "/api/v1/repos/%s/%s/%s", forkOwner.Name, forkName, path).AddTokenAuth(token), http.StatusNotFound)
				MakeRequest(t, NewRequestf(t, "POST", "/api/v1/repos/%s/%s/%s", forkOwner.Name, forkName, path).AddTokenAuth(token), http.StatusNotFound)
			}
			assert.Equal(t, forkCommitBefore, forkCommit(t))

			resp := forkOwnerSession.MakeRequest(t, NewRequest(t, "GET", forkLink), http.StatusOK)
			NewHTMLParser(t, resp.Body).AssertElement(t, "#sync_fork_msg", false)

			forkOwnerSession.MakeRequest(t, NewRequestWithValues(t, "POST", forkLink+"/sync_fork", map[string]string{
				"branch": "master",
			}), http.StatusSeeOther)
			assert.Equal(t, forkCommitBefore, forkCommit(t))
		})

		permission := "read"
		req = NewRequestWithJSON(t, "PUT", fmt.Sprintf("/api/v1/repos/%s/collaborators/%s", baseRepo.FullName(), forkOwner.Name), &api.AddCollaboratorOption{Permission: &permission}).AddTokenAuth(baseOwnerToken)
		MakeRequest(t, req, http.StatusNoContent)

		t.Run("Collaborator on the base", func(t *testing.T) {
			resp := MakeRequest(t, NewRequestf(t, "GET", "/api/v1/repos/%s/%s/sync_fork/master", forkOwner.Name, forkName).AddTokenAuth(token), http.StatusOK)
			var syncForkInfo api.SyncForkInfo
			DecodeJSON(t, resp, &syncForkInfo)
			assert.True(t, syncForkInfo.Allowed)

			MakeRequest(t, NewRequestf(t, "POST", "/api/v1/repos/%s/%s/sync_fork/master", forkOwner.Name, forkName).AddTokenAuth(token), http.StatusNoContent)
			assert.Equal(t, syncForkInfo.BaseCommit, forkCommit(t))
		})
	})
}
