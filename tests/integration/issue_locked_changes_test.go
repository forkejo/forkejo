// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	issues_model "forgejo.org/models/issues"
	repo_model "forgejo.org/models/repo"
	"forgejo.org/models/unittest"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setIssueLock(t *testing.T, issueID int64, locked bool) {
	t.Helper()
	_, err := db.GetEngine(db.DefaultContext).ID(issueID).Cols("is_locked").Update(&issues_model.Issue{IsLocked: locked})
	require.NoError(t, err)
}

// user5 can only read user2/repo1, user2 owns it.
func createIssueWithComment(t *testing.T, session *TestSession, title string) (*issues_model.Issue, *issues_model.Comment) {
	t.Helper()
	url := testNewIssue(t, session, "user2", "repo1", title, "content")
	testIssueAddComment(t, session, url, title+" comment", "")
	comment := unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{Content: title + " comment"})
	return unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: comment.IssueID}), comment
}

func TestLockedIssueWeb(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	poster, owner, admin := loginUser(t, "user5"), loginUser(t, "user2"), loginUser(t, "user1")

	type request struct {
		name, path string
		values     map[string]string
		refused    int
	}
	requests := func(issue *issues_model.Issue, comment *issues_model.Comment) []request {
		issuePath := fmt.Sprintf("/user2/repo1/issues/%d", issue.Index)
		commentPath := fmt.Sprintf("/user2/repo1/comments/%d", comment.ID)
		return []request{
			{"title", issuePath + "/title", map[string]string{"title": "new title"}, http.StatusForbidden},
			{"reference", issuePath + "/ref", map[string]string{"ref": "refs/heads/master"}, http.StatusForbidden},
			{"checkbox", issuePath + "/content", map[string]string{"content": "- [x] done", "ignore_attachments": "true"}, http.StatusBadRequest},
			{"content", issuePath + "/content", map[string]string{"content": "new content", "content_version": "1"}, http.StatusBadRequest},
			{"add reaction", issuePath + "/reactions/react", map[string]string{"content": "eyes"}, http.StatusForbidden},
			{"remove reaction", issuePath + "/reactions/unreact", map[string]string{"content": "heart"}, http.StatusForbidden},
			{"add comment reaction", commentPath + "/reactions/react", map[string]string{"content": "eyes"}, http.StatusForbidden},
			{"remove comment reaction", commentPath + "/reactions/unreact", map[string]string{"content": "heart"}, http.StatusForbidden},
			{"comment content", commentPath, map[string]string{"content": "new comment"}, http.StatusBadRequest},
			{"comment deletion", commentPath + "/delete", nil, http.StatusForbidden},
		}
	}

	t.Run("Refused", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		issue, comment := createIssueWithComment(t, poster, "locked")
		for _, path := range []string{fmt.Sprintf("/user2/repo1/issues/%d", issue.Index), fmt.Sprintf("/user2/repo1/comments/%d", comment.ID)} {
			poster.MakeRequest(t, NewRequestWithValues(t, "POST", path+"/reactions/react", map[string]string{"content": "heart"}), http.StatusOK)
		}
		setIssueLock(t, issue.ID, true)
		issue = unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: issue.ID})
		comment = unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{ID: comment.ID})
		for _, request := range requests(issue, comment) {
			t.Run(request.name, func(t *testing.T) {
				resp := poster.MakeRequest(t, NewRequestWithValues(t, "POST", request.path, request.values), request.refused)
				assert.Contains(t, resp.Body.String(), "This discussion has been locked.")
			})
		}
		assert.Equal(t, issue, unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: issue.ID}))
		assert.Equal(t, comment, unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{ID: comment.ID}))
		assert.Equal(t, 2, unittest.GetCount(t, &issues_model.Reaction{IssueID: issue.ID, Type: "heart"}))
		assert.Zero(t, unittest.GetCount(t, &issues_model.Reaction{IssueID: issue.ID, Type: "eyes"}))
	})

	for _, tc := range []struct {
		name    string
		session *TestSession
		locked  bool
	}{
		{"Unlocked", poster, false},
		{"Repository owner", owner, true},
		{"Site administrator", admin, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			issue, comment := createIssueWithComment(t, poster, tc.name)
			setIssueLock(t, issue.ID, tc.locked)
			for _, request := range requests(issue, comment) {
				tc.session.MakeRequest(t, NewRequestWithValues(t, "POST", request.path, request.values), http.StatusOK)
			}
			issue = unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: issue.ID})
			assert.Equal(t, "new title", issue.Title)
			assert.Equal(t, "new content", issue.Content)
			unittest.AssertNotExistsBean(t, &issues_model.Comment{ID: comment.ID})
		})
	}
}

