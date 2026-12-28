// Copyright 2026 The Forgejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"testing"

	actions_model "forgejo.org/models/actions"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIPullReviewJobToken(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	pullIssue := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 3})
	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: pullIssue.RepoID})

	pending := unittest.AssertExistsAndLoadBean(t, &issues_model.Review{ID: 6, ReviewerID: 2, IssueID: pullIssue.ID})
	require.Equal(t, issues_model.ReviewTypePending, pending.Type)

	task := unittest.AssertExistsAndLoadBean(t, &actions_model.ActionTask{ID: 47})
	task.RepoID = repo.ID
	task.OwnerID = repo.OwnerID
	task.GenerateToken()
	require.NoError(t, actions_model.UpdateTask(t.Context(), task))

	req := NewRequestWithJSON(t, http.MethodPost, fmt.Sprintf("/api/v1/repos/%s/pulls/%d/reviews", repo.FullName(), pullIssue.Index), &api.CreatePullReviewOptions{
		Body:  "review of a job",
		Event: api.ReviewStateComment,
		Comments: []api.CreatePullReviewComment{
			{
				Path:       "README.md",
				Body:       "comment of a job",
				NewLineNum: 1,
			},
		},
	}).AddTokenAuth(task.Token)
	resp := MakeRequest(t, req, http.StatusOK)

	var review api.PullReview
	DecodeJSON(t, resp, &review)
	assert.NotEqual(t, pending.ID, review.ID)
	assert.EqualValues(t, user_model.ActionsUserID, review.Reviewer.ID)
	assert.Equal(t, api.ReviewStateComment, review.State)
	assert.Equal(t, 1, review.CodeCommentsCount)

	pending = unittest.AssertExistsAndLoadBean(t, &issues_model.Review{ID: pending.ID})
	assert.Equal(t, issues_model.ReviewTypePending, pending.Type)
	assert.Equal(t, "New review 3", pending.Content)
	unittest.AssertNotExistsBean(t, &issues_model.Comment{ReviewID: pending.ID})
}
