// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	issues_model "forgejo.org/models/issues"
	pull_model "forgejo.org/models/pull"
	repo_model "forgejo.org/models/repo"
	unit_model "forgejo.org/models/unit"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	api "forgejo.org/modules/structs"
	"forgejo.org/services/forms"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPullRequestRetargetApprovals(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, _ *url.URL) {
		owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		ownerToken := getUserToken(t, owner.Name, auth_model.AccessTokenScopeWriteRepository)
		author := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
		authorSession := loginUser(t, author.Name)
		authorToken := getTokenForLoggedInUser(t, authorSession, auth_model.AccessTokenScopeWriteRepository)

		repo := forgery.CreateRepository(t, owner, &forgery.CreateRepositoryOptions{Files: forgery.FilesInit{}})
		forgery.EnableRepoUnits(t, repo, unit_model.TypePullRequests)
		repoAPI := "/api/v1/repos/" + repo.FullName()

		MakeRequest(t, NewRequestWithJSON(t, "PUT", repoAPI+"/collaborators/"+author.Name, &api.AddCollaboratorOption{}).AddTokenAuth(ownerToken), http.StatusNoContent)
		MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/branches", &api.CreateBranchRepoOption{
			BranchName:    "release",
			OldBranchName: "main",
		}).AddTokenAuth(ownerToken), http.StatusCreated)
		MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/branch_protections", &api.CreateBranchProtectionOption{
			RuleName:             "main",
			RequiredApprovals:    1,
			IgnoreStaleApprovals: true,
		}).AddTokenAuth(ownerToken), http.StatusCreated)
		MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/branch_protections", &api.CreateBranchProtectionOption{
			RuleName:              "release",
			RequiredApprovals:     1,
			DismissStaleApprovals: true,
		}).AddTokenAuth(ownerToken), http.StatusCreated)

		createFile := func(t *testing.T, name, branch, newBranch string) {
			t.Helper()
			MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/contents/"+name, &api.CreateFileOptions{
				FileOptions:   api.FileOptions{BranchName: branch, NewBranchName: newBranch},
				ContentBase64: base64.StdEncoding.EncodeToString([]byte(name)),
			}).AddTokenAuth(authorToken), http.StatusCreated)
		}
		approve := func(t *testing.T, pr *issues_model.PullRequest) {
			t.Helper()
			MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/reviews", repoAPI, pr.Index), &api.CreatePullReviewOptions{
				Event: api.ReviewStateApproved,
			}).AddTokenAuth(ownerToken), http.StatusOK)
		}
		createApprovedPull := func(t *testing.T, head, base string) *issues_model.PullRequest {
			t.Helper()
			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/pulls", &api.CreatePullRequestOption{
				Head:  head,
				Base:  base,
				Title: head,
			}).AddTokenAuth(authorToken), http.StatusCreated)
			var pull api.PullRequest
			DecodeJSON(t, resp, &pull)
			pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pull.ID})
			approve(t, pr)
			return pr
		}
		// createStackedPull creates an approved pull request to an unprotected branch with a commit that nobody reviewed.
		createStackedPull := func(t *testing.T, name string) *issues_model.PullRequest {
			t.Helper()
			createFile(t, name+"-unreviewed", "main", name+"-base")
			createFile(t, name+"-reviewed", name+"-base", name)
			return createApprovedPull(t, name, name+"-base")
		}
		retarget := func(t *testing.T, pr *issues_model.PullRequest, base string) {
			t.Helper()
			MakeRequest(t, NewRequestWithJSON(t, "PATCH", fmt.Sprintf("%s/pulls/%d", repoAPI, pr.Index), &api.EditPullRequestOption{
				Base: base,
			}).AddTokenAuth(authorToken), http.StatusCreated)
		}
		merge := func(t *testing.T, pr *issues_model.PullRequest, expectedStatus int) string {
			t.Helper()
			var resp *httptest.ResponseRecorder
			for range 50 {
				resp = MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/merge", repoAPI, pr.Index), &forms.MergePullRequestForm{
					Do:                     "merge",
					DeleteBranchAfterMerge: true,
				}).AddTokenAuth(authorToken), NoExpectedStatus)
				if !strings.Contains(resp.Body.String(), "Please try again later") {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			assert.Equal(t, expectedStatus, resp.Code)
			return resp.Body.String()
		}
		assertNotApproved := func(t *testing.T, pr *issues_model.PullRequest, base string, dismissed bool) {
			t.Helper()
			unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pr.ID, BaseBranch: base})
			review := unittest.AssertExistsAndLoadBean(t, &issues_model.Review{IssueID: pr.IssueID, Type: issues_model.ReviewTypeApprove})
			assert.True(t, review.Stale)
			assert.Equal(t, dismissed, review.Dismissed)
			assert.Contains(t, merge(t, pr, http.StatusMethodNotAllowed), "Does not have enough approvals")
		}

		t.Run("API", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createStackedPull(t, "api")
			retarget(t, pr, "main")
			assertNotApproved(t, pr, "main", false)

			approve(t, pr)
			merge(t, pr, http.StatusOK)
		})

		t.Run("Web", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createStackedPull(t, "web")
			authorSession.MakeRequest(t, NewRequestWithValues(t, "POST", fmt.Sprintf("/%s/pull/%d/target_branch", repo.FullName(), pr.Index), map[string]string{
				"target_branch": "main",
			}), http.StatusOK)
			assertNotApproved(t, pr, "main", false)
		})

		t.Run("Dismissed by the rule of the new target branch", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createStackedPull(t, "dismissed")
			retarget(t, pr, "release")
			assertNotApproved(t, pr, "release", true)
		})

		t.Run("Scheduled merge", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createStackedPull(t, "scheduled")
			require.NoError(t, pull_model.ScheduleAutoMerge(t.Context(), author, pr.ID, repo_model.MergeStyleMerge, "", false))
			retarget(t, pr, "release")
			assertNotApproved(t, pr, "release", true)
		})

		t.Run("Merge and deletion of the old target branch", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createStackedPull(t, "stacked")
			merge(t, createApprovedPull(t, "stacked-base", "main"), http.StatusOK)
			assertNotApproved(t, pr, "main", false)
		})
	})
}
