// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	auth_model "forgejo.org/models/auth"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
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

func TestGitPushMergedAGit(t *testing.T) {
	onApplicationRun(t, func(t *testing.T, u *url.URL) {
		owner := forgery.CreateUser(t, nil)
		contributor := forgery.CreateUser(t, nil)
		admin := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 1})
		repo := forgery.CreateRepository(t, owner, &forgery.CreateRepositoryOptions{Files: forgery.FilesInit{}})
		ownerCtx := NewAPITestContext(t, owner.Name, repo.Name, auth_model.AccessTokenScopeWriteRepository)

		clone := func(t *testing.T, user *user_model.User) string {
			t.Helper()
			dir := t.TempDir()
			remote := *u
			remote.Path = repo.FullName() + ".git"
			remote.User = url.UserPassword(user.LowerName, userPassword)
			doGitClone(dir, &remote)(t)
			return dir
		}
		push := func(dir string, refspecs ...string) (string, error) {
			_, stderr, err := git.NewCommand(git.DefaultContext, "push", "origin").AddDynamicArguments(refspecs...).RunStdString(&git.RunOpts{Dir: dir})
			return stderr, err
		}
		commit := func(t *testing.T, dir, branch string) {
			t.Helper()
			doGitFetch(dir, "origin", "main")(t)
			doGitCheckoutBranch(dir, "-b", branch, "FETCH_HEAD")(t)
			doGitAddSomeCommits(dir, branch)(t)
		}
		head := func(t *testing.T, pr *issues_model.PullRequest) string {
			t.Helper()
			commitID, err := git.GetFullCommitID(git.DefaultContext, repo.RepoPath(), pr.GetGitRefName())
			require.NoError(t, err)
			return commitID
		}
		openPR := func(t *testing.T, dir, topic string) *issues_model.PullRequest {
			t.Helper()
			stderr, err := push(dir, topic+":refs/for/main/"+topic)
			require.NoError(t, err, stderr)
			return unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID, Flow: issues_model.PullRequestFlowAGit}, "has_merged = false")
		}

		contributorDir, ownerDir, adminDir := clone(t, contributor), clone(t, owner), clone(t, admin)
		for name, dir := range map[string]string{"contributor": contributorDir, "owner": ownerDir, "admin": adminDir} {
			commit(t, dir, "other-"+name)
		}

		for _, style := range []repo_model.MergeStyle{repo_model.MergeStyleSquash, repo_model.MergeStyleMerge, repo_model.MergeStyleRebase} {
			t.Run(string(style), func(t *testing.T) {
				defer tests.PrintCurrentTest(t)()

				topic := "topic-" + string(style)
				commit(t, contributorDir, topic)
				pr := openPR(t, contributorDir, topic)
				doAPIMergePullRequestForm(t, ownerCtx, owner.Name, repo.Name, pr.Index, &forms.MergePullRequestForm{Do: string(style), MergeMessageField: "merge"})
				before := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pr.ID}, "has_merged = true")
				merged := head(t, pr)

				doGitAddSomeCommits(contributorDir, topic)(t)
				for _, attempt := range []struct{ dir, refspec string }{
					{contributorDir, fmt.Sprintf("%s:refs/pull/%d/head", topic, pr.Index)},
					{contributorDir, fmt.Sprintf("+other-contributor:refs/pull/%d/head", pr.Index)},
					{contributorDir, fmt.Sprintf("+other-contributor:refs/pull/%d/merge", pr.Index)},
					{ownerDir, fmt.Sprintf("+other-owner:refs/pull/%d/head", pr.Index)},
					{adminDir, fmt.Sprintf("+other-admin:refs/pull/%d/head", pr.Index)},
				} {
					stderr, err := push(attempt.dir, attempt.refspec)
					require.Error(t, err, attempt.refspec)
					assert.Contains(t, stderr, "The pull request is already merged", attempt.refspec)
				}

				assert.Equal(t, merged, head(t, pr))
				assert.Equal(t, before, unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pr.ID}))
			})
		}

		t.Run("Other refs of the same push", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{BaseRepoID: repo.ID, HasMerged: true, HeadBranch: contributor.LowerName + "/topic-squash"})
			merged := head(t, pr)
			stderr, err := push(ownerDir, fmt.Sprintf("+other-owner:refs/pull/%d/head", pr.Index), "other-owner:refs/heads/other-owner")
			require.Error(t, err)
			assert.Contains(t, stderr, "The pull request is already merged")
			assert.Equal(t, merged, head(t, pr))
			assert.True(t, git.IsBranchExist(git.DefaultContext, repo.RepoPath(), "other-owner"))
		})

		t.Run("Open pull requests", func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			// The topic of a merged pull request can be used again.
			doGitFetch(contributorDir, "origin", "main")(t)
			doGitCheckoutBranch(contributorDir, "-B", "topic-squash", "FETCH_HEAD")(t)
			doGitAddSomeCommits(contributorDir, "topic-squash")(t)
			pr := openPR(t, contributorDir, "topic-squash")
			state := func(t *testing.T, state string) {
				t.Helper()
				MakeRequest(t, NewRequestWithJSON(t, "PATCH", fmt.Sprintf("/api/v1/repos/%s/pulls/%d", repo.FullName(), pr.Index), &api.EditPullRequestOption{State: &state}).AddTokenAuth(ownerCtx.Token), http.StatusCreated)
			}
			update := func(t *testing.T) {
				t.Helper()
				doGitAddSomeCommits(contributorDir, "topic-squash")(t)
				stderr, err := push(contributorDir, fmt.Sprintf("topic-squash:refs/pull/%d/head", pr.Index))
				require.NoError(t, err, stderr)
				local, err := git.GetFullCommitID(git.DefaultContext, contributorDir, "refs/heads/topic-squash")
				require.NoError(t, err)
				assert.Equal(t, local, head(t, pr))
			}

			update(t)
			state(t, "closed")
			update(t)
			state(t, "open")
			update(t)
			stderr, err := push(contributorDir, fmt.Sprintf("+other-contributor:refs/pull/%d/head", pr.Index))
			require.NoError(t, err, stderr)
		})
	})
}
