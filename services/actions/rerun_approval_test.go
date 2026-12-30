// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package actions

import (
	"testing"

	actions_model "forgejo.org/models/actions"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"
	webhook_module "forgejo.org/modules/webhook"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRerun_RunNobodyApproved(t *testing.T) {
	loadRun := func(t *testing.T) (*actions_model.ActionRun, *actions_model.ActionRunJob) {
		t.Helper()
		return unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRun{ID: 800}),
			unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRunJob{ID: 10800})
	}
	prepare := func(t *testing.T, pullRequestID int64) (*actions_model.ActionRun, *actions_model.ActionRunJob) {
		t.Helper()
		t.Cleanup(unittest.OverrideFixtures("services/actions/TestActions_CancelOrApproveRun"))
		require.NoError(t, unittest.PrepareTestDatabase())

		run, _ := loadRun(t)
		run.PullRequestID = pullRequestID
		require.NoError(t, actions_model.UpdateRun(t.Context(), run, "pull_request_id"))
		require.NoError(t, CancelRun(t.Context(), run))

		run, job := loadRun(t)
		require.Equal(t, actions_model.StatusCancelled, run.Status)
		require.Equal(t, actions_model.StatusCancelled, job.Status)
		return run, job
	}
	assertWaitsForApproval := func(t *testing.T) {
		t.Helper()
		run, job := loadRun(t)
		assert.True(t, run.IsAwaitingApproval())
		assert.Equal(t, actions_model.StatusBlocked, run.Status)
		assert.Equal(t, actions_model.StatusBlocked, job.Status)

		require.NoError(t, ApproveRun(t.Context(), run, 30))
		run, job = loadRun(t)
		assert.False(t, run.NeedApproval)
		assert.EqualValues(t, 30, run.ApprovedBy)
		assert.Equal(t, actions_model.StatusWaiting, run.Status)
		assert.Equal(t, actions_model.StatusWaiting, job.Status)
	}

	t.Run("All jobs", func(t *testing.T) {
		run, _ := prepare(t, 3)
		require.False(t, run.IsAwaitingApproval())

		_, err := RerunAllJobs(t.Context(), run)
		require.NoError(t, err)
		assertWaitsForApproval(t)
	})

	t.Run("Single job", func(t *testing.T) {
		_, job := prepare(t, 3)

		_, err := RerunJob(t.Context(), job)
		require.NoError(t, err)
		assertWaitsForApproval(t)
	})

	t.Run("Pull request deleted", func(t *testing.T) {
		run, _ := prepare(t, unittest.NonexistentID)

		_, err := RerunAllJobs(t.Context(), run)
		require.ErrorIs(t, err, ErrRerunWorkflowInvalid)
		run, job := loadRun(t)
		assert.Equal(t, actions_model.StatusCancelled, run.Status)
		assert.Equal(t, actions_model.StatusCancelled, job.Status)
	})

	t.Run("Not marked", func(t *testing.T) {
		prepareUnmarked := func(t *testing.T, triggerUserID int64, event webhook_module.HookEventType) (*actions_model.ActionRun, *actions_model.ActionRunJob) {
			t.Helper()
			run, job := prepare(t, 3)
			run.NeedApproval = false
			run.IsForkPullRequest = true
			run.TriggerUserID = triggerUserID
			run.Event = event
			require.NoError(t, actions_model.UpdateRun(t.Context(), run, "need_approval", "is_fork_pull_request", "trigger_user_id", "event"))
			return run, job
		}
		assertStarted := func(t *testing.T) {
			t.Helper()
			run, job := loadRun(t)
			assert.False(t, run.NeedApproval)
			assert.Equal(t, actions_model.StatusWaiting, job.Status)
		}
		pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 3})
		require.NoError(t, pr.LoadIssue(t.Context()))

		t.Run("Triggered by the poster, all jobs", func(t *testing.T) {
			run, _ := prepareUnmarked(t, pr.Issue.PosterID, webhook_module.HookEventPullRequestSync)
			_, err := RerunAllJobs(t.Context(), run)
			require.NoError(t, err)
			assertWaitsForApproval(t)
		})

		t.Run("Triggered by the poster, single job", func(t *testing.T) {
			_, job := prepareUnmarked(t, pr.Issue.PosterID, webhook_module.HookEventPullRequestSync)
			_, err := RerunJob(t.Context(), job)
			require.NoError(t, err)
			assertWaitsForApproval(t)
		})

		t.Run("Triggered by a trusted user", func(t *testing.T) {
			run, _ := prepareUnmarked(t, 5, webhook_module.HookEventPullRequestSync)
			require.NoError(t, actions_model.InsertActionUser(t.Context(), &actions_model.ActionUser{UserID: 5, RepoID: pr.Issue.RepoID, TrustedWithPullRequests: true}))
			_, err := RerunAllJobs(t.Context(), run)
			require.NoError(t, err)
			assertStarted(t)
		})

		t.Run("Workflow of the default branch", func(t *testing.T) {
			run, _ := prepareUnmarked(t, pr.Issue.PosterID, webhook_module.HookEventIssueComment)
			_, err := RerunAllJobs(t.Context(), run)
			require.NoError(t, err)
			assertStarted(t)
		})
	})

	t.Run("Poster trusted by now", func(t *testing.T) {
		for name, rerun := range map[string]func(t *testing.T, run *actions_model.ActionRun, job *actions_model.ActionRunJob) error{
			"All jobs": func(t *testing.T, run *actions_model.ActionRun, _ *actions_model.ActionRunJob) error {
				_, err := RerunAllJobs(t.Context(), run)
				return err
			},
			"Single job": func(t *testing.T, _ *actions_model.ActionRun, job *actions_model.ActionRunJob) error {
				_, err := RerunJob(t.Context(), job)
				return err
			},
		} {
			t.Run(name, func(t *testing.T) {
				run, job := prepare(t, 3)
				pr := unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{ID: 3})
				require.True(t, pr.IsForkPullRequest())
				require.NoError(t, UpdateTrustedWithPullRequest(t.Context(), 30, pr, UserAlwaysTrusted))

				require.NoError(t, rerun(t, run, job))
				run, job = loadRun(t)
				assert.False(t, run.NeedApproval)
				assert.Equal(t, actions_model.StatusWaiting, run.Status)
				assert.Equal(t, actions_model.StatusWaiting, job.Status)
			})
		}
	})
}
