// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	issues_model "forgejo.org/models/issues"
	pull_model "forgejo.org/models/pull"
	unit_model "forgejo.org/models/unit"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	api "forgejo.org/modules/structs"
	"forgejo.org/services/forms"
	pull_service "forgejo.org/services/pull"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPullRequestMergeReviewedHead(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, _ *url.URL) {
		owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		ownerToken := getUserToken(t, owner.Name, auth_model.AccessTokenScopeWriteRepository)
		author := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
		authorToken := getUserToken(t, author.Name, auth_model.AccessTokenScopeWriteRepository)

		repo := forgery.CreateRepository(t, owner, &forgery.CreateRepositoryOptions{Files: forgery.FilesInit{}})
		forgery.EnableRepoUnits(t, repo, unit_model.TypePullRequests)
		repoAPI := "/api/v1/repos/" + repo.FullName()

		MakeRequest(t, NewRequestWithJSON(t, "PUT", repoAPI+"/collaborators/"+author.Name, &api.AddCollaboratorOption{}).AddTokenAuth(ownerToken), http.StatusNoContent)
		MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/branches", &api.CreateBranchRepoOption{
			BranchName:    "checked",
			OldBranchName: "main",
		}).AddTokenAuth(ownerToken), http.StatusCreated)
		MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/branch_protections", &api.CreateBranchProtectionOption{
			RuleName:              "main",
			RequiredApprovals:     1,
			DismissStaleApprovals: true,
		}).AddTokenAuth(ownerToken), http.StatusCreated)
		MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/branch_protections", &api.CreateBranchProtectionOption{
			RuleName:             "checked",
			RequiredApprovals:    1,
			IgnoreStaleApprovals: true,
		}).AddTokenAuth(ownerToken), http.StatusCreated)

		createFile := func(t *testing.T, name, branch, newBranch string) string {
			t.Helper()
			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/contents/"+name, &api.CreateFileOptions{
				FileOptions:   api.FileOptions{BranchName: branch, NewBranchName: newBranch},
				ContentBase64: base64.StdEncoding.EncodeToString([]byte(name)),
			}).AddTokenAuth(authorToken), http.StatusCreated)
			var file api.FileResponse
			DecodeJSON(t, resp, &file)
			return file.Commit.SHA
		}
		createPull := func(t *testing.T, head, base string) *issues_model.PullRequest {
			t.Helper()
			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/pulls", &api.CreatePullRequestOption{
				Head:  head,
				Base:  base,
				Title: head,
			}).AddTokenAuth(authorToken), http.StatusCreated)
			var pull api.PullRequest
			DecodeJSON(t, resp, &pull)
			return unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pull.ID})
		}
		approve := func(t *testing.T, pr *issues_model.PullRequest) {
			t.Helper()
			MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/reviews", repoAPI, pr.Index), &api.CreatePullReviewOptions{
				Event: api.ReviewStateApproved,
			}).AddTokenAuth(ownerToken), http.StatusOK)
		}
		merge := func(t *testing.T, pr *issues_model.PullRequest, form *forms.MergePullRequestForm, expectedStatus int) string {
			t.Helper()
			form.Do = "merge"
			var resp *httptest.ResponseRecorder
			for range 50 {
				resp = MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/merge", repoAPI, pr.Index), form).AddTokenAuth(authorToken), NoExpectedStatus)
				if !strings.Contains(resp.Body.String(), "Please try again later") {
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			assert.Equal(t, expectedStatus, resp.Code)
			return resp.Body.String()
		}

		// setHeadBranch changes the head branch like a push that is not processed yet, and processPush does that.
		setHeadBranch := func(t *testing.T, pr *issues_model.PullRequest, commitID string) {
			t.Helper()
			_, _, err := git.NewCommand(t.Context(), "update-ref").AddDynamicArguments(pr.GetGitHeadBranchRefName(), commitID).RunStdString(&git.RunOpts{Dir: repo.RepoPath()})
			require.NoError(t, err)
		}
		processPush := func(t *testing.T, pr *issues_model.PullRequest, oldCommitID, newCommitID string) {
			t.Helper()
			pull_service.TestPullRequest(t.Context(), author, repo.ID, time.Now().UnixNano(), pr.HeadBranch, true, oldCommitID, newCommitID)
			headCommitID, err := git.GetFullCommitID(t.Context(), repo.RepoPath(), pr.GetGitRefName())
			require.NoError(t, err)
			assert.Equal(t, newCommitID, headCommitID)
		}
		hasMerged := func(t *testing.T, pr *issues_model.PullRequest) bool {
			t.Helper()
			return unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pr.ID}).HasMerged
		}

		t.Run("Merge", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			approvedID := createFile(t, "reviewed", "main", "feature")
			unreviewedID := createFile(t, "unreviewed", "feature", "feature-next")
			pr := createPull(t, "feature", "main")
			approve(t, pr)

			setHeadBranch(t, pr, unreviewedID)
			for _, headCommitID := range []string{"", approvedID, unreviewedID} {
				assert.Contains(t, merge(t, pr, &forms.MergePullRequestForm{HeadCommitID: headCommitID}, http.StatusConflict), "head out of date")
			}
			assert.False(t, hasMerged(t, pr))

			processPush(t, pr, approvedID, unreviewedID)
			review := unittest.AssertExistsAndLoadBean(t, &issues_model.Review{IssueID: pr.IssueID, Type: issues_model.ReviewTypeApprove})
			assert.True(t, review.Stale)
			assert.True(t, review.Dismissed)
			assert.Contains(t, merge(t, pr, &forms.MergePullRequestForm{}, http.StatusMethodNotAllowed), "Does not have enough approvals")

			approve(t, pr)
			merge(t, pr, &forms.MergePullRequestForm{}, http.StatusOK)
			assert.True(t, hasMerged(t, pr))
		})

		t.Run("Auto merge", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			approvedID := createFile(t, "auto-reviewed", "checked", "auto")
			unreviewedID := createFile(t, "auto-unreviewed", "auto", "auto-next")
			pr := createPull(t, "auto", "checked")
			merge(t, pr, &forms.MergePullRequestForm{MergeWhenChecksSucceed: true}, http.StatusCreated)

			setHeadBranch(t, pr, unreviewedID)
			approve(t, pr)
			assert.False(t, hasMerged(t, pr))
			unittest.AssertExistsAndLoadBean(t, &pull_model.AutoMerge{PullID: pr.ID})

			processPush(t, pr, approvedID, unreviewedID)
			assert.False(t, hasMerged(t, pr))
			approve(t, pr)
			assert.True(t, hasMerged(t, pr))
		})

		t.Run("Push during an auto merge", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			approvedID := createFile(t, "raced-reviewed", "checked", "raced")
			unreviewedID := createFile(t, "raced-unreviewed", "raced", "raced-next")
			pr := createPull(t, "raced", "checked")
			merge(t, pr, &forms.MergePullRequestForm{MergeWhenChecksSucceed: true}, http.StatusCreated)

			// Change the head branch when the merge has already fetched the target branch.
			hook := filepath.Join(git.HomeDir(), "hooks", "reference-transaction")
			require.NoError(t, os.MkdirAll(filepath.Dir(hook), 0o755))
			require.NoError(t, os.WriteFile(hook, fmt.Appendf(nil, `#!/bin/sh
if [ "$1" = committed ] && grep -q ' refs/heads/original_base$'; then
	git --git-dir='%s' update-ref %s %s
fi
`, repo.RepoPath(), pr.GetGitHeadBranchRefName(), unreviewedID), 0o755))
			defer os.Remove(hook)

			approve(t, pr)
			headBranchCommitID, err := git.GetFullCommitID(t.Context(), repo.RepoPath(), pr.GetGitHeadBranchRefName())
			require.NoError(t, err)
			assert.Equal(t, unreviewedID, headBranchCommitID)
			assert.False(t, hasMerged(t, pr))
			unittest.AssertExistsAndLoadBean(t, &pull_model.AutoMerge{PullID: pr.ID})

			processPush(t, pr, approvedID, unreviewedID)
			assert.False(t, hasMerged(t, pr))
			approve(t, pr)
			// The refused merge also started a check for conflicts, which can delay this one.
			assert.Eventually(t, func() bool {
				return hasMerged(t, pr)
			}, 10*time.Second, 100*time.Millisecond)
		})
	})
}
