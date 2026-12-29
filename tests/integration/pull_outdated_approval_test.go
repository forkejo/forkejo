// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	issues_model "forgejo.org/models/issues"
	unit_model "forgejo.org/models/unit"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	api "forgejo.org/modules/structs"
	"forgejo.org/services/forms"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPullRequestApprovalOfOutdatedCommit(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, _ *url.URL) {
		owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		ownerToken := getUserToken(t, owner.Name, auth_model.AccessTokenScopeWriteRepository)
		author := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
		authorToken := getUserToken(t, author.Name, auth_model.AccessTokenScopeWriteRepository)

		repo := forgery.CreateRepository(t, owner, &forgery.CreateRepositoryOptions{Files: forgery.FilesInit{}})
		forgery.EnableRepoUnits(t, repo, unit_model.TypePullRequests)
		repoAPI := "/api/v1/repos/" + repo.FullName()

		MakeRequest(t, NewRequestWithJSON(t, "PUT", repoAPI+"/collaborators/"+author.Name, &api.AddCollaboratorOption{}).AddTokenAuth(ownerToken), http.StatusNoContent)
		MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/branch_protections", &api.CreateBranchProtectionOption{
			RuleName:              "main",
			RequiredApprovals:     1,
			DismissStaleApprovals: true,
		}).AddTokenAuth(ownerToken), http.StatusCreated)

		createFile := func(t *testing.T, name string, options api.FileOptions) string {
			t.Helper()
			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/contents/"+name, &api.CreateFileOptions{
				FileOptions:   options,
				ContentBase64: base64.StdEncoding.EncodeToString([]byte(name)),
			}).AddTokenAuth(authorToken), http.StatusCreated)
			var file api.FileResponse
			DecodeJSON(t, resp, &file)
			return file.Commit.SHA
		}

		outdatedCommitID := createFile(t, "reviewed", api.FileOptions{NewBranchName: "feature"})
		resp := MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/pulls", &api.CreatePullRequestOption{
			Head:  "feature",
			Base:  "main",
			Title: "Outdated approval",
		}).AddTokenAuth(authorToken), http.StatusCreated)
		var pull api.PullRequest
		DecodeJSON(t, resp, &pull)

		createFile(t, "unreviewed", api.FileOptions{BranchName: "feature"})
		// The divergence is updated after the reviews.
		require.Eventually(t, func() bool {
			return unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pull.ID}).CommitsAhead == 2
		}, 10*time.Second, 50*time.Millisecond)

		pullAPI := fmt.Sprintf("%s/pulls/%d", repoAPI, pull.Index)
		MakeRequest(t, NewRequestWithJSON(t, "POST", pullAPI+"/reviews", &api.CreatePullReviewOptions{
			Event:    api.ReviewStateApproved,
			CommitID: outdatedCommitID,
		}).AddTokenAuth(ownerToken), http.StatusOK)

		pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pull.ID})
		review := unittest.AssertExistsAndLoadBean(t, &issues_model.Review{IssueID: pr.IssueID, Type: issues_model.ReviewTypeApprove})
		assert.True(t, review.Official)
		assert.True(t, review.Stale)
		assert.False(t, review.Dismissed)

		require.Eventually(t, func() bool {
			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", pullAPI+"/merge", &forms.MergePullRequestForm{
				Do: "merge",
			}).AddTokenAuth(authorToken), http.StatusMethodNotAllowed)
			return strings.Contains(resp.Body.String(), "Does not have enough approvals")
		}, 10*time.Second, 100*time.Millisecond)
	})
}
