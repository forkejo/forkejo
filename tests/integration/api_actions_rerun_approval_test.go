// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"testing"

	actions_model "forgejo.org/models/actions"
	auth_model "forgejo.org/models/auth"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIActionsRerunWithoutApproval(t *testing.T) {
	defer unittest.OverrideFixtures("tests/integration/fixtures/TestActionsAPIRerunActionRun")()
	defer tests.PrepareTestEnv(t)()

	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
	task := unittest.AssertExistsAndLoadBean(t, &actions_model.ActionTask{ID: 47})
	task.RepoID = repo.ID
	task.OwnerID = repo.OwnerID
	task.GenerateToken()
	require.NoError(t, actions_model.UpdateTask(t.Context(), task))

	assertRun := func(needApproval bool, status actions_model.Status) {
		t.Helper()
		run := unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRun{ID: 35021})
		assert.Equal(t, needApproval, run.NeedApproval)
		assert.Equal(t, status, run.Status)
	}
	runURL := fmt.Sprintf("/api/v1/repos/%s/actions/runs/35021/rerun", repo.FullName())
	jobURL := fmt.Sprintf("/api/v1/repos/%s/actions/jobs/48021/rerun", repo.FullName())

	require.NoError(t, actions_model.UpdateRunApprovalByID(t.Context(), 35021, actions_model.NeedApproval, 0))
	unapprovedRun := unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRun{ID: 35021})
	unapprovedRun.PullRequestID = 3
	require.NoError(t, actions_model.UpdateRun(t.Context(), unapprovedRun, "pull_request_id"))
	for _, url := range []string{runURL, jobURL} {
		resp := MakeRequest(t, NewRequest(t, "POST", url).AddTokenAuth(task.Token), http.StatusForbidden)
		assert.Contains(t, resp.Body.String(), "a workflow run that nobody has approved")
		assertRun(true, actions_model.StatusFailure)
	}

	userToken := getUserToken(t, "user2", auth_model.AccessTokenScopeWriteRepository)
	MakeRequest(t, NewRequest(t, "POST", runURL).AddTokenAuth(userToken), http.StatusNoContent)
	assertRun(true, actions_model.StatusBlocked)

	run := unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRun{ID: 35021})
	run.NeedApproval, run.Status = false, actions_model.StatusFailure
	require.NoError(t, actions_model.UpdateRun(t.Context(), run, "need_approval", "status"))
	for _, jobID := range []int64{48021, 48022} {
		job := unittest.AssertExistsAndLoadBean(t, &actions_model.ActionRunJob{ID: jobID})
		job.Status = actions_model.StatusFailure
		_, err := actions_model.UpdateRunJobWithoutNotification(t.Context(), job, nil, "status")
		require.NoError(t, err)
	}
	MakeRequest(t, NewRequest(t, "POST", runURL).AddTokenAuth(task.Token), http.StatusNoContent)
	assertRun(false, actions_model.StatusWaiting)
}
