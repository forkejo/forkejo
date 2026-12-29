// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/db"
	"forgejo.org/models/unittest"
	user_model "forgejo.org/models/user"
	issue_indexer "forgejo.org/modules/indexer/issues"
	"forgejo.org/modules/queue"
	api "forgejo.org/modules/structs"
	"forgejo.org/modules/util"
	"forgejo.org/tests"
	"forgejo.org/tests/forgery"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOwnerVisibilityUpdatesRepositories(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	token := getUserToken(t, "user1", auth_model.AccessTokenScopeWriteAdmin, auth_model.AccessTokenScopeWriteOrganization, auth_model.AccessTokenScopeWriteIssue)

	user := forgery.CreateUser(t, nil)
	orgName := "owner-visibility"
	MakeRequest(t, NewRequestWithJSON(t, "POST", "/api/v1/orgs", &api.CreateOrgOption{UserName: orgName}).AddTokenAuth(token), http.StatusCreated)
	org := unittest.AssertExistsAndLoadBean(t, &user_model.User{Name: orgName})

	limited := "limited"
	for _, tc := range []struct {
		name  string
		owner *user_model.User
		url   string
		body  any
	}{
		{"User", user, "/api/v1/admin/users/" + user.Name, &api.EditUserOption{Visibility: limited}},
		{"Organization", org, "/api/v1/orgs/" + org.Name, &api.EditOrgOption{Visibility: &limited}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := forgery.CreateRepository(t, tc.owner, nil)

			assertExported := func(t *testing.T, expected bool) {
				t.Helper()
				exported, err := util.IsExist(filepath.Join(repo.RepoPath(), "git-daemon-export-ok"))
				require.NoError(t, err)
				assert.Equal(t, expected, exported)
			}
			search := func(t *testing.T, keyword string) []int64 {
				t.Helper()
				require.NoError(t, queue.GetManager().FlushAll(t.Context(), 10*time.Second))
				opts := &issue_indexer.SearchOptions{RepoIDs: []int64{repo.ID}}
				require.NoError(t, opts.WithKeyword(t.Context(), keyword))
				ids, _, err := issue_indexer.SearchIssues(t.Context(), opts)
				require.NoError(t, err)
				return ids
			}

			req := NewRequestWithJSON(t, "POST", fmt.Sprintf("/api/v1/repos/%s/issues", repo.FullName()), &api.CreateIssueOption{Title: "Waterfall"}).AddTokenAuth(token)
			var issue api.Issue
			DecodeJSON(t, MakeRequest(t, req, http.StatusCreated), &issue)
			assert.Equal(t, []int64{issue.ID}, search(t, "Waterfall"))
			assertExported(t, true)

			// The index only gets this title when it is updated for another reason.
			_, err := db.Exec(t.Context(), "UPDATE issue SET name = ? WHERE id = ?", "Zanzibar", issue.ID)
			require.NoError(t, err)
			assert.Empty(t, search(t, "Zanzibar"))

			MakeRequest(t, NewRequestWithJSON(t, "PATCH", tc.url, tc.body).AddTokenAuth(token), http.StatusOK)

			assert.Equal(t, []int64{issue.ID}, search(t, "Zanzibar"))
			assertExported(t, false)
		})
	}
}
