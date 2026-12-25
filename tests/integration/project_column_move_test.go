// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"testing"

	auth_model "forgejo.org/models/auth"
	"forgejo.org/models/perm"
	project_model "forgejo.org/models/project"
	"forgejo.org/models/unittest"
	"forgejo.org/tests"

	"github.com/stretchr/testify/assert"
)

func TestMoveOwnerProjectColumns(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	doAPIAddCollaborator(NewAPITestContext(t, "user2", "repo1", auth_model.AccessTokenScopeWriteRepository), "user5", perm.AccessModeWrite)(t)
	owner := loginUser(t, "user2")
	collaborator := loginUser(t, "user5")

	move := func(t *testing.T, session *TestSession, url string, status int, columnIDs ...int64) {
		t.Helper()
		columns := make([]map[string]any, 0, len(columnIDs))
		for sorting, columnID := range columnIDs {
			columns = append(columns, map[string]any{"columnID": columnID, "sorting": sorting})
		}
		session.MakeRequest(t, NewRequestWithJSON(t, "POST", url, map[string]any{"columns": columns}), status)
	}
	sorting := func(t *testing.T, columnID int64) int {
		t.Helper()
		return int(unittest.AssertExistsAndLoadBean(t, &project_model.Column{ID: columnID}).Sorting)
	}

	t.Run("Refused", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		// Project 4 belongs to user2, project 7 to org3.
		move(t, collaborator, "/user2/repo1/projects/4/move", http.StatusNotFound, 6, 4)
		move(t, owner, "/user2/repo1/projects/4/move", http.StatusNotFound, 6, 4)
		move(t, collaborator, "/user2/-/projects/4/move", http.StatusNotFound, 6, 4)
		move(t, owner, "/org3/repo3/projects/7/move", http.StatusNotFound, 10)
		// Project 1 belongs to user2/repo1.
		move(t, owner, "/user2/-/projects/1/move", http.StatusNotFound, 3, 2, 1)
		move(t, owner, "/user2/repo2/projects/1/move", http.StatusNotFound, 3, 2, 1)

		assert.Equal(t, 0, sorting(t, 4))
		assert.Equal(t, 1, sorting(t, 6))
		assert.Equal(t, 1, sorting(t, 10))
		assert.Equal(t, 0, sorting(t, 1))
	})

	t.Run("Allowed", func(t *testing.T) {
		defer tests.PrintCurrentTest(t)()

		move(t, collaborator, "/user2/repo1/projects/1/move", http.StatusOK, 3, 2, 1)
		assert.Equal(t, 0, sorting(t, 3))
		assert.Equal(t, 2, sorting(t, 1))

		move(t, owner, "/user2/-/projects/4/move", http.StatusOK, 6, 4)
		assert.Equal(t, 0, sorting(t, 6))
		assert.Equal(t, 1, sorting(t, 4))

		move(t, owner, "/org3/-/projects/7/move", http.StatusOK, 10)
		assert.Equal(t, 0, sorting(t, 10))
	})
}
