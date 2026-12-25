// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAPIPullReviewReplyLocked(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	const pullURL = "/api/v1/repos/user2/repo1/pulls/3"
	reader := getUserToken(t, "user5", auth_model.AccessTokenScopeWriteRepository)
	owner := getUserToken(t, "user2", auth_model.AccessTokenScopeWriteRepository)

	review := new(api.PullReview)
	DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", pullURL+"/reviews", &api.CreatePullReviewOptions{
		Body: "review", Event: api.ReviewStateComment, Comments: []api.CreatePullReviewComment{{Path: "iso-8859-1.txt", Body: "comment", NewLineNum: 2}},
	}).AddTokenAuth(owner), http.StatusOK), review)
	comment := unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{ReviewID: review.ID, Type: issues_model.CommentTypeCode})

	reply := func(token string, locked bool, status int) {
		t.Helper()
		_, err := db.GetEngine(db.DefaultContext).ID(comment.IssueID).Cols("is_locked").Update(&issues_model.Issue{IsLocked: locked})
		require.NoError(t, err)
		MakeRequest(t, NewRequestWithJSON(t, "POST", fmt.Sprintf("%s/comments/%d/replies", pullURL, comment.ID), &api.CreatePullReviewCommentReplyOptions{Body: "reply"}).AddTokenAuth(token), status)
	}
	comments := func() int {
		return unittest.GetCount(t, &issues_model.Comment{IssueID: comment.IssueID, Type: issues_model.CommentTypeCode})
	}

	before := comments()
	reply(reader, true, http.StatusForbidden)
	assert.Equal(t, before, comments())
	reply(owner, true, http.StatusCreated)
	reply(reader, false, http.StatusCreated)
	assert.Equal(t, before+2, comments())
}
