// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package agit

import (
	"testing"

	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/gitrepo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	unittest.MainTest(m)
}

func TestProcReceivePullRequestUpdatesReviewsFirst(t *testing.T) {
	unittest.PrepareTestEnv(t)

	pusher := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
	pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 2})
	pr.Flow = issues_model.PullRequestFlowAGit

	gitRepo, err := gitrepo.OpenRepository(t.Context(), repo)
	require.NoError(t, err)
	defer gitRepo.Close()
	oldCommitID, err := gitRepo.GetRefCommitID(pr.GetGitRefName())
	require.NoError(t, err)
	newCommitID, err := gitRepo.GetBranchCommitID("branch2")
	require.NoError(t, err)
	require.NotEqual(t, oldCommitID, newCommitID)

	_, err = db.GetEngine(db.DefaultContext).Exec("CREATE TRIGGER test_fail_review BEFORE UPDATE ON review BEGIN SELECT RAISE(ABORT, 'test'); END")
	require.NoError(t, err)
	_, receiveErr := procReceivePullRequest(db.DefaultContext, repo, gitRepo, pr, newCommitID, oldCommitID, git.RefName(pr.GetGitRefName()), pusher, true)
	_, err = db.GetEngine(db.DefaultContext).Exec("DROP TRIGGER test_fail_review")
	require.NoError(t, err)

	require.Error(t, receiveErr)
	headCommitID, err := git.GetFullCommitID(t.Context(), repo.RepoPath(), pr.GetGitRefName())
	require.NoError(t, err)
	assert.Equal(t, oldCommitID, headCommitID)
}

func TestUserNameChangedMigratedPullRequest(t *testing.T) {
	require.NoError(t, unittest.PrepareTestDatabase())

	pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 2})
	require.NoError(t, pr.LoadIssue(t.Context()))
	poster := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: pr.Issue.PosterID})

	for headBranch, expected := range map[string]string{
		poster.LowerName + "/topic": "new-name/topic",
		"fork-owner/topic":          "fork-owner/topic",
	} {
		pr.Flow, pr.HeadBranch = issues_model.PullRequestFlowAGit, headBranch
		require.NoError(t, pr.UpdateCols(t.Context(), "flow", "head_branch"))
		require.NoError(t, UserNameChanged(t.Context(), poster, "New-Name"))
		assert.Equal(t, expected, unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pr.ID}).HeadBranch)
	}
}
