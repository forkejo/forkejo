// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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
	pull_service "forgejo.org/services/pull"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPullRequestStaleApprovalOnPush(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		owner := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
		ownerToken := getUserToken(t, owner.Name, auth_model.AccessTokenScopeWriteRepository)
		author := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
		authorToken := getUserToken(t, author.Name, auth_model.AccessTokenScopeWriteRepository, auth_model.AccessTokenScopeWriteIssue)

		guard := strings.Repeat("line\n", 50)
		repo := forgery.CreateRepository(t, owner, &forgery.CreateRepositoryOptions{
			Files: forgery.MapFS{
				"guard": forgery.MapFile(guard + "vulnerable\n"),
			},
		})
		forgery.EnableRepoUnits(t, repo, unit_model.TypePullRequests)
		repoAPI := "/api/v1/repos/" + repo.FullName()

		MakeRequest(t, NewRequestWithJSON(t, "PUT", repoAPI+"/collaborators/"+author.Name, &api.AddCollaboratorOption{}).AddTokenAuth(ownerToken), http.StatusNoContent)
		MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/branch_protections", &api.CreateBranchProtectionOption{
			RuleName:               "main",
			EnablePush:             true,
			EnablePushWhitelist:    true,
			PushWhitelistUsernames: []string{owner.Name},
			RequiredApprovals:      1,
			IgnoreStaleApprovals:   true,
		}).AddTokenAuth(ownerToken), http.StatusCreated)

		clone := func(t *testing.T, user *user_model.User) string {
			t.Helper()
			dstPath := t.TempDir()
			cloneURL := *u
			cloneURL.Path = repo.FullName() + ".git"
			cloneURL.User = url.UserPassword(user.Name, userPassword)
			require.NoError(t, git.CloneWithArgs(t.Context(), nil, cloneURL.String(), dstPath, git.CloneRepoOptions{}))
			doGitSetRemoteURL(dstPath, "origin", &cloneURL)(t)
			return dstPath
		}
		run := func(t *testing.T, dstPath string, args ...string) {
			t.Helper()
			_, _, err := git.NewCommand(t.Context()).AddArguments(git.ToTrustedCmdArgs(args)...).RunStdString(&git.RunOpts{Dir: dstPath})
			require.NoError(t, err)
		}
		commit := func(t *testing.T, dstPath, name, content string) {
			t.Helper()
			require.NoError(t, os.WriteFile(filepath.Join(dstPath, name), []byte(content), 0o600))
			run(t, dstPath, "add", "--all")
			run(t, dstPath, "commit", "-m", "Change "+name)
		}

		ownerPath := clone(t, owner)

		// createApprovedPR creates an approved pull request that adds a file, after which the base branch is fixed.
		createApprovedPR := func(t *testing.T, branch string) (string, *issues_model.PullRequest) {
			t.Helper()

			authorPath := clone(t, author)
			run(t, authorPath, "switch", "-c", branch)
			commit(t, authorPath, branch, "feature\n")
			run(t, authorPath, "push", "origin", branch)

			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", repoAPI+"/pulls", &api.CreatePullRequestOption{
				Head:  branch,
				Base:  "main",
				Title: branch,
			}).AddTokenAuth(authorToken), http.StatusCreated)
			var created api.PullRequest
			DecodeJSON(t, resp, &created)

			MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/reviews", repoAPI, created.Index), &api.CreatePullReviewOptions{
				Event: "APPROVED",
			}).AddTokenAuth(ownerToken), http.StatusOK)

			run(t, ownerPath, "pull", "--ff-only")
			commit(t, ownerPath, "guard", guard+"fixed for "+branch+"\n")
			run(t, ownerPath, "push", "origin", "main")
			run(t, authorPath, "fetch", "origin")

			return authorPath, unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{Index: created.Index, BaseRepoID: repo.ID})
		}

		approval := func(t *testing.T, pr *issues_model.PullRequest) *issues_model.Review {
			t.Helper()
			return unittest.AssertExistsAndLoadBean(t, &issues_model.Review{IssueID: pr.IssueID, Type: issues_model.ReviewTypeApprove})
		}

		assertStale := func(t *testing.T, pr *issues_model.PullRequest) {
			t.Helper()
			assert.Eventually(t, func() bool {
				return approval(t, pr).Stale
			}, 10*time.Second, 50*time.Millisecond)

			MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/pulls/%d/merge", repoAPI, pr.Index), &forms.MergePullRequestForm{
				Do: "rebase",
			}).AddTokenAuth(authorToken), http.StatusMethodNotAllowed)
		}

		t.Run("Merge of the base branch", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			authorPath, pr := createApprovedPR(t, "merge")
			run(t, authorPath, "merge", "--no-ff", "origin/main")
			run(t, authorPath, "push", "origin", "merge")

			// The divergence is updated after the reviews.
			require.Eventually(t, func() bool {
				pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pr.ID})
				return pr.CommitsAhead == 2 && pr.CommitsBehind == 0
			}, 10*time.Second, 50*time.Millisecond)
			assert.False(t, approval(t, pr).Stale)
		})

		t.Run("Merge of the base branch that reverts its change", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			authorPath, pr := createApprovedPR(t, "revert")
			run(t, authorPath, "merge", "--no-ff", "origin/main")
			run(t, authorPath, "checkout", "HEAD^", "--", "guard")
			run(t, authorPath, "commit", "-m", "Restore guard")
			run(t, authorPath, "push", "origin", "revert")
			assertStale(t, pr)
		})

		t.Run("Unrelated history", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			authorPath, pr := createApprovedPR(t, "unrelated")
			run(t, authorPath, "switch", "--orphan", "orphan")
			commit(t, authorPath, "guard", "unrelated\n")
			run(t, authorPath, "push", "--force", "origin", "orphan:unrelated")
			assertStale(t, pr)
		})

		t.Run("Unknown old commit", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			_, pr := createApprovedPR(t, "unknown")
			require.NoError(t, pr.LoadBaseRepo(t.Context()))
			require.NoError(t, pr.LoadHeadRepo(t.Context()))
			require.NoError(t, pr.LoadIssue(t.Context()))
			newCommitID, err := git.GetFullCommitID(t.Context(), pr.BaseRepo.RepoPath(), pr.BaseBranch)
			require.NoError(t, err)
			pull_service.ValidatePullRequest(t.Context(), pr, newCommitID, git.Sha1ObjectFormat.EmptyObjectID().String(), author)
			assert.True(t, approval(t, pr).Stale)
		})
	})
}
