// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package pull

import (
	"testing"

	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/git"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPushToBaseRepoReviews(t *testing.T) {
	unittest.PrepareTestEnv(t)

	doer := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 2})
	pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 2})
	require.NoError(t, pr.LoadBaseRepo(db.DefaultContext))
	commitID := func(t *testing.T, ref string) string {
		t.Helper()
		id, err := git.GetFullCommitID(t.Context(), pr.BaseRepo.RepoPath(), ref)
		require.NoError(t, err)
		return id
	}
	oldCommitID, newCommitID := commitID(t, pr.GetGitRefName()), commitID(t, pr.GetGitHeadBranchRefName())
	require.NotEqual(t, oldCommitID, newCommitID)

	approval := &issues_model.Review{IssueID: pr.IssueID, ReviewerID: 4, Type: issues_model.ReviewTypeApprove, CommitID: oldCommitID}
	unittest.AssertSuccessfulInsert(t, approval)
	isStale := func(t *testing.T) bool {
		t.Helper()
		return unittest.AssertExistsAndLoadBean(t, &issues_model.Review{ID: approval.ID}).Stale
	}

	t.Run("Reviews can't be updated", func(t *testing.T) {
		_, err := db.GetEngine(db.DefaultContext).Exec("CREATE TRIGGER test_fail_review BEFORE UPDATE ON review BEGIN SELECT RAISE(ABORT, 'test'); END")
		require.NoError(t, err)
		updateErr := PushToBaseRepo(db.DefaultContext, pr, doer)
		_, err = db.GetEngine(db.DefaultContext).Exec("DROP TRIGGER test_fail_review")
		require.NoError(t, err)

		require.Error(t, updateErr)
		assert.Equal(t, oldCommitID, commitID(t, pr.GetGitRefName()))
		assert.False(t, isStale(t))
	})

	t.Run("Merged in the meantime", func(t *testing.T) {
		setMerged := func(hasMerged bool) {
			_, err := db.GetEngine(db.DefaultContext).ID(pr.ID).Cols("has_merged").Update(&issues_model.PullRequest{HasMerged: hasMerged})
			require.NoError(t, err)
		}
		setMerged(true)
		defer setMerged(false)

		require.NoError(t, PushToBaseRepo(db.DefaultContext, pr, doer))
		assert.Equal(t, oldCommitID, commitID(t, pr.GetGitRefName()))
		assert.False(t, isStale(t))
	})

	t.Run("Author without access to the repository", func(t *testing.T) {
		pr.BaseRepo.IsPrivate = true
		require.NoError(t, repo_model.UpdateRepositoryCols(t.Context(), pr.BaseRepo, "is_private"))
		require.NoError(t, issues_model.UpdateIssueCols(t.Context(), &issues_model.Issue{ID: pr.IssueID, PosterID: 4}, "poster_id"))
		pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: pr.ID})

		require.NoError(t, PushToBaseRepo(db.DefaultContext, pr, doer))
		assert.Equal(t, newCommitID, commitID(t, pr.GetGitRefName()))
		assert.True(t, isStale(t))
	})
}
