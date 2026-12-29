// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package actions

import (
	"testing"

	actions_model "forgejo.org/models/actions"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	webhook_module "forgejo.org/modules/webhook"

	gouuid "github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActionsTrust_PlaceholderPoster(t *testing.T) {
	defer unittest.OverrideFixtures("services/actions/TestActionsTrust_GetPullRequestUserIsTrustedWithActions")()
	require.NoError(t, unittest.PrepareTestDatabase())

	doer := unittest.AssertExistsAndLoadBean(t, &user_model.User{ID: 5})           // regular user
	pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 3000}) // the poster is admin
	require.True(t, pr.IsForkPullRequest())

	trust, err := GetPullRequestPosterIsTrustedWithActions(t.Context(), pr)
	require.NoError(t, err)
	require.Equal(t, UserIsImplicitlyTrustedWithActions, trust)

	pr.Issue.OriginalAuthor = "someone"
	trust, err = GetPullRequestPosterIsTrustedWithActions(t.Context(), pr)
	require.NoError(t, err)
	assert.Equal(t, UserIsNotTrustedWithActions, trust)
	_, approval, err := getPullRequestCommitAndApproval(t.Context(), pr, doer, webhook_module.HookEventPullRequest)
	require.NoError(t, err)
	assert.Equal(t, actions_model.NeedApproval, approval)

	insertRun := func(pullRequestID int64) *actions_model.ActionRun {
		run := &actions_model.ActionRun{
			TriggerUserID:       doer.ID,
			RepoID:              pr.Issue.RepoID,
			Status:              actions_model.StatusBlocked,
			NeedApproval:        true,
			PullRequestID:       pullRequestID,
			PullRequestPosterID: pr.Issue.PosterID,
		}
		require.NoError(t, actions_model.InsertRunWithoutNotification(t.Context(), run, []*actions_model.ActionRunJob{
			{Status: actions_model.StatusBlocked, Handle: gouuid.New().String()},
		}))
		return run
	}
	run, runOfAnotherAuthor := insertRun(pr.ID), insertRun(pr.ID+1000)

	require.NoError(t, UpdateTrustedWithPullRequest(t.Context(), pr.Issue.PosterID, pr, UserAlwaysTrusted))
	unittest.AssertNotExistsBean(t, &actions_model.ActionUser{RepoID: pr.Issue.RepoID, UserID: pr.Issue.PosterID})
	assert.False(t, unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRun{ID: run.ID}).NeedApproval)
	assert.True(t, unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRun{ID: runOfAnotherAuthor.ID}).NeedApproval)
}
