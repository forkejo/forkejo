// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package repository

import (
	"testing"

	git_model "forgejo.org/models/git"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"
	"forgejo.org/modules/gitrepo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeleteBranchAfterMergeHeadIsNoBranch(t *testing.T) {
	unittest.PrepareTestEnv(t)

	doer := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 2, HeadBranch: "branch2"})
	pr.Flow = issues_model.PullRequestFlowAGit
	require.NoError(t, pr.UpdateCols(t.Context(), "flow"))
	require.NoError(t, pr.LoadIssue(t.Context()))
	require.NoError(t, pr.LoadBaseRepo(t.Context()))
	require.NoError(t, pr.LoadHeadRepo(t.Context()))

	headRepo, err := gitrepo.OpenRepository(t.Context(), pr.HeadRepo)
	require.NoError(t, err)
	defer headRepo.Close()

	require.NoError(t, DeleteBranchAfterMerge(t.Context(), doer, pr, headRepo))
	assert.True(t, git.IsBranchExist(t.Context(), pr.HeadRepo.RepoPath(), "branch2"))
	unittest.AssertExistsAndLoadBean(t, &git_model.Branch{RepoID: pr.HeadRepoID, Name: "branch2"}, "is_deleted = false")
}
