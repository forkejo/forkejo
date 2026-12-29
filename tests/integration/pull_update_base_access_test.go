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
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPullUpdateBaseAccess(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		org := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 3})
		orgOwner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		orgOwnerToken := getTokenForLoggedInUser(t, loginUser(t, orgOwner.Name), auth_model.AccessTokenScopeWriteOrganization)
		baseRepo := forgery.CreateRepository(t, org, &forgery.CreateRepositoryOptions{
			Files:     forgery.FilesInit{},
			IsPrivate: true,
		})

		contributor := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 5})
		contributorSession := loginUser(t, contributor.Name)
		contributorToken := getTokenForLoggedInUser(t, contributorSession, auth_model.AccessTokenScopeWriteRepository)

		withCode := map[string]string{"repo.code": "read", "repo.pulls": "read"}
		withoutCode := map[string]string{"repo.pulls": "read"}

		req := NewRequestWithJSON(t, "POST", fmt.Sprintf("/api/v1/orgs/%s/teams", org.Name), &api.CreateTeamOption{
			Name:                    "contributors",
			IncludesAllRepositories: true,
			Permission:              "read",
			UnitsMap:                withCode,
		}).AddTokenAuth(orgOwnerToken)
		var team api.Team
		DecodeJSON(t, MakeRequest(t, req, http.StatusCreated), &team)
		req = NewRequestf(t, "PUT", "/api/v1/teams/%d/members/%s", team.ID, contributor.Name).AddTokenAuth(orgOwnerToken)
		MakeRequest(t, req, http.StatusNoContent)

		forkName := "pull-update-base-access"
		req = NewRequestWithJSON(t, "POST", fmt.Sprintf("/api/v1/repos/%s/forks", baseRepo.FullName()), &api.CreateForkOption{Name: &forkName}).AddTokenAuth(contributorToken)
		MakeRequest(t, req, http.StatusAccepted)
		fork := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{OwnerID: contributor.ID, Name: forkName})

		require.NoError(t, createOrReplaceFileInBranch(orgOwner, baseRepo, "base.txt", "main", "base"))
		require.NoError(t, createOrReplaceFileInBranch(contributor, fork, "fork.txt", "main", "fork"))

		req = NewRequestWithJSON(t, "POST", fmt.Sprintf("/api/v1/repos/%s/pulls", baseRepo.FullName()), &api.CreatePullRequestOption{
			Title: "Update needs access to the base",
			Base:  "main",
			Head:  contributor.Name + ":main",
		}).AddTokenAuth(contributorToken)
		var pull api.PullRequest
		DecodeJSON(t, MakeRequest(t, req, http.StatusCreated), &pull)

		forkCommit := func(t *testing.T) string {
			t.Helper()
			branch, err := git_model.GetBranch(t.Context(), fork.ID, "main")
			require.NoError(t, err)
			return branch.CommitID
		}
		update := func(t *testing.T, units map[string]string) {
			t.Helper()
			req := NewRequestWithJSON(t, "PATCH", fmt.Sprintf("/api/v1/teams/%d", team.ID), &api.EditTeamOption{UnitsMap: units}).AddTokenAuth(orgOwnerToken)
			MakeRequest(t, req, http.StatusOK)
			contributorSession.MakeRequest(t, NewRequestf(t, "POST", "/%s/pulls/%d/update", baseRepo.FullName(), pull.Index), http.StatusSeeOther)
		}
		forkCommitBefore := forkCommit(t)

		update(t, withoutCode)
		assert.Equal(t, forkCommitBefore, forkCommit(t))

		update(t, withCode)
		assert.NotEqual(t, forkCommitBefore, forkCommit(t))
	})
}