func TestLockedPullRequestWeb(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	reader, owner := loginUser(t, "user5"), loginUser(t, "user2")
	codeComment := map[string]string{
		"origin": "diff", "side": "proposed", "line": "2", "path": "iso-8859-1.txt", "content": "code comment", "single_review": "true",
		"latest_commit_id": "5c050d3b6d2db231ab1f64e324f1b6b9a0b181c2",
	}
	review := map[string]string{"content": "review", "type": "comment", "commit_id": "5c050d3b6d2db231ab1f64e324f1b6b9a0b181c2"}
	comments := func() int { return unittest.GetCount(t, &issues_model.Comment{IssueID: 3}) }

	setIssueLock(t, 3, true)
	before := comments()
	resp := reader.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/pulls/3/files/reviews/comments", codeComment), http.StatusForbidden)
	assert.Contains(t, resp.Body.String(), "You cannot comment on a locked issue.")
	for _, path := range []string{"files", "commits/5c050d3b6d2db231ab1f64e324f1b6b9a0b181c2"} {
		resp = reader.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/pulls/3/"+path+"/reviews/submit", review), http.StatusBadRequest)
		assert.Contains(t, resp.Body.String(), "You cannot comment on a locked issue.")
	}
	assert.Equal(t, before, comments())

	owner.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/pulls/3/files/reviews/comments", codeComment), http.StatusOK)
	owner.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/pulls/3/files/reviews/submit", review), http.StatusOK)
	assert.Greater(t, comments(), before)

	setIssueLock(t, 3, false)
	before = comments()
	reader.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/pulls/3/files/reviews/comments", codeComment), http.StatusOK)
	reader.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/pulls/3/files/reviews/submit", review), http.StatusOK)
	assert.Greater(t, comments(), before)

	t.Run("Target branch", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		// user11 opened pull request 1 of user12/repo10 and can't write there.
		poster := loginUser(t, "user11")
		target := map[string]string{"target_branch": "develop"}
		setIssueLock(t, 8, true)
		poster.MakeRequest(t, NewRequestWithValues(t, "POST", "/user12/repo10/pull/1/target_branch", target), http.StatusForbidden)
		assert.Equal(t, "master", unittest.AssertExistsAndLoadBean(t, &issues_model.PullRequest{IssueID: 8}).BaseBranch)
	})
}

