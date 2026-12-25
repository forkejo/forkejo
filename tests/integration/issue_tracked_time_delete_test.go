// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	issues_model "forgejo.org/models/issues"
	"forgejo.org/models/unittest"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
)

func TestDeleteTrackedTimeOfOtherIssue(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	deletedTimeComments := func(t *testing.T) int {
		t.Helper()
		return unittest.GetCount(t, &issues_model.Comment{Type: issues_model.CommentTypeDeleteTimeManual})
	}
	comments := deletedTimeComments(t)

	session := loginUser(t, "user2")
	token := getTokenForLoggedInUser(t, session, auth_model.AccessTokenScopeWriteIssue)
	admin := loginUser(t, "user1")
	adminToken := getTokenForLoggedInUser(t, admin, auth_model.AccessTokenScopeWriteIssue)

	// Entry 3 belongs to pull request 2 of the same repository, entry 7 to the private repository user2/repo2.
	for _, id := range []int64{3, 7} {
		t.Run(fmt.Sprintf("Entry %d", id), func(t *testing.T) {
			defer tests.PrintCurrentTest(t)()

			MakeRequest(t, NewRequestf(t, "DELETE", "/api/v1/repos/user2/repo1/issues/1/times/%d", id).AddTokenAuth(token), http.StatusNotFound)
			MakeRequest(t, NewRequestf(t, "DELETE", "/api/v1/repos/user2/repo1/issues/1/times/%d", id).AddTokenAuth(adminToken), http.StatusNotFound)
			session.MakeRequest(t, NewRequestf(t, "POST", "/user2/repo1/issues/1/times/%d/delete", id), http.StatusNotFound)

			assert.False(t, unittest.AssertExistsAndLoadBean(t, &issues_model.TrackedTime{ID: id}).Deleted)
			assert.Equal(t, comments, deletedTimeComments(t))
		})
	}

	t.Run("Through its own issue", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		session.MakeRequest(t, NewRequest(t, "POST", "/user2/repo1/pulls/2/times/3/delete"), http.StatusSeeOther)
		assert.True(t, unittest.AssertExistsAndLoadBean(t, &issues_model.TrackedTime{ID: 3}).Deleted)
		unittest.AssertExistsAndLoadBean(t, &issues_model.Comment{IssueID: 2, PosterID: 2, Type: issues_model.CommentTypeDeleteTimeManual})

		session.MakeRequest(t, NewRequest(t, "POST", "/user2/repo1/pulls/2/times/3/delete"), http.StatusNotFound)
		assert.Equal(t, comments+1, deletedTimeComments(t))

		MakeRequest(t, NewRequest(t, "DELETE", "/api/v1/repos/user2/repo1/issues/2/times/6").AddTokenAuth(adminToken), http.StatusNoContent)
		assert.True(t, unittest.AssertExistsAndLoadBean(t, &issues_model.TrackedTime{ID: 6}).Deleted)
	})

	t.Run("Delete button", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/pulls/2/times/add", map[string]string{"hours": "1"}), http.StatusSeeOther)
		page := NewHTMLParser(t, session.MakeRequest(t, NewRequest(t, "GET", "/user2/repo1/pulls/2"), http.StatusOK).Body)
		page.AssertElement(t, `.delete-time-form[action^="/user2/repo1/issues/2/times/"]`, true)
	})
}
