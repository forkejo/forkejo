// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	issues_model "forgejo.org/models/issues"
	unit_model "forgejo.org/models/unit"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	api "forgejo.org/modules/structs"
	"forgejo.org/services/forms"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPullRequestReopenApprovals(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, _ *url.URL) {
		owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		ownerToken := getUserToken(t, owner.Name, auth_model.AccessTokenScopeWriteRepository)
		author := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
		authorSession := loginUser(t, author.Name)
		authorToken := getTokenForLoggedInUser(t, authorSession, auth_model.AccessTokenScopeWriteRepository, auth_model.AccessTokenScopeWriteIssue)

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
		createApprovedPull := func(t *testing.T, branch string) *issues_model.PullRequest {
			t.Helper()
			createFile(t, "reviewed-"+branch, api.FileOptions{NewBranchName: branch})
			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/pulls", &api.CreatePullRequestOption{
				Head:  branch,
				Base:  "main",
				Title: branch,
			}).AddTokenAuth(authorToken), http.StatusCreated)
			var pull api.PullRequest
			DecodeJSON(t, resp, &pull)
			MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/reviews", repoAPI, pull.Index), &api.CreatePullReviewOptions{
				Event: api.ReviewStateApproved,
			}).AddTokenAuth(ownerToken), http.StatusOK)
			return unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pull.ID})
		}
		setState := func(t *testing.T, pr *issues_model.PullRequest, kind, state string, expectedStatus int) {
			t.Helper()
			MakeRequest(t, NewRequestWithJSON(t, "PATCH", fmt.Sprintf("%s/%s/%d", repoAPI, kind, pr.Index), map[string]string{
				"state": state,
			}).AddTokenAuth(authorToken), expectedStatus)
		}
		openFromList := func(t *testing.T, pr *issues_model.PullRequest, expectedStatus int) {
			t.Helper()
			authorSession.MakeRequest(t, NewRequestWithValues(t, "POST", "/"+repo.FullName()+"/issues/status", map[string]string{
				"action":    "open",
				"issue_ids": strconv.FormatInt(pr.IssueID, 10),
			}), expectedStatus)
		}
		run := func(t *testing.T, args ...string) string {
			t.Helper()
			stdout, _, err := git.NewCommand(t.Context()).AddArguments(git.ToTrustedCmdArgs(args)...).RunStdString(&git.RunOpts{Dir: repo.RepoPath()})
			require.NoError(t, err)
			return strings.TrimSpace(stdout)
		}

		assertOpen := func(t *testing.T, pr *issues_model.PullRequest) {
			t.Helper()
			assert.False(t, unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: pr.IssueID}).IsClosed)
			assert.Equal(t, run(t, "rev-parse", pr.GetGitHeadBranchRefName()), run(t, "rev-parse", pr.GetGitRefName()))
		}
		assertApproved := func(t *testing.T, pr *issues_model.PullRequest) {
			t.Helper()
			assertOpen(t, pr)
			review := unittest.AssertExistsAndLoadBean(t, &issues_model.Review{IssueID: pr.IssueID, Type: issues_model.ReviewTypeApprove})
			assert.False(t, review.Stale)
			assert.False(t, review.Dismissed)
		}
		assertNotApproved := func(t *testing.T, pr *issues_model.PullRequest) {
			t.Helper()
			assertOpen(t, pr)
			review := unittest.AssertExistsAndLoadBean(t, &issues_model.Review{IssueID: pr.IssueID, Type: issues_model.ReviewTypeApprove})
			assert.True(t, review.Stale)
			assert.True(t, review.Dismissed)

			assert.Eventually(t, func() bool {
				resp := MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/merge", repoAPI, pr.Index), &forms.MergePullRequestForm{
					Do: "merge",
				}).AddTokenAuth(authorToken), http.StatusMethodNotAllowed)
				return strings.Contains(resp.Body.String(), "Does not have enough approvals")
			}, 10*time.Second, 100*time.Millisecond)
		}

		t.Run("Push while closed", func(t *testing.T) {
			for i, testCase := range []struct {
				name   string
				reopen func(t *testing.T, pr *issues_model.PullRequest)
			}{
				{"Pull request API", func(t *testing.T, pr *issues_model.PullRequest) {
					setState(t, pr, "pulls", "open", http.StatusCreated)
				}},
				{"Issue API", func(t *testing.T, pr *issues_model.PullRequest) {
					setState(t, pr, "issues", "open", http.StatusCreated)
				}},
				{"Comment form", func(t *testing.T, pr *issues_model.PullRequest) {
					authorSession.MakeRequest(t, NewRequestWithValues(t, "POST", fmt.Sprintf("/%s/pulls/%d/comments", repo.FullName(), pr.Index), map[string]string{
						"status": "reopen",
					}), http.StatusOK)
				}},
				{"Pull request list", func(t *testing.T, pr *issues_model.PullRequest) {
					openFromList(t, pr, http.StatusOK)
				}},
			} {
				t.Run(testCase.name, func(t *testing.T) {
					defer tests.PrintCurrentTest(t)()

					branch := fmt.Sprintf("closed-%d", i)
					pr := createApprovedPull(t, branch)

					setState(t, pr, "pulls", "closed", http.StatusCreated)
					testCase.reopen(t, pr)
					assertApproved(t, pr)

					setState(t, pr, "pulls", "closed", http.StatusCreated)
					createFile(t, "unreviewed-"+branch, api.FileOptions{BranchName: branch})
					testCase.reopen(t, pr)
					assertNotApproved(t, pr)
				})
			}
		})

		t.Run("Push while reopening", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createApprovedPull(t, "raced")
			unreviewedID := createFile(t, "unreviewed-raced", api.FileOptions{BranchName: "raced", NewBranchName: "raced-next"})
			setState(t, pr, "pulls", "closed", http.StatusCreated)
			sameContentID := run(t, "commit-tree", "-p", pr.GetGitRefName(), "-m", "Same content", pr.GetGitRefName()+"^{tree}")
			run(t, "update-ref", pr.GetGitHeadBranchRefName(), sameContentID)

			// Change the head branch after its reviews were checked, but before the pull request is open.
			hook := filepath.Join(git.HomeDir(), "hooks", "reference-transaction")
			require.NoError(t, os.MkdirAll(filepath.Dir(hook), 0o755))
			require.NoError(t, os.WriteFile(hook, fmt.Appendf(nil, `#!/bin/sh
if [ "$1" = committed ] && grep -q ' %s$'; then
	git update-ref %s %s
fi
`, pr.GetGitRefName(), pr.GetGitHeadBranchRefName(), unreviewedID), 0o755))
			defer os.Remove(hook)

			setState(t, pr, "pulls", "open", http.StatusCreated)
			assert.Equal(t, unreviewedID, run(t, "rev-parse", pr.GetGitHeadBranchRefName()))
			assertNotApproved(t, pr)
		})

		t.Run("Closed before a push is processed", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createApprovedPull(t, "unprocessed")
			unreviewedID := createFile(t, "unreviewed-unprocessed", api.FileOptions{BranchName: "unprocessed", NewBranchName: "unprocessed-next"})
			setState(t, pr, "pulls", "closed", http.StatusCreated)
			run(t, "update-ref", pr.GetGitHeadBranchRefName(), unreviewedID)
			run(t, "update-ref", pr.GetGitRefName(), unreviewedID)

			setState(t, pr, "pulls", "open", http.StatusCreated)
			assertNotApproved(t, pr)
		})

		t.Run("Missing reference", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createApprovedPull(t, "missing")
			unreviewedID := createFile(t, "unreviewed-missing", api.FileOptions{BranchName: "missing", NewBranchName: "missing-next"})
			setState(t, pr, "pulls", "closed", http.StatusCreated)
			run(t, "update-ref", pr.GetGitHeadBranchRefName(), unreviewedID)
			run(t, "update-ref", "-d", pr.GetGitRefName())
			setState(t, pr, "pulls", "open", http.StatusCreated)
			assertNotApproved(t, pr)
		})

		t.Run("Push to the target branch while closed", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createApprovedPull(t, "outdated")
			require.Zero(t, pr.CommitsBehind)
			setState(t, pr, "pulls", "closed", http.StatusCreated)
			targetID := createFile(t, "target", api.FileOptions{BranchName: "main", NewBranchName: "target"})
			run(t, "update-ref", "refs/heads/main", targetID)

			setState(t, pr, "pulls", "open", http.StatusCreated)
			assertApproved(t, pr)
			assert.Equal(t, 1, unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pr.ID}).CommitsBehind)
		})

		t.Run("Deleted head branch", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := createApprovedPull(t, "deleted")
			setState(t, pr, "pulls", "closed", http.StatusCreated)
			MakeRequest(t, NewRequest(t, "DELETE", repoAPI+"/branches/deleted").AddTokenAuth(authorToken), http.StatusNoContent)

			setState(t, pr, "pulls", "open", http.StatusPreconditionFailed)
			setState(t, pr, "issues", "open", http.StatusPreconditionFailed)
			openFromList(t, pr, http.StatusPreconditionFailed)
			assert.True(t, unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: pr.IssueID}).IsClosed)
		})
	})
}
