// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package pull

import (
	"fmt"
	"testing"
	"time"

	"forgejo.org/models"
	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"
	"forgejo.org/modules/git"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpdateRefMerged(t *testing.T) {
	unittest.PrepareTestEnv(t)

	head := func(t *testing.T, pr *issues_model.PullRequest) string {
		t.Helper()
		require.NoError(t, pr.LoadBaseRepo(db.DefaultContext))
		commitID, err := git.GetFullCommitID(git.DefaultContext, pr.BaseRepo.RepoPath(), pr.GetGitRefName())
		require.NoError(t, err)
		return commitID
	}
	const master = "65f1bf27bc3bf70f64657658635e66094edbcb4d"

	t.Run("Merged", func(t *testing.T) {
		pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 1})
		before := head(t, pr)
		pr.HasMerged = false
		pr.HeadCommitID = master

		require.True(t, models.IsErrPullRequestHasMerged(UpdateRef(db.DefaultContext, pr)))
		assert.Equal(t, before, head(t, pr))
	})

	t.Run("Merged in the meantime", func(t *testing.T) {
		pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 2})
		before := head(t, pr)
		pr.HeadCommitID = master

		unlock := pullWorkingPool.Lock(fmt.Sprint(pr.ID))
		result := make(chan error, 1)
		go func() {
			defer close(result)
			result <- UpdateRef(db.DefaultContext, pr)
		}()
		select {
		case <-result:
			assert.Fail(t, "UpdateRef didn't wait for the merge")
		case <-time.After(200 * time.Millisecond):
		}
		_, err := db.GetEngine(db.DefaultContext).ID(pr.ID).Cols("has_merged").Update(&issues_model.PullRequest{HasMerged: true})
		require.NoError(t, err)
		unlock()

		require.True(t, models.IsErrPullRequestHasMerged(<-result))
		assert.Equal(t, before, head(t, pr))
	})

	t.Run("Open", func(t *testing.T) {
		pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 2})
		_, err := db.GetEngine(db.DefaultContext).ID(pr.ID).Cols("has_merged").Update(&issues_model.PullRequest{HasMerged: false})
		require.NoError(t, err)
		pr.HeadCommitID = master

		require.NoError(t, UpdateRef(db.DefaultContext, pr))
		assert.Equal(t, master, head(t, pr))
	})
}
