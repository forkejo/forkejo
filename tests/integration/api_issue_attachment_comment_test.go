// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
)

func TestAPIIssueAttachmentOfComment(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	ownerToken := getUserToken(t, "user2", auth_model.AccessTokenScopeWriteIssue)
	posterToken := getUserToken(t, "user5", auth_model.AccessTokenScopeWriteIssue)

	upload := func(t *testing.T, url, token string) *api.Attachment {
		t.Helper()
		body := &bytes.Buffer{}
		contentType := tests.WriteImageBody(t, generateImg(), "image.png", body)
		req := NewRequestWithBody(t, "POST", url, body).AddTokenAuth(token)
		req.Header.Add("Content-Type", contentType)
		attachment := new(api.Attachment)
		DecodeJSON(t, MakeRequest(t, req, http.StatusCreated), attachment)
		return attachment
	}
	rename := func(t *testing.T, url, token string, status int) {
		t.Helper()
		MakeRequest(t, NewRequestWithValues(t, "PATCH", url, map[string]string{"name": "renamed.png"}).AddTokenAuth(token), status)
	}
	comment := func(t *testing.T, issueURL, token string) string {
		t.Helper()
		comment := new(api.Comment)
		DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", issueURL+"/comments", api.CreateIssueCommentOption{Body: "comment"}).AddTokenAuth(token), http.StatusCreated), comment)
		return fmt.Sprintf("/api/v1/repos/user2/repo1/issues/comments/%d/assets", comment.ID)
	}

	issue := new(api.Issue)
	DecodeJSON(t, MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/repos/user2/repo1/issues", api.CreateIssueOption{Title: "issue"}).AddTokenAuth(posterToken), http.StatusCreated), issue)
	issueURL := fmt.Sprintf("/api/v1/repos/user2/repo1/issues/%d", issue.Index)

	t.Run("Comment of another user", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		commentAssets := comment(t, issueURL, ownerToken)
		attachment := upload(t, commentAssets, ownerToken)
		throughIssue := fmt.Sprintf("%s/assets/%d", issueURL, attachment.ID)
		throughComment := fmt.Sprintf("%s/%d", commentAssets, attachment.ID)

		for _, token := range []string{posterToken, ownerToken} {
			MakeRequest(t, NewRequest(t, "GET", throughIssue).AddTokenAuth(token), http.StatusNotFound)
			rename(t, throughIssue, token, http.StatusNotFound)
			MakeRequest(t, NewRequest(t, "DELETE", throughIssue).AddTokenAuth(token), http.StatusNotFound)
		}
		rename(t, throughComment, posterToken, http.StatusForbidden)
		MakeRequest(t, NewRequest(t, "DELETE", throughComment).AddTokenAuth(posterToken), http.StatusForbidden)
		assert.Equal(t, "image.png", unittest.AssertExistsAndLoadBean(t, &repo_model.Attachment{ID: attachment.ID}).Name)

		MakeRequest(t, NewRequest(t, "GET", throughComment).AddTokenAuth(posterToken), http.StatusOK)
		rename(t, throughComment, ownerToken, http.StatusCreated)
		MakeRequest(t, NewRequest(t, "DELETE", throughComment).AddTokenAuth(ownerToken), http.StatusNoContent)
		unittest.AssertNotExistsBean(t, &repo_model.Attachment{ID: attachment.ID})
	})

	t.Run("Own issue and comment", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		for _, assets := range []string{issueURL + "/assets", comment(t, issueURL, posterToken)} {
			attachment := upload(t, assets, posterToken)
			url := fmt.Sprintf("%s/%d", assets, attachment.ID)
			MakeRequest(t, NewRequest(t, "GET", url).AddTokenAuth(posterToken), http.StatusOK)
			rename(t, url, posterToken, http.StatusCreated)
			MakeRequest(t, NewRequest(t, "DELETE", url).AddTokenAuth(posterToken), http.StatusNoContent)
			unittest.AssertNotExistsBean(t, &repo_model.Attachment{ID: attachment.ID})
		}
	})
}
