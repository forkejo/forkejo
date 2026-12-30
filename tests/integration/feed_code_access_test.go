// Copyright 2026 The Forkejo Authors. All rights reserved.
// SPDX-License-Identifier: GPL-3.0-or-later

package integration

import (
	"net/http"
	"testing"

	repo_model "forgejo.org/models/repo"
	unit_model "forgejo.org/models/unit"
	"forgejo.org/models/unittest"
	repo_service "forgejo.org/services/repository"
	"forgejo.org/tests"

	"github.com/stretchr/testify/require"
)

func TestRepositoryFeedCodeAccess(t *testing.T) {
	defer tests.PrepareTestEnv(t)()

	repo := unittest.AssertExistsAndLoadBean(t, &repo_model.Repository{ID: 1})
	requestFeeds := func(t *testing.T, expectedStatus int) {
		t.Helper()
		for _, path := range []string{"", "/src/branch/master", "/src/branch/master/README.md"} {
			for _, mimeType := range []string{"application/rss+xml", "application/atom+xml"} {
				MakeRequest(t, NewRequest(t, "GET", repo.Link()+path).SetHeader("Accept", mimeType), expectedStatus)
			}
		}
	}

	requestFeeds(t, http.StatusOK)

	require.NoError(t, repo_service.UpdateRepositoryUnits(t.Context(), repo, nil, []unit_model.Type{unit_model.TypeCode}))
	requestFeeds(t, http.StatusNotFound)
	MakeRequest(t, NewRequest(t, "GET", repo.Link()+".rss"), http.StatusOK)
}