func TestLockedIssueAPI(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	scopes := []auth_model.AccessTokenScope{auth_model.AccessTokenScopeWriteIssue, auth_model.AccessTokenScopeWriteRepository}
	posterSession := loginUser(t, "user5")
	poster := getTokenForLoggedInUser(t, posterSession, scopes...)
	owner := getUserToken(t, "user2", scopes...)

	upload := func(t *testing.T, url, token string, status int) *api.Attachment {
		t.Helper()
		body := &bytes.Buffer{}
		contentType := tests.WriteImageBody(t, generateImg(), "image.png", body)
		req := NewRequestWithBody(t, "POST", url, body).AddTokenAuth(token)
		req.Header.Add("Content-Type", contentType)
		resp := MakeRequest(t, req, status)
		if status != http.StatusCreated {
			return nil
		}
		attachment := new(api.Attachment)
		DecodeJSON(t, resp, attachment)
		return attachment
	}

	t.Run("Issue", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		issue, comment := createIssueWithComment(t, posterSession, "api")
		other, _ := createIssueWithComment(t, posterSession, "other")
		issueURL := fmt.Sprintf("/api/v1/repos/user2/repo1/issues/%d", issue.Index)
		commentURL := fmt.Sprintf("/api/v1/repos/user2/repo1/issues/comments/%d", comment.ID)
		assets := map[string]*api.Attachment{}
		for _, url := range []string{issueURL, commentURL} {
			assets[url] = upload(t, url+"/assets", poster, http.StatusCreated)
		}

		setIssueLock(t, issue.ID, true)
		before := unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{ID: comment.ID})
		for _, url := range []string{commentURL, fmt.Sprintf("%s/comments/%d", issueURL, comment.ID), fmt.Sprintf("/api/v1/repos/user2/repo1/issues/%d/comments/%d", other.Index, comment.ID)} {
			MakeRequest(t, NewRequestWithJSON(t, "PATCH", url, api.EditIssueCommentOption{Body: "changed"}).AddTokenAuth(poster), http.StatusForbidden)
			MakeRequest(t, NewRequest(t, "DELETE", url).AddTokenAuth(poster), http.StatusForbidden)
		}
		assert.Equal(t, before, unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{ID: comment.ID}))
		for url, attachment := range assets {
			upload(t, url+"/assets", poster, http.StatusForbidden)
			asset := fmt.Sprintf("%s/assets/%d", url, attachment.ID)
			MakeRequest(t, NewRequestWithValues(t, "PATCH", asset, map[string]string{"name": "renamed.png"}).AddTokenAuth(poster), http.StatusForbidden)
			MakeRequest(t, NewRequest(t, "DELETE", asset).AddTokenAuth(poster), http.StatusForbidden)
			posterSession.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/issues/attachments/remove", map[string]string{"file": attachment.UUID}), http.StatusForbidden)
			assert.Equal(t, "image.png", unittest.AssertExistsAndLoadBean(t, &repo_model.Attachment{ID: attachment.ID}).Name)
			MakeRequest(t, NewRequest(t, "GET", asset).AddTokenAuth(poster), http.StatusOK)
			MakeRequest(t, NewRequestWithValues(t, "PATCH", asset, map[string]string{"name": "renamed.png"}).AddTokenAuth(owner), http.StatusCreated)
		}
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", commentURL, api.EditIssueCommentOption{Body: "by owner"}).AddTokenAuth(owner), http.StatusOK)

		setIssueLock(t, issue.ID, false)
		for url, attachment := range assets {
			MakeRequest(t, NewRequest(t, "DELETE", fmt.Sprintf("%s/assets/%d", url, attachment.ID)).AddTokenAuth(poster), http.StatusNoContent)
		}
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", commentURL, api.EditIssueCommentOption{Body: "by poster"}).AddTokenAuth(poster), http.StatusOK)
		MakeRequest(t, NewRequest(t, "DELETE", commentURL).AddTokenAuth(poster), http.StatusNoContent)
	})

	t.Run("Pull request", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		url := "/api/v1/repos/user12/repo10/pulls/1"
		pullPoster, pullOwner := getUserToken(t, "user11", scopes...), getUserToken(t, "user12", scopes...)
		body, closed := "body", "closed"
		setIssueLock(t, 8, true)
		before := unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 8})
		for _, option := range []api.EditPullRequestOption{{Title: "title"}, {Body: &body}, {State: &closed}, {Base: "develop"}} {
			MakeRequest(t, NewRequestWithJSON(t, "PATCH", url, option).AddTokenAuth(pullPoster), http.StatusForbidden)
		}
		assert.Equal(t, before, unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: 8}))
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", url, api.EditPullRequestOption{Title: "by owner"}).AddTokenAuth(pullOwner), http.StatusCreated)
		setIssueLock(t, 8, false)
		MakeRequest(t, NewRequestWithJSON(t, "PATCH", url, api.EditPullRequestOption{Title: "by poster"}).AddTokenAuth(pullPoster), http.StatusCreated)
	})

	t.Run("Reviews", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		const reviews = "/api/v1/repos/user2/repo1/pulls/3/reviews"
		comment := api.CreatePullReviewComment{Path: "iso-8859-1.txt", Body: "code comment", NewLineNum: 2}
		create := func(t *testing.T, token string, event api.ReviewStateType, status int) *api.PullReview {
			t.Helper()
			resp := MakeRequest(t, NewRequestWithJSON(t, "POST", reviews, &api.CreatePullReviewOptions{Body: "review", Event: event, Comments: []api.CreatePullReviewComment{comment}}).AddTokenAuth(token), status)
			if status != http.StatusOK {
				return nil
			}
			review := new(api.PullReview)
			DecodeJSON(t, resp, review)
			return review
		}

		finished := create(t, poster, api.ReviewStateComment, http.StatusOK)
		pending := create(t, poster, api.ReviewStatePending, http.StatusOK)
		pendingURL := fmt.Sprintf("%s/%d", reviews, pending.ID)
		reviewComment := unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{ReviewID: finished.ID, Type: issues_model.CommentTypeCode})

		setIssueLock(t, 3, true)
		count := unittest.GetCount(t, &issues_model.Comment{IssueID: 3})
		for _, event := range []api.ReviewStateType{api.ReviewStateComment, api.ReviewStatePending, api.ReviewStateApproved} {
			create(t, poster, event, http.StatusForbidden)
		}
		MakeRequest(t, NewRequestWithJSON(t, "POST", pendingURL, &api.SubmitPullReviewOptions{Body: "submit", Event: api.ReviewStateComment}).AddTokenAuth(poster), http.StatusForbidden)
		MakeRequest(t, NewRequestWithJSON(t, "POST", pendingURL+"/comments", &comment).AddTokenAuth(poster), http.StatusForbidden)
		MakeRequest(t, NewRequest(t, "DELETE", fmt.Sprintf("%s/%d/comments/%d", reviews, finished.ID, reviewComment.ID)).AddTokenAuth(poster), http.StatusForbidden)
		MakeRequest(t, NewRequest(t, "DELETE", fmt.Sprintf("%s/%d", reviews, finished.ID)).AddTokenAuth(poster), http.StatusForbidden)
		assert.Equal(t, count, unittest.GetCount(t, &issues_model.Comment{IssueID: 3}))
		create(t, owner, api.ReviewStateComment, http.StatusOK)

		setIssueLock(t, 3, false)
		MakeRequest(t, NewRequestWithJSON(t, "POST", pendingURL+"/comments", &comment).AddTokenAuth(poster), http.StatusOK)
		MakeRequest(t, NewRequestWithJSON(t, "POST", pendingURL, &api.SubmitPullReviewOptions{Body: "submit", Event: api.ReviewStateComment}).AddTokenAuth(poster), http.StatusOK)
		MakeRequest(t, NewRequest(t, "DELETE", fmt.Sprintf("%s/%d/comments/%d", reviews, finished.ID, reviewComment.ID)).AddTokenAuth(poster), http.StatusNoContent)
		MakeRequest(t, NewRequest(t, "DELETE", fmt.Sprintf("%s/%d", reviews, finished.ID)).AddTokenAuth(poster), http.StatusNoContent)
	})
}

