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
	"forgejo.org/models/organization"
	"forgejo.org/models/perm"
	"forgejo.org/models/unit"
	"forgejo.org/models/unittest"
	api "forgejo.org/modules/structs"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIssueActionsRequireWriteAccessToItem(t *testing.T) {
	// In org3/repo3, issue 6 has index 1 and pull request 12 has index 2. user4 is a member of team 2 only.
	type item struct {
		id, index int64
		link      string
	}
	issue, pull := item{6, 1, "/org3/repo3/issues/1"}, item{12, 2, "/org3/repo3/pulls/2"}

	for _, tc := range []struct {
		name               string
		readOnly           unit.Type
		refused, permitted item
	}{
		{"Write pull requests, read issues", unit.TypeIssues, issue, pull},
		{"Write issues, read pull requests", unit.TypePullRequests, pull, issue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer tests.PrepareTestEnv(t)()

			affected, err := db.GetEngine(db.DefaultContext).Where("team_id = ? AND `type` = ?", 2, tc.readOnly).Cols("access_mode").Update(&organization.TeamUnit{AccessMode: perm.AccessModeRead})
			require.NoError(t, err)
			require.EqualValues(t, 1, affected)

			session := loginUser(t, "user4")
			token := getTokenForLoggedInUser(t, session, auth_model.AccessTokenScopeWriteIssue)
			owner := loginUser(t, "user2")
			load := func(id int64) *issues_model.Issue {
				return unittest.AssertExistsAndLoadBean(t, &issues_model.Issue{ID: id})
			}
			before := load(tc.refused.id)
			comments := unittest.GetCount(t, &issues_model.Comment{IssueID: tc.refused.id})

			type action struct {
				path   string
				values map[string]string
			}
			actions := []action{
				{"status", map[string]string{"action": "close"}},
				{"labels", map[string]string{"action": "attach", "id": "3"}},
				{"labels", map[string]string{"action": "clear"}},
				{"assignee", map[string]string{"id": "4"}},
				{"assignee", map[string]string{"action": "clear"}},
				{"milestone", map[string]string{"id": "0"}},
				{"projects", map[string]string{"id": "0"}},
			}
			if tc.readOnly == unit.TypePullRequests { // Setting a project always needs write access to issues.
				actions = append(actions, action{"projects", map[string]string{"id": "2"}})
			}
			for _, action := range actions {
				for _, list := range []string{"issues", "pulls"} {
					url := fmt.Sprintf("/org3/repo3/%s/%s", list, action.path)
					for _, ids := range []string{fmt.Sprint(tc.refused.id), fmt.Sprintf("%d,%d", tc.permitted.id, tc.refused.id)} {
						action.values["issue_ids"] = ids
						session.MakeRequest(t, NewRequestWithValues(t, "POST", url, action.values), http.StatusNotFound)
					}
				}
			}
			for _, action := range []string{"lock", "unlock"} {
				session.MakeRequest(t, NewRequestWithValues(t, "POST", tc.refused.link+"/"+action, map[string]string{"reason": "Spam"}), http.StatusNotFound)
			}
			apiLock := fmt.Sprintf("/api/v1/repos/org3/repo3/issues/%d/lock", tc.refused.index)
			MakeRequest(t, NewRequestWithJSON(t, "PUT", apiLock, api.IssueLockOption{Reason: "Spam"}).AddTokenAuth(token), http.StatusForbidden)
			MakeRequest(t, NewRequest(t, "DELETE", apiLock).AddTokenAuth(token), http.StatusForbidden)

			assert.Equal(t, before, load(tc.refused.id))
			assert.Equal(t, comments, unittest.GetCount(t, &issues_model.Comment{IssueID: tc.refused.id}))
			assert.False(t, load(tc.permitted.id).IsClosed)

			for _, action := range actions {
				action.values["issue_ids"] = fmt.Sprint(tc.permitted.id)
				session.MakeRequest(t, NewRequestWithValues(t, "POST", "/org3/repo3/issues/"+action.path, action.values), http.StatusOK)
			}
			assert.True(t, load(tc.permitted.id).IsClosed)
			session.MakeRequest(t, NewRequestWithValues(t, "POST", tc.permitted.link+"/lock", map[string]string{"reason": "Spam"}), http.StatusOK)
			assert.True(t, load(tc.permitted.id).IsLocked)
			session.MakeRequest(t, NewRequest(t, "POST", tc.permitted.link+"/unlock"), http.StatusOK)
			apiLock = fmt.Sprintf("/api/v1/repos/org3/repo3/issues/%d/lock", tc.permitted.index)
			MakeRequest(t, NewRequestWithJSON(t, "PUT", apiLock, api.IssueLockOption{Reason: "Spam"}).AddTokenAuth(token), http.StatusNoContent)
			MakeRequest(t, NewRequest(t, "DELETE", apiLock).AddTokenAuth(token), http.StatusNoContent)

			owner.MakeRequest(t, NewRequestWithValues(t, "POST", "/org3/repo3/issues/status", map[string]string{"action": "close", "issue_ids": "6,12"}), http.StatusOK)
			assert.True(t, load(6).IsClosed)
			owner.MakeRequest(t, NewRequestWithValues(t, "POST", "/org3/repo3/issues/delete", map[string]string{"issue_ids": "6,12"}), http.StatusOK)
			unittest.AssertNotExistsBean(t, &issues_model.Issue{ID: 6})
		})
	}
}

func TestReviewRequestWithReadAccess(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	// user5 can only read user2/repo1 and declines the review that the owner requested.
	owner, reviewer := loginUser(t, "user2"), loginUser(t, "user5")
	request := func(session *TestSession, action string) {
		session.MakeRequest(t, NewRequestWithValues(t, "POST", "/user2/repo1/pulls/request_review", map[string]string{"issue_ids": "3", "id": "5", "action": action}), http.StatusOK)
	}
	request(owner, "attach")
	unittest.AssertExistsAndLoadBean(t, &issues_model.Review{IssueID: 3, ReviewerID: 5, Type: issues_model.ReviewTypeRequest})
	request(reviewer, "detach")
	unittest.AssertNotExistsBean(t, &issues_model.Review{IssueID: 3, ReviewerID: 5, Type: issues_model.ReviewTypeRequest})
}
