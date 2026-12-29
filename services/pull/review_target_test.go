// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package pull

import (
	"fmt"
	"testing"
	"time"

	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	"forgejo.org/modules/gitrepo"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSubmitReviewWhileTargetBranchChanges(t *testing.T) {
	unittest.PrepareTestEnv(t)

	reviewer := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 4})
	issue := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 3})
	require.NoError(t, issue.LoadRepo(db.DefaultContext))
	require.NoError(t, issue.Repo.LoadOwner(db.DefaultContext))
	require.NoError(t, issue.LoadPullRequest(db.DefaultContext))
	pullID := issue.PullRequest.ID

	gitRepo, err := gitrepo.OpenRepository(t.Context(), issue.Repo)
	require.NoError(t, err)
	defer gitRepo.Close()
	headCommitID, err := gitRepo.GetRefCommitID(issue.PullRequest.GetGitRefName())
	require.NoError(t, err)

	unlock := pullWorkingPool.Lock(fmt.Sprint(pullID))
	reviews := make(chan *issues_model.Review, 1)
	go func() {
		defer close(reviews)
		review, _, err := SubmitReview(db.DefaultContext, reviewer, gitRepo, issue, issues_model.ReviewTypeApprove, "", headCommitID, nil)
		assert.NoError(t, err)
		reviews <- review
	}()
	select {
	case <-reviews:
		assert.Fail(t, "SubmitReview didn't wait for the change of the target branch")
	case <-time.After(200 * time.Millisecond):
	}
	_, err = db.GetEngine(db.DefaultContext).ID(pullID).Cols("base_branch").Update(&issues_model.PullRequest{BaseBranch: "develop"})
	require.NoError(t, err)
	unlock()

	review := <-reviews
	require.NotNil(t, review)
	assert.True(t, unittest.AssertExistsAndLoadBean(t, &issues_model.Review{ID: review.ID}).Stale)
}