func TestRemoveUnattachedUpload(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	uploader, other := loginUser(t, "user5"), loginUser(t, "user4")
	uuid := createAttachment(t, uploader, "user2/repo1", "image.png", generateImg(), http.StatusOK)
	remove := func(session *TestSession, status int) {
		session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/issues/attachments/remove", map[string]string{"file": uuid}), status)
	}

	remove(other, http.StatusForbidden)
	unittest.AssertExistsAndLoadBean(t, &repo_model.Attachment{UUID: uuid})
	remove(uploader, http.StatusOK)
	unittest.AssertNotExistsBean(t, &repo_model.Attachment{UUID: uuid})
}

func TestLockedIssuePages(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	poster, owner := loginUser(t, "user5"), loginUser(t, "user2")
	page := func(t *testing.T, session *TestSession, url string) *HTMLDoc {
		t.Helper()
		return NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", url), http.StatusOK).Body)
	}
	issue, _ := createIssueWithComment(t, poster, "page")
	issueURL := fmt.Sprintf("/user2/repo1/issues/%d", issue.Index)
	poster.MakeRequest(t, NewRequestWithValues(t, "POST", issueURL+"/reactions/react", map[string]string{"content": "heart"}), http.StatusOK)

	for _, locked := range []bool{false, true} {
		t.Run(fmt.Sprintf("Locked %t", locked), func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			setIssueLock(t, issue.ID, locked)
			setIssueLock(t, 3, locked)
			for _, viewer := range []struct {
				session *TestSession
				allowed bool
			}{{poster, !locked}, {owner, true}} {
				doc := page(t, viewer.session, issueURL)
				for _, selector := range []string{"#issue-title-edit-show", "#issue-title-editor", ".select-reaction", "button.edit-content", "button.delete-comment", "button.quote-reply", "[data-can-edit]", "#comment-form"} {
					assert.Equal(t, viewer.allowed, doc.Find(selector).Length() > 0, selector)
				}
				assert.Equal(t, !viewer.allowed, doc.Find(".comment-reaction-button").HasClass("disabled"))

				files := page(t, viewer.session, "/user2/repo1/pulls/3/files")
				assert.Equal(t, viewer.allowed, files.Find(".add-code-comment").Length() > 0)
				assert.Equal(t, !viewer.allowed, files.Find("#review-box button.js-btn-review").HasClass("disabled"))
			}
		})
	}
}
